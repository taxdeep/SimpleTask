// Package currencyapi holds the exchange-rate engine contract. Currency, rate
// tables and conversion live in the ENGINE, not in the fx functional module
// (ADR D15), because posting depends on them: if fx were a disablable module,
// posting would break when the module is off.
package currencyapi

import (
	"context"

	"citus/core/platform"
)

// RateType selects which rate a lookup uses.
type RateType string

const (
	RateSpot    RateType = "spot"    // daily trading
	RateClosing RateType = "closing" // period-end revaluation
	RateAverage RateType = "average" // period average
)

// Rate is one recorded exchange rate. Only one direction is stored: how many
// base units per 1 unit of foreign currency (ADR 2.10). No reciprocal rates.
type Rate struct {
	Foreign      string
	Base         string
	Type         RateType
	EffectiveDate platform.Date
	Rate         platform.Money // NUMERIC(20,10)
	Source       string // "manual" or an external source name
}

// Rates is the exchange-rate engine interface. It is an engine interface, not
// an extension point, because posting depends on it (ADR D15).
type Rates interface {
	// Lookup returns the most recent rate with effective_date <= on. Returns
	// platform.ErrRateMissing when none exists, or when the newest rate is
	// older than the company's configured max age (default 7 days). Callers
	// must refuse to post on ErrRateMissing — never default to 1 (ADR 2.10).
	Lookup(ctx context.Context, tx platform.Tx, foreign string, typ RateType, on platform.Date) (Rate, error)

	// LookupOrFetch behaves like Lookup but, when an external rate source is
	// wired and may have a newer rate than the stored one (none stored, or a
	// working day in between), fetches from that source, records the returned
	// rates, and looks up again. This is the single "use a rate,
	// fetch it if missing" entry point a posting path should call (ADR D15).
	LookupOrFetch(ctx context.Context, tx platform.Tx, foreign string, typ RateType, on platform.Date) (Rate, error)

	// Record appends a new rate row. Rates are append-only: corrections
	// insert a row with a later recorded_at rather than editing the old row,
	// so any historical point can be reproduced (ADR 2.10).
	Record(ctx context.Context, tx platform.Tx, r Rate) error

	// ConvertToBase converts an amount in foreign currency to the company's
	// base currency using the previous day's closing rate (fetching it first if
	// missing), and returns the rounded base amount plus the rate used. When
	// foreign is the base currency itself, it returns the amount unchanged and
	// rate 1. This is the single helper a posting path should use to turn a
	// foreign-currency line into its base-currency amount (ADR 2.10).
	ConvertToBase(ctx context.Context, tx platform.Tx, foreign string, amount platform.Money, on platform.Date) (baseAmount platform.Money, rate platform.Money, err error)
}

// Convert converts an amount from foreign currency to base currency at the
// given rate, returning the rounded base amount. Rounding happens here, via
// platform/money, so the caller cannot forget it (ADR 2.3).
//
// The caller supplies minorPlaces (the base currency's decimal places).
func Convert(amount, rate platform.Money, minorPlaces int32) platform.Money {
	return amount.MulNoRound(rate.Decimal()).RoundToMinorUnits(minorPlaces)
}