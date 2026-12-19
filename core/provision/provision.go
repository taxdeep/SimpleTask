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

	// Default Canadian tax codes. PST/RST are non-recoverable (0%), GST/HST and
	// QST are fully recoverable -- see docs/tax-gst-design.md.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tax.codes (company_id, code, name, tax_type, jurisdiction, rate,
		                       recoverable_pct, creditable_mechanism, reporting_form)
		VALUES
		  ($1, 'GST5',      'GST 5%',             'GST', 'CRA', 0.05,    1, 'ITC',  'GST34'),
		  ($1, 'HST13_ON',  'HST 13% (ON)',       'HST', 'CRA', 0.13,    1, 'ITC',  'GST34'),
		  ($1, 'HST14_NS',  'HST 14% (NS)',       'HST', 'CRA', 0.14,    1, 'ITC',  'GST34'),
		  ($1, 'HST15',     'HST 15% (NB/NL/PE)', 'HST', 'CRA', 0.15,    1, 'ITC',  'GST34'),
		  ($1, 'PST7_BC',   'PST 7% (BC)',        'PST', 'BC',  0.07,    0, 'NONE', 'PST'),
		  ($1, 'PST6_SK',   'PST 6% (SK)',        'PST', 'SK',  0.06,    0, 'NONE', 'PST'),
		  ($1, 'RST7_MB',   'RST 7% (MB)',        'RST', 'MB',  0.07,    0, 'NONE', 'PST'),
		  ($1, 'QST9975',   'QST 9.975% (QC)',    'QST', 'QC',  0.09975, 1, 'ITR',  'QST'),
		  ($1, 'ZERO',      'Zero-rated (recoverable)',     'GST', 'CRA', 0, 1, 'ITC', 'GST34'),
		  ($1, 'EXEMPT',    'Exempt (not recoverable)',     'GST', 'CRA', 0, 0, 'NONE','GST34')
		ON CONFLICT (company_id, code) DO NOTHING`, companyID); err != nil {
		return fmt.Errorf("provision: tax codes: %w", err)
	}

	// Twelve open periods for the current fiscal year so the first entry can be
	// posted immediately (ADR 2.2).
	// The current and the next fiscal year, from the company's fiscal_year_start.
	if err := EnsurePeriods(ctx, tx, companyID, time.Now()); err != nil {
		return err
	}

	return nil
}
