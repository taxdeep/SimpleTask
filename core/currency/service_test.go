package currency

import (
	"context"
	"errors"
	"testing"

	currencyapi "citus/core/currency/api"
	"citus/core/platform"
)

// fakeStore is an in-memory currency.Store for unit tests.
type fakeStore struct {
	base   string
	places int32
	rates  map[string]currencyapi.Rate // key foreign|type|date
}

func (f *fakeStore) LookupLatestRate(_ context.Context, _ platform.Tx, foreign, base string, typ currencyapi.RateType, on platform.Date) (currencyapi.Rate, error) {
	// The latest rate on or before on, like the real store.
	var best currencyapi.Rate
	found := false
	for _, r := range f.rates {
		if r.Foreign == foreign && r.Type == typ && r.EffectiveDate <= on && (!found || r.EffectiveDate > best.EffectiveDate) {
			best, found = r, true
		}
	}
	if !found {
		return currencyapi.Rate{}, platform.ErrRateMissing
	}
	return best, nil
}

func (f *fakeStore) RecordRate(_ context.Context, _ platform.Tx, r currencyapi.Rate) error {
	if f.rates == nil {
		f.rates = map[string]currencyapi.Rate{}
	}
	f.rates[r.Foreign+"|"+string(r.Type)+"|"+string(r.EffectiveDate)] = r
	return nil
}

func (f *fakeStore) RecordFetchedRate(ctx context.Context, tx platform.Tx, r currencyapi.Rate) (bool, error) {
	if old, ok := f.rates[r.Foreign+"|"+string(r.Type)+"|"+string(r.EffectiveDate)]; ok && (old.Source == "manual" || old.Rate.Equal(r.Rate)) {
		return false, nil
	}
	return true, f.RecordRate(ctx, tx, r)
}

func (f *fakeStore) MinorPlaces(_ context.Context, _ platform.Tx, code string) (int32, error) {
	return f.places, nil
}

func (f *fakeStore) BaseCurrency(_ context.Context, _ platform.Tx) (string, error) {
	return f.base, nil
}

func (f *fakeStore) KnownCurrencies(_ context.Context, _ platform.Tx) (map[string]bool, error) {
	return map[string]bool{"CAD": true, "USD": true, "EUR": true, "GBP": true, "JPY": true}, nil
}

func TestPreviousDay(t *testing.T) {
	got, ok := previousDay("2026-01-31")
	if !ok || got != "2026-01-30" {
		t.Fatalf("previousDay(2026-01-31) = %q,%v want 2026-01-30,true", got, ok)
	}
	// Across a month boundary.
	got, ok = previousDay("2026-03-01")
	if !ok || got != "2026-02-28" {
		t.Fatalf("previousDay(2026-03-01) = %q,%v want 2026-02-28,true", got, ok)
	}
	if _, ok := previousDay("bad"); ok {
		t.Fatalf("previousDay(bad) should fail")
	}
}

func TestConvertToBase_BaseCurrencyIsIdentity(t *testing.T) {
	store := &fakeStore{base: "CAD", places: 2}
	svc := NewService(store)
	amt, _ := platform.NewMoneyFromString("123.45")
	got, rate, err := svc.ConvertToBase(context.Background(), nil, "CAD", amt, "2026-01-31")
	if err != nil {
		t.Fatalf("ConvertToBase base: %v", err)
	}
	if !got.Equal(amt) {
		t.Fatalf("base amount = %s, want %s", got, amt)
	}
	if !rate.Equal(platform.NewMoneyFromInt(1)) {
		t.Fatalf("base rate = %s, want 1", rate)
	}
}

func TestConvertToBase_ForeignUsesPreviousDayClose(t *testing.T) {
	store := &fakeStore{base: "CAD", places: 2}
	// Seed a closing rate for the previous day (2026-01-30): 1 USD = 1.35 CAD.
	rate, _ := platform.NewMoneyFromString("1.35")
	store.rates = map[string]currencyapi.Rate{
		"USD|closing|2026-01-30": {Foreign: "USD", Base: "CAD", Type: currencyapi.RateClosing, EffectiveDate: "2026-01-30", Rate: rate, Source: "manual"},
	}
	svc := NewService(store)
	amt, _ := platform.NewMoneyFromString("100")
	got, usedRate, err := svc.ConvertToBase(context.Background(), nil, "USD", amt, "2026-01-31")
	if err != nil {
		t.Fatalf("ConvertToBase foreign: %v", err)
	}
	// 100 * 1.35 = 135.00
	want, _ := platform.NewMoneyFromString("135.00")
	if !got.Equal(want) {
		t.Fatalf("converted = %s, want %s", got, want)
	}
	if !usedRate.Equal(rate) {
		t.Fatalf("used rate = %s, want %s", usedRate, rate)
	}
}

func TestConvertToBase_MissingFetchesViaSource(t *testing.T) {
	store := &fakeStore{base: "CAD", places: 2}
	// No seeded rate; wire a source that returns USD = 1.40 CAD for the
	// previous day, and verify ConvertToBase fetches then converts.
	src := &stubSource{
		fetch: func(base string, on platform.Date) ([]currencyapi.Rate, error) {
			rate, _ := platform.NewMoneyFromString("1.40")
			return []currencyapi.Rate{{
				Foreign: "USD", Base: base, Type: currencyapi.RateClosing,
				EffectiveDate: on, Rate: rate, Source: "test",
			}}, nil
		},
	}
	svc := NewService(store, WithRateSource(src))
	amt, _ := platform.NewMoneyFromString("50")
	got, _, err := svc.ConvertToBase(context.Background(), nil, "USD", amt, "2026-01-31")
	if err != nil {
		t.Fatalf("ConvertToBase fetch: %v", err)
	}
	want, _ := platform.NewMoneyFromString("70.00")
	if !got.Equal(want) {
		t.Fatalf("converted = %s, want %s", got, want)
	}
}

// stubSource implements contracts.RateSource for tests.
type stubSource struct {
	fetch func(base string, on platform.Date) ([]currencyapi.Rate, error)
}

func (s *stubSource) Fetch(_ context.Context, base string, _ []string, _, to platform.Date) ([]currencyapi.Rate, error) {
	return s.fetch(base, to)
}

// TestConvertToBase_StaleRate (D12): a rate more than DefaultMaxRateAge days
// old is not used; the source is asked, and without a fresh rate the
// conversion fails rather than converting at an old rate.
func TestConvertToBase_StaleRate(t *testing.T) {
	rate, _ := platform.NewMoneyFromString("1.30")
	old := map[string]currencyapi.Rate{
		"USD|closing|2026-01-10": {Foreign: "USD", Base: "CAD", Type: currencyapi.RateClosing, EffectiveDate: "2026-01-10", Rate: rate, Source: "manual"},
	}
	amt, _ := platform.NewMoneyFromString("100")

	// Within the window (2026-01-17 is 7 days after): used.
	svc := NewService(&fakeStore{base: "CAD", places: 2, rates: old})
	if _, _, err := svc.ConvertToBase(context.Background(), nil, "USD", amt, "2026-01-18"); err != nil {
		t.Fatalf("7-day-old rate must be used: %v", err)
	}
	// Past the window, no source: missing.
	_, _, err := svc.ConvertToBase(context.Background(), nil, "USD", amt, "2026-01-19")
	if !errors.Is(err, platform.ErrRateMissing) {
		t.Fatalf("stale rate: want ErrRateMissing, got %v", err)
	}
	// Past the window with a source: the fresh rate is fetched and used.
	src := &stubSource{fetch: func(base string, on platform.Date) ([]currencyapi.Rate, error) {
		r, _ := platform.NewMoneyFromString("1.40")
		return []currencyapi.Rate{{Foreign: "USD", Base: base, Type: currencyapi.RateClosing, EffectiveDate: on, Rate: r, Source: "test"}}, nil
	}}
	svc = NewService(&fakeStore{base: "CAD", places: 2, rates: old}, WithRateSource(src))
	got, _, err := svc.ConvertToBase(context.Background(), nil, "USD", amt, "2026-01-31")
	if err != nil || got.String() != "140" {
		t.Fatalf("fetched rate: got %s %v", got, err)
	}
	// No limit: the old rate is used.
	svc = NewService(&fakeStore{base: "CAD", places: 2, rates: old}, WithMaxRateAge(0))
	if _, _, err := svc.ConvertToBase(context.Background(), nil, "USD", amt, "2026-03-01"); err != nil {
		t.Fatalf("no limit: %v", err)
	}
}

// TestLookupOrFetch_NewerRate: a stored rate is not used blindly while a newer
// one may have been published; a weekend does not trigger a fetch, and a
// failing source falls back to the stored rate.
func TestLookupOrFetch_NewerRate(t *testing.T) {
	m := func(s string) platform.Money { v, _ := platform.NewMoneyFromString(s); return v }
	stored := func() *fakeStore { // Friday 2026-01-09
		return &fakeStore{base: "CAD", places: 2, rates: map[string]currencyapi.Rate{
			"USD|closing|2026-01-09": {Foreign: "USD", Base: "CAD", Type: currencyapi.RateClosing, EffectiveDate: "2026-01-09", Rate: m("1.30"), Source: "boc"},
		}}
	}
	calls := 0
	var out []currencyapi.Rate
	var fail error
	src := &stubSource{fetch: func(string, platform.Date) ([]currencyapi.Rate, error) { calls++; return out, fail }}
	lookup := func(on platform.Date) string {
		t.Helper()
		r, err := NewService(stored(), WithRateSource(src)).LookupOrFetch(context.Background(), nil, "USD", currencyapi.RateClosing, on)
		if err != nil {
			t.Fatalf("%s: %v", on, err)
		}
		return r.Rate.String()
	}
	if got := lookup("2026-01-09") + lookup("2026-01-11"); got != "1.31.3" || calls != 0 {
		t.Fatalf("same day and Sunday: %s after %d fetches", got, calls)
	}
	out = []currencyapi.Rate{{Foreign: "USD", Base: "CAD", Type: currencyapi.RateClosing, EffectiveDate: "2026-01-12", Rate: m("1.40"), Source: "boc"}}
	if got := lookup("2026-01-13"); got != "1.4" || calls != 1 {
		t.Fatalf("Tuesday: %s after %d fetches", got, calls)
	}
	out = nil // a holiday: nothing newer
	if got := lookup("2026-01-12"); got != "1.3" {
		t.Fatalf("holiday: %s", got)
	}
	fail = errors.New("down")
	if got := lookup("2026-01-13"); got != "1.3" {
		t.Fatalf("source down: %s", got)
	}
	if _, err := NewService(stored(), WithRateSource(src)).LookupOrFetch(context.Background(), nil, "USD", currencyapi.RateClosing, "2026-02-13"); !errors.Is(err, fail) {
		t.Fatalf("source down and stale rate: %v", err)
	}
}
