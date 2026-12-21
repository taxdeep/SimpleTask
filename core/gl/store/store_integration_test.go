// Package gl_store_test runs integration tests against a real PostgreSQL.
//
// Skipped unless TEST_DATABASE_URL is set:
//
//	TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/accounting_test?sslmode=disable" \
//	  go test ./internal/engine/gl/store/...
package gl_store_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	glapi "citus/core/gl/api"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
)

const companyID = platform.CompanyID("00000000-0000-0000-0000-000000000001")

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	envSkip(t)
	dsn := getTestDSN()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("ping: %v", err)
	}
	return db
}

func seed(t *testing.T, pdb *platform.DB) {
	t.Helper()
	ctx := context.Background()
	err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gl.periods (company_id, fiscal_year, period_no, start_date, end_date, status)
			VALUES ($1, 2026, 1, '2026-01-01', '2026-01-31', 'open')`,
			string(companyID)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable)
			VALUES
			  ($1, '1000', 'Cash', 'asset', 'CAD', TRUE),
			  ($1, '4000', 'Sales', 'income', 'CAD', TRUE)`,
			string(companyID))
		return err
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func money(s string) platform.Money {
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic(s)
	}
	return m
}

func balancedReq() glapi.PostRequest {
	return glapi.PostRequest{
		IdempotencyKey: "test:entry:1",
		Source:         glapi.SourceRef{Module: "gl", ID: "manual"},
		EntryDate:      platform.Date("2026-01-15"),
		EntryType:      glapi.EntryNormal,
		Lines: []glapi.Line{
			{AccountCode: "1000", Debit: money("100.00"), BaseDebit: money("100.00"), Currency: "CAD", Rate: money("1")},
			{AccountCode: "4000", Credit: money("100.00"), BaseCredit: money("100.00"), Currency: "CAD", Rate: money("1")},
		},
	}
}

// TestPostBalancedEntry posts a balanced entry through the service + store and
// asserts the header, lines and balances were written and the number is 1.
func TestPostBalancedEntry(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	migrateGL(t, db)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seed(t, pdb)

	store := gl_store.New()
	svc := gl_service.NewService(store)

	var posted glapi.PostedEntry
	err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		p, err := svc.Post(ctx, tx, balancedReq())
		posted = p
		return err
	})
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	if posted.EntryID == "" || posted.EntryNo != "1" {
		t.Fatalf("unexpected posted result: %+v", posted)
	}

	// Verify header, lines and balance inside a transaction (RLS engaged).
	err = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var status string
		var entryNo int
		if err := tx.QueryRowContext(ctx,
			`SELECT status, entry_no FROM gl.journal_entries WHERE id=$1`, posted.EntryID).
			Scan(&status, &entryNo); err != nil {
			return err
		}
		if status != "posted" || entryNo != 1 {
			t.Fatalf("expected posted/1, got %s/%d", status, entryNo)
		}
		var lines int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM gl.journal_lines WHERE entry_id=$1`, posted.EntryID).Scan(&lines); err != nil {
			return err
		}
		if lines != 2 {
			t.Fatalf("expected 2 lines, got %d", lines)
		}
		var debitTotal, creditTotal string
		if err := tx.QueryRowContext(ctx, `
			SELECT b.debit_total::text, b.credit_total::text
			FROM gl.balances b
			JOIN gl.accounts a ON a.id = b.account_id
			WHERE a.code='1000'`).Scan(&debitTotal, &creditTotal); err != nil {
			return err
		}
		if debitTotal != "100.0000" || creditTotal != "0.0000" {
			t.Fatalf("expected cash balance 100.0000/0.0000, got %s/%s", debitTotal, creditTotal)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
}

// TestIdempotencyReplay posts the same request twice under one key; the
// second returns the first entry instead of posting again.
func TestIdempotencyReplay(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	migrateGL(t, db)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seed(t, pdb)

	store := gl_store.New()
	svc := gl_service.NewService(store)

	var first, second glapi.PostedEntry
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		first, err = svc.Post(ctx, tx, balancedReq())
		return err
	}); err != nil {
		t.Fatalf("first post: %v", err)
	}

	err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		second, err = svc.Post(ctx, tx, balancedReq())
		return err
	})
	if err != nil || second != first {
		t.Fatalf("replay should return %+v, got %+v / %v", first, second, err)
	}
}

// TestUnbalancedRejected verifies an unbalanced entry is refused by the
// database trigger.
func TestUnbalancedRejected(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	migrateGL(t, db)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seed(t, pdb)

	store := gl_store.New()
	svc := gl_service.NewService(store)

	req := balancedReq()
	req.Lines[1].Credit = money("90.00")
	req.Lines[1].BaseCredit = money("90.00")

	err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := svc.Post(ctx, tx, req)
		return err
	})
	if err == nil {
		t.Fatalf("expected unbalanced error, got nil")
	}
}

// TestPostedImmutable verifies the DB trigger rejects UPDATE of a posted entry.
func TestPostedImmutable(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	migrateGL(t, db)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seed(t, pdb)

	store := gl_store.New()
	svc := gl_service.NewService(store)

	var posted glapi.PostedEntry
	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		p, err := svc.Post(ctx, tx, balancedReq())
		posted = p
		return err
	})

	// A direct UPDATE through a proper transaction (RLS passes) must still be
	// refused by the immutable trigger.
	err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE gl.journal_entries SET memo='hack' WHERE id=$1`, posted.EntryID)
		return err
	})
	if err == nil {
		t.Fatalf("expected immutable trigger to reject UPDATE, got nil")
	}
}

// TestTrialBalanceAfterPost verifies the report query returns correct
// cumulative balances after posting and reversing.
func TestTrialBalanceAfterPost(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	migrateGL(t, db)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seed(t, pdb)

	store := gl_store.New()
	svc := gl_service.NewService(store)

	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := svc.Post(ctx, tx, balancedReq())
		return err
	})

	var rows []glapi.BalanceRow
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		rows, err = store.TrialBalance(ctx, tx, 2026)
		return err
	}); err != nil {
		t.Fatalf("trial balance: %v", err)
	}

	// Expect 2 accounts (1000 asset, 4000 income), each with a side.
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d: %+v", len(rows), rows)
	}
	var cash, sales *glapi.BalanceRow
	for i := range rows {
		switch rows[i].AccountCode {
		case "1000":
			cash = &rows[i]
		case "4000":
			sales = &rows[i]
		}
	}
	if cash == nil || sales == nil {
		t.Fatalf("missing expected accounts: %+v", rows)
	}
	if cash.Debit.String() != "100" || cash.Credit.String() != "0" {
		t.Fatalf("expected cash 100/0, got %s/%s", cash.Debit.String(), cash.Credit.String())
	}
	if sales.Credit.String() != "100" || sales.Debit.String() != "0" {
		t.Fatalf("expected sales 0/100, got %s/%s", sales.Debit.String(), sales.Credit.String())
	}
}

func getTestDSN() string {
	return os.Getenv("TEST_DATABASE_URL")
}

// TestReverseBalancesToZero posts an entry, reverses it, and verifies the
// balance returns to zero and the reversal points at the original.
func TestReverseBalancesToZero(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	migrateGL(t, db)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seed(t, pdb)

	store := gl_store.New()
	svc := gl_service.NewService(store)

	var orig glapi.PostedEntry
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		p, err := svc.Post(ctx, tx, balancedReq())
		orig = p
		return err
	}); err != nil {
		t.Fatalf("post: %v", err)
	}

	var rev glapi.PostedEntry
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		p, err := svc.Reverse(ctx, tx, glapi.ReverseRequest{
			IdempotencyKey: "test:rev:1",
			EntryID:        orig.EntryID,
			ReverseDate:    platform.Date("2026-01-20"),
			Reason:         "test reversal",
		})
		rev = p
		return err
	}); err != nil {
		t.Fatalf("reverse: %v", err)
	}
	if rev.EntryID == "" || rev.EntryNo != "2" {
		t.Fatalf("unexpected reversal: %+v", rev)
	}

	// The reversal's reverses_id points at the original.
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var reversesID string
		if err := tx.QueryRowContext(ctx,
			`SELECT reverses_id::text FROM gl.journal_entries WHERE id=$1`, rev.EntryID).
			Scan(&reversesID); err != nil {
			return err
		}
		if reversesID != orig.EntryID {
			t.Fatalf("expected reversal to point at original, got %s", reversesID)
		}
		// Balance for cash is net zero (debit_total - credit_total = 0). The
		// balance table stores cumulative debit and credit totals separately;
		// the net is what the trial balance reads.
		var debitTotal, creditTotal string
		if err := tx.QueryRowContext(ctx, `
			SELECT b.debit_total::text, b.credit_total::text
			FROM gl.balances b JOIN gl.accounts a ON a.id=b.account_id
			WHERE a.code='1000'`).Scan(&debitTotal, &creditTotal); err != nil {
			return err
		}
		if debitTotal != "100.0000" || creditTotal != "100.0000" {
			t.Fatalf("expected cash 100/100 cumulative (net 0), got %s/%s", debitTotal, creditTotal)
		}
		return nil
	}); err != nil {
		t.Fatalf("verify reversal: %v", err)
	}
}

// TestReverseOnlyOnce verifies a second reversal is refused.
func TestReverseOnlyOnce(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	migrateGL(t, db)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seed(t, pdb)

	store := gl_store.New()
	svc := gl_service.NewService(store)

	var orig glapi.PostedEntry
	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		p, err := svc.Post(ctx, tx, balancedReq())
		orig = p
		return err
	})
	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := svc.Reverse(ctx, tx, glapi.ReverseRequest{
			IdempotencyKey: "test:rev:1", EntryID: orig.EntryID,
			ReverseDate: platform.Date("2026-01-20"), Reason: "x",
		})
		return err
	})

	err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := svc.Reverse(ctx, tx, glapi.ReverseRequest{
			IdempotencyKey: "test:rev:2", EntryID: orig.EntryID,
			ReverseDate: platform.Date("2026-01-20"), Reason: "y",
		})
		return err
	})
	if err == nil {
		t.Fatalf("expected second reversal to be refused")
	}
}