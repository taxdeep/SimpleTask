// Package ap_test -- tax integration tests.
//
// These lock down the single most important accounting behaviour of the
// Canadian consumption-tax model: a purchase can carry BOTH a recoverable tax
// (GST/HST/QST -> input tax credit, an asset) and a non-recoverable tax
// (PST/RST -> part of cost, an expense). See docs/tax-gst-design.md.
package ap_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/pressly/goose/v3"

	_ "github.com/jackc/pgx/v5/stdlib"

	"simpletask/accounting/internal/engine"
	gl_service "simpletask/accounting/internal/engine/gl/service"
	gl_store "simpletask/accounting/internal/engine/gl/store"
	glmig "simpletask/accounting/internal/engine/gl/migrations"
	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/modules/ap"
	apmig "simpletask/accounting/internal/modules/ap/migrations"
	"simpletask/accounting/internal/modules/tax"
	taxmig "simpletask/accounting/internal/modules/tax/migrations"
	tax_store "simpletask/accounting/internal/modules/tax/store"
)

// taxCompanyID is separate from the AP tests' company so the two suites can run
// in the same database without fighting over rows.
const taxCompanyID = platform.CompanyID("00000000-0000-0000-0000-0000000000ac")

func setupTax(t *testing.T) (*platform.DB, *ap.Service) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	if _, err := db.ExecContext(ctx, `
		DROP SCHEMA IF EXISTS gl CASCADE;
		DROP SCHEMA IF EXISTS ap CASCADE;
		DROP SCHEMA IF EXISTS tax CASCADE;
		DROP TABLE IF EXISTS public.gl_schema_migrations;
		DROP TABLE IF EXISTS public.ap_schema_migrations;
		DROP TABLE IF EXISTS public.tax_schema_migrations;
		CREATE SCHEMA gl;
		CREATE SCHEMA ap;
		CREATE SCHEMA tax;`); err != nil {
		t.Fatalf("reset schemas: %v", err)
	}
	goose.SetTableName("gl_schema_migrations")
	goose.SetBaseFS(glmig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("gl migrations: %v", err)
	}
	goose.SetTableName("ap_schema_migrations")
	goose.SetBaseFS(apmig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("ap migrations: %v", err)
	}
	goose.SetTableName("tax_schema_migrations")
	goose.SetBaseFS(taxmig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("tax migrations: %v", err)
	}

	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})

	if err := pdb.InTx(ctx, taxCompanyID, func(tx platform.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gl.periods (company_id, fiscal_year, period_no, start_date, end_date, status)
			VALUES ($1, 2026, 1, '2026-01-01', '2026-01-31', 'open')`, string(taxCompanyID)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable, control_module)
			VALUES
			  ($1, '1000', 'Cash', 'asset', 'CAD', TRUE, ''),
			  ($1, '1300', 'GST/HST Input Tax Credit', 'asset', 'CAD', TRUE, ''),
			  ($1, '2100', 'Accounts Payable', 'liability', 'CAD', TRUE, 'ap'),
			  ($1, '6000', 'Expenses', 'expense', 'CAD', TRUE, '')`, string(taxCompanyID)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO tax.codes (company_id, code, name, tax_type, jurisdiction, rate,
			                       recoverable_pct, creditable_mechanism, reporting_form)
			VALUES
			  ($1, 'GST5',    'GST 5%',      'GST', 'CRA', 0.05, 1, 'ITC',  'GST34'),
			  ($1, 'PST7_BC', 'PST 7% (BC)', 'PST', 'BC',  0.07, 0, 'NONE', 'PST')`,
			string(taxCompanyID))
		return err
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	glStore := gl_store.New()
	eng := engine.New(pdb,
		engine.WithGLPoster(gl_service.NewService(glStore)),
		engine.WithGLReports(glStore),
		engine.WithTax(tax.NewCalculator(tax_store.New())),
	)
	return pdb, ap.NewService(eng)
}

// TestBillTaxSplitRecoverableVsNot posts a bill whose line carries both a GST
// code and a PST code and asserts the two taxes land in different accounts:
//   - GST 5%  -> account 1300 (input tax credit, recoverable, asset)
//   - PST 7%  -> account 6000 (expense, NOT recoverable, part of cost)
func TestBillTaxSplitRecoverableVsNot(t *testing.T) {
	pdb, svc := setupTax(t)
	ctx := context.Background()

	// Two separate bills, because one line carries one tax code in this model.
	if err := pdb.InTx(ctx, taxCompanyID, func(tx platform.Tx) error {
		if _, err := svc.PostBill(ctx, tx, ap.BillInput{
			BillNo:   "BILL-GST",
			Currency: "CAD",
			BillDate: platform.Date("2026-01-16"),
			IdemKey:  "ap:bill:gst",
			Lines: []ap.BillLineInput{{
				AccountCode: "6000",
				Qty:         taxMoney("1"),
				UnitPrice:   taxMoney("100.00"),
				TaxCodeID:   "GST5",
			}},
		}); err != nil {
			return err
		}
		_, err := svc.PostBill(ctx, tx, ap.BillInput{
			BillNo:   "BILL-PST",
			Currency: "CAD",
			BillDate: platform.Date("2026-01-16"),
			IdemKey:  "ap:bill:pst",
			Lines: []ap.BillLineInput{{
				AccountCode: "6000",
				Qty:         taxMoney("1"),
				UnitPrice:   taxMoney("100.00"),
				TaxCodeID:   "PST7_BC",
			}},
		})
		return err
	}); err != nil {
		t.Fatalf("post bills: %v", err)
	}

	if err := pdb.InTx(ctx, taxCompanyID, func(tx platform.Tx) error {
		// The recoverable GST must sit in 1300, and ONLY the GST: 5.00.
		var itcDebit string
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(sum(l.debit),0)::text
			FROM gl.journal_lines l JOIN gl.accounts a ON a.id = l.account_id
			WHERE a.code = '1300'`).Scan(&itcDebit); err != nil {
			return err
		}
		if itcDebit != "5.0000" {
			t.Fatalf("input tax credit account must hold exactly 5.0000 (GST only), got %s", itcDebit)
		}

		// Expenses must hold: 100 (GST bill net) + 100 (PST bill net) + 7 (PST,
		// non-recoverable, capitalised into cost) = 207. The GST portion must
		// NOT appear here.
		var expDebit string
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(sum(l.debit),0)::text
			FROM gl.journal_lines l JOIN gl.accounts a ON a.id = l.account_id
			WHERE a.code = '6000'`).Scan(&expDebit); err != nil {
			return err
		}
		if expDebit != "207.0000" {
			t.Fatalf("expense account must hold 207.0000 (100+100+7 PST as cost), got %s", expDebit)
		}

		// AP must be credited the gross of both bills: 105 + 107 = 212.
		var apCredit string
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(sum(l.credit),0)::text
			FROM gl.journal_lines l JOIN gl.accounts a ON a.id = l.account_id
			WHERE a.code = '2100'`).Scan(&apCredit); err != nil {
			return err
		}
		if apCredit != "212.0000" {
			t.Fatalf("AP control must be credited 212.0000 (105+107 gross), got %s", apCredit)
		}
		return nil
	}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

// TestBillTaxCodeIsRecordedOnLines verifies the tax code reaches the journal
// line, which is what later makes per-tax reporting possible.
func TestBillTaxCodeIsRecordedOnLines(t *testing.T) {
	pdb, svc := setupTax(t)
	ctx := context.Background()

	if err := pdb.InTx(ctx, taxCompanyID, func(tx platform.Tx) error {
		_, err := svc.PostBill(ctx, tx, ap.BillInput{
			BillNo:   "BILL-CODE",
			Currency: "CAD",
			BillDate: platform.Date("2026-01-16"),
			IdemKey:  "ap:bill:code",
			Lines: []ap.BillLineInput{{
				AccountCode: "6000",
				Qty:         taxMoney("1"),
				UnitPrice:   taxMoney("50.00"),
				TaxCodeID:   "GST5",
			}},
		})
		return err
	}); err != nil {
		t.Fatalf("post bill: %v", err)
	}

	if err := pdb.InTx(ctx, taxCompanyID, func(tx platform.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `
			SELECT count(*) FROM gl.journal_lines WHERE tax_code = 'GST5'`).Scan(&n); err != nil {
			return err
		}
		if n != 2 {
			t.Fatalf("expected 2 lines tagged GST5 (expense + ITC), got %d", n)
		}
		return nil
	}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

func taxMoney(s string) platform.Money {
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic("bad money: " + s)
	}
	return m
}