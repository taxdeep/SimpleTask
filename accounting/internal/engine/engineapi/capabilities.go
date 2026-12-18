// Package engineapi defines the capability and module-contract interfaces that
// functional modules depend on. It is a leaf package (imports platform and the
// engine's api/contracts packages only), so modules may import it without
// creating an import cycle: the engine never imports a functional module, and
// cmd/server wires everything at startup.
package engineapi

import (
	"context"

	currencyapi "simpletask/accounting/internal/engine/currency/api"
	"simpletask/accounting/internal/engine/contracts"
	glapi "simpletask/accounting/internal/engine/gl/api"
	"simpletask/accounting/internal/engine/platform"
)

// Engine is the aggregate capability surface handed to functional modules.
// Modules never hold a *engine.Engine; they hold this interface, so the
// dependency direction is strictly module -> engine (ADR 4.0).
//
// It embeds platform.Engine (InTx + Outbox) so any consumer that only needs
// transactions works with either.
type Engine interface {
	platform.Engine
	// GL is the general ledger poster, accounts and periods (ADR 4.3).
	GL() GLAccess
	// Currency is the exchange-rate engine interface (ADR D15).
	Currency() CurrencyAccess
	// Tax returns the tax calculator extension point, or
	// platform.ErrCapabilityUnavailable if the tax module is not installed or
	// disabled for the company.
	Tax() (contracts.TaxCalculator, error)
	// RateSource returns the rate-source extension point, or
	// platform.ErrCapabilityUnavailable.
	RateSource() (contracts.RateSource, error)
}

// GLAccess groups the gl engine interfaces a functional module needs.
type GLAccess interface {
	Poster() glapi.Poster
	Accounts() glapi.Accounts
	Periods() glapi.Periods
	// Reports is the read-only report query surface (trial balance etc.).
	Reports() glapi.ReportQuery
}

// CurrencyAccess groups the currency engine interfaces.
type CurrencyAccess interface {
	Rates() currencyapi.Rates
}

// Context is an alias for context.Context.
type Context = context.Context