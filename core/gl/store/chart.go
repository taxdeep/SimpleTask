// Chart of accounts store: list / create / update / deactivate, plus the
// current fiscal year's balances per account.
package gl_store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

// List returns every account for the transaction's company, ordered by code,
// with the current fiscal year's totals. The explicit company_id filter is the
// second line of defence behind RLS (ADR 3).
//
// The totals are summed in a subquery and LEFT JOINed, so an account with no
// activity in the current fiscal year (e.g. only in earlier years) is still
// listed, with zero totals. The current fiscal year is the one of the period
// containing today, falling back to the calendar year (as CurrentFiscalYear).
func (s *Store) List(ctx context.Context, tx platform.Tx) ([]glapi.ChartAccount, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.id::text, a.code, a.name, a.type::text, a.currency,
		       a.is_postable, a.control_module, a.is_active,
		       COALESCE(t.debit, 0)::text,
		       COALESCE(t.credit, 0)::text
		FROM gl.accounts a
		LEFT JOIN (
		    SELECT b.account_id, SUM(b.debit_total) AS debit, SUM(b.credit_total) AS credit
		    FROM gl.balances b
		    JOIN gl.periods p ON p.id = b.period_id
		    WHERE b.company_id = $1
		      AND p.fiscal_year = COALESCE(
		          (SELECT fiscal_year FROM gl.periods
		           WHERE company_id = $1 AND CURRENT_DATE BETWEEN start_date AND end_date
		           ORDER BY start_date LIMIT 1),
		          extract(year FROM CURRENT_DATE)::int)
		    GROUP BY b.account_id
		) t ON t.account_id = a.id
		WHERE a.company_id = $1
		ORDER BY a.code`, string(tx.CompanyID()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []glapi.ChartAccount
	for rows.Next() {
		var a glapi.ChartAccount
		var typ, debit, credit string
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &typ, &a.Currency,
			&a.IsPostable, &a.ControlModule, &a.IsActive, &debit, &credit); err != nil {
			return nil, err
		}
		a.Type = glapi.AccountType(typ)
		a.Debit = mustMoney(debit)
		a.Credit = mustMoney(credit)
		out = append(out, a)
	}
	return out, rows.Err()
}

// Create adds a new account. The code must be unique within the company; the
// currency defaults to the company's base currency.
func (s *Store) Create(ctx context.Context, tx platform.Tx, in glapi.ChartInput) (glapi.ChartAccount, error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_required", "gl: code and name are required")
	}
	if !validAccountType(in.Type) {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.bad_account_type", "gl: unknown account type %q", in.Type)
	}
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if in.Currency == "" {
		base, err := s.BaseCurrency(ctx, tx)
		if err != nil {
			return glapi.ChartAccount{}, err
		}
		in.Currency = base
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM gl.accounts WHERE company_id = $1 AND code = $2)`,
		string(tx.CompanyID()), in.Code).Scan(&exists); err != nil {
		return glapi.ChartAccount{}, err
	}
	if exists {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_exists", "gl: account %s already exists", in.Code)
	}
	var a glapi.ChartAccount
	var typ string
	err := tx.QueryRowContext(ctx, `
		INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable)
		VALUES ($1, $2, $3, $4::gl_account_type, $5, $6)
		RETURNING id::text, code, name, type::text, currency, is_postable,
		        control_module, is_active`,
		string(tx.CompanyID()), in.Code, in.Name, string(in.Type),
		in.Currency, in.IsPostable).
		Scan(&a.ID, &a.Code, &a.Name, &typ, &a.Currency,
			&a.IsPostable, &a.ControlModule, &a.IsActive)
	if err != nil {
		return glapi.ChartAccount{}, fmt.Errorf("gl: create account: %w", err)
	}
	a.Type = glapi.AccountType(typ)
	return a, nil
}

// closingTargets are the equity accounts the month-end (3100) and year-end
// (3200) closes post into; their type may not change and they may not be
// deactivated.
var closingTargets = map[string]bool{"3100": true, "3200": true}

func validAccountType(t glapi.AccountType) bool {
	switch t {
	case glapi.AccountAsset, glapi.AccountLiability, glapi.AccountEquity, glapi.AccountIncome, glapi.AccountExpense:
		return true
	}
	return false
}

// accountState is what the safeguards of Update and Deactivate look at.
type accountState struct {
	ID, Type, Currency, ControlModule string
	IsPostable                        bool
	Used                              bool           // has journal lines
	Net                               platform.Money // all-time debit - credit
}

// accountState loads an account and its use, locking the row so a posting
// (which reads it) and the change cannot interleave unseen.
func (s *Store) accountState(ctx context.Context, tx platform.Tx, code string) (accountState, error) {
	var st accountState
	var net string
	err := tx.QueryRowContext(ctx, `
		SELECT a.id::text, a.type::text, a.currency, a.control_module, a.is_postable,
		       EXISTS(SELECT 1 FROM gl.journal_lines l WHERE l.company_id = a.company_id AND l.account_id = a.id),
		       COALESCE((SELECT SUM(b.debit_total - b.credit_total) FROM gl.balances b
		                 WHERE b.company_id = a.company_id AND b.account_id = a.id), 0)::text
		FROM gl.accounts a
		WHERE a.company_id = $1 AND a.code = $2
		FOR UPDATE OF a`, string(tx.CompanyID()), code).
		Scan(&st.ID, &st.Type, &st.Currency, &st.ControlModule, &st.IsPostable, &st.Used, &net)
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrNotFound
	}
	if err != nil {
		return st, fmt.Errorf("gl: load account: %w", err)
	}
	st.Net = mustMoney(net)
	return st, nil
}

// Update edits name / type / currency / postable for an existing account.
// Empty type or currency keep the current value. Safeguards:
//   - a control account (owned by a module) keeps its type, currency and
//     postable flag; only its name may change;
//   - an account with postings keeps its type and currency, which its history
//     (and the reports and closes built on it) were recorded under;
//   - the closing targets 3100 / 3200 keep their type;
//   - an account with a balance stays postable, or the balance could never
//     be cleared.
func (s *Store) Update(ctx context.Context, tx platform.Tx, code string, in glapi.ChartInput) (glapi.ChartAccount, error) {
	cur, err := s.accountState(ctx, tx, code)
	if err != nil {
		return glapi.ChartAccount{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_required", "gl: name is required")
	}
	if in.Type == "" {
		in.Type = glapi.AccountType(cur.Type)
	}
	if !validAccountType(in.Type) {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.bad_account_type", "gl: unknown account type %q", in.Type)
	}
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if in.Currency == "" {
		in.Currency = cur.Currency
	}
	typeChanged := string(in.Type) != cur.Type
	curChanged := in.Currency != cur.Currency
	if cur.ControlModule != "" && (typeChanged || curChanged || in.IsPostable != cur.IsPostable) {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_control",
			"gl: %s is a control account of the %s module; only its name may change", code, cur.ControlModule)
	}
	if typeChanged && closingTargets[code] {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_closing_target",
			"gl: %s receives the period closes; its type cannot change", code)
	}
	if cur.Used && (typeChanged || curChanged) {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_in_use",
			"gl: %s has postings; its type and currency cannot change", code)
	}
	if cur.IsPostable && !in.IsPostable && !cur.Net.IsZero() {
		return glapi.ChartAccount{}, gl_domain.Refuse("gl.account_has_balance",
			"gl: %s has a balance of %s; it must stay postable", code, cur.Net)
	}
	var a glapi.ChartAccount
	var typ string
	err = tx.QueryRowContext(ctx, `
		UPDATE gl.accounts
		SET name = $2, type = $3::gl_account_type, currency = $4,
		    is_postable = $5, version = version + 1
		WHERE company_id = $1 AND code = $6
		RETURNING id::text, code, name, type::text, currency, is_postable,
		        control_module, is_active`,
		string(tx.CompanyID()), in.Name, string(in.Type), in.Currency,
		in.IsPostable, code).
		Scan(&a.ID, &a.Code, &a.Name, &typ, &a.Currency,
			&a.IsPostable, &a.ControlModule, &a.IsActive)
	if err != nil {
		return glapi.ChartAccount{}, fmt.Errorf("gl: update account: %w", err)
	}
	a.Type = glapi.AccountType(typ)
	return a, nil
}

// Deactivate soft-deletes an account. It never touches gl.balances or
// journal lines, which stay immutable. A control account, a closing target
// (3100 / 3200) and an account with a non-zero balance cannot be deactivated:
// an inactive account takes no postings, so its balance could never be
// cleared.
func (s *Store) Deactivate(ctx context.Context, tx platform.Tx, code string) error {
	cur, err := s.accountState(ctx, tx, code)
	if err != nil {
		return err
	}
	if cur.ControlModule != "" {
		return gl_domain.Refuse("gl.account_control",
			"gl: %s is a control account of the %s module and cannot be deactivated", code, cur.ControlModule)
	}
	if closingTargets[code] {
		return gl_domain.Refuse("gl.account_closing_target",
			"gl: %s receives the period closes and cannot be deactivated", code)
	}
	if !cur.Net.IsZero() {
		return gl_domain.Refuse("gl.account_has_balance",
			"gl: %s has a balance of %s; clear it before deactivating", code, cur.Net)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE gl.accounts SET is_active = FALSE, version = version + 1
		WHERE company_id = $1 AND code = $2`, string(tx.CompanyID()), code); err != nil {
		return fmt.Errorf("gl: deactivate account: %w", err)
	}
	return nil
}
