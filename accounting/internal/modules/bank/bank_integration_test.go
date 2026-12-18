// Package bank_test runs the bank module's integration tests against a real
// PostgreSQL.
//
// Skipped unless TEST_DATABASE_URL is set:
//
//	TEST_DATABASE_URL="postgres://...?sslmode=disable" \
//	  go test ./internal/modules/bank/...
package bank_test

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
	"simpletask/accounting/internal/modules/bank"
	bankmig "simpletask/accounting/internal/modules/bank/migrations"
)

const companyID = platform.CompanyID("00000000-0000-0000-0000-0000000000cc")

func setup(t *testing.T) (*platform.DB, *bank.Service) {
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
		DROP SCHEMA IF EXISTS bank CASCADE;
		DROP TABLE IF EXISTS public.gl_schema_migrations;
		DROP TABLE IF EXISTS public.bank_schema_migrations;
		CREATE SCHEMA gl;
		CREATE SCHEMA bank;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	goose.SetTableName("gl_schema_migrations")
	goose.SetBaseFS(glmig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("gl migrations: %v", err)
	}
	goose.SetTableName("bank_schema_migrations")
	goose.SetBaseFS(bankmig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("bank migrations: %v", err)
	}
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})

	// Seed an open period + gl poster (so bank transactions can post).
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gl.periods (company_id, fiscal_year, period_no, start_date, end_date, status)
			VALUES ($1, 2026, 1, '2026-01-01', '2026-12-31', 'open')`, string(companyID)); err != nil {
			return err
		}
		// 3000 is the owner's equity/clearing account used as counter-side.
		_, err := tx.ExecContext(ctx, `
			INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable, control_module)
			VALUES
			  ($1, '1000', 'Cash', 'asset', 'CAD', TRUE, ''),
			  ($1, '3000', 'Owner Equity', 'equity', 'CAD', TRUE, '')`, string(companyID))
		return err
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	// Build an engine with a real gl poster.
	glStore := gl_store.New()
	glSvc := gl_service.NewService(glStore)
	eng := engine.New(pdb,
		engine.WithGLPoster(glSvc),
		engine.WithGLReports(glStore),
	)
	if err := eng.Start(); err != nil {
		t.Fatalf("engine start: %v", err)
	}
	return pdb, bank.NewService(eng)
}

func TestBankAccountAndTransaction(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()

	// Create a bank account.
	var acc bank.Account
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var e error
		acc, e = svc.CreateAccount(ctx, tx, bank.AccountInput{
			Name: "Operating", AccountNumber: "1234", Currency: "CAD",
			OpeningBalance: mustMoney("100.00"),
		})
		return e
	}); err != nil {
		t.Fatalf("create account: %v", err)
	}
	if acc.ID == "" || acc.GLEntryID == "" {
		t.Fatalf("create account: missing id/gl, got %+v", acc)
	}

	// Post a deposit.
	var tx1 bank.Transaction
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var e error
		tx1, e = svc.PostTransaction(ctx, tx, bank.TransactionInput{
			AccountID: acc.ID, Date: "2026-01-05", Description: "Deposit",
			Amount: mustMoney("500.00"), CounterAccount: "3000", IdemKey: "bank:tx:1",
		})
		return e
	}); err != nil {
		t.Fatalf("post deposit: %v", err)
	}
	if tx1.GLEntryID == "" {
		t.Fatal("deposit missing gl entry")
	}

	// Post a withdrawal.
	var tx2 bank.Transaction
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var e error
		tx2, e = svc.PostTransaction(ctx, tx, bank.TransactionInput{
			AccountID: acc.ID, Date: "2026-01-20", Description: "Payroll",
			Amount: mustMoney("-200.00"), CounterAccount: "3000", IdemKey: "bank:tx:2",
		})
		return e
	}); err != nil {
		t.Fatalf("post withdrawal: %v", err)
	}
	if tx2.GLEntryID == "" {
		t.Fatal("withdrawal missing gl entry")
	}

	// Balance should be 100 + 500 - 200 = 400.
	var accounts []bank.Account
	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var e error
		accounts, e = svc.ListAccounts(ctx, tx, companyID)
		return e
	})
	if len(accounts) != 1 {
		t.Fatalf("accounts: got %d, want 1", len(accounts))
	}
	// Balance = opening 100 + deposit 500 - withdrawal 200 = 400, read from GL.
	if got := accounts[0].Balance; !got.Equal(mustMoney("400.00")) {
		t.Fatalf("balance: got %s, want 400.00", got.String())
	}

	// Transactions list has both.
	var txs []bank.Transaction
	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var e error
		txs, e = svc.ListTransactions(ctx, tx, companyID, acc.ID)
		return e
	})
	if len(txs) != 2 {
		t.Fatalf("transactions: got %d, want 2", len(txs))
	}

	// GL balance of the account's OWN asset code equals the reported balance
	// (opening 100 + deposit 500 - withdrawal 200 = 400). Each bank account gets
	// a dedicated code from 1010 upward, so this never picks up AR/AP cash.
	var glCode, glBal string
	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `
			SELECT acc.code,
			       (COALESCE(SUM(l.base_debit),0) - COALESCE(SUM(l.base_credit),0))::text
			FROM gl.accounts acc
			LEFT JOIN gl.journal_lines l ON l.account_id = acc.id
			WHERE acc.company_id = $1 AND acc.id = $2::uuid
			GROUP BY acc.code`, string(companyID), acc.GLEntryID).Scan(&glCode, &glBal)
	})
	if glCode != "1010" {
		t.Fatalf("bank gl account code: got %s, want 1010", glCode)
	}
	got, _ := platform.NewMoneyFromString(glBal)
	if !got.Equal(mustMoney("400.00")) {
		t.Fatalf("gl cash balance: got %s, want 400.00", glBal)
	}
}

func mustMoney(s string) platform.Money {
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic("bad money " + s)
	}
	return m
}
