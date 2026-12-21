// Package provision creates the starter data a brand-new company needs to be
// usable immediately: a chart of accounts, the default Canadian tax codes and
// the current fiscal year's open periods.
//
// It is shared by the first-run bootstrap (setup) and by sysadmin company
// creation, so a company created from the UI is never left unable to post.
package provision

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Execer is the subset of a transaction both *sql.Tx and platform.Tx satisfy.
// Provisioning only needs to run statements, never to commit, so a narrow
// interface keeps it usable from either entry point.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Company initialises a new company's books inside an existing transaction.
// companyID and baseCurrency must be valid; the caller has already inserted the
// tenancy.companies row and set app.company_id.
func Company(ctx context.Context, tx Execer, companyID, baseCurrency string) error {
	if baseCurrency == "" {
		baseCurrency = "CAD"
	}

	// Chart of accounts. Control accounts are owned by their module so the gl
	// engine rejects cross-module postings (ADR 2.4).
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable, control_module)
		VALUES
		  ($1, '1000', 'Cash', 'asset', $2, TRUE, ''),
		  ($1, '1200', 'Accounts Receivable', 'asset', $2, TRUE, 'ar'),
		  ($1, '1300', 'GST/HST Input Tax Credit', 'asset', $2, TRUE, ''),
		  ($1, '2100', 'Accounts Payable', 'liability', $2, TRUE, 'ap'),
		  ($1, '2200', 'GST/HST Collected', 'liability', $2, TRUE, ''),
		  -- Current Year Earnings: month-end close zeroes each period's P&L
		  -- here, so the balance sheet separates this year's profit (3100)
		  -- from prior-year retained earnings (3200).
		  ($1, '3100', 'Current Year Earnings', 'equity', $2, TRUE, ''),
		  -- Retained earnings: the year-end close target. It must exist for
		  -- YearEndClose to have somewhere to post net income.
		  ($1, '3200', 'Retained Earnings', 'equity', $2, TRUE, ''),
		  ($1, '4000', 'Sales', 'income', $2, TRUE, ''),
		  ($1, '6000', 'Expenses', 'expense', $2, TRUE, '')
		ON CONFLICT (company_id, code) DO NOTHING`, companyID, baseCurrency); err != nil {
		return fmt.Errorf("provision: accounts: %w", err)
	}

	// The sales tax setup: tax accounts per authority, the default codes
	// and the provinces' group codes (see tax.go).
	if err := EnsureTaxSetup(ctx, tx, companyID); err != nil {
		return err
	}

	// The system account roles (AR / AP control, closing targets, opening
	// balance equity, exchange gain or loss, …); see roles.go.
	if err := EnsureRoles(ctx, tx, companyID); err != nil {
		return err
	}

	// Twelve open periods for the current fiscal year so the first entry can be
	// posted immediately (ADR 2.2).
	// The current and the next fiscal year, from the company's fiscal_year_start.
	if err := EnsurePeriods(ctx, tx, companyID, time.Now()); err != nil {
		return err
	}

	return nil
}
