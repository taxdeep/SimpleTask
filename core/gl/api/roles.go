package glapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"citus/core/platform"
)

// Role is a system account role: an account a module or the closes post to
// by purpose rather than by a fixed code (the Sage 50 "integration
// accounts"). The account playing each role is recorded per company in
// gl.account_roles; RoleCode falls back to the default code when a company
// has no row yet, so callers work before EnsureRoles has run.
type Role string

const (
	RoleARControl        Role = "ar_control"
	RoleAPControl        Role = "ap_control"
	RoleCurrentEarnings  Role = "current_earnings"
	RoleRetainedEarnings Role = "retained_earnings"
	RoleOpeningEquity    Role = "opening_equity"
	RoleFXGainLoss       Role = "fx_gain_loss"
	// RoleFXUnrealized takes the period-end revaluation of open foreign
	// balances, apart from RoleFXGainLoss (realized differences).
	RoleFXUnrealized Role = "fx_unrealized"
	RoleDefaultCash  Role = "default_cash"
	// RoleUndepositedFunds holds receipts until they are deposited to a bank
	// account in one batch (bank deposit), so a deposit slip of several
	// cheques is one line on the bank statement and in the books.
	RoleUndepositedFunds Role = "undeposited_funds"
	RoleSalesTax         Role = "sales_tax"
	RolePurchaseTax      Role = "purchase_tax"
)

// RoleSpec describes a role: the account it starts on, the account type it
// needs, and whether an admin may point it at another account.
type RoleSpec struct {
	Role        Role
	DefaultCode string
	// DefaultName is used when EnsureRoles creates the account.
	DefaultName string
	Type        AccountType
	// Create: EnsureRoles creates the default account when the chart lacks
	// it. Roles without Create are filled only when the account exists.
	Create bool
	// Editable: an admin may reassign the role. Control accounts and the
	// closing targets are fixed: moving them would split a subledger or the
	// earnings history across two accounts.
	Editable bool
}

// Roles lists every system role, in display order.
var Roles = []RoleSpec{
	{RoleARControl, "1200", "Accounts Receivable", AccountAsset, false, false},
	{RoleAPControl, "2100", "Accounts Payable", AccountLiability, false, false},
	{RoleCurrentEarnings, "3100", "Current Year Earnings", AccountEquity, false, false},
	{RoleRetainedEarnings, "3200", "Retained Earnings", AccountEquity, false, false},
	{RoleOpeningEquity, "3900", "Opening Balance Equity", AccountEquity, true, true},
	{RoleFXGainLoss, "7900", "Exchange Gain or Loss", AccountExpense, true, true},
	{RoleFXUnrealized, "7910", "Unrealized Exchange Gain or Loss", AccountExpense, true, true},
	{RoleDefaultCash, "1000", "Cash", AccountAsset, false, true},
	{RoleUndepositedFunds, "1050", "Undeposited Funds", AccountAsset, true, true},
	{RoleSalesTax, "2200", "GST/HST Collected", AccountLiability, false, true},
	{RolePurchaseTax, "1300", "GST/HST Input Tax Credit", AccountAsset, false, true},
}

// SpecOf returns the spec of a role.
func SpecOf(r Role) (RoleSpec, bool) {
	for _, s := range Roles {
		if s.Role == r {
			return s, true
		}
	}
	return RoleSpec{}, false
}

// RoleCode returns the code of the account playing a role for the
// transaction's company: the recorded account, else the role's default code.
func RoleCode(ctx context.Context, tx platform.Tx, r Role) (string, error) {
	var code string
	err := tx.QueryRowContext(ctx, `
		SELECT a.code FROM gl.account_roles ro
		JOIN gl.accounts a ON a.id = ro.account_id
		WHERE ro.company_id = $1 AND ro.role = $2`,
		string(tx.CompanyID()), string(r)).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		spec, ok := SpecOf(r)
		if !ok {
			return "", fmt.Errorf("gl: unknown account role %q", r)
		}
		return spec.DefaultCode, nil
	}
	if err != nil {
		return "", fmt.Errorf("gl: account role %s: %w", r, err)
	}
	return code, nil
}
