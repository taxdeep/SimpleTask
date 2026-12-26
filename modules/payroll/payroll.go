// Package payroll is the Canadian payroll module: employees, pay runs and the
// statutory deductions computed by modules/payroll/calc (CRA T4127, Quebec
// excluded). A finalized pay run is posted to the GL through glapi.Poster as
// source module "payroll"; reopening it reverses that entry as the same
// module. The module never writes gl rows itself.
package payroll

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/shopspring/decimal"

	"citus/core/audit"
	"citus/core/engineapi"
	"citus/core/fieldcrypt"
	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/payroll/calc"
	payrollmig "citus/modules/payroll/migrations"
)

// ModuleName is the schema name, route prefix and GL source module.
const ModuleName = "payroll"

// Module returns the payroll functional module.
func Module() engineapi.Module { return payrollModule{} }

type payrollModule struct{}

func (payrollModule) Name() string { return ModuleName }

func (payrollModule) Migrations() fs.FS { return payrollmig.FS }

func (payrollModule) Permissions() []platform.Permission {
	return []platform.Permission{
		{Key: "payroll.read", Description: "Read employees, pay runs and pay amounts"},
		{Key: "payroll.write", Description: "Manage employees and run payroll"},
	}
}

func (payrollModule) Register(reg engineapi.Registrar) error {
	_ = reg
	// The chart asks before deactivating or retyping a mapped account. The
	// settings row exists once payroll is used; without it nothing is mapped.
	glapi.RegisterReferenceCheck("payroll", func(ctx context.Context, tx platform.Tx, code string) ([]string, error) {
		return glapi.SettingReferences(ctx, tx, "payroll.settings", code, []glapi.SettingRef{
			{Column: "wages_expense_account", Label: "Payroll settings: wages expense"},
			{Column: "employer_expense_account", Label: "Payroll settings: employer contributions expense"},
			{Column: "remittance_payable_account", Label: "Payroll settings: remittances payable"},
			{Column: "net_pay_payable_account", Label: "Payroll settings: net pay payable"},
			{Column: "tips_payable_account", Label: "Payroll settings: tips payable"},
			{Column: "reimbursement_account", Label: "Payroll settings: reimbursements"},
			{Column: "vacation_payable_account", Label: "Payroll settings: vacation pay payable"},
			{Column: "vacation_expense_account", Label: "Payroll settings: vacation pay expense"},
			{Column: "deductions_payable_account", Label: "Payroll settings: deductions payable"},
			{Column: "advances_account", Label: "Payroll settings: employee advances"},
		})
	})
	return nil
}

// Service implements payroll operations against the engine.
type Service struct {
	eng    engineapi.Engine
	cipher *fieldcrypt.Cipher // nil: SINs cannot be stored or shown
	audit  *audit.Service
}

// NewService constructs the payroll service. cipher encrypts SINs; without
// one everything else works and saving a SIN is refused.
func NewService(eng engineapi.Engine, auditSvc *audit.Service, cipher *fieldcrypt.Cipher) *Service {
	return &Service{eng: eng, audit: auditSvc, cipher: cipher}
}

// Error is a payroll rule violation. Code is stable (payroll.<area>.<reason>)
// and Message is for people.
type Error struct {
	Code    string
	Message string
	// Ref is the record the error is about, for the page to open; often "".
	Ref string
}

func (e *Error) Error() string { return e.Message }

func fail(code, format string, args ...any) error {
	return &Error{Code: "payroll." + code, Message: fmt.Sprintf(format, args...)}
}

// ── Settings ────────────────────────────────────────────────────────────────

// Settings is the company's GL account mapping for payroll postings.
type Settings struct {
	VacationPayableAccount   string   `json:"vacation_payable_account"`
	VacationExpenseAccount   string   `json:"vacation_expense_account"`
	DeductionsPayableAccount string   `json:"deductions_payable_account"`
	AdvancesAccount          string   `json:"advances_account"`
	WagesExpenseAccount      string   `json:"wages_expense_account"`
	EmployerExpenseAccount   string   `json:"employer_expense_account"`
	RemittancePayableAccount string   `json:"remittance_payable_account"`
	NetPayPayableAccount     string   `json:"net_pay_payable_account"`
	TipsPayableAccount       string   `json:"tips_payable_account"`
	ReimbursementAccount     string   `json:"reimbursement_account"`
	Version                  int64    `json:"version"`
	Editions                 []string `json:"editions"` // CRA T4127 editions shipped
	// EarningTypes is the catalogue of earnings a pay line can hold.
	EarningTypes []EarningType `json:"earning_types"`
	// DeductionTypes is the catalogue of deductions other than CPP, EI and tax.
	DeductionTypes []DeductionType `json:"deduction_types"`
	// SINReady is false when the server has no encryption key for SINs.
	SINReady bool `json:"sin_ready"`
}

// defaultAccounts are created on first use, so a new company can run payroll
// without touching the chart first. Existing codes are left alone.
var defaultAccounts = []struct{ code, name, typ string }{
	{"1250", "Employee Advances", "asset"},
	{"2300", "Payroll Remittances Payable", "liability"},
	{"2310", "Net Pay Payable", "liability"},
	{"2320", "Tips Payable", "liability"},
	{"2330", "Vacation Pay Payable", "liability"},
	{"2340", "Employee Deductions Payable", "liability"},
	{"6100", "Wages and Salaries", "expense"},
	{"6110", "Employer Payroll Contributions", "expense"},
	{"6120", "Employee Expense Reimbursements", "expense"},
	{"6130", "Vacation Pay Expense", "expense"},
}

// ensureSetup creates the settings row and the default GL accounts if they do
// not exist yet. Idempotent.
func (s *Service) ensureSetup(ctx context.Context, tx platform.Tx) error {
	cid := string(tx.CompanyID())
	var base string
	if err := tx.QueryRowContext(ctx,
		`SELECT base_currency FROM tenancy.companies WHERE id = $1`, cid).Scan(&base); err != nil {
		return fmt.Errorf("payroll: read company: %w", err)
	}
	for _, a := range defaultAccounts {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable, control_module)
			VALUES ($1, $2, $3, $4, $5, TRUE, '')
			ON CONFLICT (company_id, code) DO NOTHING`, cid, a.code, a.name, a.typ, base); err != nil {
			return fmt.Errorf("payroll: create account %s: %w", a.code, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO payroll.settings (company_id) VALUES ($1)
		ON CONFLICT (company_id) DO NOTHING`, cid); err != nil {
		return fmt.Errorf("payroll: create settings: %w", err)
	}
	return nil
}

// GetSettings returns the GL mapping, creating the defaults on first use.
func (s *Service) GetSettings(ctx context.Context, tx platform.Tx) (Settings, error) {
	if err := s.ensureSetup(ctx, tx); err != nil {
		return Settings{}, err
	}
	var st Settings
	err := tx.QueryRowContext(ctx, `
		SELECT wages_expense_account, employer_expense_account,
		       remittance_payable_account, net_pay_payable_account,
		       tips_payable_account, reimbursement_account, vacation_payable_account,
		       vacation_expense_account, deductions_payable_account, advances_account, version
		FROM payroll.settings WHERE company_id = $1`, string(tx.CompanyID())).
		Scan(&st.WagesExpenseAccount, &st.EmployerExpenseAccount,
			&st.RemittancePayableAccount, &st.NetPayPayableAccount,
			&st.TipsPayableAccount, &st.ReimbursementAccount, &st.VacationPayableAccount,
			&st.VacationExpenseAccount, &st.DeductionsPayableAccount, &st.AdvancesAccount, &st.Version)
	if err != nil {
		return Settings{}, fmt.Errorf("payroll: read settings: %w", err)
	}
	st.Editions = calc.Editions()
	st.EarningTypes = EarningTypes
	st.DeductionTypes = DeductionTypes
	st.SINReady = s.cipher != nil
	return st, nil
}

// UpdateSettings validates and stores a new GL mapping (optimistic lock on
// Version).
func (s *Service) UpdateSettings(ctx context.Context, tx platform.Tx, in Settings) (Settings, error) {
	if err := s.ensureSetup(ctx, tx); err != nil {
		return Settings{}, err
	}
	for _, code := range []*string{&in.WagesExpenseAccount, &in.EmployerExpenseAccount,
		&in.RemittancePayableAccount, &in.NetPayPayableAccount, &in.TipsPayableAccount,
		&in.ReimbursementAccount, &in.VacationPayableAccount, &in.VacationExpenseAccount,
		&in.DeductionsPayableAccount, &in.AdvancesAccount} {
		*code = strings.TrimSpace(*code)
	}
	if err := validateMapping(ctx, tx, in, uses{true, true, true, true, true}); err != nil {
		return Settings{}, err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE payroll.settings
		SET wages_expense_account = $2, employer_expense_account = $3,
		    remittance_payable_account = $4, net_pay_payable_account = $5,
		    tips_payable_account = $7, reimbursement_account = $8,
		    vacation_payable_account = $9, vacation_expense_account = $10,
		    deductions_payable_account = $11, advances_account = $12,
		    updated_at = now(), version = version + 1
		WHERE company_id = $1 AND version = $6`,
		string(tx.CompanyID()), in.WagesExpenseAccount, in.EmployerExpenseAccount,
		in.RemittancePayableAccount, in.NetPayPayableAccount, in.Version,
		in.TipsPayableAccount, in.ReimbursementAccount, in.VacationPayableAccount,
		in.VacationExpenseAccount, in.DeductionsPayableAccount, in.AdvancesAccount)
	if err != nil {
		return Settings{}, fmt.Errorf("payroll: update settings: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Settings{}, fail("settings.version_conflict", "settings were changed by someone else; reload and try again")
	}
	return s.GetSettings(ctx, tx)
}

// uses says which of the optional accounts a posting needs.
type uses struct{ tips, reimbursements, vacation, deductions, advances bool }

// validateMapping checks every mapped account is an active, postable,
// non-control account of the right type. A control account would refuse the
// posting (or, for the payables, the bank payment that clears them). The
// accounts in uses matter only to a run that posts to them.
func validateMapping(ctx context.Context, tx platform.Tx, st Settings, u uses) error {
	type check struct {
		code  string
		want  glapi.AccountType
		label string
	}
	checks := []check{
		{st.WagesExpenseAccount, glapi.AccountExpense, "wages expense"},
		{st.EmployerExpenseAccount, glapi.AccountExpense, "employer contributions expense"},
		{st.RemittancePayableAccount, glapi.AccountLiability, "remittances payable"},
		{st.NetPayPayableAccount, glapi.AccountLiability, "net pay payable"},
	}
	if u.tips {
		checks = append(checks, check{st.TipsPayableAccount, glapi.AccountLiability, "tips payable"})
	}
	if u.reimbursements {
		checks = append(checks, check{st.ReimbursementAccount, glapi.AccountExpense, "reimbursements"})
	}
	if u.vacation {
		checks = append(checks, check{st.VacationPayableAccount, glapi.AccountLiability, "vacation pay payable"},
			check{st.VacationExpenseAccount, glapi.AccountExpense, "vacation pay expense"})
	}
	if u.deductions {
		checks = append(checks, check{st.DeductionsPayableAccount, glapi.AccountLiability, "deductions payable"})
	}
	if u.advances {
		checks = append(checks, check{st.AdvancesAccount, glapi.AccountAsset, "employee advances"})
	}
	for _, c := range checks {
		if c.code == "" {
			return fail("settings.account_required", "the %s account is required", c.label)
		}
		_, err := glapi.CheckAccount(ctx, tx, c.code, glapi.Requirement{
			Types: []glapi.AccountType{c.want}, Control: glapi.NoControl})
		var p *glapi.AccountProblem
		if errors.As(err, &p) {
			if p.Reason == "not_found" {
				return fail("settings.account_not_found", "%s account %s not found", c.label, c.code)
			}
			return fail("settings.bad_account", "%s account %s must be an active, postable, non-control %s account",
				c.label, c.code, c.want)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// ── helpers ─────────────────────────────────────────────────────────────────

func money(d decimal.Decimal) platform.Money {
	m, _ := platform.NewMoneyFromString(d.StringFixed(2))
	return m
}

func round2(d decimal.Decimal) decimal.Decimal { return d.Round(2) }

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isUUID(s string) bool { return uuidRE.MatchString(s) }
