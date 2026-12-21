package gl_store_test

import (
	"context"
	"testing"

	glapi "citus/core/gl/api"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
)

// TestChartListKeepsAccountsWithoutCurrentYearActivity: an account whose only
// postings are in an earlier fiscal year must still be listed (with zero
// current-year totals) once the current date is in a later fiscal year.
func TestChartListKeepsAccountsWithoutCurrentYearActivity(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	migrateGL(t, db)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seed(t, pdb)

	// Post into 2026-01, then make "today" fall into a period of fiscal year
	// 2099, which has no activity.
	svc := gl_service.NewService(gl_store.New())
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		if _, err := svc.Post(ctx, tx, balancedReq()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO gl.periods (company_id, fiscal_year, period_no, start_date, end_date, status)
			VALUES ($1, 2099, 1, CURRENT_DATE - 1, CURRENT_DATE + 1, 'open')`, string(companyID))
		return err
	}); err != nil {
		t.Fatalf("setup: %v", err)
	}

	var list []glapi.ChartAccount
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		list, err = gl_store.New().List(ctx, tx)
		return err
	}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 || list[0].Code != "1000" || list[1].Code != "4000" {
		t.Fatalf("both accounts must be listed, got %+v", list)
	}
	// A balance-sheet account shows its cumulative balance; an income /
	// expense account only the current fiscal year's activity.
	if cash := list[0]; cash.Debit.String() != "100" || !cash.Credit.IsZero() || cash.Balance.String() != "100" {
		t.Fatalf("1000: cumulative totals 100/0 and balance 100, got %s/%s %s", cash.Debit, cash.Credit, cash.Balance)
	}
	if sales := list[1]; !sales.Debit.IsZero() || !sales.Credit.IsZero() || !sales.Balance.IsZero() {
		t.Fatalf("4000: current-year totals must be zero, got %s/%s %s", sales.Debit, sales.Credit, sales.Balance)
	}
}

// TestChartLifecycle covers create → list → update → deactivate on a real DB,
// reusing the shared migrateGL/seed helpers so the schema is the production one.
func TestChartLifecycle(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	migrateGL(t, db)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seed(t, pdb)

	store := gl_store.New()

	// Create a new income account.
	var created glapi.ChartAccount
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		created, err = store.Create(ctx, tx, glapi.ChartInput{
			Code: "5000", Name: "Consulting", Type: glapi.AccountIncome,
			Currency: "CAD", IsPostable: true,
		})
		return err
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Code != "5000" || created.Name != "Consulting" || !created.IsPostable {
		t.Fatalf("create returned wrong account: %+v", created)
	}

	// List includes the seeded pair plus the new one, ordered by code, and the
	// new account has a zero balance.
	var list []glapi.ChartAccount
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		list, err = store.List(ctx, tx)
		return err
	}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("list length: got %d, want 3", len(list))
	}
	if list[0].Code != "1000" || list[1].Code != "4000" || list[2].Code != "5000" {
		t.Fatalf("unexpected order: %s %s %s", list[0].Code, list[1].Code, list[2].Code)
	}
	if !list[2].Debit.IsZero() || !list[2].Credit.IsZero() {
		t.Fatalf("new account should have zero balance: %+v", list[2])
	}

	// Update the account.
	var updated glapi.ChartAccount
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		updated, err = store.Update(ctx, tx, "5000", glapi.ChartInput{
			Code: "5000", Name: "Consulting Income", Type: glapi.AccountIncome,
			Currency: "CAD", IsPostable: false,
		})
		return err
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "Consulting Income" || updated.Currency != "CAD" || updated.IsPostable {
		t.Fatalf("update returned wrong account: %+v", updated)
	}

	// Deactivate.
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		return store.Deactivate(ctx, tx, "5000")
	}); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		list, err = store.List(ctx, tx)
		return err
	}); err != nil {
		t.Fatalf("list after deactivate: %v", err)
	}
	for _, a := range list {
		if a.Code == "5000" && a.IsActive {
			t.Fatalf("account should be inactive after deactivate: %+v", a)
		}
	}
}
