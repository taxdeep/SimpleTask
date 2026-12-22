// Package gl_store implements the gl service's Store interface against
// PostgreSQL. It runs inside a platform.Tx so that posting, balance updates and
// the outbox event all share one transaction (ADR 4.4).
//
// Every query is scoped by company_id explicitly (the RLS policy is the first
// line of defence; the explicit WHERE is the second — ADR 3). The company id is
// read from tx.CompanyID() and is never passed in by the caller, so it cannot
// be forgotten.
package gl_store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	glapi "citus/core/gl/api"
	gl_service "citus/core/gl/service"
	"citus/core/platform"
)

// Store implements gl_service.Store.
type Store struct{}

// Compile-time assertion that Store satisfies the gl service Store interface.
var _ gl_service.Store = (*Store)(nil)

// New constructs the gl store.
func New() *Store { return &Store{} }

// ErrNotFound is returned when a requested row does not exist.
var ErrNotFound = gl_service.ErrNotFound

// AccountByCode returns an active chart-of-accounts node by code, scoped to
// the transaction's company (ADR 3: explicit company_id filter as second line
// of defence behind RLS). It share-locks the row until the transaction ends,
// so a concurrent deactivation (FOR UPDATE in accountState) waits for the
// posting and then sees its balance, instead of deactivating an account a
// posting is about to use.
func (s *Store) AccountByCode(ctx context.Context, tx platform.Tx, code string) (glapi.Account, error) {
	companyID := tx.CompanyID()
	row := tx.QueryRowContext(ctx, `
		SELECT id, code, name, type::text, is_postable, control_module, currency
		FROM gl.accounts
		WHERE company_id = $1 AND code = $2 AND is_active = TRUE
		FOR SHARE`,
		string(companyID), code)
	var a glapi.Account
	var typ string
	if err := row.Scan(&a.ID, &a.Code, &a.Name, &typ, &a.IsPostable, &a.ControlModule, &a.Currency); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return a, ErrNotFound
		}
		return a, err
	}
	a.Type = glapi.AccountType(typ)
	return a, nil
}

// InactiveAccounts returns the codes of the given accounts that are inactive,
// share-locking the rows read (see AccountByCode).
func (s *Store) InactiveAccounts(ctx context.Context, tx platform.Tx, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT code, is_active FROM gl.accounts
		WHERE company_id = $1 AND id::text = ANY($2)
		ORDER BY code
		FOR SHARE`,
		string(tx.CompanyID()), ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var code string
		var active bool
		if err := rows.Scan(&code, &active); err != nil {
			return nil, err
		}
		if !active {
			out = append(out, code)
		}
	}
	return out, rows.Err()
}

// PeriodForDate returns the period containing the date, scoped to the company.
// It share-locks the period row for the rest of the transaction: a month-end
// close or status change (FOR UPDATE) waits for the posting to commit, and a
// posting that waited reads the period's new status.
func (s *Store) PeriodForDate(ctx context.Context, tx platform.Tx, date platform.Date) (glapi.Period, error) {
	companyID := tx.CompanyID()
	row := tx.QueryRowContext(ctx, `
		SELECT id, fiscal_year, period_no, status::text
		FROM gl.periods
		WHERE company_id = $1 AND start_date <= $2::date AND end_date >= $2::date
		FOR SHARE`,
		string(companyID), string(date))
	var p glapi.Period
	var status string
	if err := row.Scan(&p.ID, &p.FiscalYear, &p.PeriodNo, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return p, ErrNotFound
		}
		return p, err
	}
	p.Status = glapi.PeriodStatus(status)
	return p, nil
}

// NextEntryNo atomically allocates the next entry number for (company, fiscal
// year). It locks the counter row FOR UPDATE so concurrent postings in the same
// company/year serialise on this point (ADR 6.1). It is deliberately not a
// sequence: a rolled-back posting must not leave a gap (ADR 2.1).
func (s *Store) NextEntryNo(ctx context.Context, tx platform.Tx, fiscalYear int) (int, error) {
	companyID := tx.CompanyID()
	// Upsert the counter row, then lock and increment.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO gl.entry_counters (company_id, fiscal_year, last_entry_no)
		VALUES ($1, $2, 0)
		ON CONFLICT (company_id, fiscal_year) DO NOTHING`,
		string(companyID), fiscalYear); err != nil {
		return 0, err
	}

	var next int
	err := tx.QueryRowContext(ctx, `
		UPDATE gl.entry_counters
		SET last_entry_no = last_entry_no + 1, version = version + 1
		WHERE company_id = $1 AND fiscal_year = $2
		RETURNING last_entry_no`,
		string(companyID), fiscalYear).Scan(&next)
	if err != nil {
		return 0, err
	}
	return next, nil
}

// InsertEntry persists the header and all lines, returning the new entry id.
// The header is inserted as 'draft', lines are added, then the header is moved
// to 'posted' — that transition is the single point at which the balance,
// period and control-account triggers fire (ADR 2.1/6.2). Inserting lines after
// a header is already 'posted' would be rejected by the immutability trigger.
func (s *Store) InsertEntry(ctx context.Context, tx platform.Tx, e gl_service.StoredEntry) (string, error) {
	companyID := tx.CompanyID()
	var entryID string
	err := tx.QueryRowContext(ctx, `
		INSERT INTO gl.journal_entries
		  (company_id, fiscal_year, entry_no, entry_date, period_id, status,
		   entry_type, memo, source_module, source_id, idempotency_key, reverses_id, corrects_id)
		VALUES ($1, $2, $3, $4::date, $5, 'draft', $6::gl_entry_type, $7, $8, $9, $10, $11, $12)
		RETURNING id`,
		string(companyID), e.FiscalYear, e.EntryNo, string(e.EntryDate), e.PeriodID,
		string(e.EntryType), e.Memo, e.SourceModule, e.SourceID, e.IdempotencyKey,
		nullableID(e.ReversesID), nullableID(e.CorrectsID)).Scan(&entryID)
	if err != nil {
		return "", fmt.Errorf("gl_store: insert entry: %w", err)
	}

	if len(e.Lines) == 0 {
		return "", errors.New("gl_store: entry has no lines")
	}
	for i, l := range e.Lines {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gl.journal_lines
			  (company_id, entry_id, account_id, debit, credit, currency, fx_rate,
			   base_debit, base_credit, contact_id, tax_code, memo, line_no)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
			string(companyID), entryID, l.AccountID,
			l.Debit.String(), l.Credit.String(), l.Currency, l.Rate.String(),
			l.BaseDebit.String(), l.BaseCredit.String(),
			nullableID(l.ContactID), l.TaxCodeID, l.Memo, i+1); err != nil {
			return "", fmt.Errorf("gl_store: insert line: %w", err)
		}
	}

	// Transition draft -> posted. This single UPDATE fires the balance, period
	// and control-account triggers with all lines present.
	if _, err := tx.ExecContext(ctx, `
		UPDATE gl.journal_entries
		SET status='posted', posted_by=$2, posted_at=now()
		WHERE id=$1`, entryID, nullableID(string(tx.UserID()))); err != nil {
		return "", fmt.Errorf("gl_store: post entry: %w", err)
	}
	return entryID, nil
}

// UpdateBalances applies debit/credit deltas to gl.balances in the same
// transaction. It upserts per (account, period, currency), adding to existing
// totals (ADR "余额").
func (s *Store) UpdateBalances(ctx context.Context, tx platform.Tx, deltas []gl_service.BalanceDelta) error {
	companyID := tx.CompanyID()
	for _, d := range deltas {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gl.balances
			  (company_id, account_id, period_id, currency, debit_total, credit_total)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (company_id, account_id, period_id, currency) DO UPDATE SET
			  debit_total  = gl.balances.debit_total  + EXCLUDED.debit_total,
			  credit_total = gl.balances.credit_total + EXCLUDED.credit_total,
			  version      = gl.balances.version + 1`,
			string(companyID), d.AccountID, d.PeriodID, d.Currency,
			d.Debit.String(), d.Credit.String()); err != nil {
			return fmt.Errorf("gl_store: update balance: %w", err)
		}
	}
	return nil
}

// EntryIDByIdempotencyKey returns the id of the posted entry that used the
// key, or ErrNotFound.
func (s *Store) EntryIDByIdempotencyKey(ctx context.Context, tx platform.Tx, key string) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `
		SELECT id::text FROM gl.journal_entries
		WHERE company_id = $1 AND idempotency_key = $2 AND status = 'posted'`,
		string(tx.CompanyID()), key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// EntryByID loads a posted entry with its lines, used to build a reversal.
// It returns glapi.ErrEntryNotFound when the entry does not exist or is not posted.
func (s *Store) EntryByID(ctx context.Context, tx platform.Tx, entryID string) (gl_service.StoredEntry, error) {
	companyID := tx.CompanyID()
	var e gl_service.StoredEntry
	if !isUUID(entryID) {
		return e, glapi.ErrEntryNotFound
	}
	var dateStr, periodID, entryType string
	var reversesID sql.NullString
	err := tx.QueryRowContext(ctx, `
		SELECT e.entry_no, e.fiscal_year, e.entry_date::text, e.period_id::text,
		       e.entry_type::text, e.memo, e.source_module, e.source_id,
		       e.reverses_id::text
		FROM gl.journal_entries e
		WHERE e.id = $1 AND e.company_id = $2 AND e.status = 'posted'`,
		entryID, string(companyID)).Scan(
		&e.EntryNo, &e.FiscalYear, &dateStr, &periodID, &entryType,
		&e.Memo, &e.SourceModule, &e.SourceID, &reversesID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return e, glapi.ErrEntryNotFound
		}
		return e, fmt.Errorf("gl_store: load entry: %w", err)
	}
	e.EntryDate = platform.Date(dateStr)
	e.PeriodID = periodID
	e.EntryType = glapi.EntryType(entryType)
	if reversesID.Valid {
		e.ReversesID = reversesID.String
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT l.account_id::text, l.debit::text, l.credit::text, l.currency, l.fx_rate::text,
		       l.base_debit::text, l.base_credit::text, l.contact_id::text, l.tax_code, l.memo
		FROM gl.journal_lines l
		WHERE l.entry_id = $1 AND l.company_id = $2
		ORDER BY l.line_no, l.id`, entryID, string(companyID))
	if err != nil {
		return e, fmt.Errorf("gl_store: load lines: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var l gl_service.StoredLine
		var debit, credit, rate, baseDebit, baseCredit string
		var contactID, taxCodeID sql.NullString
		if err := rows.Scan(&l.AccountID, &debit, &credit, &l.Currency, &rate,
			&baseDebit, &baseCredit, &contactID, &taxCodeID, &l.Memo); err != nil {
			return e, fmt.Errorf("gl_store: scan line: %w", err)
		}
		l.Debit = mustMoney(debit)
		l.Credit = mustMoney(credit)
		l.Rate = mustMoney(rate)
		l.BaseDebit = mustMoney(baseDebit)
		l.BaseCredit = mustMoney(baseCredit)
		l.ContactID = contactID.String
		l.TaxCodeID = taxCodeID.String
		e.Lines = append(e.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return e, fmt.Errorf("gl_store: iterate lines: %w", err)
	}
	return e, nil
}

// ContactExists reports whether the company has this customer / vendor.
func (s *Store) ContactExists(ctx context.Context, tx platform.Tx, id string) (bool, error) {
	if !isUUID(id) {
		return false, nil
	}
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM parties.parties WHERE company_id = $1 AND id = $2)`,
		string(tx.CompanyID()), id).Scan(&ok)
	return ok, err
}

// ReversesExists reports whether the entry already has a reversal
// (ADR 2.1: an entry may be reversed at most once).
func (s *Store) ReversesExists(ctx context.Context, tx platform.Tx, entryID string) (bool, error) {
	companyID := tx.CompanyID()
	var exists bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM gl.journal_entries
			WHERE company_id = $1 AND reverses_id = $2
		)`,
		string(companyID), entryID).Scan(&exists)
	return exists, err
}

func mustMoney(s string) platform.Money {
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		return platform.ZeroMoney()
	}
	return m
}

func nullableID(id string) any {
	if id == "" {
		return nil
	}
	return id
}
