package fx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"citus/core/currency"
	currencyapi "citus/core/currency/api"
	currency_store "citus/core/currency/store"
	"citus/core/platform"
	"citus/core/testdb"
)

// TestOnDemand: a document's date uses the stored rate; only when there is none
// is the source asked, and its answer is stored for the next time.
func TestOnDemand(t *testing.T) {
	pool := testdb.Fresh(t)
	ctx := context.Background()
	db := platform.NewDB(pool, platform.DBConfig{})
	var id string
	if err := pool.QueryRowContext(ctx, `
		WITH o AS (INSERT INTO tenancy.organizations (name) VALUES ('A') RETURNING id)
		INSERT INTO tenancy.companies (org_id, name, base_currency, allowed_currencies)
		SELECT id, 'A', 'CAD', 'DKK,USD' FROM o RETURNING id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	company := platform.CompanyID(id)
	src := &fakeSources{ecb: ecbBody, boc: `{"observations":[
		{"d":"2026-12-10","FXUSDCAD":{"v":"1.3701"},"FXGBPCAD":{"v":"1.8"}},{"d":"2026-12-11","FXUSDCAD":{"v":"1.3712"}}]}`}

	// Each call has a new service, so nothing but the database remembers.
	rate := func(cur, date string) string {
		t.Helper()
		svc := currency.NewService(currency_store.New(), currency.WithRateSource(src.service(t)))
		var out platform.Money
		if err := db.InTx(ctx, company, func(tx platform.Tx) (err error) {
			_, out, err = svc.ConvertToBase(ctx, tx, cur, platform.NewMoneyFromInt(1), platform.Date(date))
			return err
		}); err != nil {
			t.Fatalf("%s %s: %v", cur, date, err)
		}
		return out.String()
	}
	count := func() (n int) {
		t.Helper()
		if err := pool.QueryRowContext(ctx, `SELECT count(*) FROM currency.rates`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Saturday 2026-12-12: Friday's rate, asked for once and stored.
	if got := rate("USD", "2026-12-12"); got != "1.3712" || len(src.calls) != 1 || src.calls[0] != "boc 2026-12-01..2026-12-11" || count() != 2 {
		t.Fatalf("first: %s, calls %v, %d stored", got, src.calls, count())
	}
	// Again, over the weekend, and for a day stored along with it: local.
	if got := rate("USD", "2026-12-12") + rate("USD", "2026-12-14") + rate("USD", "2026-12-11"); got != "1.37121.37121.3701" || len(src.calls) != 1 || count() != 2 {
		t.Fatalf("local: %s, calls %v, %d stored", got, src.calls, count())
	}
	// Tuesday needs Monday's rate, which is not stored; one entered by hand
	// for Friday is not replaced by the answer.
	manual, _ := platform.NewMoneyFromString("1.4")
	if err := db.InTx(ctx, company, func(tx platform.Tx) error {
		return currency_store.New().RecordRate(ctx, tx, currencyapi.Rate{Foreign: "USD", Base: "CAD", Type: currencyapi.RateClosing, EffectiveDate: "2026-12-11", Rate: manual, Source: "manual"})
	}); err != nil {
		t.Fatal(err)
	}
	src.boc = strings.Replace(src.boc, `}]}`, `},{"d":"2026-12-14","FXUSDCAD":{"v":"1.3650"}}]}`, 1)
	if got := rate("USD", "2026-12-15") + rate("USD", "2026-12-12"); got != "1.3651.4" || len(src.calls) != 2 {
		t.Fatalf("Tuesday: %s, calls %v", got, src.calls)
	}

	// The page: what is stored, per currency and per day.
	r := chi.NewRouter()
	NewServer(db).Register(r)
	call := func(path string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/c/"+id+"/fx/"+path, nil))
		if w.Code != code {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	if got := call("status", http.StatusOK); !strings.Contains(got, `{"currency":"DKK","rate":"","date":"","source":"","previous":""},{"currency":"USD","rate":"1.365","date":"2026-12-14","source":"boc","previous":"1.4"}`) {
		t.Fatalf("status: %s", got)
	}
	if got := call("rates?currency=usd&from=2026-12-01&to=2026-12-31", http.StatusOK); strings.Count(got, `"date"`) != 3 {
		t.Fatalf("rates: %s", got)
	}
	call("rates?currency=USD&from=x&to=2026-12-31", http.StatusBadRequest)
}
