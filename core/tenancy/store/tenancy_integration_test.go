// Package tenancy_store_test runs integration tests against a real PostgreSQL.
//
// Skipped unless TEST_DATABASE_URL is set:
//
//	TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/accounting_test?sslmode=disable" \
//	  go test ./internal/engine/tenancy/store/...
//
// The central scenario is the multi-company role model: one user holds a
// DIFFERENT role in each company (admin in company B, accountant in company A).
package tenancy_store_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	_ "github.com/jackc/pgx/v5/stdlib"

	identitymig "citus/core/identity/migrations"
	"citus/core/platform"
	"citus/core/tenancy"
	tenancy_store "citus/core/tenancy/store"
	tenancymig "citus/core/tenancy/migrations"
)

const (
	companyA = platform.CompanyID("00000000-0000-0000-0000-00000000aa01")
	companyB = platform.CompanyID("00000000-0000-0000-0000-00000000bb01")
)

func setup(t *testing.T) (*platform.DB, *tenancy.Service) {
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

	// Fresh schemas so re-runs are deterministic.
	if _, err := db.ExecContext(ctx, `
		DROP SCHEMA IF EXISTS identity CASCADE;
		DROP SCHEMA IF EXISTS tenancy CASCADE;
		DROP TABLE IF EXISTS public.identity_schema_migrations;
		DROP TABLE IF EXISTS public.tenancy_schema_migrations;
		CREATE SCHEMA identity;
		CREATE SCHEMA tenancy;`); err != nil {
		t.Fatalf("reset schemas: %v", err)
	}
	goose.SetTableName("identity_schema_migrations")
	goose.SetBaseFS(identitymig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("identity migrations: %v", err)
	}
	goose.SetTableName("tenancy_schema_migrations")
	goose.SetBaseFS(tenancymig.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("tenancy migrations: %v", err)
	}

	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})

	// Two users and two companies, sharing one organization.
	if err := pdb.InTx(ctx, "", func(tx platform.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tenancy.organizations (id, name)
			VALUES ('00000000-0000-0000-0000-00000000ffff', 'Test Org')`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO identity.users (id, email, password_hash)
			VALUES
			  ('00000000-0000-0000-0000-0000000000a1', 'userA@test.local', 'x'),
			  ('00000000-0000-0000-0000-0000000000b2', 'userB@test.local', 'x')`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO tenancy.companies (id, org_id, name)
			VALUES
			  ($1, '00000000-0000-0000-0000-00000000ffff', 'Company A'),
			  ($2, '00000000-0000-0000-0000-00000000ffff', 'Company B')`,
			string(companyA), string(companyB))
		return err
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	return pdb, tenancy.NewService(tenancy_store.New())
}

const (
	userA = platform.UserID("00000000-0000-0000-0000-0000000000a1")
	userB = platform.UserID("00000000-0000-0000-0000-0000000000b2")
)

// TestUserHasDifferentRolePerCompany is the requirement in one test: user A is
// an admin in company B and an accountant in company A.
func TestUserHasDifferentRolePerCompany(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()

	if err := pdb.InTx(ctx, "", func(tx platform.Tx) error {
		if err := svc.AddMember(ctx, tx, companyA, userA, tenancy.RoleAccountant); err != nil {
			return err
		}
		return svc.AddMember(ctx, tx, companyB, userA, tenancy.RoleAdmin)
	}); err != nil {
		t.Fatalf("add member: %v", err)
	}

	if err := pdb.InTx(ctx, "", func(tx platform.Tx) error {
		roleA, err := svc.CheckAccess(ctx, tx, userA, companyA)
		if err != nil {
			return err
		}
		roleB, err := svc.CheckAccess(ctx, tx, userA, companyB)
		if err != nil {
			return err
		}
		if len(roleA) != 1 || roleA[0] != tenancy.RoleAccountant {
			t.Fatalf("expected accountant in company A, got %v", roleA)
		}
		if len(roleB) != 1 || roleB[0] != tenancy.RoleAdmin {
			t.Fatalf("expected admin in company B, got %v", roleB)
		}

		// The company list must carry the per-company role.
		companies, err := svc.CompaniesForUser(ctx, tx, userA)
		if err != nil {
			return err
		}
		if len(companies) != 2 {
			t.Fatalf("expected 2 companies, got %d", len(companies))
		}
		byID := map[string]string{}
		for _, c := range companies {
			byID[c.ID] = c.Role
		}
		if byID[string(companyA)] != tenancy.RoleAccountant {
			t.Fatalf("company A role in list = %q, want accountant", byID[string(companyA)])
		}
		if byID[string(companyB)] != tenancy.RoleAdmin {
			t.Fatalf("company B role in list = %q, want admin", byID[string(companyB)])
		}
		return nil
	}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

// TestMembershipIsolation checks that being a member of one company grants
// nothing in another.
func TestMembershipIsolation(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()

	if err := pdb.InTx(ctx, "", func(tx platform.Tx) error {
		return svc.AddMember(ctx, tx, companyA, userB, tenancy.RoleViewer)
	}); err != nil {
		t.Fatalf("add member: %v", err)
	}

	if err := pdb.InTx(ctx, "", func(tx platform.Tx) error {
		if _, err := svc.CheckAccess(ctx, tx, userB, companyB); err != tenancy.ErrForbidden {
			t.Fatalf("expected ErrForbidden for company B, got %v", err)
		}
		// And user B must not see company B in their list.
		companies, err := svc.CompaniesForUser(ctx, tx, userB)
		if err != nil {
			return err
		}
		if len(companies) != 1 || companies[0].ID != string(companyA) {
			t.Fatalf("expected only company A, got %+v", companies)
		}
		return nil
	}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

// TestRoleChangeTakesEffectImmediately checks that a role change is visible on
// the next check (no caching).
func TestRoleChangeTakesEffectImmediately(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()

	if err := pdb.InTx(ctx, "", func(tx platform.Tx) error {
		if err := svc.AddMember(ctx, tx, companyA, userA, tenancy.RoleViewer); err != nil {
			return err
		}
		return svc.SetMemberRole(ctx, tx, companyA, userA, tenancy.RoleOwner)
	}); err != nil {
		t.Fatalf("setup: %v", err)
	}

	if err := pdb.InTx(ctx, "", func(tx platform.Tx) error {
		roles, err := svc.CheckAccess(ctx, tx, userA, companyA)
		if err != nil {
			return err
		}
		if len(roles) != 1 || roles[0] != tenancy.RoleOwner {
			t.Fatalf("expected owner after change, got %v", roles)
		}
		return nil
	}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}

// TestInvalidRoleRejected checks the role whitelist.
func TestInvalidRoleRejected(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()
	err := pdb.InTx(ctx, "", func(tx platform.Tx) error {
		return svc.AddMember(ctx, tx, companyA, userA, "superuser")
	})
	if err != tenancy.ErrInvalidRole {
		t.Fatalf("expected ErrInvalidRole, got %v", err)
	}
}

// TestRemoveMemberRevokesAccess checks that removing a membership cuts access.
func TestRemoveMemberRevokesAccess(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()

	if err := pdb.InTx(ctx, "", func(tx platform.Tx) error {
		if err := svc.AddMember(ctx, tx, companyA, userA, tenancy.RoleAdmin); err != nil {
			return err
		}
		return svc.RemoveMember(ctx, tx, companyA, userA)
	}); err != nil {
		t.Fatalf("remove: %v", err)
	}

	if err := pdb.InTx(ctx, "", func(tx platform.Tx) error {
		if _, err := svc.CheckAccess(ctx, tx, userA, companyA); err != tenancy.ErrForbidden {
			t.Fatalf("expected ErrForbidden after removal, got %v", err)
		}
		return nil
	}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}
// TestCompanyKeepsAnOwner: the only owner cannot be given another role or
// taken out, also by adding them again; with two, not both at once.
func TestCompanyKeepsAnOwner(t *testing.T) {
	pdb, svc := setup(t)
	ctx := context.Background()
	do := func(fn func(tx platform.Tx) error) error { return pdb.InTx(ctx, "", fn) }
	role := func(u platform.UserID, r string) func(tx platform.Tx) error {
		return func(tx platform.Tx) error { return svc.SetMemberRole(ctx, tx, companyA, u, r) }
	}
	if err := do(func(tx platform.Tx) error { return svc.AddMember(ctx, tx, companyA, userA, tenancy.RoleOwner) }); err != nil {
		t.Fatal(err)
	}
	for name, fn := range map[string]func(tx platform.Tx) error{
		"role":   role(userA, tenancy.RoleViewer),
		"add":    func(tx platform.Tx) error { return svc.AddMember(ctx, tx, companyA, userA, tenancy.RoleViewer) },
		"remove": func(tx platform.Tx) error { return svc.RemoveMember(ctx, tx, companyA, userA) },
	} {
		if err := do(fn); !errors.Is(err, tenancy.ErrLastOwner) {
			t.Errorf("%s: %v, want ErrLastOwner", name, err)
		}
	}
	if err := do(func(tx platform.Tx) error { return svc.AddMember(ctx, tx, companyA, userB, tenancy.RoleOwner) }); err != nil {
		t.Fatal(err)
	}
	// Each takes the other out at the same time: A holds its transaction
	// open while B starts.
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- do(func(tx platform.Tx) error {
			err := svc.RemoveMember(ctx, tx, companyA, userB)
			close(started)
			<-release
			return err
		})
	}()
	<-started
	second := make(chan error, 1)
	go func() { second <- do(func(tx platform.Tx) error { return svc.RemoveMember(ctx, tx, companyA, userA) }) }()
	time.Sleep(200 * time.Millisecond)
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("first: %v", err)
	}
	if err := <-second; !errors.Is(err, tenancy.ErrLastOwner) {
		t.Errorf("second: %v, want ErrLastOwner", err)
	}
}
