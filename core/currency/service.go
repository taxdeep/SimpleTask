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
	maxAge     int // days; 0 = no limit
}

// DefaultMaxRateAge is how many days older than the day asked for a rate may
// be (COA audit D12). The ECB publishes on working days, so a long holiday
// weekend leaves a gap of four or five days; a week covers it, while a rate
// left over from weeks ago is not silently used to convert a document.
const DefaultMaxRateAge = 7

// NewService constructs the currency service. Optional options wire the
// external rate source (the fx module); without one, Lookup never fetches and
// simply returns platform.ErrRateMissing when no local rate exists.
func NewService(store Store, opts ...Option) *Service {
	s := &Service{store: store, maxAge: DefaultMaxRateAge}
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

// WithMaxRateAge sets how many days older than the requested date a rate may
// be; 0 removes the limit.
func WithMaxRateAge(days int) Option {
	return func(s *Service) { s.maxAge = days }
}

// Store is the persistence boundary for the rate table and currency list.
type Store interface {
	// LookupLatestRate returns the most recent rate for (foreign, base, type)
	// on or before on. ErrRateMissing if none within the freshness window.
	LookupLatestRate(ctx context.Context, tx platform.Tx, foreign, base string, typ currencyapi.RateType, on platform.Date) (currencyapi.Rate, error)
	// RecordRate inserts a new rate row.
	RecordRate(ctx context.Context, tx platform.Tx, r currencyapi.Rate) error
	// RecordFetchedRate inserts a rate from an external source, unless the
	// day's current rate is the same one or was entered by hand. It reports
	// whether a row was added.
	RecordFetchedRate(ctx context.Context, tx platform.Tx, r currencyapi.Rate) (bool, error)
	// MinorPlaces returns the number of decimal places for a currency.
	MinorPlaces(ctx context.Context, tx platform.Tx, code string) (int32, error)
	// BaseCurrency returns the company's base currency.
	BaseCurrency(ctx context.Context, tx platform.Tx) (string, error)
	// KnownCurrencies returns the codes of the currency list.
	KnownCurrencies(ctx context.Context, tx platform.Tx) (map[string]bool, error)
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

// fetchWindow is how many days before the requested day a fetch asks for: long
// enough to reach the last publication over any run of holidays.
const fetchWindow = 10

// LookupOrFetch returns the most recent rate for (foreign, typ) on or before
// on. It asks the rate source first when a newer rate may have been published
// than the one stored: when there is none, or when a working day lies between
// the stored rate and on. Everything the source returns for the currency is
// recorded. It is the single "use a rate, fetch it if missing" entry point a
// posting path should call (ADR D15).
//
// When the source has nothing newer (a holiday) or cannot be reached, the
// stored rate is used as long as it is at most maxAge days old (D12). Without
// such a rate the lookup fails, so callers refuse to post rather than default
// to 1.
func (s *Service) LookupOrFetch(ctx context.Context, tx platform.Tx, foreign string, typ currencyapi.RateType, on platform.Date) (currencyapi.Rate, error) {
	r, err := s.fresh(on)(s.Lookup(ctx, tx, foreign, typ, on))
	if err != nil && !errors.Is(err, platform.ErrRateMissing) {
		return currencyapi.Rate{}, err
	}
	if s.rateSource == nil || (err == nil && !workdayAfter(r.EffectiveDate, on)) {
		return r, err
	}
	base, berr := s.store.BaseCurrency(ctx, tx)
	if berr != nil {
		return currencyapi.Rate{}, berr
	}
	from, ok := addDays(on, -fetchWindow)
	if !ok {
		return currencyapi.Rate{}, fmt.Errorf("currency: invalid date %q", on)
	}
	rates, ferr := s.rateSource.Fetch(ctx, base, []string{foreign}, from, on)
	if ferr != nil {
		if err == nil {
			return r, nil // the stored rate is recent enough to use
		}
		// Without a rate the reason matters: report the fetch error.
		return currencyapi.Rate{}, ferr
	}
	if _, err := s.RecordFetched(ctx, tx, rates); err != nil {
		return currencyapi.Rate{}, err
	}
	return s.fresh(on)(s.Lookup(ctx, tx, foreign, typ, on))
}

// RecordFetched stores rates that came from an external source and returns how
// many were new. A rate already stored is not repeated, and a day with a rate
// entered by hand keeps it. A source may quote currencies the list does not
// hold; those cannot be recorded (currency.rates references the list) and are
// skipped.
func (s *Service) RecordFetched(ctx context.Context, tx platform.Tx, rates []currencyapi.Rate) (int, error) {
	if len(rates) == 0 {
		return 0, nil
	}
	known, err := s.store.KnownCurrencies(ctx, tx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, r := range rates {
		if !known[r.Foreign] || !known[r.Base] {
			continue
		}
		added, err := s.store.RecordFetchedRate(ctx, tx, r)
		if err != nil {
			return n, err
		}
		if added {
			n++
		}
	}
	return n, nil
}

// workdayAfter reports whether a Monday-to-Friday day lies after eff, up to
// and including on: a day on which a newer rate may have been published.
func workdayAfter(eff, on platform.Date) bool {
	d, e1 := time.Parse("2006-01-02", string(eff))
	end, e2 := time.Parse("2006-01-02", string(on))
	if e1 != nil || e2 != nil {
		return false
	}
	for d = d.AddDate(0, 0, 1); !d.After(end); d = d.AddDate(0, 0, 1) {
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			return true
		}
	}
	return false
}

// fresh refuses a rate older than maxAge days before on.
func (s *Service) fresh(on platform.Date) func(r currencyapi.Rate, err error) (currencyapi.Rate, error) {
	return func(r currencyapi.Rate, err error) (currencyapi.Rate, error) {
		if err != nil || s.maxAge <= 0 {
			return r, err
		}
		eff, e1 := time.Parse("2006-01-02", string(r.EffectiveDate))
		day, e2 := time.Parse("2006-01-02", string(on))
		if e1 != nil || e2 != nil {
			return r, nil
		}
		if day.Sub(eff) > time.Duration(s.maxAge)*24*time.Hour {
			return currencyapi.Rate{}, fmt.Errorf("%w: the latest %s rate is from %s, more than %d days before %s",
				platform.ErrRateMissing, r.Foreign, r.EffectiveDate, s.maxAge, on)
		}
		return r, nil
	}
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
func previousDay(d platform.Date) (platform.Date, bool) { return addDays(d, -1) }

// addDays returns d moved by n calendar days, or ok=false if d is malformed.
func addDays(d platform.Date, n int) (platform.Date, bool) {
	t, err := time.Parse("2006-01-02", string(d))
	if err != nil {
		return "", false
	}
	return platform.Date(t.AddDate(0, 0, n).Format("2006-01-02")), true
}

var _ currencyapi.Rates = (*Service)(nil)
