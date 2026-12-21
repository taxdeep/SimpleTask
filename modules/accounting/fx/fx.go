// Package fx is the foreign-exchange module: it implements the engine's
// contracts.RateSource extension point (ADR D15) by fetching daily reference
// rates from the European Central Bank and handing them back to the currency
// engine, which records them in currency.rates (append-only) and serves them
// through Currency().Rates().Lookup.
//
// The module itself never writes currency.rates: it only fetches and converts.
// Recording is the currency engine's job (currency.Service.LookupOrFetch), so
// the rate table stays engine-owned and a disabled fx module merely means no
// automatic backfill — posting still fails loudly on a missing rate rather than
// defaulting to 1.
package fx

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"citus/core/contracts"
	currencyapi "citus/core/currency/api"
	"citus/core/engineapi"
	"citus/core/platform"
	fxmig "citus/modules/accounting/fx/migrations"
)

// ModuleName is the schema name, route prefix and permission-point prefix.
const ModuleName = "fx"

// ecbEndpoint is the ECB Data Portal exchange-rate endpoint. D..EUR.SP00.A =
// daily, any currency against EUR, spot reference rate. The 'A' suffix is the
// reference (closing) rate ECB publishes once each working day.
const ecbEndpoint = "https://data-api.ecb.europa.eu/service/data/EXR/D..EUR.SP00.A"

// Module returns the fx functional module.
func Module() engineapi.Module { return fxModule{} }

type fxModule struct{}

func (fxModule) Name() string { return ModuleName }

func (fxModule) Migrations() fs.FS { return fxmig.FS }

func (fxModule) Permissions() []platform.Permission {
	return []platform.Permission{
		{Key: "fx.read", Description: "Read fetched exchange rates and fetch history"},
		{Key: "fx.fetch", Description: "Manually fetch exchange rates from an external source"},
	}
}

func (fxModule) Register(reg engineapi.Registrar) error {
	// The fx Service is also the engine's contracts.RateSource. It is injected
	// via engine.WithRateSource at startup (cmd/citus), not here, because the
	// rate source needs the HTTP client and is constructed in main.
	_ = reg
	return nil
}

// Service implements contracts.RateSource: it fetches ECB daily reference
// rates for a base currency on a given date and returns them as currencyapi
// Rate values (one direction: 1 foreign unit = N base units).
type Service struct {
	client *http.Client

	// downloadFn is the downloader used by fetchBack. It defaults to download;
	// tests swap it for a stub to exercise the lookback logic without a network.
	downloadFn func(ctx context.Context, on string) ([]ecbRow, error)
}

// NewService constructs the fx service with a bounded HTTP client.
func NewService() *Service {
	return &Service{client: &http.Client{Timeout: 15 * time.Second}}
}

var _ contracts.RateSource = (*Service)(nil)

// ecbRow is one row of the ECB CSV: KEY = "D.USD.EUR.SP00.A", TIME_PERIOD =
// "2026-01-30", OBS_VALUE = "0.9234" meaning 1 EUR = 0.9234 USD.
type ecbRow struct {
	currency string // the foreign currency code (second dimension)
	date     string
	value    string // 1 EUR = value foreign units
}

// maxLookbackDays bounds how far Fetch walks backwards from the requested date
// looking for the most recent working day with published rates. A posting is
// for a single business day; looking back more than a couple of weeks means
// something is wrong (e.g. the base currency is not covered or the feed is
// stale) and we should fail rather than silently post at a stale rate.
const maxLookbackDays = 10

// Fetch implements contracts.RateSource. It downloads ECB's daily reference
// rates for the given date, converting each "1 EUR = N foreign" quote into
// "1 foreign = N base" using the EUR/base cross, and returns one Rate per
// foreign currency.
//
// The requested date is a *posting* date; the rate that applies is the last
// published closing rate, so if ECB has no data for that date (weekend or
// holiday) Fetch walks backwards one calendar day at a time until it finds a
// date with data, up to maxLookbackDays. Each returned Rate carries its own
// EffectiveDate (the date it was actually published), so the currency engine
// records it truthfully and a later Lookup(on) matches it via
// effective_date <= on.
//
// It returns (nil, nil) only when no working day within the lookback window
// has data, so the currency engine keeps its ErrRateMissing and the posting
// refuses rather than inventing a rate.
func (s *Service) Fetch(ctx context.Context, base string, on platform.Date) ([]currencyapi.Rate, error) {
	rows, err := s.fetchBack(ctx, on)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	// We need the EUR/base cross to convert. ECB always quotes EUR itself (1.0),
	// but the CSV may or may not include a EUR row; treat EUR as exactly 1.
	eurBase, eurDate := "", ""
	for _, r := range rows {
		if r.currency == base {
			eurBase, eurDate = r.value, r.date
			break
		}
	}
	baseIsEUR := base == "EUR"
	var baseValue string
	if baseIsEUR {
		baseValue = "1"
	} else if eurBase != "" {
		baseValue = eurBase
	} else {
		// Base not quoted against EUR and not EUR itself: we cannot convert.
		return nil, fmt.Errorf("fx: base currency %s not quoted by ECB on %s", base, on)
	}

	baseM, ok := platform.NewMoneyFromString(baseValue)
	if !ok {
		return nil, fmt.Errorf("fx: bad base rate %q", baseValue)
	}

	out := make([]currencyapi.Rate, 0, len(rows)+1)
	if !baseIsEUR {
		// EUR itself as a foreign currency: 1 EUR = the base's own quote.
		out = append(out, currencyapi.Rate{
			Foreign: "EUR", Base: base, Type: currencyapi.RateClosing,
			EffectiveDate: platform.Date(eurDate), Rate: baseM, Source: "ecb",
		})
	}
	for _, r := range rows {
		if r.currency == base || r.currency == "EUR" {
			continue // no need to store the base-against-itself or EUR row
		}
		foreignEUR, ok := platform.NewMoneyFromString(r.value)
		if !ok || foreignEUR.IsZero() {
			continue // skip malformed or zero quotes
		}
		// rate(foreign -> base) = (1 EUR in base) / (1 EUR in foreign).
		// Both are decimal.Decimal; the result keeps full precision (the
		// currency engine stores NUMERIC(20,10)).
		rate := baseM.Decimal().Div(foreignEUR.Decimal())
		rateM, ok := platform.NewMoneyFromString(rate.String())
		if !ok {
			continue
		}
		out = append(out, currencyapi.Rate{
			Foreign:       r.currency,
			Base:          base,
			Type:          currencyapi.RateClosing,
			EffectiveDate: platform.Date(r.date),
			Rate:          rateM,
			Source:        "ecb",
		})
	}
	return out, nil
}

// fetchBack downloads ECB data for on; if that date has no published rates
// (weekend/holiday) it steps backwards one day at a time up to maxLookbackDays
// and returns the first non-empty day's rows. It returns (nil, nil) when no day
// in the window has data. A hard error (network/HTTP/parse) is returned as-is:
// we do not silently retry earlier days on failure, because a feed that is
// down is a different problem from a date that simply has no observation.
func (s *Service) fetchBack(ctx context.Context, on platform.Date) ([]ecbRow, error) {
	cur := on
	for i := 0; i <= maxLookbackDays; i++ {
		rows, err := s.downloader()(ctx, string(cur))
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			return rows, nil
		}
		prev, ok := previousDay(cur)
		if !ok {
			return nil, nil
		}
		cur = prev
	}
	return nil, nil
}

// downloader returns the active download function (the injected stub, or the
// real download method).
func (s *Service) downloader() func(ctx context.Context, on string) ([]ecbRow, error) {
	if s.downloadFn != nil {
		return s.downloadFn
	}
	return s.download
}

// previousDay returns the calendar day before d, or ok=false if d is malformed.
func previousDay(d platform.Date) (platform.Date, bool) {
	t, err := time.Parse("2006-01-02", string(d))
	if err != nil {
		return "", false
	}
	return platform.Date(t.AddDate(0, 0, -1).Format("2006-01-02")), true
}

// download fetches and parses the ECB CSV for a single date. It requests
// startPeriod=endPeriod=on so only that day's observations come back.
func (s *Service) download(ctx context.Context, on string) ([]ecbRow, error) {
	url := ecbEndpoint + "?startPeriod=" + on + "&endPeriod=" + on + "&format=csvdata"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/csv")
	// No explicit Accept-Encoding: the transport then asks for gzip itself
	// and decompresses transparently. Setting it by hand turns that off and
	// hands the parser a compressed body.
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fx: fetch ECB: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fx: ECB returned %s", resp.Status)
	}
	return parseECB(resp.Body)
}

// parseECB reads the ECB CSV and extracts (currency, date, value) rows.
func parseECB(r io.Reader) ([]ecbRow, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	header, err := cr.Read()
	if err == io.EOF {
		// A day without observations (weekend, holiday) comes back empty.
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("fx: read ECB header: %w", err)
	}
	idx := func(name string) int {
		for i, h := range header {
			if strings.EqualFold(strings.TrimSpace(h), name) {
				return i
			}
		}
		return -1
	}
	keyCol := idx("KEY")
	periodCol := idx("TIME_PERIOD")
	valCol := idx("OBS_VALUE")
	curCol := idx("CURRENCY") // the series' own currency dimension, when present
	if keyCol < 0 || periodCol < 0 || valCol < 0 {
		return nil, fmt.Errorf("fx: ECB CSV missing expected columns (KEY/TIME_PERIOD/OBS_VALUE)")
	}
	var rows []ecbRow
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("fx: parse ECB CSV: %w", err)
		}
		if len(rec) <= max(keyCol, periodCol, valCol) {
			continue
		}
		currency := ""
		if curCol >= 0 && curCol < len(rec) {
			currency = strings.ToUpper(strings.TrimSpace(rec[curCol]))
		}
		if currency == "" {
			currency = currencyFromKey(strings.TrimSpace(rec[keyCol]))
		}
		if currency == "" {
			continue
		}
		val := strings.TrimSpace(rec[valCol])
		if val == "" || val == "NaN" {
			continue
		}
		rows = append(rows, ecbRow{
			currency: currency,
			date:     strings.TrimSpace(rec[periodCol]),
			value:    val,
		})
	}
	return rows, nil
}

// currencyFromKey extracts the currency code from a series key like
// "D.USD.EUR.SP00.A" (second dot-separated dimension). The API now prefixes
// the dataflow ("EXR.D.USD.EUR.SP00.A"); that prefix is skipped.
func currencyFromKey(key string) string {
	parts := strings.Split(key, ".")
	if len(parts) > 0 && strings.EqualFold(parts[0], "EXR") {
		parts = parts[1:]
	}
	if len(parts) < 2 {
		return ""
	}
	return strings.ToUpper(parts[1])
}

func max(a, b, c int) int {
	if a > b {
		b = a
	}
	if b > c {
		return b
	}
	return c
}
