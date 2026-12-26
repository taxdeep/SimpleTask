// Package tenancy implements organization / company / membership and RBAC.
// ADR "多租户与多公司模型": an organization is the billing unit, a company is
// one set of books, and a user is authorized per company.
package tenancy

import (
	"context"
	"errors"
	"strings"
	"time"

	"citus/core/platform"
)

// Permission is a registered permission point.
type Permission struct {
	Key         string
	Description string
}

// Per-company roles. A user holds exactly one of these in each company, so the
// same user can be an owner in one company and a viewer in another.
const (
	RoleOwner      = "owner"
	RoleAdmin      = "admin"
	RoleAccountant = "accountant"
	RoleViewer     = "viewer"
)

// CompanyRoles are the allowed role values for company_members.role.
var CompanyRoles = []string{RoleOwner, RoleAdmin, RoleAccountant, RoleViewer}

// UI languages a company supports (ADR "多语言"). Default is Chinese; English is
// optional. A company's language is stored on the company row, not the user row,
// because "账户为多语言" means the account (账套) carries the setting.
const (
	LanguageChinese = "zh"
	LanguageEnglish = "en"
)

// CompanyLanguages are the allowed values for companies.language.
var CompanyLanguages = []string{LanguageChinese, LanguageEnglish}

// IsValidLanguage reports whether lang is a supported UI language.
func IsValidLanguage(lang string) bool {
	for _, x := range CompanyLanguages {
		if x == lang {
			return true
		}
	}
	return false
}

// ErrInvalidLanguage is returned when a language is not supported.
var ErrInvalidLanguage = errors.New("tenancy: invalid language")

// IsValidRole reports whether r is one of the company roles.
func IsValidRole(r string) bool {
	for _, x := range CompanyRoles {
		if x == r {
			return true
		}
	}
	return false
}

// Company is one set of books as seen by the UI.
type Company struct {
	ID              string
	Name            string
	BaseCurrency    string
	Locale          string
	Language        string
	RequireApproval bool
	// FiscalYearStart is the first day of the company's accounting year
	// (e.g. 2026-01-01). The UI derives the current fiscal year from it.
	FiscalYearStart string
	// Address and TaxID are the company's legal mailing address and tax
	// registration number, shown on reports and invoices.
	Address string
	TaxID   string
	// AllowedCurrencies are the ISO 4217 codes the books may transact in,
	// always including BaseCurrency. Stored as a comma-separated string in the
	// database and exposed to the UI as a list.
	AllowedCurrencies []string
	// Role is the acting user's role in THIS company. The same user may hold a
	// different role in each company (owner in one, viewer in another).
	Role string
	// IncorporationDate is "YYYY-MM-DD", or blank when not recorded.
	IncorporationDate string
	// Version changes with every edit of the profile; send it back with one.
	Version int64
}

// CreateCompanyInput describes a new company.
type CreateCompanyInput struct {
	OrgID        string
	Name         string
	BaseCurrency string
	Locale       string
	Language     string
	CreatedBy    platform.UserID
}

// UpdateProfileInput is the company-wide profile seen in Settings → Profile.
// Name/Address/TaxID/FiscalYearStart are straightforward fields.
// BaseCurrency is included so an administrator can correct it before any
// books are posted; AllowedCurrencies lists the extra currencies (besides the
// base one) the company may record transactions in.
type UpdateProfileInput struct {
	Name              string
	Address           string
	TaxID             string
	BaseCurrency      string
	FiscalYearStart   string
	AllowedCurrencies []string
	// IncorporationDate is "YYYY-MM-DD", or blank when not recorded.
	IncorporationDate string
	// Language is the one a browser starts in when its user has chosen none.
	Language string
}

// ErrInvalidProfile / ErrInvalidCurrency are returned when profile input fails
// validation. ErrCurrencyNotAllowed reports a base currency missing from the
// allowed list (the service fixes this by adding it, so it is rarely surfaced).
var (
	ErrInvalidProfile  = errors.New("tenancy: invalid company profile")
	ErrInvalidCurrency = errors.New("tenancy: invalid currency code")
	// ErrInvalidIncorporationDate: not a calendar date.
	ErrInvalidIncorporationDate = errors.New("tenancy: invalid incorporation date")
)

// IsValidCurrencyCode reports whether code looks like an ISO 4217 alpha code:
// exactly three ASCII letters. It does not maintain a full registry, so any
// three-letter code is accepted (the UI offers a curated suggestion list).
func IsValidCurrencyCode(code string) bool {
	if len(code) != 3 {
		return false
	}
	for i := 0; i < len(code); i++ {
		c := code[i]
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
			return false
		}
	}
	return true
}

// Member is a company member and their role within it.
type Member struct {
	UserID string
	Email  string
	Role   string
	Active bool
}

// Store is the persistence boundary for tenancy.
type Store interface {
	// CompaniesForUser returns the companies the user belongs to (via org or
	// direct company membership).
	CompaniesForUser(ctx context.Context, tx platform.Tx, userID platform.UserID) ([]Company, error)
	// UserInCompany checks the user is a member of the company.
	UserInCompany(ctx context.Context, tx platform.Tx, userID platform.UserID, companyID platform.CompanyID) (bool, error)
	// RolesForUser returns the user's role names in a company.
	RolesForUser(ctx context.Context, tx platform.Tx, userID platform.UserID, companyID platform.CompanyID) ([]string, error)
	// PermissionsForRole returns the permission keys for the given roles.
	PermissionsForRoles(ctx context.Context, tx platform.Tx, roles []string) ([]string, error)
	// RegisterPermission upserts a permission point.
	RegisterPermission(ctx context.Context, tx platform.Tx, p Permission) error
	// ModulesForCompany returns enabled modules for a company.
	ModulesForCompany(ctx context.Context, tx platform.Tx, companyID platform.CompanyID) ([]string, error)

	// ── Administration ────────────────────────────────────────────────────
	// CreateCompany creates a company under an organization.
	CreateCompany(ctx context.Context, tx platform.Tx, in CreateCompanyInput) (Company, error)
	// AddMember grants a user a role in a company.
	AddMember(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, userID platform.UserID, role string) error
	// SetMemberRole changes an existing member's role.
	SetMemberRole(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, userID platform.UserID, role string) error
	// LockOwners returns the ids of the company's owners, locking their rows.
	LockOwners(ctx context.Context, tx platform.Tx, companyID platform.CompanyID) ([]string, error)
	// RemoveMember revokes a user's membership.
	RemoveMember(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, userID platform.UserID) error
	// Members lists a company's members with their roles.
	Members(ctx context.Context, tx platform.Tx, companyID platform.CompanyID) ([]Member, error)
	// CompanyByID loads one company.
	CompanyByID(ctx context.Context, tx platform.Tx, companyID platform.CompanyID) (Company, error)
	// AllCompanies lists every company (sysadmin view).
	AllCompanies(ctx context.Context, tx platform.Tx) ([]Company, error)
	// SetLanguage changes the company's UI language (zh|en).
	SetLanguage(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, language string) (Company, error)
	// SetFiscalYearStart changes the company's accounting year start.
	SetFiscalYearStart(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, start string) (Company, error)
	// UpdateProfile persists the company-wide profile in a single statement.
	UpdateProfile(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, in UpdateProfileInput) (Company, error)
}

// ErrForbidden is returned when a user is not authorized for a company.
var ErrForbidden = errors.New("tenancy: forbidden")

// ErrLastOwner is returned for a change that would leave a company without an owner.
var ErrLastOwner = errors.New("tenancy: a company needs at least one owner")

// ErrMemberNotFound is returned when a user is not a member of the company.
var ErrMemberNotFound = errors.New("tenancy: member not found")

// ErrCompanyNotFound is returned when a company does not exist.
var ErrCompanyNotFound = errors.New("tenancy: company not found")

// ErrInvalidRole is returned when a role name is not one of CompanyRoles.
var ErrInvalidRole = errors.New("tenancy: invalid role")

// Service implements company switching and permission checks.
type Service struct {
	store Store
}

// NewService constructs the tenancy service.
func NewService(store Store) *Service { return &Service{store: store} }

// CompaniesForUser returns companies the user can access.
func (s *Service) CompaniesForUser(ctx context.Context, tx platform.Tx, userID platform.UserID) ([]Company, error) {
	return s.store.CompaniesForUser(ctx, tx, userID)
}

// AllCompanies returns every company (sysadmin view). The role reported for a
// company the sysadmin is not a member of is "sysadmin", which grants full
// rights without a membership row.
func (s *Service) AllCompanies(ctx context.Context, tx platform.Tx) ([]Company, error) {
	return s.store.AllCompanies(ctx, tx)
}

// CheckAccess verifies the user belongs to the company and returns their roles.
// It is called per request (ADR 认证/授权: 授权按当前公司重新判定).
func (s *Service) CheckAccess(ctx context.Context, tx platform.Tx, userID platform.UserID, companyID platform.CompanyID) ([]string, error) {
	ok, err := s.store.UserInCompany(ctx, tx, userID, companyID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrForbidden
	}
	return s.store.RolesForUser(ctx, tx, userID, companyID)
}

// HasPermission checks whether the user's roles include a permission point.
func (s *Service) HasPermission(ctx context.Context, tx platform.Tx, userID platform.UserID, companyID platform.CompanyID, perm string) (bool, error) {
	roles, err := s.CheckAccess(ctx, tx, userID, companyID)
	if err != nil {
		return false, err
	}
	perms, err := s.store.PermissionsForRoles(ctx, tx, roles)
	if err != nil {
		return false, err
	}
	for _, p := range perms {
		if p == perm {
			return true, nil
		}
	}
	// Owner role has everything.
	for _, r := range roles {
		if r == "owner" {
			return true, nil
		}
	}
	return false, nil
}

// RegisterPermission registers a module's permission points (ADR 授权).
func (s *Service) RegisterPermission(ctx context.Context, tx platform.Tx, p Permission) error {
	return s.store.RegisterPermission(ctx, tx, p)
}

// ModulesForCompany returns enabled modules.
func (s *Service) ModulesForCompany(ctx context.Context, tx platform.Tx, companyID platform.CompanyID) ([]string, error) {
	return s.store.ModulesForCompany(ctx, tx, companyID)
}

// ── Administration ──────────────────────────────────────────────────────────

// CreateCompany creates a company in an organization and makes the creator its
// owner. This is the "new company" action for a sysadmin or org owner.
func (s *Service) CreateCompany(ctx context.Context, tx platform.Tx, in CreateCompanyInput) (Company, error) {
	c, err := s.store.CreateCompany(ctx, tx, in)
	if err != nil {
		return Company{}, err
	}
	if in.CreatedBy != "" {
		if err := s.store.AddMember(ctx, tx, platform.CompanyID(c.ID), in.CreatedBy, RoleOwner); err != nil {
			return Company{}, err
		}
		// The creator owns the new company, so report that role back: the UI
		// renders it directly.
		c.Role = RoleOwner
	}
	return c, nil
}

// AddMember grants a user a role in a company.
func (s *Service) AddMember(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, userID platform.UserID, role string) error {
	if !IsValidRole(role) {
		return ErrInvalidRole
	}
	// Adding someone who is a member already changes their role.
	if err := s.keepOwner(ctx, tx, companyID, userID, role); err != nil {
		return err
	}
	return s.store.AddMember(ctx, tx, companyID, userID, role)
}

// SetMemberRole changes an existing member's role.
func (s *Service) SetMemberRole(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, userID platform.UserID, role string) error {
	if !IsValidRole(role) {
		return ErrInvalidRole
	}
	if err := s.keepOwner(ctx, tx, companyID, userID, role); err != nil {
		return err
	}
	return s.store.SetMemberRole(ctx, tx, companyID, userID, role)
}

// RemoveMember revokes a user's membership.
func (s *Service) RemoveMember(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, userID platform.UserID) error {
	if err := s.keepOwner(ctx, tx, companyID, userID, ""); err != nil {
		return err
	}
	return s.store.RemoveMember(ctx, tx, companyID, userID)
}

// keepOwner refuses to give the company's only owner another role ("" takes
// them out): nobody could then manage the company. The owners stay locked
// until the transaction ends, so two owners cannot take each other out.
func (s *Service) keepOwner(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, userID platform.UserID, role string) error {
	if role == RoleOwner {
		return nil
	}
	owners, err := s.store.LockOwners(ctx, tx, companyID)
	if err != nil {
		return err
	}
	if len(owners) == 1 && strings.EqualFold(owners[0], string(userID)) {
		return ErrLastOwner
	}
	return nil
}

// Members lists a company's members with their roles.
func (s *Service) Members(ctx context.Context, tx platform.Tx, companyID platform.CompanyID) ([]Member, error) {
	return s.store.Members(ctx, tx, companyID)
}

// CompanyByID loads one company.
func (s *Service) CompanyByID(ctx context.Context, tx platform.Tx, companyID platform.CompanyID) (Company, error) {
	return s.store.CompanyByID(ctx, tx, companyID)
}

// SetLanguage switches the company's UI language (ADR "多语言": the setting is
// per company, so a user can have one company in Chinese and another in English).
// It refuses unsupported values rather than silently storing a nonsense code.
func (s *Service) SetLanguage(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, language string) (Company, error) {
	if !IsValidLanguage(language) {
		return Company{}, ErrInvalidLanguage
	}
	return s.store.SetLanguage(ctx, tx, companyID, language)
}

// ErrInvalidFiscalYearStart is returned when a fiscal year start is not a
// valid calendar date.
var ErrInvalidFiscalYearStart = errors.New("tenancy: invalid fiscal year start")

// SetFiscalYearStart changes the company's accounting year start ("YYYY-MM-DD").
// The calendar year is configurable, not hard-coded: a company may start its
// books on 01-01 (calendar) or any other date (e.g. 04-01).
func (s *Service) SetFiscalYearStart(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, start string) (Company, error) {
	if _, err := time.Parse("2006-01-02", start); err != nil {
		return Company{}, ErrInvalidFiscalYearStart
	}
	return s.store.SetFiscalYearStart(ctx, tx, companyID, start)
}

// normaliseProfile validates and normalises profile input: the name must not be
// blank, the fiscal year start must be a real date, and currency codes must be
// three letters. AllowedCurrencies holds ADDITIONAL currencies only — the base
// currency is stored separately and is implicitly allowed, so it is excluded
// from this list. Codes are upper-cased and de-duplicated deterministically
// (sorted), so the stored comma-separated string is stable regardless of the
// order the UI sends them in.
func normaliseProfile(in UpdateProfileInput) (UpdateProfileInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return UpdateProfileInput{}, ErrInvalidProfile
	}
	if in.Language != "" && !IsValidLanguage(in.Language) {
		return UpdateProfileInput{}, ErrInvalidLanguage
	}
	in.Address = strings.TrimSpace(in.Address)
	in.TaxID = strings.TrimSpace(in.TaxID)

	in.BaseCurrency = strings.ToUpper(strings.TrimSpace(in.BaseCurrency))
	if in.BaseCurrency == "" {
		in.BaseCurrency = "CAD"
	}
	if !IsValidCurrencyCode(in.BaseCurrency) {
		return UpdateProfileInput{}, ErrInvalidCurrency
	}
	if in.FiscalYearStart != "" {
		if _, err := time.Parse("2006-01-02", in.FiscalYearStart); err != nil {
			return UpdateProfileInput{}, ErrInvalidFiscalYearStart
		}
	}

	in.IncorporationDate = strings.TrimSpace(in.IncorporationDate)
	if in.IncorporationDate != "" {
		if _, err := time.Parse("2006-01-02", in.IncorporationDate); err != nil {
			return UpdateProfileInput{}, ErrInvalidIncorporationDate
		}
	}

	seen := map[string]bool{in.BaseCurrency: true}
	var codes []string
	for _, raw := range in.AllowedCurrencies {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if code == "" {
			continue
		}
		if !IsValidCurrencyCode(code) {
			return UpdateProfileInput{}, ErrInvalidCurrency
		}
		if !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
	}
	sortStrings(codes)
	in.AllowedCurrencies = codes
	return in, nil
}

// sortStrings sorts in place; kept local to avoid a sort import spread.
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// UpdateProfile persists the company-wide profile. It validates the input in
// the service layer so bad currency codes or dates never reach the database.
func (s *Service) UpdateProfile(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, in UpdateProfileInput) (Company, error) {
	clean, err := normaliseProfile(in)
	if err != nil {
		return Company{}, err
	}
	return s.store.UpdateProfile(ctx, tx, companyID, clean)
}

// CanAdministerCompany reports whether the user may manage the company's
// members. A sysadmin always can; otherwise the user needs owner or admin.
func (s *Service) CanAdministerCompany(ctx context.Context, tx platform.Tx, userID platform.UserID, companyID platform.CompanyID, isSysadmin bool) (bool, error) {
	if isSysadmin {
		return true, nil
	}
	roles, err := s.CheckAccess(ctx, tx, userID, companyID)
	if err != nil {
		return false, err
	}
	for _, r := range roles {
		if r == RoleOwner || r == RoleAdmin {
			return true, nil
		}
	}
	return false, nil
}
