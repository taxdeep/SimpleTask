package fx

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	currencyapi "citus/core/currency/api"
	"citus/core/platform"
)

// TestParseECB: only the currencies and days asked for are kept. The form is
// that of eurofxref-hist-90d.xml, captured 2026-12.
func TestParseECB(t *testing.T) {
	file := ecbFixture(`<Cube time="2026-12-22"><Cube currency="USD" rate="1.069"/><Cube currency="CAD" rate="1.5345"/><Cube currency="JPY" rate="172.84"/></Cube>` +
		`<Cube time="2026-12-21"><Cube currency="CAD" rate="1.53"/></Cube><Cube time="2026-12-18"><Cube currency="CAD" rate="1.52"/></Cube>`)
	rows, err := parseECB(strings.NewReader(file), []string{"CAD", "USD"}, "2026-12-19", "2026-12-22")
	if err != nil || fmt.Sprint(rows) != "[{USD 2026-12-22 1.069} {CAD 2026-12-22 1.5345} {CAD 2026-12-21 1.53}]" {
		t.Fatalf("%v %v", rows, err)
	}
	// A weekend has no quotes; that is not an error.
	if rows, err := parseECB(strings.NewReader(file), []string{"CAD"}, "2026-12-19", "2026-12-20"); err != nil || len(rows) != 0 {
		t.Fatalf("weekend: %v %v", rows, err)
	}
	for _, bad := range []string{"", "<html><body>maintenance</body></html>", file[:len(file)-60]} {
		if _, err := parseECB(strings.NewReader(bad), []string{"CAD"}, "2026-12-19", "2026-12-20"); err == nil {
			t.Fatalf("%q must be an error, not a day without rates", bad)
		}
	}
}

func TestECBFile(t *testing.T) {
	now := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	for from, want := range map[platform.Date]string{
		"2026-12-11": "eurofxref-hist-90d.xml", "2026-10-03": "eurofxref-hist-90d.xml",
		"2026-10-02": "eurofxref-hist.xml", "2020-01-01": "eurofxref-hist.xml",
	} {
		if got := ecbFile(from, now); got != want {
			t.Errorf("%s: %s, want %s", from, got, want)
		}
	}
}

func ecbFixture(days string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref"><gesmes:subject>Reference rates</gesmes:subject><Cube>` + days + `</Cube></gesmes:Envelope>`
}

// show lists rates as "day foreign rate source", for comparison.
func show(rates []currencyapi.Rate) map[string]string {
	out := map[string]string{}
	for _, r := range rates {
		if r.Type != currencyapi.RateClosing {
			out["type"] = string(r.Type)
		}
		out[string(r.EffectiveDate)+" "+r.Foreign] = r.Rate.Decimal().StringFixed(4) + " " + r.Base + " " + r.Source
	}
	return out
}

func wantRates(t *testing.T, got []currencyapi.Rate, want map[string]string) {
	t.Helper()
	if g := show(got); fmt.Sprint(g) != fmt.Sprint(want) || len(got) != len(want) {
		t.Fatalf("rates = %v\nwant    %v", g, want)
	}
}

// TestCrossRates: each day is converted with that day's own EUR/base quote; a
// day without one is left out; EUR itself is the base's quote.
func TestCrossRates(t *testing.T) {
	rows := []ecbRow{
		{"CAD", "2026-01-29", "1.5"}, {"USD", "2026-01-29", "1.2"},
		{"CAD", "2026-01-30", "1.4820"}, {"USD", "2026-01-30", "0.9234"}, {"JPY", "2026-01-30", "0"},
		{"USD", "2026-02-02", "1.1"},
	}
	got, err := crossRates("CAD", rows)
	if err != nil {
		t.Fatal(err)
	}
	wantRates(t, got, map[string]string{
		"2026-01-29 EUR": "1.5000 CAD ecb", "2026-01-29 USD": "1.2500 CAD ecb",
		"2026-01-30 EUR": "1.4820 CAD ecb", "2026-01-30 USD": "1.6049 CAD ecb",
	})
	if got, err = crossRates("EUR", rows[:1]); err != nil {
		t.Fatal(err)
	}
	wantRates(t, got, map[string]string{"2026-01-29 CAD": "0.6667 EUR ecb"})
	if _, err := crossRates("XYZ", rows); err == nil {
		t.Fatal("a base currency the ECB does not quote must be an error")
	}
}

// TestParseBoC: the answer's shape as captured from the Valet API (2026-12). A
// day may lack a series, and a series may have an empty value.
func TestParseBoC(t *testing.T) {
	got, err := parseBoC([]byte(`{"terms":{"url":"x"},"seriesDetail":{"FXUSDCAD":{"label":"USD/CAD"}},"observations":[
		{"d":"2026-12-18","FXUSDCAD":{"v":"1.3712"},"FXIDRCAD":{"v":"0.00008100"}},
		{"d":"2026-12-21","FXUSDCAD":{"v":"1.3688"},"FXTRYCAD":{"v":""}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	wantRates(t, got, map[string]string{
		"2026-12-18 USD": "1.3712 CAD boc", "2026-12-18 IDR": "0.0001 CAD boc", "2026-12-21 USD": "1.3688 CAD boc",
	})
	if got, err := parseBoC([]byte(`{"observations":[]}`)); err != nil || len(got) != 0 {
		t.Fatalf("a weekend: %v %v", got, err)
	}
	for _, bad := range []string{`<html>`, `{"message":"no"}`} {
		if _, err := parseBoC([]byte(bad)); err == nil {
			t.Fatalf("%s must be an error, not an empty day", bad)
		}
	}
}

// fakeSources serves both APIs. The zero value answers with the fixture; a
// status makes a source fail.
type fakeSources struct {
	boc, ecb             string
	bocStatus, ecbStatus int
	calls                []string // "boc 2026-01-01..2026-01-31"
}

func (f *fakeSources) service(t *testing.T) *Service {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		status, body := f.bocStatus, f.boc
		if r.URL.Path == "/boc" {
			f.calls = append(f.calls, "boc "+q.Get("start_date")+".."+q.Get("end_date"))
		} else {
			f.calls = append(f.calls, "ecb")
			status, body = f.ecbStatus, f.ecb
		}
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	s := NewService()
	s.bocURL, s.ecbURL = srv.URL+"/boc", srv.URL+"/ecb/"
	return s
}

var ecbBody = ecbFixture(`<Cube time="2026-12-18"><Cube currency="CAD" rate="1.5"/><Cube currency="USD" rate="1.2"/><Cube currency="DKK" rate="7.5"/></Cube>`)

const (
	bocBody = `{"observations":[{"d":"2026-12-18","FXUSDCAD":{"v":"1.3712"},"FXGBPCAD":{"v":"1.8"}},{"d":"2026-12-21","FXUSDCAD":{"v":"1.3688"}}]}`
)

// TestFetchSources: a CAD company gets Bank of Canada rates, and only what the
// Bank does not quote from the ECB; another base currency uses the ECB alone.
func TestFetchSources(t *testing.T) {
	ctx := context.Background()
	f := &fakeSources{boc: bocBody, ecb: ecbBody}
	s := f.service(t)
	got, err := s.Fetch(ctx, "CAD", []string{"USD", "CAD"}, "2026-12-11", "2026-12-21")
	if err != nil {
		t.Fatal(err)
	}
	wantRates(t, got, map[string]string{"2026-12-18 USD": "1.3712 CAD boc", "2026-12-21 USD": "1.3688 CAD boc"})
	if fmt.Sprint(f.calls) != "[boc 2026-12-11..2026-12-21]" {
		t.Fatalf("calls: %v", f.calls)
	}
	// The same days again: DKK needs the ECB, the Bank's answer is reused.
	if got, err = s.Fetch(ctx, "CAD", []string{"USD", "DKK"}, "2026-12-11", "2026-12-21"); err != nil {
		t.Fatal(err)
	}
	wantRates(t, got, map[string]string{"2026-12-18 USD": "1.3712 CAD boc", "2026-12-21 USD": "1.3688 CAD boc", "2026-12-18 DKK": "0.2000 CAD ecb"})
	if len(f.calls) != 2 || f.calls[1] != "ecb" {
		t.Fatalf("calls: %v", f.calls)
	}
	if got, err = s.Fetch(ctx, "USD", []string{"CAD"}, "2026-12-11", "2026-12-21"); err != nil {
		t.Fatal(err)
	}
	wantRates(t, got, map[string]string{"2026-12-18 CAD": "0.8000 USD ecb"})

	// A failing source is an error, not "no rates", and is not hammered.
	f = &fakeSources{bocStatus: 503, ecb: ecbBody}
	s = f.service(t)
	for range 2 {
		if _, err := s.Fetch(ctx, "CAD", []string{"USD"}, "2026-12-11", "2026-12-21"); err == nil || !strings.Contains(err.Error(), "503") {
			t.Fatalf("want the 503, got %v", err)
		}
	}
	if len(f.calls) != 1 {
		t.Fatalf("calls: %v", f.calls)
	}
	// Only the second source down: what the first had is returned too.
	f = &fakeSources{boc: bocBody, ecbStatus: 500}
	if got, err := f.service(t).Fetch(ctx, "CAD", []string{"USD", "DKK"}, "2026-12-11", "2026-12-21"); err == nil || len(got) != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	// A period without quotes is no error; a missing file is.
	f = &fakeSources{ecb: ecbBody}
	if got, err := f.service(t).Fetch(ctx, "USD", []string{"CAD"}, "2026-12-19", "2026-12-20"); err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
	f = &fakeSources{ecbStatus: 404}
	if _, err := f.service(t).Fetch(ctx, "USD", []string{"CAD"}, "2026-12-19", "2026-12-20"); err == nil {
		t.Fatal("a missing file must be an error")
	}
}

// TestECBStall: a download that stalls halfway is started again.
func TestECBStall(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			_, _ = w.Write([]byte(ecbBody[:200]))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		_, _ = w.Write([]byte(ecbBody))
	}))
	defer srv.Close()
	s := NewService()
	s.ecbURL, s.ecbAttempt = srv.URL+"/", 300*time.Millisecond
	got, err := s.Fetch(context.Background(), "USD", []string{"CAD"}, "2026-12-11", "2026-12-21")
	if err != nil || calls.Load() != 2 {
		t.Fatalf("%v after %d calls", err, calls.Load())
	}
	wantRates(t, got, map[string]string{"2026-12-18 CAD": "0.8000 USD ecb"})
}
