// Package fx is the foreign-exchange module: it implements the engine's
// contracts.RateSource extension point (ADR D15) by fetching published daily
// rates (Bank of Canada, European Central Bank). Nothing runs on a schedule:
// the currency engine asks when a document's date needs a rate that is not
// stored yet, and stores the answer (currency.Service.LookupOrFetch).
//
// The rate table stays engine-owned: this module never writes it. Without
// this module nothing is fetched and posting fails loudly on a missing rate
// rather than defaulting to 1.
package fx

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"citus/core/contracts"
	currencyapi "citus/core/currency/api"
	"citus/core/engineapi"
	"citus/core/platform"
	fxmig "citus/modules/accounting/fx/migrations"
)

// ModuleName is the schema name, route prefix and permission-point prefix.
const ModuleName = "fx"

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

// The external sources, as recorded in currency.rates.source.
const (
	SourceBoC = "boc" // Bank of Canada daily average rate, in CAD
	SourceECB = "ecb" // European Central Bank reference rate, against EUR
)

// The Bank of Canada Valet API and the ECB's published rate files; both are
// public and need no key. The files are used rather than the ECB's data API,
// which can go minutes without answering (seen 2026-12-22).
const (
	bocEndpoint = "https://www.bankofcanada.ca/valet/observations/group/FX_RATES_DAILY/json"
	ecbEndpoint = "https://www.ecb.europa.eu/stats/eurofxref/"
)

// A download is reused for a while, so entering several documents in a row
// does not ask the source each time; a failure is remembered for less long.
const (
	keepResult  = 30 * time.Minute
	keepFailure = 5 * time.Minute
	maxBody     = 32 << 20

	// Someone entering a document is waiting.
	fetchTimeout = 30 * time.Second

	// The ECB's site now and then stalls halfway through a file that otherwise
	// takes a second or two; a new connection gets it.
	ecbAttempt  = 5 * time.Second
	ecbAttempts = 5
)

// Service implements contracts.RateSource. For a CAD company the rates are the
// Bank of Canada's, which the CRA accepts; a currency the Bank does not quote,
// and every other base currency, comes from the ECB.
type Service struct {
	client         *http.Client
	bocURL, ecbURL string
	ecbAttempt     time.Duration

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	rates   []currencyapi.Rate
	err     error
	expires time.Time
}

// NewService constructs the fx service with a bounded HTTP client.
func NewService() *Service {
	return &Service{client: &http.Client{Timeout: fetchTimeout},
		bocURL: bocEndpoint, ecbURL: ecbEndpoint, ecbAttempt: ecbAttempt, cache: map[string]cached{}}
}

var _ contracts.RateSource = (*Service)(nil)

// MainSource is the source used for a base currency.
func MainSource(base string) string {
	if base == "CAD" {
		return SourceBoC
	}
	return SourceECB
}

// Fetch implements contracts.RateSource, reusing a recent download. It asks
// the main source, then the ECB for the currencies the main source had nothing
// for. When only the second request fails, the rates of the first are returned
// together with the error.
func (s *Service) Fetch(ctx context.Context, base string, foreign []string, from, to platform.Date) ([]currencyapi.Rate, error) {
	want := map[string]bool{}
	for _, f := range foreign {
		if f != "" && f != base {
			want[f] = true
		}
	}
	var out []currencyapi.Rate
	take := func(rates []currencyapi.Rate) {
		got := map[string]bool{}
		for _, r := range rates {
			if want[r.Foreign] {
				out = append(out, r)
				got[r.Foreign] = true
			}
		}
		for f := range got {
			delete(want, f)
		}
	}
	if MainSource(base) == SourceBoC && len(want) > 0 {
		rates, err := s.cached(ctx, SourceBoC, base, nil, from, to)
		if err != nil {
			return nil, err
		}
		take(rates)
	}
	if len(want) == 0 {
		return out, nil
	}
	left := make([]string, 0, len(want))
	for f := range want {
		left = append(left, f)
	}
	slices.Sort(left)
	rates, err := s.cached(ctx, SourceECB, base, left, from, to)
	take(rates)
	return out, err
}

// cached returns the rates one source has for the days, from a recent download
// if there is one: the Bank of Canada's for every currency it quotes, the
// ECB's for the foreign currencies named.
func (s *Service) cached(ctx context.Context, source, base string, foreign []string, from, to platform.Date) ([]currencyapi.Rate, error) {
	key := strings.Join([]string{source, base, strings.Join(foreign, "+"), string(from), string(to)}, "|")
	now := time.Now()
	s.mu.Lock()
	c, ok := s.cache[key]
	s.mu.Unlock()
	if ok && now.Before(c.expires) {
		return c.rates, c.err
	}
	c = cached{expires: now.Add(keepResult)}
	if source == SourceBoC {
		c.rates, c.err = s.downloadBoC(ctx, from, to)
	} else {
		c.rates, c.err = s.downloadECB(ctx, base, foreign, from, to)
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return nil, ctx.Err() // the caller gave up; that says nothing about the source
	}
	if c.err != nil {
		c.expires = now.Add(keepFailure)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, old := range s.cache {
		if now.After(old.expires) {
			delete(s.cache, k)
		}
	}
	s.cache[key] = c
	return c.rates, c.err
}

// get downloads one URL. found is false when the source answers that it has no
// data (404).
func (s *Service) get(ctx context.Context, name, url, accept string) (body []byte, found bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Accept", accept)
	req.Close = true // a retry must not reuse the connection that stalled
	// No explicit Accept-Encoding: the transport then asks for gzip itself
	// and decompresses transparently. Setting it by hand turns that off and
	// hands the parser a compressed body.
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("fx: fetch %s: %w", name, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, false, nil
	default:
		return nil, false, fmt.Errorf("fx: %s returned %s", name, resp.Status)
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, false, fmt.Errorf("fx: read %s: %w", name, err)
	}
	return body, true, nil
}

// downloadBoC fetches the Bank of Canada daily rates: already "1 foreign unit
// = N CAD", the direction currency.rates stores.
func (s *Service) downloadBoC(ctx context.Context, from, to platform.Date) ([]currencyapi.Rate, error) {
	body, found, err := s.get(ctx, "Bank of Canada", s.bocURL+"?start_date="+string(from)+"&end_date="+string(to), "application/json")
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("fx: Bank of Canada: the daily rates were not found")
	}
	return parseBoC(body)
}

// parseBoC reads {"observations":[{"d":"2026-12-18","FXUSDCAD":{"v":"1.37"}}]}.
func parseBoC(body []byte) ([]currencyapi.Rate, error) {
	var doc struct {
		Observations []map[string]json.RawMessage `json:"observations"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("fx: read Bank of Canada rates: %w", err)
	}
	if doc.Observations == nil {
		return nil, fmt.Errorf("fx: read Bank of Canada rates: no observations in the answer")
	}
	var out []currencyapi.Rate
	for _, o := range doc.Observations {
		var day string
		if err := json.Unmarshal(o["d"], &day); err != nil {
			return nil, fmt.Errorf("fx: read Bank of Canada rates: observation without a date")
		}
		for series, raw := range o {
			if len(series) != 8 || !strings.HasPrefix(series, "FX") || !strings.HasSuffix(series, "CAD") {
				continue
			}
			var v struct {
				V string `json:"v"`
			}
			if err := json.Unmarshal(raw, &v); err != nil {
				return nil, fmt.Errorf("fx: read Bank of Canada rate %s: %w", series, err)
			}
			rate, ok := platform.NewMoneyFromString(v.V)
			if !ok || !rate.Decimal().IsPositive() {
				continue // no quote that day
			}
			out = append(out, currencyapi.Rate{Foreign: series[2:5], Base: "CAD", Type: currencyapi.RateClosing,
				EffectiveDate: platform.Date(day), Rate: rate, Source: SourceBoC})
		}
	}
	return out, nil
}

// ecbRow is one ECB quote: 1 EUR = value units of currency.
type ecbRow struct {
	currency string
	date     string
	value    string
}

// ecbFile names the ECB file that covers the days since from: the last 90
// days (small), or everything since 1999 (about 1 MB compressed).
func ecbFile(from platform.Date, now time.Time) string {
	if string(from) >= now.UTC().AddDate(0, 0, -80).Format(time.DateOnly) {
		return "eurofxref-hist-90d.xml"
	}
	return "eurofxref-hist.xml"
}

// downloadECB fetches the ECB reference rates and converts them to the base
// currency.
func (s *Service) downloadECB(ctx context.Context, base string, foreign []string, from, to platform.Date) ([]currencyapi.Rate, error) {
	var body []byte
	var found bool
	var err error
	for range ecbAttempts {
		try, cancel := context.WithTimeout(ctx, s.ecbAttempt)
		body, found, err = s.get(try, "ECB", s.ecbURL+ecbFile(from, time.Now()), "application/xml, text/xml")
		stalled := err != nil && try.Err() != nil && ctx.Err() == nil
		cancel()
		if !stalled {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("fx: ECB: the reference rate file was not found")
	}
	rows, err := parseECB(bytes.NewReader(body), append([]string{base}, foreign...), string(from), string(to))
	if err != nil {
		return nil, err
	}
	return crossRates(base, rows)
}

// crossRates turns "1 EUR = N foreign" quotes into "1 foreign = N base", day by
// day: rate = (1 EUR in base) / (1 EUR in foreign). The division keeps full
// precision (currency.rates stores NUMERIC(20,10)).
func crossRates(base string, rows []ecbRow) ([]currencyapi.Rate, error) {
	eur := map[string]platform.Money{} // day -> 1 EUR in base
	for _, r := range rows {
		if base == "EUR" {
			eur[r.date] = platform.NewMoneyFromInt(1)
		} else if r.currency == base {
			if v, ok := platform.NewMoneyFromString(r.value); ok && v.Decimal().IsPositive() {
				eur[r.date] = v
			}
		}
	}
	if len(rows) > 0 && len(eur) == 0 {
		return nil, fmt.Errorf("fx: base currency %s not quoted by the ECB", base)
	}
	var out []currencyapi.Rate
	add := func(foreign, day string, rate platform.Money) {
		out = append(out, currencyapi.Rate{Foreign: foreign, Base: base, Type: currencyapi.RateClosing,
			EffectiveDate: platform.Date(day), Rate: rate, Source: SourceECB})
	}
	if base != "EUR" {
		for day, v := range eur { // the ECB has no EUR row: 1 EUR = the base's own quote
			add("EUR", day, v)
		}
	}
	for _, r := range rows {
		b, ok := eur[r.date]
		if !ok || r.currency == base || r.currency == "EUR" {
			continue
		}
		v, ok := platform.NewMoneyFromString(r.value)
		if !ok || !v.Decimal().IsPositive() {
			continue // skip malformed or zero quotes
		}
		if rate, ok := platform.NewMoneyFromString(b.Decimal().Div(v.Decimal()).String()); ok {
			add(r.currency, r.date, rate)
		}
	}
	return out, nil
}

// parseECB reads an ECB rate file, <Cube time="2026-12-22"><Cube currency="USD"
// rate="1.069"/>…</Cube>, keeping the currencies and days (inclusive) asked for.
func parseECB(r io.Reader, currencies []string, from, to string) ([]ecbRow, error) {
	dec := xml.NewDecoder(r)
	var rows []ecbRow
	day, days := "", 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("fx: read ECB rates: %w", err)
		}
		el, ok := tok.(xml.StartElement)
		if !ok || el.Name.Local != "Cube" {
			continue
		}
		row := ecbRow{date: day}
		for _, a := range el.Attr {
			switch a.Name.Local {
			case "time":
				day = a.Value
				days++
			case "currency":
				row.currency = a.Value
			case "rate":
				row.value = a.Value
			}
		}
		if row.currency != "" && row.date >= from && row.date <= to && slices.Contains(currencies, row.currency) {
			rows = append(rows, row)
		}
	}
	if days == 0 {
		return nil, fmt.Errorf("fx: read ECB rates: no days in the file")
	}
	return rows, nil
}
