// Package currency implements the FX engine half (ADR D15): rate lookup and
// conversion. Currency and the rate table live in the ENGINE, not in the fx
// functional module, because posting depends on them: if the fx module were
// disabled for a company, posting would still have to work.
package currency

import (
	"context"

	currencyapi "simpletask/accounting/internal/engine/currency/api"
	"simpletask/accounting/internal/engine/platform"
)

// Service implements currencyapi.Rates.
type Service struct {
	store Store
}

// NewService constructs the currency service.
func NewService(store Store) *Service { return &Service{store: store} }

// Store is the persistence boundary for the rate table and currency list.
type Store interface {
	// LookupLatestRate returns the most recent rate for (foreign, base, type)
	// on or before on. ErrRateMissing if none within the freshness window.
	LookupLatestRate(ctx context.Context, tx platform.Tx, foreign, base string, typ currencyapi.RateType, on platform.Date) (currencyapi.Rate, error)
	// RecordRate inserts a new rate row.
	RecordRate(ctx context.Context, tx platform.Tx, r currencyapi.Rate) error
	// MinorPlaces returns the number of decimal places for a currency.
	MinorPlaces(ctx context.Context, tx platform.Tx, code string) (int32, error)
	// BaseCurrency returns the company's base currency.
	BaseCurrency(ctx context.Context, tx platform.Tx) (string, error)
}

// Lookup implements currencyapi.Rates.Lookup. The base currency comes from the
// company configuration, never from the caller.
func (s *Service) Lookup(ctx context.Context, tx platform.Tx, foreign string, typ currencyapi.RateType, on platform.Date) (currencyapi.Rate, error) {
	base, err := s.store.BaseCurrency(ctx, tx)
	if err != nil {
		return currencyapi.Rate{}, err
	}
	return s.store.LookupLatestRate(ctx, tx, foreign, base, typ, on)
}

// Record implements currencyapi.Rates.Record.
func (s *Service) Record(ctx context.Context, tx platform.Tx, r currencyapi.Rate) error {
	return s.store.RecordRate(ctx, tx, r)
}

var _ currencyapi.Rates = (*Service)(nil)