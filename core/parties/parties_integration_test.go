// Package parties_test runs the parties module's integration tests against a
// real PostgreSQL.
//
// Skipped unless TEST_DATABASE_URL is set:
//
//	TEST_DATABASE_URL="postgres://...?sslmode=disable" \
//	  go test ./internal/modules/parties/...
package parties_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/pressly/goose/v3"

	_ "github.com/jackc/pgx/v5/stdlib"

	"citus/core/parties"
	partiesmig "citus/core/parties/migrations"
	"citus/core/platform"
)

const companyID = platform.CompanyID("00000000-0000-0000-0000-0000000000bb")

func setup(t *testing.T) (*platform.DB, *parties.Service) {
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
		DROP SCHEMA IF EXISTS parties CASCADE;
		DROP TABLE IF EXISTS public.parties_schema_migrations;
		CREATE SCHEMA parties;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	goose.SetTableName("parties_schema_migrations")
	goose.SetBaseFS(partiesmig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	return pdb, parties.NewService()
}

func TestPartyLifecycle(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()

	var created parties.Party
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var e error
		created, e = svc.Create(ctx, tx, companyID, parties.PartyInput{
			Type: "customer", Name: "Acme Ltd", Email: "acme@example.com",
			Currency: "CAD",
		})
		return e
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID == "" {
		t.Fatal("create returned empty id")
	}

	// List customers.
	var customers []parties.Party
	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var e error
		customers, e = svc.List(ctx, tx, companyID, "customer")
		return e
	})
	if len(customers) != 1 || customers[0].Name != "Acme Ltd" {
		t.Fatalf("list customers: got %d, want 1", len(customers))
	}

	// A customer is not returned as a vendor.
	var vendors []parties.Party
	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var e error
		vendors, e = svc.List(ctx, tx, companyID, "vendor")
		return e
	})
	if len(vendors) != 0 {
		t.Fatalf("list vendors: got %d, want 0", len(vendors))
	}

	// Update.
	var updated parties.Party
	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var e error
		updated, e = svc.Update(ctx, tx, companyID, created.ID, parties.PartyInput{
			Type: "both", Name: "Acme Supplies Ltd", Email: "acme@example.com",
			Currency: "CAD",
		})
		return e
	})
	if updated.Type != "both" {
		t.Fatalf("update type: got %q, want both", updated.Type)
	}

	// Now it shows up for both kinds.
	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var e error
		vendors, e = svc.List(ctx, tx, companyID, "vendor")
		return e
	})
	if len(vendors) != 1 {
		t.Fatalf("list vendors after update: got %d, want 1", len(vendors))
	}

	// Deactivate.
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		return svc.Deactivate(ctx, tx, companyID, created.ID)
	}); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	_ = pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		var e error
		customers, e = svc.List(ctx, tx, companyID, "customer")
		return e
	})
	if len(customers) != 0 {
		t.Fatalf("list after deactivate: got %d, want 0", len(customers))
	}
}

func TestPartyRejectsInvalidType(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()
	err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, e := svc.Create(ctx, tx, companyID, parties.PartyInput{Type: "bogus", Name: "X"})
		return e
	})
	if err != parties.ErrInvalidType {
		t.Fatalf("want ErrInvalidType, got %v", err)
	}
}

// TestNameTaken: a name in use is refused as such, by a new party and by a
// change; a retried form does not make a second party.
func TestNameTaken(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()
	in := func(name string) parties.PartyInput {
		return parties.PartyInput{Type: "customer", Name: name, Currency: "CAD"}
	}
	create := func(name string) (p parties.Party, err error) {
		err = pdb.InTx(ctx, companyID, func(tx platform.Tx) (e error) {
			p, e = svc.Create(ctx, tx, companyID, in(name))
			return e
		})
		return p, err
	}
	if _, err := create("Taken Ltd"); err != nil {
		t.Fatal(err)
	}
	if _, err := create("Taken Ltd"); err != parties.ErrNameConflict {
		t.Errorf("same name again: %v", err)
	}
	other, err := create("Other Ltd")
	if err != nil {
		t.Fatal(err)
	}
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, e := svc.Update(ctx, tx, companyID, other.ID, in("Taken Ltd"))
		return e
	}); err != parties.ErrNameConflict {
		t.Errorf("renamed to a name in use: %v", err)
	}
}

// TestPartyVersion (WEB-039, WEB-040): the later of two edits is refused; an
// edit that names no type keeps the one the party has.
func TestPartyVersion(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()
	var p parties.Party
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) (e error) {
		p, e = svc.Create(ctx, tx, companyID, parties.PartyInput{Type: "both", Name: "Acme", Currency: "CAD"})
		return e
	}); err != nil {
		t.Fatal(err)
	}
	update := func(in parties.PartyInput) (out parties.Party, err error) {
		in.Currency = "CAD"
		err = pdb.InTx(ctx, companyID, func(tx platform.Tx) (e error) {
			out, e = svc.Update(ctx, tx, companyID, p.ID, in)
			return e
		})
		return out, err
	}
	mine, err := update(parties.PartyInput{Name: "Acme Ltd", Version: p.Version})
	if err != nil || mine.Type != "both" || mine.Version == p.Version {
		t.Fatalf("first edit: %+v, %v; want type both and a new version", mine, err)
	}
	if _, err := update(parties.PartyInput{Name: "Acme Inc", Version: p.Version}); err != parties.ErrVersionConflict {
		t.Errorf("second edit: %v, want ErrVersionConflict", err)
	}
	if out, err := update(parties.PartyInput{Name: "Acme Co", Type: "vendor"}); err != nil || out.Type != "vendor" {
		t.Errorf("edit without a version: %+v, %v", out, err)
	}
}
