package gl_store_test

import (
	"context"
	"testing"

	glapi "citus/core/gl/api"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
)

// TestChartVersion (WEB-040): the later of two edits of an account is refused.
func TestChartVersion(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	migrateGL(t, db)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	seed(t, pdb)
	ctx := context.Background()
	store := gl_store.New()
	var a glapi.ChartAccount
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) (e error) {
		a, e = store.Create(ctx, tx, glapi.ChartInput{Code: "5000", Name: "Consulting", Type: glapi.AccountIncome,
			Currency: "CAD", IsPostable: true})
		return e
	}); err != nil {
		t.Fatal(err)
	}
	update := func(name string, v int64) (out glapi.ChartAccount, err error) {
		err = pdb.InTx(ctx, companyID, func(tx platform.Tx) (e error) {
			out, e = store.Update(ctx, tx, "5000", glapi.ChartInput{Code: "5000", Name: name, Type: glapi.AccountIncome,
				Currency: "CAD", IsPostable: true, Version: v})
			return e
		})
		return out, err
	}
	b, err := update("Advice", a.Version)
	if err != nil || b.Version == a.Version {
		t.Fatalf("first edit: %+v, %v", b, err)
	}
	_, err = update("Training", a.Version)
	wantCode(t, "second edit", err, "gl.version_conflict")
	if _, err := update("Training", 0); err != nil {
		t.Errorf("edit without a version: %v", err)
	}
}
