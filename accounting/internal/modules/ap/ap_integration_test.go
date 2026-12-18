// Package ap_test runs AP module integration tests against a real PostgreSQL.
//
// Skipped unless TEST_DATABASE_URL is set:
//
//	TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/accounting_test?sslmode=disable" \
//	  go test ./internal/modules/ap/...
package ap_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/pressly/goose/v3"

	_ "github.com/jackc/pgx/v5/stdlib"

	"simpletask/accounting/internal/engine"
	glapi "simpletask/accounting/internal/engine/gl/api"
	gl_service "simpletask/accounting/internal/engine/gl/service"
	gl_store "simpletask/accounting/internal/engine/gl/store"
	glmig "simpletask/accounting/internal/engine/gl/migrations"
	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/modules/ap"
	apmig "simpletask/accounting/internal/modules/ap/migrations"
)

const companyID = platform.CompanyID("00000000-0000-0000-0000-0000000000ab")

func setup(t *testing.T) (*platform.DB, *ap.Service) {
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
		DROP SCHEMA IF EXISTS parties CASCADE;
		DROP SCHEMA IF EXISTS ap CASCADE;
		DROP TABLE IF EXISTS public.gl_schema_migrations;
		DROP TABLE IF EXISTS public.ap_schema_migrations;
		CREATE SCHEMA gl;
		CREATE SCHEMA ap;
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
	goose.SetTableName("ap_schema_migrations")
	goose.SetBaseFS(apmig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("ap migrations: %v", err)
	}

	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})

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
			  ($1, '2100', 'Accounts Payable', 'liability', 'CAD', TRUE, 'ap'),
			  ($1, '6000', 'Expenses', 'expense', 'CAD', TRUE, '')`, string(companyID))
		return err
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	glStore := gl_store.New()
	eng := engine.New(pdb,
		engine.WithGLPoster(gl_service.NewService(glStore)),
		engine.WithGLReports(glStore),
	)
	return pdb, ap.NewService(eng)
}

// TestPostBillAndPayment posts an AP bill, pays it, and checks the bill is
// marked paid and the AP control nets to zero.
func TestPostBillAndPayment(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()

	var billID, total string
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		b, err := svc.PostBill(ctx, tx, ap.BillInput{
			BillNo:   "BILL-T1",
			Currency: "CAD",
			BillDate: platform.Date("2026-01-16"),
			IdemKey:  "ap:bill:t1",
			Lines: []ap.BillLineInput{{
				AccountCode: "6000",
				Qty:         money("1"),
				UnitPrice:   money("300.00"),
			}},
		})
		if err != nil {
			return err
		}
		billID = b.ID
		total = b.Total.String()
		return nil
	}); err != nil {
		t.Fatalf("post bill: %v", err)
	}
	if total != "300" {
		t.Fatalf("expected bill total 300, got %s", total)
	}

	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := svc.RecordPayment(ctx, tx, ap.PaymentInput{
			PaymentNo:   "PAY-T1",
			Currency:    "CAD",
			PaymentDate: platform.Date("2026-01-25"),
			Amount:      money("300.00"),
			BillID:      billID,
			IdemKey:     "ap:pay:t1",
		})
		return err
	}); err != nil {
		t.Fatalf("record payment: %v", err)
	}

	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var status string
		if err := tx.QueryRowContext(ctx, `
			SELECT status FROM ap.bills WHERE id=$1`, billID).Scan(&status); err != nil {
			return err
		}
		if status != "paid" {
			t.Fatalf("expected bill status paid, got %s", status)
		}
		var debit, credit string
		if err := tx.QueryRowContext(ctx, `
			SELECT b.debit_total::text, b.credit_total::text
			FROM gl.balances b JOIN gl.accounts a ON a.id=b.account_id
			WHERE a.code='2100'`).Scan(&debit, &credit); err != nil {
			return err
		}
		if debit != credit {
			t.Fatalf("expected AP control to net to zero, got debit=%s credit=%s", debit, credit)
		}
		return nil
	}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

// TestControlAccountRejectsForeignModule proves the gl engine refuses a
// posting to the AP control account from the AR module (ADR 2.4).
func TestControlAccountRejectsForeignModule(t *testing.T) {
	pdb, _ := setup(t)
	ctx := context.Background()
	poster := gl_service.NewService(gl_store.New())

	err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := poster.Post(ctx, tx, glapi.PostRequest{
			IdempotencyKey: "cross:1",
			Source:         glapi.SourceRef{Module: "ar", ID: "cross"},
			EntryDate:      platform.Date("2026-01-15"),
			EntryType:      glapi.EntryNormal,
			Lines: []glapi.Line{
				{AccountCode: "2100", Debit: money("10"), BaseDebit: money("10"), Currency: "CAD", Rate: money("1")},
				{AccountCode: "6000", Credit: money("10"), BaseCredit: money("10"), Currency: "CAD", Rate: money("1")},
			},
		})
		return err
	})
	if err == nil {
		t.Fatalf("expected the gl engine to reject a cross-module control posting")
	}
}

func money(s string) platform.Money {
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic("bad money: " + s)
	}
	return m
}