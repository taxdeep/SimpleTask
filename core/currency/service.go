// Package currency implements the FX engine half (ADR D15): rate lookup and
// conversion. Currency and the rate table live in the ENGINE, not in the fx
// functional module, because posting depends on them: if the fx module were
// disabled for a company, posting would still have to work.
package currency

import (
	"context"
	"errors"
	"fmt"
	"time"

	"citus/core/contracts"
	currencyapi "citus/core/currency/api"
	"citus/core/platform"
)

// Service implements currencyapi.Rates.
type Service struct {
	store      Store
	rateSource contracts.RateSource
}

// NewService constructs the currency service. Optional options wire the
// external rate source (the fx module); without one, Lookup never fetches and
// simply returns platform.ErrRateMissing when no local rate exists.
func NewService(store Store, opts ...Option) *Service {
	s := &Service{store: store}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Option configures the currency service.
type Option func(*Service)

// WithRateSource injects an external rate source used by LookupOrFetch to
// backfill rates that are missing locally. It is the same contracts.RateSource
// the fx module implements and registers via engine.WithRateSource.
func WithRateSource(rs contracts.RateSource) Option {
	return func(s *Service) { s.rateSource = rs }
}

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

// LookupOrFetch returns the most recent rate for (foreign, typ) on or before
// on. If no local rate exists and a rate source is wired, it fetches from the
// source for the company's base currency on the same date, records every
// returned rate, then looks up again. It is the single "use a rate, fetch it
// if missing" entry point a posting path should call (ADR D15).
//
// A fetch that returns no data for the date leaves the original
// platform.ErrRateMissing intact, so callers still refuse to post rather than
// default to 1.
func (s *Service) LookupOrFetch(ctx context.Context, tx platform.Tx, foreign string, typ currencyapi.RateType, on platform.Date) (currencyapi.Rate, error) {
	r, err := s.Lookup(ctx, tx, foreign, typ, on)
	if err == nil {
		return r, nil
	}
	if !errors.Is(err, platform.ErrRateMissing) || s.rateSource == nil {
		return currencyapi.Rate{}, err
	}
	base, berr := s.store.BaseCurrency(ctx, tx)
	if berr != nil {
		return currencyapi.Rate{}, berr
	}
	rates, ferr := s.rateSource.Fetch(ctx, base, on)
	if ferr != nil {
		// A fetch failure must not mask the original "missing" signal: the
		// caller still has no rate. Report the fetch error so it is visible.
		return currencyapi.Rate{}, ferr
	}
	for _, rr := range rates {
		if err := s.store.RecordRate(ctx, tx, rr); err != nil {
			return currencyapi.Rate{}, err
		}
	}
	return s.Lookup(ctx, tx, foreign, typ, on)
}

// ConvertToBase implements currencyapi.Rates.ConvertToBase. The previous
// day's closing rate is used: a bill dated 2026-01-31 posts at the 2026-01-30
// close, because that is the last rate known when the day's books are cut.
func (s *Service) ConvertToBase(ctx context.Context, tx platform.Tx, foreign string, amount platform.Money, on platform.Date) (platform.Money, platform.Money, error) {
	base, err := s.store.BaseCurrency(ctx, tx)
	if err != nil {
		return platform.ZeroMoney(), platform.ZeroMoney(), err
	}
	if foreign == "" || foreign == base {
		return amount, platform.NewMoneyFromInt(1), nil
	}
	prev, ok := previousDay(on)
	if !ok {
		return platform.ZeroMoney(), platform.ZeroMoney(), fmt.Errorf("currency: invalid date %q", on)
	}
	r, err := s.LookupOrFetch(ctx, tx, foreign, currencyapi.RateClosing, prev)
	if err != nil {
		return platform.ZeroMoney(), platform.ZeroMoney(), err
	}
	places, err := s.store.MinorPlaces(ctx, tx, base)
	if err != nil {
		return platform.ZeroMoney(), platform.ZeroMoney(), err
	}
	return currencyapi.Convert(amount, r.Rate, places), r.Rate, nil
}

// previousDay returns the calendar day before d.
func previousDay(d platform.Date) (platform.Date, bool) {
	t, err := time.Parse("2006-01-02", string(d))
	if err != nil {
		return "", false
	}
	return platform.Date(t.AddDate(0, 0, -1).Format("2006-01-02")), true
}

var _ currencyapi.Rates = (*Service)(nil)