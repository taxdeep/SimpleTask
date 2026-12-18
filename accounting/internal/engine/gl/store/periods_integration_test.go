package gl_store_test

import (
	"context"
	"testing"

	glapi "simpletask/accounting/internal/engine/gl/api"
	gl_service "simpletask/accounting/internal/engine/gl/service"
	gl_store "simpletask/accounting/internal/engine/gl/store"
	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/engine/testdb"
)

// seedPeriods builds a fiscal year with 12 periods, a full P&L chart and the
// company's functional currency so the year-end close has income/expense to
// zero, a retained-earnings target, and a real base currency to close in.
func seedPeriods(t *testing.T, pdb *platform.DB, baseCurrency string) {
	t.Helper()
	ctx := context.Background()
	err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		// Upsert the company's functional currency. The test database has the
		// real tenancy.companies (with org_id/language constraints); reuse the
		// existing org and only set the base_currency we need for this test.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tenancy.organizations (id, name)
			VALUES ('00000000-0000-0000-0000-00000000ffff', 'Test Org')
			ON CONFLICT (id) DO NOTHING`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tenancy.companies
			  (id, org_id, name, base_currency, locale, language, status)
			VALUES
			  ($1, '00000000-0000-0000-0000-00000000ffff', 'Test Books', $2, 'en', 'zh', 'active')
			ON CONFLICT (id) DO UPDATE SET base_currency = EXCLUDED.base_currency`,
			string(companyID), baseCurrency); err != nil {
			return err
		}
		for i := 1; i <= 12; i++ {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO gl.periods (company_id, fiscal_year, period_no, start_date, end_date, status)
				VALUES ($1, 2026, $2,
				        make_date(2026, $2, 1),
				        (make_date(2026, $2, 1) + interval '1 month' - interval '1 day')::date,
				        'open')`,
				string(companyID), i); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable)
			VALUES
			  ($1, '1000', 'Cash', 'asset', $2, TRUE),
			  ($1, '4000', 'Sales', 'income', $2, TRUE),
			  ($1, '6000', 'Expenses', 'expense', $2, TRUE),
			  ($1, '3100', 'Current Year Earnings', 'equity', $2, TRUE),
			  ($1, '3200', 'Opening Balance Equity', 'equity', $2, TRUE)`,
			string(companyID), baseCurrency)
		return err
	})
	if err != nil {
		t.Fatalf("seedPeriods: %v", err)
	}
}

// TestPeriodStatusTransition verifies open → locked → closed and that an
// invalid transition is rejected.
func TestPeriodStatusTransition(t *testing.T) {
	// An isolated, fully migrated database: these tests need tenancy.companies,
	// which the shared database only has once other packages have migrated it.
	db := testdb.Fresh(t)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seedPeriods(t, pdb, "CAD")

	store := gl_store.New()
	var periods []glapi.PeriodInfo
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		periods, err = store.ListPeriods(ctx, tx)
		return err
	}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(periods) != 12 {
		t.Fatalf("expected 12 periods, got %d", len(periods))
	}
	p0 := periods[0]
	if p0.Status != glapi.PeriodOpen {
		t.Fatalf("expected open, got %s", p0.Status)
	}

	// open → locked
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		return store.SetPeriodStatus(ctx, tx, p0.ID, glapi.PeriodLocked)
	}); err != nil {
		t.Fatalf("lock: %v", err)
	}
	// locked → closed
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		return store.SetPeriodStatus(ctx, tx, p0.ID, glapi.PeriodClosed)
	}); err != nil {
		t.Fatalf("close: %v", err)
	}
	// closed → open is invalid (must not go backwards)
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		return store.SetPeriodStatus(ctx, tx, p0.ID, glapi.PeriodOpen)
	}); err == nil {
		t.Fatalf("expected backward transition to be rejected")
	}
}

// TestYearEndClose posts income/expense for the year, runs the close, and
// verifies a closing entry and that all 12 periods are closed.
func TestYearEndClose(t *testing.T) {
	// An isolated, fully migrated database: these tests need tenancy.companies,
	// which the shared database only has once other packages have migrated it.
	db := testdb.Fresh(t)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seedPeriods(t, pdb, "USD")

	store := gl_store.New()
	svc := gl_service.NewService(store)

	// Post a balanced entry in period 1: cash up, sales income. The company's
	// functional currency is USD, so the lines carry USD and rate 1.
	var posted glapi.PostedEntry
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		posted, err = svc.Post(ctx, tx, glapi.PostRequest{
			IdempotencyKey: "ye:entry:1",
			Source:         glapi.SourceRef{Module: "gl", ID: "manual"},
			EntryDate:      platform.Date("2026-01-15"),
			EntryType:      glapi.EntryNormal,
			Memo:           "Sale",
			Lines: []glapi.Line{
				{AccountCode: "1000", Debit: money("500.00"), BaseDebit: money("500.00"), Currency: "USD", Rate: money("1")},
				{AccountCode: "4000", Credit: money("500.00"), BaseCredit: money("500.00"), Currency: "USD", Rate: money("1")},
			},
		})
		return err
	}); err != nil {
		t.Fatalf("post: %v", err)
	}
	if posted.EntryID == "" {
		t.Fatal("expected posted entry")
	}

	// Year-end close for 2026.
	var closeEntry glapi.PostedEntry
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		closeEntry, err = svc.YearEndClose(ctx, tx, 2026)
		return err
	}); err != nil {
		t.Fatalf("year-end: %v", err)
	}
	if closeEntry.EntryID == "" {
		t.Fatal("expected a closing entry")
	}

	// The closing entry must be posted in the functional currency (USD), not a
	// hard-coded CAD.
	var closeCurrency string
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `
			SELECT l.currency FROM gl.journal_lines l
			JOIN gl.journal_entries e ON e.id = l.entry_id
			WHERE e.id = $1 LIMIT 1`, closeEntry.EntryID).Scan(&closeCurrency)
	}); err != nil {
		t.Fatalf("close currency: %v", err)
	}
	if closeCurrency != "USD" {
		t.Fatalf("expected closing entry in USD, got %s", closeCurrency)
	}

	// All 12 periods must now be closed.
	var periods []glapi.PeriodInfo
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		periods, err = store.ListPeriods(ctx, tx)
		return err
	}); err != nil {
		t.Fatalf("list after close: %v", err)
	}
	for _, p := range periods {
		if p.Status != glapi.PeriodClosed {
			t.Fatalf("period %d not closed: %s", p.PeriodNo, p.Status)
		}
	}
}

// TestMonthlyClose posts income in period 1, runs the month-end close, and
// verifies a closing entry was posted into period 1 and that period 1 is now
// locked (adjusting-only) while later periods stay open.
func TestMonthlyClose(t *testing.T) {
	// An isolated, fully migrated database: these tests need tenancy.companies,
	// which the shared database only has once other packages have migrated it.
	db := testdb.Fresh(t)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seedPeriods(t, pdb, "CAD")

	store := gl_store.New()
	svc := gl_service.NewService(store)

	// Period 1: cash up, sales income.
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := svc.Post(ctx, tx, glapi.PostRequest{
			IdempotencyKey: "mc:entry:1",
			Source:         glapi.SourceRef{Module: "gl", ID: "manual"},
			EntryDate:      platform.Date("2026-01-15"),
			EntryType:      glapi.EntryNormal,
			Memo:           "January sale",
			Lines: []glapi.Line{
				{AccountCode: "1000", Debit: money("300.00"), BaseDebit: money("300.00"), Currency: "CAD", Rate: money("1")},
				{AccountCode: "4000", Credit: money("300.00"), BaseCredit: money("300.00"), Currency: "CAD", Rate: money("1")},
			},
		})
		return err
	}); err != nil {
		t.Fatalf("post: %v", err)
	}

	// Resolve period 1's id.
	var p1 glapi.PeriodInfo
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		list, err := store.ListPeriods(ctx, tx)
		if err != nil {
			return err
		}
		p1 = list[0]
		return nil
	}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if p1.PeriodNo != 1 {
		t.Fatalf("expected period 1, got %d", p1.PeriodNo)
	}

	// Month-end close period 1.
	var closeEntry glapi.PostedEntry
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		closeEntry, err = svc.MonthlyClose(ctx, tx, p1.ID)
		return err
	}); err != nil {
		t.Fatalf("month close: %v", err)
	}
	if closeEntry.EntryID == "" {
		t.Fatal("expected a monthly closing entry")
	}

	// Period 1 must now be locked (not closed), period 2 still open.
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		list, err := store.ListPeriods(ctx, tx)
		if err != nil {
			return err
		}
		if list[0].Status != glapi.PeriodLocked {
			t.Fatalf("period 1 should be locked, got %s", list[0].Status)
		}
		if list[1].Status != glapi.PeriodOpen {
			t.Fatalf("period 2 should stay open, got %s", list[1].Status)
		}
		return nil
	}); err != nil {
		t.Fatalf("verify lock: %v", err)
	}
}

// TestTwoLevelClose verifies the two-stage P&L close:
//  1. Month-end close zeroes each period's P&L into 3100 Current Year Earnings.
//  2. Year-end close zeroes 3100 (plus any un-closed income/expense) into 3200
//     Retained Earnings, so the balance sheet separates this year's profit
//     (3100) from prior-year retained earnings (3200).
func TestTwoLevelClose(t *testing.T) {
	// An isolated, fully migrated database: these tests need tenancy.companies,
	// which the shared database only has once other packages have migrated it.
	db := testdb.Fresh(t)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seedPeriods(t, pdb, "CAD")

	store := gl_store.New()
	svc := gl_service.NewService(store)

	// P1: sales 300. P2: sales 200. Each is month-end closed into 3100.
	postSale := func(idem, date string, amount string) {
		t.Helper()
		if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
			_, err := svc.Post(ctx, tx, glapi.PostRequest{
				IdempotencyKey: idem,
				Source:         glapi.SourceRef{Module: "gl", ID: "manual"},
				EntryDate:      platform.Date(date),
				EntryType:      glapi.EntryNormal,
				Memo:           "sale",
				Lines: []glapi.Line{
					{AccountCode: "1000", Debit: money(amount), BaseDebit: money(amount), Currency: "CAD", Rate: money("1")},
					{AccountCode: "4000", Credit: money(amount), BaseCredit: money(amount), Currency: "CAD", Rate: money("1")},
				},
			})
			return err
		}); err != nil {
			t.Fatalf("post %s: %v", idem, err)
		}
	}
	postSale("t2:p1", "2026-01-15", "300.00")
	postSale("t2:p2", "2026-02-15", "200.00")

	// Month-end close P1 and P2.
	var p1, p2 glapi.PeriodInfo
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		list, err := store.ListPeriods(ctx, tx)
		if err != nil {
			return err
		}
		p1, p2 = list[0], list[1]
		return nil
	}); err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, p := range []glapi.PeriodInfo{p1, p2} {
		if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
			_, err := svc.MonthlyClose(ctx, tx, p.ID)
			return err
		}); err != nil {
			t.Fatalf("month close %d: %v", p.PeriodNo, err)
		}
	}

	// After month closes, 3100 holds the two months' profit (500 credit).
	// Check the balance of 3100 directly.
	var cyDebit, cyCredit string
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(b.debit_total),0)::text, COALESCE(SUM(b.credit_total),0)::text
			FROM gl.accounts a JOIN gl.balances b ON b.account_id = a.id
			JOIN gl.periods p ON p.id = b.period_id
			WHERE a.company_id = $1 AND a.code = '3100' AND p.fiscal_year = 2026`,
			string(companyID)).Scan(&cyDebit, &cyCredit)
	}); err != nil {
		t.Fatalf("3100 balance: %v", err)
	}
	if cyDebit != "0.0000" || cyCredit != "500.0000" {
		t.Fatalf("expected 3100 credit 500 after month closes, got debit=%s credit=%s", cyDebit, cyCredit)
	}

	// Year-end close: 3100 (500) plus remaining income/expense (P3-P12, zero)
	// flows into 3200 Retained Earnings.
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := svc.YearEndClose(ctx, tx, 2026)
		return err
	}); err != nil {
		t.Fatalf("year-end: %v", err)
	}

	// After year-end: 3100 zeroed, 3200 credit 500, all periods closed.
	var reDebit, reCredit string
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(b.debit_total),0)::text, COALESCE(SUM(b.credit_total),0)::text
			FROM gl.accounts a JOIN gl.balances b ON b.account_id = a.id
			JOIN gl.periods p ON p.id = b.period_id
			WHERE a.company_id = $1 AND a.code = '3200' AND p.fiscal_year = 2026`,
			string(companyID)).Scan(&reDebit, &reCredit)
	}); err != nil {
		t.Fatalf("3200 balance: %v", err)
	}
	if reDebit != "0.0000" || reCredit != "500.0000" {
		t.Fatalf("expected 3200 credit 500 after year-end, got debit=%s credit=%s", reDebit, reCredit)
	}

	// 3100 must be zeroed after year-end.
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(b.debit_total),0)::text, COALESCE(SUM(b.credit_total),0)::text
			FROM gl.accounts a JOIN gl.balances b ON b.account_id = a.id
			JOIN gl.periods p ON p.id = b.period_id
			WHERE a.company_id = $1 AND a.code = '3100' AND p.fiscal_year = 2026`,
			string(companyID)).Scan(&cyDebit, &cyCredit)
	}); err != nil {
		t.Fatalf("3100 after year-end: %v", err)
	}
	if cyDebit != "500.0000" || cyCredit != "500.0000" {
		t.Fatalf("expected 3100 balanced (debit=credit=500) after year-end, got debit=%s credit=%s", cyDebit, cyCredit)
	}
}
