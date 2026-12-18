// Package setup implements first-run bootstrapping: when a fresh instance has
// no users at all, the operator sets their own administrator account through
// the UI instead of relying on a seed file or hardcoded credentials.
//
// It is the ONLY way to create a user before any user exists. Once at least one
// user is present the endpoint is closed (ADR "认证": no open self-registration
// in a multi-tenant accounting system).
package setup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"simpletask/accounting/internal/engine/identity"
	"simpletask/accounting/internal/engine/provision"
)

// Service performs first-run bootstrap against a connection pool.
type Service struct {
	db *sql.DB
}

// NewService constructs a setup service. db may not be nil.
func NewService(db *sql.DB) *Service { return &Service{db: db} }

// ErrAlreadyBootstrapped is returned when a user already exists.
var ErrAlreadyBootstrapped = errors.New("setup: a user already exists")

// ErrWeakPassword is returned when the password fails the minimum bar.
var ErrWeakPassword = errors.New("setup: password must be at least 10 characters")

// ErrBadEmail is returned when the email is empty or malformed.
var ErrBadEmail = errors.New("setup: a valid email is required")

// Admin describes the accounts created by the first-run flow.
type Admin struct {
	UserID    string
	OrgID     string
	CompanyID string
	Email     string
}

// NeedsSetup reports whether no user exists yet, i.e. the first-run screen
// should be shown.
func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `
		SELECT count(*) FROM identity.users WHERE is_active = TRUE`).Scan(&n); err != nil {
		return false, fmt.Errorf("setup: count users: %w", err)
	}
	return n == 0, nil
}

// CreateFirstAdmin validates the credentials, then atomically creates the first
// user, an organization, the first company, the memberships, a starter chart of
// accounts and an open period for the current fiscal year.
//
// It refuses to run when any user already exists, so it can never be abused as
// an open registration endpoint.
func (s *Service) CreateFirstAdmin(ctx context.Context, email, password, companyName, baseCurrency string) (Admin, error) {
	ok, err := s.NeedsSetup(ctx)
	if err != nil {
		return Admin{}, err
	}
	if !ok {
		return Admin{}, ErrAlreadyBootstrapped
	}

	email = strings.TrimSpace(email)
	if !validEmail(email) {
		return Admin{}, ErrBadEmail
	}
	if len(password) < 10 {
		return Admin{}, ErrWeakPassword
	}
	if companyName == "" {
		companyName = "My Company"
	}
	if baseCurrency == "" {
		baseCurrency = "CAD"
	}

	hash, err := identity.HashPassword(password)
	if err != nil {
		return Admin{}, fmt.Errorf("setup: hash password: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Admin{}, fmt.Errorf("setup: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Create the organization first: company_id is not known yet, so the
	// company-scoped RLS variables are set after the company exists.
	var orgID, companyID, userID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO tenancy.organizations (name, plan)
		VALUES ($1, 'starter')
		RETURNING id::text`, companyName).Scan(&orgID); err != nil {
		return Admin{}, fmt.Errorf("setup: create org: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		SELECT set_config('app.org_id', $1, true)`, orgID); err != nil {
		return Admin{}, fmt.Errorf("setup: set org_id: %w", err)
	}

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO tenancy.companies (org_id, name, base_currency, locale)
		VALUES ($1, $2, $3, 'en')
		RETURNING id::text`, orgID, companyName, baseCurrency).Scan(&companyID); err != nil {
		return Admin{}, fmt.Errorf("setup: create company: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		SELECT set_config('app.company_id', $1, true),
		       set_config('app.org_id', $2, true)`, companyID, orgID); err != nil {
		return Admin{}, fmt.Errorf("setup: set rls vars: %w", err)
	}

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO identity.users (email, password_hash, is_sysadmin)
		VALUES ($1, $2, TRUE)
		RETURNING id::text`, strings.ToLower(email), hash).Scan(&userID); err != nil {
		return Admin{}, fmt.Errorf("setup: create user: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tenancy.org_members (org_id, user_id, org_role)
		VALUES ($1, $2, 'owner')`, orgID, userID); err != nil {
		return Admin{}, fmt.Errorf("setup: org member: %w", err)
	}
	// The first user owns the company they created.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO tenancy.company_members (company_id, user_id, role)
		VALUES ($1, $2, 'owner')`, companyID, userID); err != nil {
		return Admin{}, fmt.Errorf("setup: company member: %w", err)
	}

	// Starter books: chart of accounts, tax codes and open periods. Shared with
	// sysadmin company creation so both paths yield a usable company.
	if err := ProvisionCompany(ctx, tx, companyID, baseCurrency); err != nil {
		return Admin{}, err
	}

	if err := tx.Commit(); err != nil {
		return Admin{}, fmt.Errorf("setup: commit: %w", err)
	}

	return Admin{UserID: userID, OrgID: orgID, CompanyID: companyID, Email: email}, nil
}

// ProvisionCompany gives a freshly created company everything it needs to post
// its first entry: a starter chart of accounts (with AR/AP control accounts and
// the tax accounts), the default Canadian tax codes, and twelve open periods
// for the current fiscal year.
//
// It is idempotent (ON CONFLICT DO NOTHING) and must run inside a transaction
// that has app.company_id set. Both the first-run bootstrap and sysadmin
// company creation call it, so a company created from the UI is never left
// unable to post.
//
// The statements live in the provision package so the HTTP layer (which has a
// platform.Tx rather than *sql.Tx) can reuse them.
func ProvisionCompany(ctx context.Context, tx *sql.Tx, companyID, baseCurrency string) error {
	return provision.Company(ctx, tx, companyID, baseCurrency)
}

func validEmail(email string) bool {
	at := strings.Index(email, "@")
	if at < 1 || at >= len(email)-1 {
		return false
	}
	domain := email[at+1:]
	if !strings.Contains(domain, ".") || strings.ContainsAny(email, " \t\n") {
		return false
	}
	return true
}