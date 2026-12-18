package gl_store_test

import (
	"context"
	"testing"

	glapi "simpletask/accounting/internal/engine/gl/api"
	gl_store "simpletask/accounting/internal/engine/gl/store"
	"simpletask/accounting/internal/engine/platform"
)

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
			Currency: "USD", IsPostable: false,
		})
		return err
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "Consulting Income" || updated.Currency != "USD" || updated.IsPostable {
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
