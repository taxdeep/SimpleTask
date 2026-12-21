// Period management store: list periods and advance their status.
package gl_store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

// ListPeriods returns every period for the company, ordered by fiscal year
// then period number.
func (s *Store) ListPeriods(ctx context.Context, tx platform.Tx) ([]glapi.PeriodInfo, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id::text, fiscal_year, period_no,
		       start_date::text, end_date::text, status::text
		FROM gl.periods
		WHERE company_id = $1
		ORDER BY fiscal_year, period_no`, string(tx.CompanyID()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []glapi.PeriodInfo
	for rows.Next() {
		var p glapi.PeriodInfo
		var st string
		if err := rows.Scan(&p.ID, &p.FiscalYear, &p.PeriodNo,
			&p.StartDate, &p.EndDate, &st); err != nil {
			return nil, err
		}
		p.Status = glapi.PeriodStatus(st)
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetStatus advances a period's status. The transition must be forward only:
// open → locked → closed. Locking or closing is irreversible (the DB trigger
// refuses postings into locked/closed periods; closing also refuses adjusting
// entries).
func (s *Store) SetPeriodStatus(ctx context.Context, tx platform.Tx, periodID string, status glapi.PeriodStatus) error {
	// Read the current status, locked for update so concurrent transitions
	// cannot race.
	var cur string
	if err := tx.QueryRowContext(ctx, `
		SELECT status::text FROM gl.periods
		WHERE company_id = $1 AND id = $2
		FOR UPDATE`, string(tx.CompanyID()), periodID).Scan(&cur); err != nil {
		return fmt.Errorf("gl: period lookup: %w", err)
	}
	rank := func(st glapi.PeriodStatus) int {
		switch st {
		case glapi.PeriodOpen:
			return 0
		case glapi.PeriodLocked:
			return 1
		case glapi.PeriodClosed:
			return 2
		}
		return -1
	}
	curRank, newRank := rank(glapi.PeriodStatus(cur)), rank(status)
	if curRank < 0 || newRank < 0 {
		return errors.New("gl: unknown period status")
	}
	if newRank != curRank+1 {
		return errors.New("gl: period status must advance one step (open → locked → closed)")
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE gl.periods SET status = $2::gl_period_status, version = version + 1
		WHERE company_id = $1 AND id = $3`,
		string(tx.CompanyID()), string(status), periodID)
	if err != nil {
		return fmt.Errorf("gl: set period status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// LastPeriod returns the highest-numbered period of a fiscal year.
func (s *Store) LastPeriod(ctx context.Context, tx platform.Tx, fiscalYear int) (glapi.PeriodInfo, error) {
	var p glapi.PeriodInfo
	var st string
	err := tx.QueryRowContext(ctx, `
		SELECT id::text, fiscal_year, period_no, start_date::text, end_date::text, status::text
		FROM gl.periods
		WHERE company_id = $1 AND fiscal_year = $2
		ORDER BY period_no DESC LIMIT 1`,
		string(tx.CompanyID()), fiscalYear).
		Scan(&p.ID, &p.FiscalYear, &p.PeriodNo, &p.StartDate, &p.EndDate, &st)
	if err != nil {
		return glapi.PeriodInfo{}, ErrNotFound
	}
	p.Status = glapi.PeriodStatus(st)
	return p, nil
}

// YearEndRows collects the closing rows for a fiscal year: every income and
// expense account with its net balance (debit_total - credit_total), plus the
// retained-earnings equity account that receives the difference.
func (s *Store) YearEndRows(ctx context.Context, tx platform.Tx, fiscalYear int) (glapi.YearEndData, error) {
	var out glapi.YearEndData
	out.FiscalYear = fiscalYear

	rows, err := tx.QueryContext(ctx, `
		SELECT a.code, a.name, a.type::text,
		       COALESCE(SUM(b.debit_total),0)::text,
		       COALESCE(SUM(b.credit_total),0)::text
		FROM gl.accounts a
		LEFT JOIN gl.balances b ON b.account_id = a.id
		LEFT JOIN gl.periods p ON p.id = b.period_id
		WHERE a.company_id = $1 AND p.fiscal_year = $2
		  AND a.type IN ('income','expense') AND a.is_postable = TRUE
		GROUP BY a.id, a.code, a.name, a.type
		ORDER BY a.code`,
		string(tx.CompanyID()), fiscalYear)
	if err != nil {
		return glapi.YearEndData{}, fmt.Errorf("gl: year-end rows: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var l glapi.YearEndLine
		var typ, debit, credit string
		if err := rows.Scan(&l.AccountCode, &l.AccountName, &typ, &debit, &credit); err != nil {
			return glapi.YearEndData{}, err
		}
		l.Type = glapi.AccountType(typ)
		l.Net = mustMoney(debit).Sub(mustMoney(credit))
		if !l.Net.IsZero() {
			out.Lines = append(out.Lines, l)
		}
	}
	if err := rows.Err(); err != nil {
		return glapi.YearEndData{}, err
	}

	// Resolve the two equity targets: 3100 Current Year Earnings (month-end
	// target) and 3200 Retained Earnings (year-end target), each preferring
	// the exact code and falling back to the first equity account.
	cy, re, err := s.equityTargets(ctx, tx)
	if err != nil {
		return glapi.YearEndData{}, err
	}
	out.CurrentYearCode, out.CurrentYearName = cy.Code, cy.Name
	out.RetainedCode, out.RetainedName = re.Code, re.Name

	// The year-end close also zeroes the current-year earnings account (3100),
	// which holds the accumulated month-end closings, into retained earnings.
	if cy.Code != re.Code {
		var debit, credit string
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(b.debit_total),0)::text,
			       COALESCE(SUM(b.credit_total),0)::text
			FROM gl.accounts a
			LEFT JOIN gl.balances b ON b.account_id = a.id
			LEFT JOIN gl.periods p ON p.id = b.period_id
			WHERE a.company_id = $1 AND p.fiscal_year = $2
			  AND a.code = $3`,
			string(tx.CompanyID()), fiscalYear, cy.Code).Scan(&debit, &credit); err != nil {
			return glapi.YearEndData{}, fmt.Errorf("gl: year-end current-year: %w", err)
		}
		net := mustMoney(debit).Sub(mustMoney(credit))
		if !net.IsZero() {
			out.Lines = append(out.Lines, glapi.YearEndLine{
				AccountCode: cy.Code,
				AccountName: cy.Name,
				Type:        glapi.AccountEquity,
				Net:         net,
			})
		}
	}
	return out, nil
}

// BaseCurrency returns the company's functional currency from tenancy. The
// query runs inside the transaction's RLS context; tenancy.companies exposes a
// SELECT USING (true) policy, so the company id is the only filter needed.
func (s *Store) BaseCurrency(ctx context.Context, tx platform.Tx) (string, error) {
	var cur string
	err := tx.QueryRowContext(ctx, `
		SELECT base_currency FROM tenancy.companies WHERE id = $1`,
		string(tx.CompanyID())).Scan(&cur)
	if err != nil {
		return "", fmt.Errorf("gl: base currency: %w", err)
	}
	if cur == "" {
		cur = "CAD"
	}
	return cur, nil
}

// PeriodIncomeRows returns the income/expense net balances for a single period
// plus the retained-earnings account. Used by MonthlyClose to build the monthly
// P&L closing entry.
func (s *Store) PeriodIncomeRows(ctx context.Context, tx platform.Tx, periodID string) (glapi.YearEndData, error) {
	var out glapi.YearEndData

	// Resolve the period so we know the fiscal year.
	per, err := s.PeriodByID(ctx, tx, periodID)
	if err != nil {
		return glapi.YearEndData{}, err
	}
	out.FiscalYear = per.FiscalYear

	rows, err := tx.QueryContext(ctx, `
		SELECT a.code, a.name, a.type::text,
		       COALESCE(SUM(b.debit_total),0)::text,
		       COALESCE(SUM(b.credit_total),0)::text
		FROM gl.accounts a
		LEFT JOIN gl.balances b ON b.account_id = a.id
		WHERE a.company_id = $1 AND b.period_id = $2
		  AND a.type IN ('income','expense') AND a.is_postable = TRUE
		GROUP BY a.id, a.code, a.name, a.type
		ORDER BY a.code`,
		string(tx.CompanyID()), periodID)
	if err != nil {
		return glapi.YearEndData{}, fmt.Errorf("gl: period income rows: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var l glapi.YearEndLine
		var typ, debit, credit string
		if err := rows.Scan(&l.AccountCode, &l.AccountName, &typ, &debit, &credit); err != nil {
			return glapi.YearEndData{}, err
		}
		l.Type = glapi.AccountType(typ)
		l.Net = mustMoney(debit).Sub(mustMoney(credit))
		if !l.Net.IsZero() {
			out.Lines = append(out.Lines, l)
		}
	}
	if err := rows.Err(); err != nil {
		return glapi.YearEndData{}, err
	}

	// Same two-target resolution as YearEndRows. MonthlyClose reads
	// CurrentYearCode; YearEndClose reads RetainedCode.
	cy, re, err := s.equityTargets(ctx, tx)
	if err != nil {
		return glapi.YearEndData{}, err
	}
	out.CurrentYearCode, out.CurrentYearName = cy.Code, cy.Name
	out.RetainedCode, out.RetainedName = re.Code, re.Name
	return out, nil
}

// PeriodByID loads one period by id.
func (s *Store) PeriodByID(ctx context.Context, tx platform.Tx, periodID string) (glapi.PeriodInfo, error) {
	var p glapi.PeriodInfo
	var st string
	err := tx.QueryRowContext(ctx, `
		SELECT id::text, fiscal_year, period_no, start_date::text, end_date::text, status::text
		FROM gl.periods
		WHERE company_id = $1 AND id = $2`,
		string(tx.CompanyID()), periodID).
		Scan(&p.ID, &p.FiscalYear, &p.PeriodNo, &p.StartDate, &p.EndDate, &st)
	if err != nil {
		return glapi.PeriodInfo{}, ErrNotFound
	}
	p.Status = glapi.PeriodStatus(st)
	return p, nil
}

// LockPeriod loads one period and locks its row FOR UPDATE until the
// transaction ends (see PeriodForDate for the postings' side).
func (s *Store) LockPeriod(ctx context.Context, tx platform.Tx, periodID string) (glapi.PeriodInfo, error) {
	var p glapi.PeriodInfo
	var st string
	err := tx.QueryRowContext(ctx, `
		SELECT id::text, fiscal_year, period_no, start_date::text, end_date::text, status::text
		FROM gl.periods
		WHERE company_id = $1 AND id = $2
		FOR UPDATE`,
		string(tx.CompanyID()), periodID).
		Scan(&p.ID, &p.FiscalYear, &p.PeriodNo, &p.StartDate, &p.EndDate, &st)
	if errors.Is(err, sql.ErrNoRows) {
		return glapi.PeriodInfo{}, ErrNotFound
	}
	if err != nil {
		return glapi.PeriodInfo{}, fmt.Errorf("gl: lock period: %w", err)
	}
	p.Status = glapi.PeriodStatus(st)
	return p, nil
}

// LockFiscalYear locks every period row of a fiscal year FOR UPDATE, in
// period order, until the transaction ends.
func (s *Store) LockFiscalYear(ctx context.Context, tx platform.Tx, fiscalYear int) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT id FROM gl.periods
		WHERE company_id = $1 AND fiscal_year = $2
		ORDER BY period_no
		FOR UPDATE`, string(tx.CompanyID()), fiscalYear)
	if err != nil {
		return fmt.Errorf("gl: lock fiscal year: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
	}
	return rows.Err()
}

// equityTarget is a closing target account.
type equityTarget struct{ Code, Name string }

// equityTargets returns the two closing targets: the accounts playing the
// current-year-earnings role (month-end close, default 3100) and the
// retained-earnings role (year-end close, default 3200). Each must be an
// active, postable equity account; a missing one is refused rather than
// silently replaced by another equity account, which would post a year's
// earnings somewhere the user did not choose.
func (s *Store) equityTargets(ctx context.Context, tx platform.Tx) (cy, re equityTarget, err error) {
	get := func(role glapi.Role) (equityTarget, error) {
		code, err := glapi.RoleCode(ctx, tx, role)
		if err != nil {
			return equityTarget{}, err
		}
		var t equityTarget
		var typ string
		var postable, active bool
		err = tx.QueryRowContext(ctx, `
			SELECT code, name, type::text, is_postable, is_active FROM gl.accounts
			WHERE company_id = $1 AND code = $2`, string(tx.CompanyID()), code).
			Scan(&t.Code, &t.Name, &typ, &postable, &active)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (typ != "equity" || !postable || !active)) {
			return equityTarget{}, gl_domain.Refuse("gl.closing_account_missing",
				"gl: the %s account %s must be an active, postable equity account", role, code)
		}
		return t, err
	}
	if cy, err = get(glapi.RoleCurrentEarnings); err != nil {
		return
	}
	re, err = get(glapi.RoleRetainedEarnings)
	return
}
