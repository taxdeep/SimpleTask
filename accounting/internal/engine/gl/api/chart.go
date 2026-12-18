// Chart of accounts accessor and management surface.
package glapi

import (
	"context"

	"simpletask/accounting/internal/engine/platform"
)

// ChartAccount is one node of the chart of accounts as exposed over HTTP,
// with the current fiscal year's net balance. Field names are the JSON tags
// (lower snake), consistent with the rest of the API.
type ChartAccount struct {
	ID            string      `json:"id"`
	Code          string      `json:"code"`
	Name          string      `json:"name"`
	Type          AccountType `json:"type"`
	Currency      string      `json:"currency"`
	IsPostable    bool        `json:"is_postable"`
	ControlModule string      `json:"control_module"`
	IsActive      bool        `json:"is_active"`
	// Current fiscal year totals in base currency.
	Debit  platform.Money `json:"debit"`
	Credit platform.Money `json:"credit"`
}

// ChartInput is the wire form for creating / updating an account.
type ChartInput struct {
	Code       string      `json:"code"`
	Name       string      `json:"name"`
	Type       AccountType `json:"type"`
	Currency   string      `json:"currency"`
	IsPostable bool        `json:"is_postable"`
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
}
