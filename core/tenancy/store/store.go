// Package tenancy_store implements tenancy.Store against PostgreSQL.
package tenancy_store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"citus/core/platform"
	"citus/core/tenancy"
)

// Store implements tenancy.Store.
type Store struct{}

// New constructs the tenancy store.
func New() *Store { return &Store{} }

var _ tenancy.Store = (*Store)(nil)

// companyCols is the shared column list for a company row. Every read/write
// uses it so the new profile columns are selected consistently; scanCompany
// below must stay in the same order.
const companyCols = `id::text, name, base_currency, locale, language, require_approval,
	                    to_char(fiscal_year_start, 'YYYY-MM-DD'), address, tax_id, allowed_currencies,
	                    COALESCE(to_char(incorporation_date, 'YYYY-MM-DD'), ''), version`

type scanner interface {
	Scan(dest ...any) error
}

// scanCompany scans a row produced by companyCols into c. When the query also
// selects the acting user's role (companies_for_user), pass its destination in
// role; otherwise pass nil.
func scanCompany(s scanner, c *tenancy.Company, role *string) error {
	var allowed string
	dest := []any{
		&c.ID, &c.Name, &c.BaseCurrency, &c.Locale, &c.Language, &c.RequireApproval,
		&c.FiscalYearStart, &c.Address, &c.TaxID, &allowed, &c.IncorporationDate, &c.Version,
	}
	if role != nil {
		dest = append(dest, role)
	}
	if err := s.Scan(dest...); err != nil {
		return err
	}
	c.AllowedCurrencies = splitCurrencies(allowed)
	return nil
}

func splitCurrencies(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func joinCurrencies(codes []string) string { return strings.Join(codes, ",") }

func (s *Store) CompaniesForUser(ctx context.Context, tx platform.Tx, userID platform.UserID) ([]tenancy.Company, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT c.id::text, c.name, c.base_currency, c.locale, c.language, c.require_approval,
		       to_char(c.fiscal_year_start, 'YYYY-MM-DD'), c.address, c.tax_id, c.allowed_currencies,
		       COALESCE(to_char(c.incorporation_date, 'YYYY-MM-DD'), ''), c.version, cm.role
		FROM tenancy.companies c
		JOIN tenancy.company_members cm ON cm.company_id = c.id
		WHERE cm.user_id = $1 AND c.status = 'active'
		ORDER BY c.name`,
		string(userID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tenancy.Company
	for rows.Next() {
		var c tenancy.Company
		if err := scanCompany(rows, &c, &c.Role); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) UserInCompany(ctx context.Context, tx platform.Tx, userID platform.UserID, companyID platform.CompanyID) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM tenancy.company_members
			WHERE company_id = $1 AND user_id = $2
		)`, string(companyID), string(userID)).Scan(&exists)
	return exists, err
}

func (s *Store) RolesForUser(ctx context.Context, tx platform.Tx, userID platform.UserID, companyID platform.CompanyID) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT cm.role
		FROM tenancy.company_members cm
		WHERE cm.company_id = $1 AND cm.user_id = $2`,
		string(companyID), string(userID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roles []string
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			return nil, err
		}
		roles = append(roles, r)
	}
	return roles, rows.Err()
}

func (s *Store) PermissionsForRoles(ctx context.Context, tx platform.Tx, roles []string) ([]string, error) {
	if len(roles) == 0 {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT p.key
		FROM tenancy.role_permissions rp
		JOIN tenancy.roles r ON r.id = rp.role_id
		JOIN tenancy.permissions p ON p.id = rp.permission_id
		WHERE r.name = ANY($1)`, roles)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var perms []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		perms = append(perms, p)
	}
	return perms, rows.Err()
}

func (s *Store) RegisterPermission(ctx context.Context, tx platform.Tx, p tenancy.Permission) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO tenancy.permissions (key, description)
		VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET description = EXCLUDED.description`,
		p.Key, p.Description)
	return err
}

func (s *Store) ModulesForCompany(ctx context.Context, tx platform.Tx, companyID platform.CompanyID) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT module FROM tenancy.company_modules
		WHERE company_id = $1 AND enabled = TRUE
		ORDER BY module`, string(companyID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

var _ = sql.ErrNoRows

// ── Administration ──────────────────────────────────────────────────────────

func (s *Store) CreateCompany(ctx context.Context, tx platform.Tx, in tenancy.CreateCompanyInput) (tenancy.Company, error) {
	if in.BaseCurrency == "" {
		in.BaseCurrency = "CAD"
	}
	if in.Locale == "" {
		in.Locale = "en"
	}
	if in.Language == "" {
		in.Language = tenancy.LanguageChinese
	}
	var out tenancy.Company
	if err := scanCompany(tx.QueryRowContext(ctx, `
		INSERT INTO tenancy.companies (org_id, name, base_currency, locale, language, created_by)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6,'')::uuid)
		RETURNING `+companyCols,
		in.OrgID, in.Name, in.BaseCurrency, in.Locale, in.Language, string(in.CreatedBy)), &out, nil); err != nil {
		return tenancy.Company{}, err
	}
	return out, nil
}

func (s *Store) AddMember(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, userID platform.UserID, role string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO tenancy.company_members (company_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (company_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		string(companyID), string(userID), role)
	return err
}

func (s *Store) SetMemberRole(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, userID platform.UserID, role string) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE tenancy.company_members SET role = $3
		WHERE company_id = $1 AND user_id = $2`,
		string(companyID), string(userID), role)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return tenancy.ErrMemberNotFound
	}
	return nil
}

// LockOwners returns the ids of the company's owners, locking their rows.
func (s *Store) LockOwners(ctx context.Context, tx platform.Tx, companyID platform.CompanyID) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT user_id::text FROM tenancy.company_members
		WHERE company_id = $1 AND role = 'owner' ORDER BY user_id FOR UPDATE`, string(companyID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) RemoveMember(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, userID platform.UserID) error {
	res, err := tx.ExecContext(ctx, `
		DELETE FROM tenancy.company_members
		WHERE company_id = $1 AND user_id = $2`,
		string(companyID), string(userID))
	if err != nil {
		return err
	}
	if n, _ := rowsAffected(res); n == 0 {
		return tenancy.ErrMemberNotFound
	}
	return nil
}

func (s *Store) Members(ctx context.Context, tx platform.Tx, companyID platform.CompanyID) ([]tenancy.Member, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT cm.user_id::text, u.email, cm.role, u.is_active
		FROM tenancy.company_members cm
		JOIN identity.users u ON u.id = cm.user_id
		WHERE cm.company_id = $1
		ORDER BY u.email`, string(companyID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tenancy.Member
	for rows.Next() {
		var m tenancy.Member
		if err := rows.Scan(&m.UserID, &m.Email, &m.Role, &m.Active); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) CompanyByID(ctx context.Context, tx platform.Tx, companyID platform.CompanyID) (tenancy.Company, error) {
	var out tenancy.Company
	err := scanCompany(tx.QueryRowContext(ctx, `
		SELECT `+companyCols+`
		FROM tenancy.companies WHERE id = $1`, string(companyID)), &out, nil)
	if errors.Is(err, sql.ErrNoRows) {
		return tenancy.Company{}, tenancy.ErrCompanyNotFound
	}
	return out, err
}

// AllCompanies lists every company (sysadmin view). The role is reported as
// 'sysadmin' so the UI can show full rights without a membership row.
func (s *Store) AllCompanies(ctx context.Context, tx platform.Tx) ([]tenancy.Company, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT `+companyCols+`
		FROM tenancy.companies
		WHERE status = 'active'
		ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tenancy.Company
	for rows.Next() {
		var c tenancy.Company
		if err := scanCompany(rows, &c, nil); err != nil {
			return nil, err
		}
		c.Role = "sysadmin"
		out = append(out, c)
	}
	return out, rows.Err()
}
func rowsAffected(r sql.Result) (int64, error) {
	if r == nil {
		return 0, nil
	}
	return r.RowsAffected()
}

// SetLanguage changes the company's UI language (ADR "多语言": per-company,
// default zh, optional en). The CHECK constraint rejects anything else.
func (s *Store) SetLanguage(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, language string) (tenancy.Company, error) {
	var out tenancy.Company
	err := scanCompany(tx.QueryRowContext(ctx, `
		UPDATE tenancy.companies SET language = $2, version = version + 1
		WHERE id = $1
		RETURNING `+companyCols,
		string(companyID), language), &out, nil)
	if errors.Is(err, sql.ErrNoRows) {
		return tenancy.Company{}, tenancy.ErrCompanyNotFound
	}
	if err != nil {
		return tenancy.Company{}, err
	}
	return out, nil
}

// SetFiscalYearStart changes the company's accounting year start ("YYYY-MM-DD").
// The value is passed through PostgreSQL's ::date cast, so an invalid string
// fails at the database and is surfaced as an error.
func (s *Store) SetFiscalYearStart(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, start string) (tenancy.Company, error) {
	var out tenancy.Company
	err := scanCompany(tx.QueryRowContext(ctx, `
		UPDATE tenancy.companies SET fiscal_year_start = $2::date, version = version + 1
		WHERE id = $1
		RETURNING `+companyCols,
		string(companyID), start), &out, nil)
	if errors.Is(err, sql.ErrNoRows) {
		return tenancy.Company{}, tenancy.ErrCompanyNotFound
	}
	if err != nil {
		return tenancy.Company{}, err
	}
	return out, nil
}

// UpdateProfile persists all profile fields in one statement. The service has
// already validated and normalised the input (including the currency list).
func (s *Store) UpdateProfile(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, in tenancy.UpdateProfileInput) (tenancy.Company, error) {
	var out tenancy.Company
	err := scanCompany(tx.QueryRowContext(ctx, `
		UPDATE tenancy.companies
		SET name = $2, address = $3, tax_id = $4, base_currency = $5,
		    fiscal_year_start = $6::date, allowed_currencies = $7,
		    incorporation_date = NULLIF($8, '')::date, language = COALESCE(NULLIF($9, ''), language), version = version + 1
		WHERE id = $1
		RETURNING `+companyCols,
		string(companyID), in.Name, in.Address, in.TaxID, in.BaseCurrency,
		in.FiscalYearStart, joinCurrencies(in.AllowedCurrencies), in.IncorporationDate, in.Language), &out, nil)
	if errors.Is(err, sql.ErrNoRows) {
		return tenancy.Company{}, tenancy.ErrCompanyNotFound
	}
	if err != nil {
		return tenancy.Company{}, err
	}
	return out, nil
}
