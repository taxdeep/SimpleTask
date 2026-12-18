// Package ar_test runs AR module integration tests against a real PostgreSQL.
//
// Skipped unless TEST_DATABASE_URL is set:
//
//	TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/accounting_test?sslmode=disable" \
//	  go test ./internal/modules/ar/...
package ar_test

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
	"simpletask/accounting/internal/modules/ar"
	armig "simpletask/accounting/internal/modules/ar/migrations"
)

const companyID = platform.CompanyID("00000000-0000-0000-0000-0000000000aa")

func setup(t *testing.T) (*platform.DB, *ar.Service) {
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

	// Fresh gl + ar schemas so re-runs are deterministic.
	if _, err := db.ExecContext(ctx, `
		DROP SCHEMA IF EXISTS gl CASCADE;
		DROP SCHEMA IF EXISTS parties CASCADE;
		DROP SCHEMA IF EXISTS ar CASCADE;
		DROP TABLE IF EXISTS public.gl_schema_migrations;
		DROP TABLE IF EXISTS public.ar_schema_migrations;
		CREATE SCHEMA gl;
		CREATE SCHEMA ar;
		-- The list queries LEFT JOIN parties.parties for the contact name, so
		-- the schema must exist even in a module-only test database.
		CREATE SCHEMA parties;
		CREATE TABLE parties.parties (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			company_id UUID NOT NULL,
			party_type TEXT NOT NULL DEFAULT 'customer',
			name TEXT NOT NULL
		);`); err != nil {
		t.Fatalf("reset schemas: %v", err)
	}
	goose.SetTableName("gl_schema_migrations")
	goose.SetBaseFS(glmig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("gl migrations: %v", err)
	}
	goose.SetTableName("ar_schema_migrations")
	goose.SetBaseFS(armig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("ar migrations: %v", err)
	}

	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})

	// Seed an open period and a chart of accounts. 1200 is the AR control
	// account (control_module='ar').
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gl.periods (company_id, fiscal_year, period_no, start_date, end_date, status)
			VALUES ($1, 2026, 1, '2026-01-01', '2026-01-31', 'open')`, string(companyID)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable, control_module)
			VALUES
			  ($1, '1000', 'Cash', 'asset', 'CAD', TRUE, ''),
			  ($1, '1200', 'Accounts Receivable', 'asset', 'CAD', TRUE, 'ar'),
			  ($1, '4000', 'Sales', 'income', 'CAD', TRUE, '')`, string(companyID))
		return err
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	glStore := gl_store.New()
	eng := engine.New(pdb,
		engine.WithGLPoster(gl_service.NewService(glStore)),
		engine.WithGLReports(glStore),
	)
	return pdb, ar.NewService(eng)
}

// TestPostInvoiceAndReceipt posts an AR invoice, then a receipt that clears it,
// and checks the invoice is marked paid and AR nets to zero.
func TestPostInvoiceAndReceipt(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()

	var invID, total string
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		inv, err := svc.PostInvoice(ctx, tx, ar.InvoiceInput{
			InvoiceNo: "INV-T1",
			Currency:  "CAD",
			IssueDate: platform.Date("2026-01-15"),
			IdemKey:   "ar:inv:t1",
			Lines: []ar.InvoiceLineInput{{
				AccountCode: "4000",
				Qty:         money("2"),
				UnitPrice:   money("500.00"),
			}},
		})
		if err != nil {
			return err
		}
		invID = inv.ID
		total = inv.Total.String()
		return nil
	}); err != nil {
		t.Fatalf("post invoice: %v", err)
	}
	if total != "1000" {
		t.Fatalf("expected invoice total 1000, got %s", total)
	}

	// Receipt clears the invoice.
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := svc.RecordReceipt(ctx, tx, ar.PaymentInput{
			PaymentNo:   "RCPT-T1",
			Currency:    "CAD",
			PaymentDate: platform.Date("2026-01-20"),
			Amount:      money("1000.00"),
			InvoiceID:   invID,
			IdemKey:     "ar:rcpt:t1",
		})
		return err
	}); err != nil {
		t.Fatalf("record receipt: %v", err)
	}

	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var status string
		var paid string
		if err := tx.QueryRowContext(ctx, `
			SELECT status, amount_paid::text FROM ar.invoices WHERE id=$1`, invID).
			Scan(&status, &paid); err != nil {
			return err
		}
		if status != "paid" {
			t.Fatalf("expected invoice status paid, got %s", status)
		}
		// AR control nets to zero.
		var debit, credit string
		if err := tx.QueryRowContext(ctx, `
			SELECT b.debit_total::text, b.credit_total::text
			FROM gl.balances b JOIN gl.accounts a ON a.id=b.account_id
			WHERE a.code='1200'`).Scan(&debit, &credit); err != nil {
			return err
		}
		if debit != credit {
			t.Fatalf("expected AR control to net to zero, got debit=%s credit=%s", debit, credit)
		}
		return nil
	}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

func money(s string) platform.Money {
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic("bad money: " + s)
	}
	return m
}