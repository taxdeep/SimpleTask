package glapi

import (
	"context"
	"strings"

	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

// AccountCurrency normalises the currency of an account being created or
// changed (empty means the base currency) and checks it against the company's
// base and enabled currencies with gl_domain.CheckAccountCurrency. Every path
// that creates a user-chosen account (the chart, the bank module) calls it.
func AccountCurrency(ctx context.Context, tx platform.Tx, accountType, currency string) (string, error) {
	base, allowed, err := companyCurrencies(ctx, tx)
	if err != nil {
		return "", err
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		return base, nil
	}
	return currency, gl_domain.CheckAccountCurrency(accountType, currency, base, allowed)
}

// DocumentCurrency normalises the currency of a document, receipt or payment
// (empty means the base currency) and checks the company transacts in it: the
// base currency or one enabled under Company › Currencies.
func DocumentCurrency(ctx context.Context, tx platform.Tx, currency string) (string, error) {
	base, allowed, err := companyCurrencies(ctx, tx)
	if err != nil {
		return "", err
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" || currency == base {
		return base, nil
	}
	for _, a := range allowed {
		if a == currency {
			return currency, nil
		}
	}
	return "", gl_domain.Refuse("gl.currency_not_enabled",
		"gl: %s is not enabled for this company; add it under Company › Currencies first", currency)
}
