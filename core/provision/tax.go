package provision

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// The default sales tax setup of a Canadian company: one payable per tax
// authority (and a receivable where the tax is recoverable), the single tax
// codes, the group codes of the provinces that charge two taxes, and each
// code's accounts. EnsureTaxSetup is idempotent: provisioning a new company
// runs it, and so does every startup for the existing ones (EnsureAllTaxSetup),
// which is how a company created before a default existed receives it.
//
// It never overwrites what a company set: an account a code already names, an
// existing account or code are left alone.

// taxAccount is a default tax account; key names it for the code mapping.
type taxAccount struct{ key, code, name, typ string }

var taxAccounts = []taxAccount{
	{"gst_in", "1300", "GST/HST Input Tax Credit", "asset"},
	{"qst_in", "1310", "QST Input Tax Refund", "asset"},
	{"gst_out", "2200", "GST/HST Collected", "liability"},
	{"qst_out", "2210", "QST Payable", "liability"},
	{"pst_bc", "2220", "PST Payable (BC)", "liability"},
	{"pst_sk", "2230", "PST Payable (SK)", "liability"},
	{"rst_mb", "2240", "RST Payable (MB)", "liability"},
}

// taxCode is a default single code with the keys of its accounts.
type taxCode struct {
	code, name, typ, juris, rate, pct, mech, form, sales, purchase string
}

var taxCodes = []taxCode{
	{"GST5", "GST 5%", "GST", "CRA", "0.05", "1", "ITC", "GST34", "gst_out", "gst_in"},
	{"HST13_ON", "HST 13% (ON)", "HST", "CRA", "0.13", "1", "ITC", "GST34", "gst_out", "gst_in"},
	{"HST14_NS", "HST 14% (NS)", "HST", "CRA", "0.14", "1", "ITC", "GST34", "gst_out", "gst_in"},
	{"HST15", "HST 15% (NB/NL/PE)", "HST", "CRA", "0.15", "1", "ITC", "GST34", "gst_out", "gst_in"},
	{"PST7_BC", "PST 7% (BC)", "PST", "BC", "0.07", "0", "NONE", "PST", "pst_bc", ""},
	{"PST6_SK", "PST 6% (SK)", "PST", "SK", "0.06", "0", "NONE", "PST", "pst_sk", ""},
	{"RST7_MB", "RST 7% (MB)", "RST", "MB", "0.07", "0", "NONE", "PST", "rst_mb", ""},
	{"QST9975", "QST 9.975% (QC)", "QST", "QC", "0.09975", "1", "ITR", "QST", "qst_out", "qst_in"},
	{"ZERO", "Zero-rated (recoverable)", "GST", "CRA", "0", "1", "ITC", "GST34", "gst_out", "gst_in"},
	{"EXEMPT", "Exempt (not recoverable)", "GST", "CRA", "0", "0", "NONE", "GST34", "gst_out", ""},
}

// taxGroups are the provinces' two-tax codes.
var taxGroups = []struct {
	code, name string
	parts      []string
}{
	{"GST_PST_BC", "GST 5% + PST 7% (BC)", []string{"GST5", "PST7_BC"}},
	{"GST_PST_SK", "GST 5% + PST 6% (SK)", []string{"GST5", "PST6_SK"}},
	{"GST_RST_MB", "GST 5% + RST 7% (MB)", []string{"GST5", "RST7_MB"}},
	{"GST_QST", "GST 5% + QST 9.975% (QC)", []string{"GST5", "QST9975"}},
}

// EnsureTaxSetup adds whatever of the default tax setup the company lacks.
// The caller has set app.company_id.
func EnsureTaxSetup(ctx context.Context, tx Execer, companyID string) error {
	var base string
	if err := tx.QueryRowContext(ctx, `SELECT base_currency FROM tenancy.companies WHERE id = $1`, companyID).Scan(&base); err != nil {
		return fmt.Errorf("provision: base currency: %w", err)
	}
	if base == "" {
		base = "CAD"
	}
	accts := map[string]string{}
	for _, a := range taxAccounts {
		code, err := ensureTaxAccount(ctx, tx, companyID, base, a)
		if err != nil {
			return err
		}
		accts[a.key] = code
	}

	for _, c := range taxCodes {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tax.codes (company_id, code, name, tax_type, jurisdiction, rate, recoverable_pct,
			                       creditable_mechanism, reporting_form, sales_account, purchase_account)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (company_id, code) DO NOTHING`,
			companyID, c.code, c.name, c.typ, c.juris, c.rate, c.pct, c.mech, c.form,
			accts[c.sales], accts[c.purchase]); err != nil {
			return fmt.Errorf("provision: tax code %s: %w", c.code, err)
		}
	}
	// Codes that predate the account columns (or were created without them)
	// get their authority's accounts.
	if _, err := tx.ExecContext(ctx, `
		UPDATE tax.codes SET
		  sales_account = CASE
		      WHEN tax_type IN ('GST','HST') THEN $2
		      WHEN tax_type = 'QST' THEN $3
		      WHEN jurisdiction = 'BC' THEN $4
		      WHEN jurisdiction = 'SK' THEN $5
		      WHEN jurisdiction = 'MB' THEN $6
		      ELSE '' END,
		  purchase_account = CASE
		      WHEN recoverable_pct = 0 THEN ''
		      WHEN tax_type = 'QST' THEN $7
		      ELSE $8 END
		WHERE company_id = $1 AND NOT is_group AND sales_account = ''`,
		companyID, accts["gst_out"], accts["qst_out"], accts["pst_bc"], accts["pst_sk"], accts["rst_mb"],
		accts["qst_in"], accts["gst_in"]); err != nil {
		return fmt.Errorf("provision: tax code accounts: %w", err)
	}
	// QST was once stored as 0.0998 (column precision); 9.975% is the rate.
	if _, err := tx.ExecContext(ctx, `
		UPDATE tax.codes SET rate = 0.09975 WHERE company_id = $1 AND code = 'QST9975' AND rate = 0.0998`,
		companyID); err != nil {
		return fmt.Errorf("provision: QST rate: %w", err)
	}

	for _, g := range taxGroups {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM tax.codes WHERE company_id = $1 AND code = $2)`,
			companyID, g.code).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		var n int
		if err := tx.QueryRowContext(ctx, `
			SELECT count(*) FROM tax.codes WHERE company_id = $1 AND NOT is_group
			  AND code = ANY(string_to_array($2, ','))`, companyID, g.parts[0]+","+g.parts[1]).Scan(&n); err != nil {
			return err
		}
		if n != len(g.parts) {
			continue // a component was removed: leave the group out
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tax.codes (company_id, code, name, tax_type, jurisdiction, rate, recoverable_pct,
			                       creditable_mechanism, reporting_form, is_group)
			SELECT $1, $2, $3, 'GROUP', '', COALESCE(SUM(rate), 0), 0, 'NONE', '', TRUE
			FROM tax.codes WHERE company_id = $1 AND code = ANY(string_to_array($4, ','))`,
			companyID, g.code, g.name, g.parts[0]+","+g.parts[1]); err != nil {
			return fmt.Errorf("provision: tax group %s: %w", g.code, err)
		}
		for i, p := range g.parts {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO tax.code_parts (company_id, group_code, part_code, seq) VALUES ($1, $2, $3, $4)`,
				companyID, g.code, p, i+1); err != nil {
				return fmt.Errorf("provision: tax group %s: %w", g.code, err)
			}
		}
	}
	return nil
}

// ensureTaxAccount returns the code of the company's account for a default
// tax account: the default code when that account exists with the right type
// (or is created there), else the next free code after it, so an account the
// company already uses for something else is never taken over.
func ensureTaxAccount(ctx context.Context, tx Execer, companyID, base string, a taxAccount) (string, error) {
	start, _ := strconv.Atoi(a.code)
	for c := start; c < start+10; c++ {
		code := strconv.Itoa(c)
		var typ, name, control string
		var postable, active bool
		err := tx.QueryRowContext(ctx, `
			SELECT type::text, name, control_module, is_postable, is_active FROM gl.accounts
			WHERE company_id = $1 AND code = $2`, companyID, code).Scan(&typ, &name, &control, &postable, &active)
		if errors.Is(err, sql.ErrNoRows) {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable)
				VALUES ($1, $2, $3, $4::gl_account_type, $5, TRUE)`, companyID, code, a.name, a.typ, base); err != nil {
				return "", fmt.Errorf("provision: tax account %s: %w", code, err)
			}
			return code, nil
		}
		if err != nil {
			return "", err
		}
		// The default code holds the right kind of account: it is the tax
		// account (as provisioned, or renamed by the company). Or a later
		// code holds this very account (created by an earlier run). The tax
		// codes post to it, so an inactive one is reactivated: left inactive,
		// every document with the tax would be refused.
		if typ == a.typ && control == "" && postable && (c == start || name == a.name) {
			if !active {
				if _, err := tx.ExecContext(ctx, `
					UPDATE gl.accounts SET is_active = TRUE, version = version + 1
					WHERE company_id = $1 AND code = $2`, companyID, code); err != nil {
					return "", fmt.Errorf("provision: reactivate tax account %s: %w", code, err)
				}
			}
			return code, nil
		}
	}
	return "", fmt.Errorf("provision: no free account code near %s for %s", a.code, a.name)
}

// EnsureAllTaxSetup runs EnsureTaxSetup for every active company, each in its
// own company-scoped transaction; errors are returned joined.
func EnsureAllTaxSetup(ctx context.Context, pool *sql.DB) error {
	ids, err := activeCompanies(ctx, pool)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		if err := inCompany(ctx, pool, id, func(tx *sql.Tx) error { return EnsureTaxSetup(ctx, tx, id) }); err != nil {
			errs = append(errs, fmt.Errorf("company %s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

func activeCompanies(ctx context.Context, pool *sql.DB) ([]string, error) {
	rows, err := pool.QueryContext(ctx, `SELECT id::text FROM tenancy.companies WHERE status = 'active'`)
	if err != nil {
		return nil, fmt.Errorf("provision: list companies: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func inCompany(ctx context.Context, pool *sql.DB, companyID string, fn func(tx *sql.Tx) error) error {
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT set_config('app.company_id', $1, true)`, companyID); err != nil {
		return fmt.Errorf("provision: set company scope: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
