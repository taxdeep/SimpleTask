package provision

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"
)

// Accounting periods.
//
// A fiscal year is labelled by the calendar year it STARTS in (the frontend's
// currentFiscalYear uses the same rule): with fiscal_year_start = 04-01,
// fiscal year 2026 runs 2026-04-01 .. 2027-03-31. Only the month and day of
// tenancy.companies.fiscal_year_start matter; its year is just a seed.
//
// Each fiscal year has twelve monthly periods starting on the fiscal start
// day. Every period's start is computed from the fiscal start (not from the
// previous period), so a 31st start day clamps per month without drifting,
// and consecutive periods are always contiguous (end = next start - 1).
//
// The current AND the next fiscal year are kept open ahead of time, at
// startup and on a timer (see EnsureAllPeriods), so posting keeps working
// across the year boundary without a restart. Earlier years (back-dated
// entries, opening balances) are opened explicitly with EnsureFiscalYear.

var (
	// ErrPeriodOverlap means the fiscal year's dates collide with existing
	// periods of a different shape, typically because fiscal_year_start was
	// changed after periods were created. Nothing is inserted.
	ErrPeriodOverlap = errors.New("provision: fiscal year overlaps existing periods")
	// ErrBadFiscalYear is returned for a fiscal year outside a sane range.
	ErrBadFiscalYear = errors.New("provision: fiscal year out of range")
	// ErrCompanyNotFound is returned when the company row does not exist.
	ErrCompanyNotFound = errors.New("provision: company not found")
)

// FiscalYearContaining returns the label of the fiscal year containing d for
// a fiscal year starting on (startMonth, startDay).
func FiscalYearContaining(d time.Time, startMonth time.Month, startDay int) int {
	if d.Month() < startMonth || (d.Month() == startMonth && d.Day() < startDay) {
		return d.Year() - 1
	}
	return d.Year()
}

// fiscalStart reads the month and day the company's fiscal year starts on.
func fiscalStart(ctx context.Context, tx Execer, companyID string) (time.Month, int, error) {
	var m, d int
	err := tx.QueryRowContext(ctx, `
		SELECT extract(month FROM fiscal_year_start)::int,
		       extract(day   FROM fiscal_year_start)::int
		FROM tenancy.companies WHERE id = $1::uuid`, companyID).Scan(&m, &d)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, ErrCompanyNotFound
	}
	if err != nil {
		return 0, 0, fmt.Errorf("provision: read fiscal year start: %w", err)
	}
	return time.Month(m), d, nil
}

// genPeriods is the twelve periods of fiscal year $2 for a fiscal start of
// month $3 / day $4. The day is added to the 1st (not passed to make_date) so
// a Feb 29 seed doesn't fail in a non-leap year.
const genPeriods = `
	gen AS (
		SELECT g AS period_no,
		       (x.fs + (g - 1) * interval '1 month')::date     AS start_date,
		       (x.fs + g * interval '1 month')::date - 1       AS end_date
		FROM (SELECT make_date($2::int, $3::int, 1) + ($4::int - 1) AS fs) x,
		     generate_series(1, 12) g
	)`

// EnsureFiscalYear creates the twelve open periods of fiscal year fy for the
// company, filling in any that are missing. It is idempotent. It returns how
// many periods were created, and ErrPeriodOverlap (creating nothing) if the
// year's dates collide with differently-shaped existing periods.
//
// tx must be scoped to the company (app.company_id set), as gl.periods is
// under RLS.
func EnsureFiscalYear(ctx context.Context, tx Execer, companyID string, fy int) (int, error) {
	if fy < 1900 || fy > 9998 {
		return 0, ErrBadFiscalYear
	}
	month, day, err := fiscalStart(ctx, tx, companyID)
	if err != nil {
		return 0, err
	}

	// Refuse to create periods whose dates overlap periods that aren't exactly
	// the ones we would generate: two periods covering one date would make
	// "which period does this entry belong to" ambiguous.
	var clashes int
	if err := tx.QueryRowContext(ctx, `WITH `+genPeriods+`
		SELECT count(*)
		FROM gl.periods p
		JOIN gen ON p.start_date <= gen.end_date AND p.end_date >= gen.start_date
		WHERE p.company_id = $1::uuid
		  AND NOT (p.fiscal_year = $2::int AND p.period_no = gen.period_no
		           AND p.start_date = gen.start_date AND p.end_date = gen.end_date)`,
		companyID, fy, int(month), day).Scan(&clashes); err != nil {
		return 0, fmt.Errorf("provision: check period overlap: %w", err)
	}
	if clashes > 0 {
		return 0, fmt.Errorf("%w (fiscal year %d, %d conflicting periods)", ErrPeriodOverlap, fy, clashes)
	}

	res, err := tx.ExecContext(ctx, `WITH `+genPeriods+`
		INSERT INTO gl.periods (company_id, fiscal_year, period_no, start_date, end_date, status)
		SELECT $1::uuid, $2::int, gen.period_no, gen.start_date, gen.end_date, 'open'
		FROM gen
		ON CONFLICT (company_id, fiscal_year, period_no) DO NOTHING`,
		companyID, fy, int(month), day)
	if err != nil {
		return 0, fmt.Errorf("provision: create periods for %d: %w", fy, err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// ErrPeriodsInUse is returned by ReshapePeriods when the company's books
// already depend on the current period layout: an entry (of any status) sits
// in a period, or a period has been locked or closed. Entry numbers are per
// fiscal year and periods carry balances and closes, so they can't be
// relabelled; changing the fiscal year start then needs a proper transition.
var ErrPeriodsInUse = errors.New("provision: periods are in use")

// ReshapePeriods rebuilds the company's periods after its fiscal year start
// changed (call it after tenancy.companies.fiscal_year_start is updated, in
// the same transaction). Without this the old-shape periods block
// EnsureFiscalYear with ErrPeriodOverlap and no new year could be opened.
//
//   - Periods that already fit the new start (e.g. changing back to the start
//     the books were kept in) are kept; only missing years are added.
//   - Otherwise, while no period is in use, every period is empty and open:
//     they are deleted and the same fiscal years (plus the current and next
//     one) are created in the new shape.
//   - Otherwise ErrPeriodsInUse, and nothing changes.
//
// The periods are locked first, so a concurrent posting either commits before
// the in-use check sees it or waits and then fails on the deleted period.
func ReshapePeriods(ctx context.Context, tx Execer, companyID string, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `
		SELECT 1 FROM gl.periods WHERE company_id = $1::uuid FOR UPDATE`, companyID); err != nil {
		return fmt.Errorf("provision: lock periods: %w", err)
	}
	month, day, err := fiscalStart(ctx, tx, companyID)
	if err != nil {
		return err
	}
	// Periods not exactly as genPeriods would make them for the new start.
	var misfits int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM gl.periods p,
		     LATERAL (SELECT make_date(p.fiscal_year, $2::int, 1) + ($3::int - 1) AS fs) x
		WHERE p.company_id = $1::uuid
		  AND (p.period_no NOT BETWEEN 1 AND 12
		       OR p.start_date <> (x.fs + (p.period_no - 1) * interval '1 month')::date
		       OR p.end_date   <> (x.fs + p.period_no * interval '1 month')::date - 1)`,
		companyID, int(month), day).Scan(&misfits); err != nil {
		return fmt.Errorf("provision: check period shape: %w", err)
	}
	if misfits == 0 {
		return EnsurePeriods(ctx, tx, companyID, now)
	}
	inUse, err := PeriodsInUse(ctx, tx, companyID)
	if err != nil {
		return err
	}
	if inUse {
		return ErrPeriodsInUse
	}

	// The range of fiscal years opened so far (e.g. a past year opened for
	// opening balances), so the same years are open afterwards.
	var minFY, maxFY sql.NullInt64
	if err := tx.QueryRowContext(ctx, `
		SELECT min(fiscal_year), max(fiscal_year) FROM gl.periods WHERE company_id = $1::uuid`,
		companyID).Scan(&minFY, &maxFY); err != nil {
		return fmt.Errorf("provision: read fiscal years: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM gl.periods WHERE company_id = $1::uuid`, companyID); err != nil {
		return fmt.Errorf("provision: delete periods: %w", err)
	}
	// Fiscal years of one shape never overlap each other, so this can't clash.
	if minFY.Valid {
		for fy := int(minFY.Int64); fy <= int(maxFY.Int64); fy++ {
			if _, err := EnsureFiscalYear(ctx, tx, companyID, fy); err != nil {
				return err
			}
		}
	}
	return EnsurePeriods(ctx, tx, companyID, now)
}

// PeriodsInUse reports whether any of the company's periods holds a journal
// entry or is no longer open (see ErrPeriodsInUse).
func PeriodsInUse(ctx context.Context, tx Execer, companyID string) (bool, error) {
	var inUse bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM gl.journal_entries WHERE company_id = $1::uuid)
		    OR EXISTS (SELECT 1 FROM gl.periods WHERE company_id = $1::uuid AND status <> 'open')`,
		companyID).Scan(&inUse)
	if err != nil {
		return false, fmt.Errorf("provision: check periods in use: %w", err)
	}
	return inUse, nil
}

// EnsurePeriods makes sure the fiscal year containing `now` and the one after
// it exist. Creating next year ahead of time is what lets postings dated on
// or after the year boundary succeed with no restart or manual step.
func EnsurePeriods(ctx context.Context, tx Execer, companyID string, now time.Time) error {
	month, day, err := fiscalStart(ctx, tx, companyID)
	if err != nil {
		return err
	}
	cur := FiscalYearContaining(now, month, day)
	for _, fy := range []int{cur, cur + 1} {
		if _, err := EnsureFiscalYear(ctx, tx, companyID, fy); err != nil {
			return err
		}
	}
	return nil
}

// EnsureAllPeriods runs EnsurePeriods for every active company, each in its
// own company-scoped transaction. One failing company (e.g. a period overlap
// after a fiscal-year-start change) does not stop the others; all errors are
// returned joined. Safe to run on every startup and periodically.
func EnsureAllPeriods(ctx context.Context, pool *sql.DB, now time.Time) error {
	rows, err := pool.QueryContext(ctx, `SELECT id::text FROM tenancy.companies WHERE status = 'active'`)
	if err != nil {
		return fmt.Errorf("provision: list companies: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	var errs []error
	for _, id := range ids {
		if err := ensurePeriodsForCompany(ctx, pool, id, now); err != nil {
			errs = append(errs, fmt.Errorf("company %s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

func ensurePeriodsForCompany(ctx context.Context, pool *sql.DB, companyID string, now time.Time) error {
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT set_config('app.company_id', $1, true)`, companyID); err != nil {
		return fmt.Errorf("provision: set company scope: %w", err)
	}
	if err := EnsurePeriods(ctx, tx, companyID, now); err != nil {
		return err
	}
	return tx.Commit()
}

// KeepPeriodsAhead runs EnsureAllPeriods every `every` until ctx is done, so
// a long-running server rolls into a new fiscal year on its own.
func KeepPeriodsAhead(ctx context.Context, pool *sql.DB, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := EnsureAllPeriods(ctx, pool, time.Now()); err != nil {
				log.Printf("ensure periods: %v", err)
			}
		}
	}
}
