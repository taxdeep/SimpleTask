// Package contracts defines the extension points: interfaces declared by the
// engine and implemented by functional modules (ADR 4.0, 4.3).
//
// Rules:
//   - A functional module that needs another module's capability depends on the
//     interface here, not on that module.
//   - The providing module registers its implementation via Registrar.Provide.
//   - The using module declares its dependency via Registrar.Require. The
//     engine refuses to start if a required point has no (or more than one)
//     provider.
//   - Use sides call eng.Tax() etc., which returns ErrCapabilityUnavailable if
//     the module is not installed or is disabled for the company. They do not
//     nil-check.
package contracts

import (
	"context"

	currencyapi "citus/core/currency/api"
	"citus/core/platform"
)

// TaxRequest describes a taxable amount to be computed. It is deliberately
// minimal so that the first (GST/HST) implementation can be added without a
// redesign; more fields can be added without breaking callers because it is a
// struct passed by value.
type TaxRequest struct {
	Amount    platform.Money
	TaxCodeID string // tax code chosen on the document
	Date      platform.Date
	// Inclusive says Amount already includes the tax (a bank movement, a
	// receipt total): the calculator splits it into the net (TaxResult.Net)
	// and the tax components, which then add up to Amount exactly.
	Inclusive bool
}

// TaxError is a tax request the calculator refuses for a reason the user can
// act on (unknown, inactive or not-yet-effective code); Code is the API code.
type TaxError struct{ Code, Msg string }

func (e *TaxError) Error() string { return e.Msg }

// TaxResult is the computed tax lines. A tax module returns one or more
// component tax amounts (e.g. GST 5%, PST, combined HST).
type TaxResult struct {
	// Lines are the tax components, each with its own code and amount. A
	// group code (e.g. GST + PST in BC) yields one line per component.
	Lines []TaxLine
	// Net is the pre-tax amount: the request amount, or for an inclusive
	// request the amount less the tax.
	Net platform.Money
}

// TaxLine is one tax component.
//
// The recoverability split is the heart of a Canadian consumption-tax model:
// the same invoice can carry a recoverable GST (claimable as an input tax
// credit) and a non-recoverable PST (which becomes part of cost). AR/AP must
// post the two halves to different accounts, so the calculator returns them
// separately rather than as a single amount.
type TaxLine struct {
	Code   string
	Amount platform.Money

	// TaxType is the regime: GST, HST, PST, RST, QST.
	TaxType string
	// Jurisdiction is the administering authority: CRA, BC, SK, MB, QC, QC.
	Jurisdiction string
	// Mechanism is how the input amount is recovered:
	// ITC (GST/HST), ITR (Quebec QST), REBATE (public service bodies) or NONE.
	Mechanism string
	// RecoverablePct is the fraction of Amount claimable (0..1), after
	// business-use and category caps (e.g. meals capped at 50%).
	RecoverablePct platform.Money
	// RecoverableAmount = Amount * RecoverablePct, posted to the input tax
	// credit receivable account.
	RecoverableAmount platform.Money
	// NonRecoverableAmount = Amount - RecoverableAmount, posted to the expense
	// or asset account (tax included cost).
	NonRecoverableAmount platform.Money
	// SalesAccount receives this tax when charged on a sale (the authority's
	// payable: GST/HST collected, PST payable BC, QST payable…).
	SalesAccount string
	// PurchaseAccount receives the recoverable part when paid on a purchase
	// (GST/HST ITC, QST ITR). Empty for a tax with nothing to recover.
	PurchaseAccount string
}

// TaxCalculator is implemented by the tax module and used by ar/ap (ADR D8:
// first implementation is Canadian GST/HST).
type TaxCalculator interface {
	Calculate(ctx context.Context, tx platform.Tx, req TaxRequest) (TaxResult, error)
}

// RateSource is implemented by the fx module and used by the currency engine
// to fetch daily rates from an external source (ADR D15).
type RateSource interface {
	// Fetch returns every rate published for the foreign currencies on the
	// days from..to (inclusive). Days without a publication (weekends,
	// holidays) and currencies the source does not quote are simply absent.
	Fetch(ctx context.Context, base string, foreign []string, from, to platform.Date) ([]currencyapi.Rate, error)
}
