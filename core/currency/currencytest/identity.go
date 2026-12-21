// Package currencytest holds currency doubles for tests.
package currencytest

import (
	"context"

	currencyapi "citus/core/currency/api"
	"citus/core/platform"
)

// Identity is a currency.Rates whose every rate is 1. It serves tests that
// post only in the base currency on a partial schema (no currency tables);
// a test that needs real rates wires currency.NewService instead.
type Identity struct{}

var _ currencyapi.Rates = Identity{}

// Lookup returns rate 1.
func (Identity) Lookup(context.Context, platform.Tx, string, currencyapi.RateType, platform.Date) (currencyapi.Rate, error) {
	return currencyapi.Rate{Rate: platform.NewMoneyFromInt(1)}, nil
}

// LookupOrFetch returns rate 1.
func (i Identity) LookupOrFetch(ctx context.Context, tx platform.Tx, f string, t currencyapi.RateType, on platform.Date) (currencyapi.Rate, error) {
	return i.Lookup(ctx, tx, f, t, on)
}

// Record discards the rate.
func (Identity) Record(context.Context, platform.Tx, currencyapi.Rate) error { return nil }

// ConvertToBase returns the amount unchanged at rate 1.
func (Identity) ConvertToBase(_ context.Context, _ platform.Tx, _ string, a platform.Money, _ platform.Date) (platform.Money, platform.Money, error) {
	return a, platform.NewMoneyFromInt(1), nil
}
