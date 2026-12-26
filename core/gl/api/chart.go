// Chart of accounts accessor and management surface.
package glapi

import (
	"context"

	"citus/core/platform"
)

// ChartAccount is one node of the chart of accounts as exposed over HTTP,
// with its balance. Field names are the JSON tags (lower snake), consistent
// with the rest of the API.
type ChartAccount struct {
	ID            string      `json:"id"`
	Code          string      `json:"code"`
	Name          string      `json:"name"`
	Type          AccountType `json:"type"`
	Currency      string      `json:"currency"`
	IsPostable    bool        `json:"is_postable"`
	ControlModule string      `json:"control_module"`
	IsActive      bool        `json:"is_active"`
	// ReportGroup places the account in the statements; ParentCode makes it
	// a sub-account ("" for none).
	ReportGroup ReportGroup `json:"report_group"`
	ParentCode  string      `json:"parent_code"`
	// Totals in base currency on the reports' basis: cumulative for a
	// balance-sheet account, current fiscal year to date (closing entries
	// excluded) for an income or expense account. Balance = Debit - Credit.
	Debit   platform.Money `json:"debit"`
	Credit  platform.Money `json:"credit"`
	Balance platform.Money `json:"balance"`
	// Roles are the system roles the account plays (see roles.go).
	Roles []string `json:"roles,omitempty"`
	// Version changes with every edit; send it back with one (ChartInput).
	Version int64 `json:"version"`
}

// RoleAssignment is a system role and the account playing it.
type RoleAssignment struct {
	Role     Role        `json:"role"`
	Type     AccountType `json:"type"`
	Editable bool        `json:"editable"`
	Code     string      `json:"code"`
	// Name is empty when no account has the code yet.
	Name string `json:"name"`
}

// ChartInput is the wire form for creating / updating an account.
type ChartInput struct {
	Code       string      `json:"code"`
	Name       string      `json:"name"`
	Type       AccountType `json:"type"`
	Currency   string      `json:"currency"`
	IsPostable bool        `json:"is_postable"`
	// ReportGroup: "" keeps the current group (inferred for a new account).
	// A sub-account always takes its parent's group.
	ReportGroup ReportGroup `json:"report_group"`
	// ParentCode: "" for a top-level account.
	ParentCode string `json:"parent_code"`
	// Version is the one the edit started from; the edit is refused when
	// somebody else saved since. 0 does not check.
	Version int64 `json:"version"`
}

// Chart is the read/write chart-of-accounts surface. Only the gl store
// implements it; HTTP handlers depend on this interface (ADR D4).
type Chart interface {
	// List returns every account for the transaction's company, ordered by
	// code, with the current fiscal year's balances.
	List(ctx context.Context, tx platform.Tx) ([]ChartAccount, error)
	// Create adds a new account.
	Create(ctx context.Context, tx platform.Tx, in ChartInput) (ChartAccount, error)
	// Update edits name / type / currency / postable for an existing account.
	Update(ctx context.Context, tx platform.Tx, code string, in ChartInput) (ChartAccount, error)
	// Deactivate soft-deletes an account (is_active = FALSE).
	Deactivate(ctx context.Context, tx platform.Tx, code string) error
	// Reactivate makes an inactive account usable again.
	Reactivate(ctx context.Context, tx platform.Tx, code string) error
	// Roles lists the system account roles and their accounts.
	Roles(ctx context.Context, tx platform.Tx) ([]RoleAssignment, error)
	// SetRole points an editable system role at another account.
	SetRole(ctx context.Context, tx platform.Tx, role Role, code string) error
}
