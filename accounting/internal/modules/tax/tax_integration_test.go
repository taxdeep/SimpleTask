// Package tax_test verifies the Canadian recoverable / non-recoverable split.
//
// Skipped unless TEST_DATABASE_URL is set:
//
//	TEST_DATABASE_URL="postgres://..." go test ./internal/modules/tax/...
package tax_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/pressly/goose/v3"

	_ "github.com/jackc/pgx/v5/stdlib"

	"simpletask/accounting/internal/engine/contracts"
	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/modules/tax"
	taxmig "simpletask/accounting/internal/modules/tax/migrations"
	tax_store "simpletask/accounting/internal/modules/tax/store"
)

const companyID = platform.CompanyID("00000000-0000-0000-0000-0000000000c1")

func setup(t *testing.T) (*platform.DB, *tax.Calculator) {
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
		DROP SCHEMA IF EXISTS tax CASCADE;
		DROP TABLE IF EXISTS public.tax_schema_migrations;
		CREATE SCHEMA tax;`); err != nil {
		t.Fatalf("reset tax schema: %v", err)
	}
	goose.SetTableName("tax_schema_migrations")
	goose.SetBaseFS(taxmig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("tax migrations: %v", err)
	}

	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})

	// GST and HST are fully recoverable; BC PST is not.
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO tax.codes (company_id, code, name, tax_type, jurisdiction, rate,
			                       recoverable_pct, creditable_mechanism, reporting_form)
			VALUES
			  ($1, 'GST5',    'GST 5%',       'GST', 'CRA', 0.05, 1, 'ITC',  'GST34'),
			  ($1, 'PST7_BC', 'PST 7% (BC)',  'PST', 'BC',  0.07, 0, 'NONE', 'PST'),
			  ($1, 'HST13',   'HST 13% (ON)', 'HST', 'CRA', 0.13, 1, 'ITC',  'GST34')`,
			string(companyID))
		return err
	}); err != nil {
		t.Fatalf("seed tax codes: %v", err)
	}
	return pdb, tax.NewCalculator(tax_store.New())
}

// TestGSTFullyRecoverable: 5% GST on 100 -> 5.00 all recoverable.
func TestGSTFullyRecoverable(t *testing.T) {
	pdb, calc := setup(t)
	ctx := context.Background()
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{
			Amount:    money("100"),
			TaxCodeID: "GST5",
			Date:      platform.Date("2026-01-15"),
		})
		if err != nil {
			return err
		}
		l := res.Lines[0]
		if l.Amount.String() != "5" || l.RecoverableAmount.String() != "5" || l.NonRecoverableAmount.String() != "0" {
			t.Fatalf("GST split wrong: amount=%s rec=%s nonrec=%s",
				l.Amount.String(), l.RecoverableAmount.String(), l.NonRecoverableAmount.String())
		}
		if l.Mechanism != "ITC" {
			t.Fatalf("expected ITC mechanism, got %s", l.Mechanism)
		}
		return nil
	}); err != nil {
		t.Fatalf("calculate: %v", err)
	}
}

// TestPSTNotRecoverable: 7% BC PST on 100 -> 7.00 all non-recoverable (cost).
func TestPSTNotRecoverable(t *testing.T) {
	pdb, calc := setup(t)
	ctx := context.Background()
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{
			Amount:    money("100"),
			TaxCodeID: "PST7_BC",
			Date:      platform.Date("2026-01-15"),
		})
		if err != nil {
			return err
		}
		l := res.Lines[0]
		if l.Amount.String() != "7" || l.RecoverableAmount.String() != "0" || l.NonRecoverableAmount.String() != "7" {
			t.Fatalf("PST split wrong: amount=%s rec=%s nonrec=%s",
				l.Amount.String(), l.RecoverableAmount.String(), l.NonRecoverableAmount.String())
		}
		if l.Mechanism != "NONE" {
			t.Fatalf("expected NONE mechanism for PST, got %s", l.Mechanism)
		}
		return nil
	}); err != nil {
		t.Fatalf("calculate: %v", err)
	}
}

// TestHSTSingleLine: 13% HST on 100 -> 13.00, one line, fully recoverable.
func TestHSTSingleLine(t *testing.T) {
	pdb, calc := setup(t)
	ctx := context.Background()
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{
			Amount:    money("100"),
			TaxCodeID: "HST13",
			Date:      platform.Date("2026-01-15"),
		})
		if err != nil {
			return err
		}
		if len(res.Lines) != 1 {
			t.Fatalf("HST must be a single line, got %d", len(res.Lines))
		}
		l := res.Lines[0]
		if l.Amount.String() != "13" || l.RecoverableAmount.String() != "13" {
			t.Fatalf("HST split wrong: amount=%s rec=%s", l.Amount.String(), l.RecoverableAmount.String())
		}
		return nil
	}); err != nil {
		t.Fatalf("calculate: %v", err)
	}
}

// TestQSTPrecision guards the 9.975% rate: a NUMERIC(10,4) column truncates it
// to 9.98%, silently over-taxing every Quebec invoice by 0.005%.
func TestQSTPrecision(t *testing.T) {
	pdb, calc := setup(t)
	ctx := context.Background()

	// Seed QST at full precision (5 decimals).
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO tax.codes (company_id, code, name, tax_type, jurisdiction, rate,
			                       recoverable_pct, creditable_mechanism, reporting_form)
			VALUES ($1, 'QST9975', 'QST 9.975% (QC)', 'QST', 'QC', 0.09975, 1, 'ITR', 'QST')`,
			string(companyID))
		return err
	}); err != nil {
		t.Fatalf("seed QST: %v", err)
	}

	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		// Read back the stored rate: it must survive the round trip intact.
		var rate string
		if err := tx.QueryRowContext(ctx, `
			SELECT rate::text FROM tax.codes WHERE code='QST9975'`).Scan(&rate); err != nil {
			return err
		}
		if rate != "0.099750" {
			t.Fatalf("QST rate truncated to %s; the column must hold 6 decimals", rate)
		}

		// 100.00 * 9.975% = 9.975 -> 9.98 (2 dp). With the truncated 9.98%
		// rate it would be 9.98 as well, so assert on a base where the two
		// rates diverge: 1000 * 9.975% = 99.75 vs 99.80 truncated.
		res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{
			Amount:    money("1000"),
			TaxCodeID: "QST9975",
			Date:      platform.Date("2026-01-15"),
		})
		if err != nil {
			return err
		}
		if got := res.Lines[0].Amount.String(); got != "99.75" {
			t.Fatalf("QST on 1000 must be 99.75, got %s (rate truncated?)", got)
		}
		if res.Lines[0].Mechanism != "ITR" {
			t.Fatalf("QST must use ITR, got %s", res.Lines[0].Mechanism)
		}
		return nil
	}); err != nil {
		t.Fatalf("calculate: %v", err)
	}
}

func money(s string) platform.Money {
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic("bad money: " + s)
	}
	return m
}