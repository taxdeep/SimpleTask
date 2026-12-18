// Command seed inserts a demo user, organization, company and membership so
// the end-to-end login -> company -> post flow can be exercised manually.
//
// Usage: DATABASE_URL=... SEED_PASSWORD=... go run ./cmd/seed
//
// The demo user's password comes from SEED_PASSWORD; it is never stored here.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"

	"simpletask/accounting/internal/engine/identity"
)

const (
	demoEmail   = "lei@example.com"
	demoCompany = "00000000-0000-0000-0000-000000000001"
	demoOrg     = "00000000-0000-0000-0000-0000000000a1"
)

func main() {
	demoPassword := os.Getenv("SEED_PASSWORD")
	if demoPassword == "" {
		log.Fatal("SEED_PASSWORD is required (the demo user's password)")
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://accounting_app:accounting_app@127.0.0.1:5432/accounting?sslmode=disable"
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		log.Fatalf("ping: %v", err)
	}
	ctx := context.Background()

	hash, err := identity.HashPassword(demoPassword)
	if err != nil {
		log.Fatalf("hash: %v", err)
	}

	// Seeding crosses several company-scoped schemas, so open a raw transaction
	// and set both RLS variables directly (identity.users has no RLS).
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		log.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		SELECT set_config('app.company_id', $1, true),
		       set_config('app.org_id', $2, true)`,
		demoCompany, demoOrg); err != nil {
		log.Fatalf("set vars: %v", err)
	}

	var userID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO identity.users (email, password_hash)
		VALUES ($1, $2)
		ON CONFLICT (email) DO UPDATE SET password_hash = EXCLUDED.password_hash
		RETURNING id::text`, demoEmail, hash).Scan(&userID); err != nil {
		log.Fatalf("user: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tenancy.organizations (id, name, plan)
		VALUES ($1, 'Demo Org', 'starter')
		ON CONFLICT (id) DO NOTHING`, demoOrg); err != nil {
		log.Fatalf("org: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tenancy.org_members (org_id, user_id, org_role)
		VALUES ($1, $2, 'owner')
		ON CONFLICT (org_id, user_id) DO NOTHING`, demoOrg, userID); err != nil {
		log.Fatalf("org_member: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tenancy.companies (id, org_id, name, base_currency, locale)
		VALUES ($1, $2, 'Demo Books', 'CAD', 'en')
		ON CONFLICT (id) DO NOTHING`, demoCompany, demoOrg); err != nil {
		log.Fatalf("company: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tenancy.company_members (company_id, user_id, role)
		VALUES ($1, $2, 'owner')
		ON CONFLICT (company_id, user_id) DO UPDATE SET role = 'owner'`, demoCompany, userID); err != nil {
		log.Fatalf("company_member: %v", err)
	}

	// Chart of accounts: cash, AR (control ar), AP (control ap), sales income,
	// expense. Keeps the demo self-contained and matches what provision gives a
	// new company.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable, control_module)
		VALUES
		  ($1, '1000', 'Cash', 'asset', 'CAD', TRUE, ''),
		  ($1, '1200', 'Accounts Receivable', 'asset', 'CAD', TRUE, 'ar'),
		  ($1, '1300', 'GST/HST Input Tax Credit', 'asset', 'CAD', TRUE, ''),
		  ($1, '2100', 'Accounts Payable', 'liability', 'CAD', TRUE, 'ap'),
		  ($1, '2200', 'GST/HST Collected', 'liability', 'CAD', TRUE, ''),
		  ($1, '4000', 'Sales', 'income', 'CAD', TRUE, ''),
		  ($1, '6000', 'Expenses', 'expense', 'CAD', TRUE, '')
		ON CONFLICT (company_id, code) DO UPDATE SET control_module = EXCLUDED.control_module`, demoCompany); err != nil {
		log.Fatalf("accounts: %v", err)
	}
	// Twelve open periods for the current year, so a posting dated today always
	// finds an open period (the demo used to seed January only, which made any
	// posting later in the year fail with "period not found").
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO gl.periods (company_id, fiscal_year, period_no, start_date, end_date, status)
		SELECT $1, extract(year FROM CURRENT_DATE)::int, g,
		       make_date(extract(year FROM CURRENT_DATE)::int, g, 1),
		       (make_date(extract(year FROM CURRENT_DATE)::int, g, 1) + INTERVAL '1 month')::date - 1,
		       'open'
		FROM generate_series(1, 12) g
		ON CONFLICT ON CONSTRAINT ux_gl_periods_number DO NOTHING`, demoCompany); err != nil {
		log.Fatalf("period: %v", err)
	}

	if err := tx.Commit(); err != nil {
		log.Fatalf("commit: %v", err)
	}
	fmt.Printf("SEEDED user=%s company=%s org=%s\n", demoEmail, demoCompany, demoOrg)
}