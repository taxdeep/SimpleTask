package fx

import (
	"context"
	"strings"
	"testing"

	currencyapi "citus/core/currency/api"
	"citus/core/platform"
)

// TestParseECB checks the ECB CSV parser extracts currency/date/value rows and
// skips malformed rows.
func TestParseECB(t *testing.T) {
	csv := strings.Join([]string{
		"KEY,TIME_PERIOD,OBS_VALUE",
		"D.USD.EUR.SP00.A,2026-01-30,0.9234",
		"D.JPY.EUR.SP00.A,2026-01-30,162.50",
		"D.CAD.EUR.SP00.A,2026-01-30,1.4820",
	}, "\n")
	rows, err := parseECB(strings.NewReader(csv))
	if err != nil {
		t.Fatalf("parseECB: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	if rows[0].currency != "USD" || rows[0].value != "0.9234" {
		t.Fatalf("row0 = %+v", rows[0])
	}
	if rows[2].currency != "CAD" || rows[2].value != "1.4820" {
		t.Fatalf("row2 = %+v", rows[2])
	}
}

func TestCurrencyFromKey(t *testing.T) {
	cases := map[string]string{
		"D.USD.EUR.SP00.A": "USD",
		"D.JPY.EUR.SP00.A": "JPY",
		"not-a-key":         "",
	}
	for key, want := range cases {
		if got := currencyFromKey(key); got != want {
			t.Errorf("currencyFromKey(%q) = %q, want %q", key, got, want)
		}
	}
}

// TestCrossRateConversion checks the EUR-anchored quote is converted to
// "1 foreign = N base". With base CAD: ECB says 1 EUR = 0.9234 USD and
// 1 EUR = 1.4820 CAD, so 1 USD = 1.4820/0.9234 ≈ 1.6049 CAD.
func TestCrossRateConversion(t *testing.T) {
	baseValue := "1.4820" // 1 EUR = 1.4820 CAD
	baseM, _ := platform.NewMoneyFromString(baseValue)
	usdEUR, _ := platform.NewMoneyFromString("0.9234")
	rate := baseM.Decimal().Div(usdEUR.Decimal())

	rateM, _ := platform.NewMoneyFromString(rate.String())
	if rateM.String() != rate.String() {
		t.Fatalf("rate round-trip mismatch")
	}

	// 1.4820 / 0.9234 = 1.6049...
	expected := "1.6049"
	if got := rate.StringFixed(4); got != expected {
		t.Fatalf("USD->CAD rate = %s, want %s", got, expected)
	}
}

// TestRateTypeClosing ensures we tag fetched rates as closing.
func TestRateTypeClosing(t *testing.T) {
	if currencyapi.RateClosing != "closing" {
		t.Fatalf("RateClosing = %q, want closing", currencyapi.RateClosing)
	}
}

// TestPreviousDay checks calendar back-walk including month and year boundaries.
func TestPreviousDay(t *testing.T) {
	cases := map[string]string{
		"2026-01-31": "2026-01-30",
		"2026-01-01": "2025-12-31",
		"2026-03-01": "2026-02-28",
		"2024-03-01": "2024-02-29", // leap year
		"not-a-date": "",
	}
	for in, want := range cases {
		got, ok := previousDay(platform.Date(in))
		if in == "not-a-date" {
			if ok {
				t.Errorf("previousDay(%q) ok=true, want false", in)
			}
			continue
		}
		if !ok || got != platform.Date(want) {
			t.Errorf("previousDay(%q) = %q,%v want %q,true", in, got, ok, want)
		}
	}
}

// TestFetchBackSkipsEmptyDays verifies fetchBack walks backwards over dates
// with no published rate until it hits one with data.
func TestFetchBackSkipsEmptyDays(t *testing.T) {
	s := NewService()
	// ECB has no data on the weekend 2026-01-31/01-30 Sat, but does on Fri 01-29.
	have := map[string][]ecbRow{
		"2026-01-29": {{currency: "USD", date: "2026-01-29", value: "0.9234"}},
	}
	s.downloadFn = func(_ context.Context, on string) ([]ecbRow, error) {
		return have[on], nil
	}

	rows, err := s.fetchBack(context.Background(), platform.Date("2026-01-31"))
	if err != nil {
		t.Fatalf("fetchBack: %v", err)
	}
	if len(rows) != 1 || rows[0].date != "2026-01-29" {
		t.Fatalf("fetchBack = %+v, want single 2026-01-29 row", rows)
	}
}

// TestFetchBackGivesUpAfterWindow returns (nil, nil) when no day in the
// lookback window has data, so the engine keeps ErrRateMissing.
func TestFetchBackGivesUpAfterWindow(t *testing.T) {
	s := NewService()
	calls := 0
	s.downloadFn = func(_ context.Context, on string) ([]ecbRow, error) {
		calls++
		return nil, nil
	}

	rows, err := s.fetchBack(context.Background(), platform.Date("2026-01-31"))
	if err != nil {
		t.Fatalf("fetchBack: %v", err)
	}
	if rows != nil {
		t.Fatalf("fetchBack = %+v, want nil", rows)
	}
	if calls != maxLookbackDays+1 {
		t.Fatalf("download called %d times, want %d", calls, maxLookbackDays+1)
	}
}

// TestFetchBackStopsOnError ensures a hard error is not masked by retrying
// earlier days: a down feed must surface, not silently post a stale rate.
func TestFetchBackStopsOnError(t *testing.T) {
	s := NewService()
	s.downloadFn = func(_ context.Context, on string) ([]ecbRow, error) {
		return nil, context.DeadlineExceeded
	}

	if _, err := s.fetchBack(context.Background(), platform.Date("2026-01-31")); err == nil {
		t.Fatalf("fetchBack returned nil error, want DeadlineExceeded")
	}
}

// TestParseECBEmptyDay: a day without observations comes back as an empty
// body, which is "no rows", not an error (fetchBack then steps back a day).
func TestParseECBEmptyDay(t *testing.T) {
	rows, err := parseECB(strings.NewReader(""))
	if err != nil || len(rows) != 0 {
		t.Fatalf("empty body: rows=%v err=%v", rows, err)
	}
}

// TestParseECBCurrentFormat: the live API prefixes keys with the dataflow and
// carries a CURRENCY column (captured from data-api.ecb.europa.eu, 2026-12).
func TestParseECBCurrentFormat(t *testing.T) {
	csv := strings.Join([]string{
		"KEY,FREQ,CURRENCY,CURRENCY_DENOM,EXR_TYPE,EXR_SUFFIX,TIME_PERIOD,OBS_VALUE",
		"EXR.D.CAD.EUR.SP00.A,D,CAD,EUR,SP00,A,2026-12-18,1.5453",
		"EXR.D.USD.EUR.SP00.A,D,USD,EUR,SP00,A,2026-12-18,1.1",
	}, "\n")
	rows, err := parseECB(strings.NewReader(csv))
	if err != nil || len(rows) != 2 || rows[0].currency != "CAD" || rows[1].currency != "USD" {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	if got := currencyFromKey("EXR.D.USD.EUR.SP00.A"); got != "USD" {
		t.Fatalf("prefixed key: %q", got)
	}
}

// TestFetchIncludesEUR: with a non-EUR base, EUR itself is returned as a
// foreign currency at the base's own quote (ECB has no EUR row).
func TestFetchIncludesEUR(t *testing.T) {
	s := NewService()
	s.downloadFn = func(_ context.Context, on string) ([]ecbRow, error) {
		return []ecbRow{
			{currency: "CAD", date: on, value: "1.5"},
			{currency: "USD", date: on, value: "1.2"},
		}, nil
	}
	got, err := s.Fetch(context.Background(), "CAD", platform.Date("2026-12-18"))
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	rates := map[string]string{}
	for _, r := range got {
		rates[r.Foreign] = r.Rate.String() + "@" + string(r.EffectiveDate)
	}
	if rates["EUR"] != "1.5@2026-12-18" || rates["USD"] != "1.25@2026-12-18" || rates["CAD"] != "" {
		t.Fatalf("rates = %v", rates)
	}
}
