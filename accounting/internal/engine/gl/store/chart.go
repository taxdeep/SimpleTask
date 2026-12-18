// Chart of accounts store: list / create / update / deactivate, plus the
// current fiscal year's balances per account.
package gl_store

import (
	"context"
	"errors"
	"fmt"

	glapi "simpletask/accounting/internal/engine/gl/api"
	"simpletask/accounting/internal/engine/platform"
)

// List returns every account for the transaction's company, ordered by code,
// with the current fiscal year's totals. The explicit company_id filter is the
// second line of defence behind RLS (ADR 3).
func (s *Store) List(ctx context.Context, tx platform.Tx) ([]glapi.ChartAccount, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.id::text, a.code, a.name, a.type::text, a.currency,
		       a.is_postable, a.control_module, a.is_active,
		       COALESCE(SUM(b.debit_total),0)::text,
		       COALESCE(SUM(b.credit_total),0)::text
		FROM gl.accounts a
		LEFT JOIN gl.balances b ON b.account_id = a.id
		LEFT JOIN gl.periods p ON p.id = b.period_id
		WHERE a.company_id = $1
		  AND (p.fiscal_year = extract(year FROM CURRENT_DATE)::int OR b.id IS NULL)
		GROUP BY a.id, a.code, a.name, a.type, a.currency,
		         a.is_postable, a.control_module, a.is_active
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

// Create adds a new account. The code must be unique within the company.
func (s *Store) Create(ctx context.Context, tx platform.Tx, in glapi.ChartInput) (glapi.ChartAccount, error) {
	if in.Code == "" || in.Name == "" {
		return glapi.ChartAccount{}, errors.New("gl: code and name are required")
	}
	if in.Currency == "" {
		in.Currency = "CAD"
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

// Update edits name / type / currency / postable for an existing account.
func (s *Store) Update(ctx context.Context, tx platform.Tx, code string, in glapi.ChartInput) (glapi.ChartAccount, error) {
	var a glapi.ChartAccount
	var typ string
	err := tx.QueryRowContext(ctx, `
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
// journal lines, which stay immutable.
func (s *Store) Deactivate(ctx context.Context, tx platform.Tx, code string) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE gl.accounts SET is_active = FALSE, version = version + 1
		WHERE company_id = $1 AND code = $2`, string(tx.CompanyID()), code)
	if err != nil {
		return fmt.Errorf("gl: deactivate account: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
