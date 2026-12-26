// Integration tests for business line phase BL-1 (BL-02 TASK-B101–B105):
// list filters / paging / totals / status counts, document details, number
// sequences, party fields and the party list / summary, and the receipt /
// payment account. They drive the real AR, AP and parties HTTP routes.
//
// Skipped unless TEST_DATABASE_URL is set:
//
//	TEST_DATABASE_URL="postgres://postgres@127.0.0.1:5432/postgres?sslmode=disable" \
//	  go test -p 1 ./modules/accounting/bizdoc/...
package bizdoc_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"citus/core/audit"
	"citus/core/contracts"
	currencyapi "citus/core/currency/api"
	"citus/core/engine"
	glmig "citus/core/gl/migrations"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/parties"
	partiesmig "citus/core/parties/migrations"
	"citus/core/platform"
	"citus/modules/accounting/ap"
	apmig "citus/modules/accounting/ap/migrations"
	"citus/modules/accounting/ar"
	armig "citus/modules/accounting/ar/migrations"
	"citus/modules/accounting/bizdoc"
)

const cid = "00000000-0000-0000-0000-0000000000cc"

// stubRates converts every currency at rate 1 (the tests are not about FX).
type stubRates struct{}

func (stubRates) Lookup(context.Context, platform.Tx, string, currencyapi.RateType, platform.Date) (currencyapi.Rate, error) {
	return currencyapi.Rate{Rate: platform.NewMoneyFromInt(1)}, nil
}
func (s stubRates) LookupOrFetch(ctx context.Context, tx platform.Tx, f string, t currencyapi.RateType, on platform.Date) (currencyapi.Rate, error) {
	return s.Lookup(ctx, tx, f, t, on)
}
func (stubRates) Record(context.Context, platform.Tx, currencyapi.Rate) error { return nil }
func (stubRates) ConvertToBase(_ context.Context, _ platform.Tx, _ string, amount platform.Money, _ platform.Date) (platform.Money, platform.Money, error) {
	return amount, platform.NewMoneyFromInt(1), nil
}

// stubTax: GST 5 % fully recoverable, PST 7 % not recoverable.
type stubTax struct{}

func (stubTax) Calculate(_ context.Context, _ platform.Tx, req contracts.TaxRequest) (contracts.TaxResult, error) {
	pct := map[string]string{"GST": "0.05", "PST": "0.07"}[req.TaxCodeID]
	if pct == "" {
		return contracts.TaxResult{}, fmt.Errorf("unknown tax code %s", req.TaxCodeID)
	}
	r, _ := platform.NewMoneyFromString(pct)
	amt := req.Amount.MulNoRound(r.Decimal()).RoundToMinorUnits(2)
	l := contracts.TaxLine{Code: req.TaxCodeID, Amount: amt, TaxType: req.TaxCodeID}
	if req.TaxCodeID == "GST" {
		l.RecoverableAmount, l.NonRecoverableAmount = amt, platform.ZeroMoney()
	} else {
		l.RecoverableAmount, l.NonRecoverableAmount = platform.ZeroMoney(), amt
	}
	return contracts.TaxResult{Lines: []contracts.TaxLine{l}}, nil
}

type env struct {
	t      *testing.T
	db     *sql.DB
	router http.Handler
	audit  *auditLog
}

func setup(t *testing.T) *env {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
		DROP SCHEMA IF EXISTS gl CASCADE;
		DROP SCHEMA IF EXISTS parties CASCADE;
		DROP SCHEMA IF EXISTS ar CASCADE;
		DROP SCHEMA IF EXISTS ap CASCADE;
		DROP TABLE IF EXISTS public.gl_schema_migrations, public.parties_schema_migrations,
		                     public.ar_schema_migrations, public.ap_schema_migrations;
		CREATE SCHEMA gl; CREATE SCHEMA parties; CREATE SCHEMA ar; CREATE SCHEMA ap;`); err != nil {
		t.Fatalf("reset schemas: %v", err)
	}
	for _, m := range []struct {
		table string
		fs    fs.FS
	}{{"gl_schema_migrations", glmig.FS}, {"parties_schema_migrations", partiesmig.FS},
		{"ar_schema_migrations", armig.FS}, {"ap_schema_migrations", apmig.FS}} {
		goose.SetTableName(m.table)
		goose.SetBaseFS(m.fs)
		if err := goose.UpContext(ctx, db, "."); err != nil {
			t.Fatalf("%s: %v", m.table, err)
		}
	}
	// The company keeps CAD books with USD enabled (documents in a currency
	// the company has not enabled are refused).
	if _, err := db.ExecContext(ctx, `
		INSERT INTO tenancy.organizations (id, name) VALUES ('00000000-0000-0000-0000-0000000000cf', 'Bizdoc Org')
		ON CONFLICT (id) DO NOTHING;
		INSERT INTO tenancy.companies (id, org_id, name, base_currency, allowed_currencies)
		VALUES ('`+cid+`', '00000000-0000-0000-0000-0000000000cf', 'Bizdoc Co', 'CAD', 'USD')
		ON CONFLICT (id) DO UPDATE SET base_currency = 'CAD', allowed_currencies = 'USD';`); err != nil {
		t.Fatalf("company: %v", err)
	}
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	if err := pdb.InTx(ctx, platform.CompanyID(cid), func(tx platform.Tx) error {
		for m := 1; m <= 12; m++ {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO gl.periods (company_id, fiscal_year, period_no, start_date, end_date, status)
				VALUES ($1, 2026, $2, make_date(2026, $2, 1), (make_date(2026, $2, 1) + interval '1 month - 1 day')::date, 'open')`,
				cid, m); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable, control_module) VALUES
			  ($1, '1000', 'Cash', 'asset', 'CAD', TRUE, ''),
			  ($1, '1010', 'Bank', 'asset', 'CAD', TRUE, ''),
			  ($1, '1050', 'Undeposited Funds', 'asset', 'CAD', TRUE, ''),
			  ($1, '1200', 'Accounts Receivable', 'asset', 'CAD', TRUE, 'ar'),
			  ($1, '1300', 'Input tax', 'asset', 'CAD', TRUE, ''),
			  ($1, '2100', 'Accounts Payable', 'liability', 'CAD', TRUE, 'ap'),
			  ($1, '2200', 'Output tax', 'liability', 'CAD', TRUE, ''),
			  ($1, '4000', 'Sales', 'income', 'CAD', TRUE, ''),
			  ($1, '6000', 'Expenses', 'expense', 'CAD', TRUE, '')`, cid)
		return err
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	glStore := gl_store.New()
	eng := engine.New(pdb,
		engine.WithGLPoster(gl_service.NewService(glStore)),
		engine.WithGLReports(glStore),
		engine.WithCurrency(stubRates{}),
		engine.WithTax(stubTax{}),
	)
	r := chi.NewRouter()
	ar.NewServer(ar.NewService(eng), pdb).Register(r)
	ap.NewServer(ap.NewService(eng), pdb).Register(r)
	parties.NewServer(parties.NewService(), pdb).Register(r)
	log := &auditLog{}
	bizdoc.NewNumberingServer(pdb, audit.NewService(log),
		bizdoc.NumberGroup{Module: "ar", Seq: ar.Numbers},
		bizdoc.NumberGroup{Module: "ap", Seq: ap.Numbers}).Register(r)
	return &env{t: t, db: db, router: r, audit: log}
}

// call sends a request to /api/c/{cid}{path} and decodes the JSON answer.
func (e *env) call(method, path string, body any) (int, any) {
	e.t.Helper()
	var rd *strings.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	} else {
		rd = strings.NewReader("")
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, httptest.NewRequest(method, "/api/c/"+cid+path, rd))
	var out any
	if rec.Body.Len() > 0 {
		dec := json.NewDecoder(strings.NewReader(rec.Body.String()))
		dec.UseNumber()
		if err := dec.Decode(&out); err != nil {
			e.t.Fatalf("%s %s: decode %q: %v", method, path, rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

// ok calls and fails the test unless the status is want.
func (e *env) ok(want int, method, path string, body any) map[string]any {
	e.t.Helper()
	code, out := e.call(method, path, body)
	if code != want {
		e.t.Fatalf("%s %s: status %d, want %d: %v", method, path, code, want, out)
	}
	m, _ := out.(map[string]any)
	return m
}

// errCode calls and checks the status and error code.
func (e *env) errCode(want int, code, method, path string, body any) {
	e.t.Helper()
	got, out := e.call(method, path, body)
	m, _ := out.(map[string]any)
	if got != want || m["code"] != code {
		e.t.Fatalf("%s %s: got %d %v, want %d %s", method, path, got, out, want, code)
	}
}

func (e *env) party(typ, name string, extra map[string]any) string {
	e.t.Helper()
	body := map[string]any{"type": typ, "name": name, "currency": "CAD"}
	for k, v := range extra {
		body[k] = v
	}
	return e.ok(http.StatusCreated, "POST", "/parties", body)["id"].(string)
}

func (e *env) invoice(no, party, cur, date, due string, amount string, extra map[string]any) string {
	e.t.Helper()
	body := map[string]any{
		"invoice_no": no, "contact_id": party, "currency": cur, "issue_date": date, "due_date": due,
		"idempotency_key": "inv:" + no + ":" + date + ":" + amount,
		"lines":           []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": amount}},
	}
	for k, v := range extra {
		body[k] = v
	}
	return e.ok(http.StatusCreated, "POST", "/ar/invoices", body)["ID"].(string)
}

func (e *env) receipt(no, party, cur, date, amount string, allocs []map[string]any, extra map[string]any) map[string]any {
	e.t.Helper()
	body := map[string]any{
		"payment_no": no, "contact_id": party, "currency": cur, "payment_date": date, "amount": amount,
		"allocations": allocs, "idempotency_key": "rcpt:" + no + ":" + date + ":" + amount,
	}
	for k, v := range extra {
		body[k] = v
	}
	return e.ok(http.StatusCreated, "POST", "/ar/receipts", body)
}

func (e *env) list(path string) (items []any, page map[string]any) {
	e.t.Helper()
	page = e.ok(http.StatusOK, "GET", path, nil)
	items, _ = page["items"].([]any)
	return items, page
}

// num compares decimal strings numerically ("600.0000" == "600").
func num(t *testing.T, label string, got any, want string) {
	t.Helper()
	g, ok1 := platform.NewMoneyFromString(fmt.Sprint(got))
	w, _ := platform.NewMoneyFromString(want)
	if !ok1 || !g.Equal(w) {
		t.Fatalf("%s = %v, want %s", label, got, want)
	}
}

func count(t *testing.T, label string, got any, want int) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%s = %v, want %d", label, got, want)
	}
}

// arData builds two customers and five invoices (one void, one USD), with
// one partial and one full receipt and one unallocated USD receipt.
type arData struct {
	acme, beta                   string
	inv1, inv2, inv3, inv4, inv5 string
}

func seedAR(e *env) arData {
	var d arData
	d.acme = e.party("customer", "Acme Ltd", map[string]any{"credit_limit": "5000", "payment_terms_days": 30})
	d.beta = e.party("both", "Beta Inc", nil)
	d.inv1 = e.invoice("A-1", d.acme, "CAD", "2026-01-10", "2026-02-10", "1000", map[string]any{"memo": "alpha shipment"})
	d.inv2 = e.invoice("A-2", d.acme, "CAD", "2026-02-10", "2099-01-01", "500", map[string]any{"reference": "PO-77"})
	d.inv3 = e.invoice("B-1", d.beta, "USD", "2026-03-01", "2026-03-31", "200", nil)
	d.inv4 = e.invoice("B-2", d.beta, "CAD", "2026-03-05", "2099-01-01", "300", nil)
	d.inv5 = e.invoice("A-3", d.acme, "CAD", "2026-01-20", "2099-01-01", "700", nil)
	if _, err := e.db.Exec(`UPDATE ar.invoices SET status = 'void' WHERE id = $1`, d.inv5); err != nil {
		e.t.Fatalf("void: %v", err)
	}
	e.receipt("R-1", d.acme, "CAD", "2026-02-15", "400", []map[string]any{{"doc_id": d.inv1, "amount": "400"}}, nil)
	e.receipt("R-2", d.beta, "CAD", "2026-03-10", "300", []map[string]any{{"doc_id": d.inv4, "amount": "300"}},
		map[string]any{"account_code": "1010", "method": "cheque", "reference": "CHQ-1", "memo": "march"})
	e.receipt("R-3", d.beta, "USD", "2026-03-12", "50", nil, nil)
	return d
}

// countTotal counts the invoices of exactly this total, over the whole list.
func countTotal(e *env, total string) int {
	e.t.Helper()
	want, _ := platform.NewMoneyFromString(total)
	items, _ := e.list("/ar/invoices?limit=100")
	n := 0
	for _, it := range items {
		if m, _ := platform.NewMoneyFromString(it.(map[string]any)["total"].(string)); m.Equal(want) {
			n++
		}
	}
	if n == 0 {
		e.t.Fatalf("no invoice of %s to search for", total)
	}
	return n
}

func TestInvoiceListFilters(t *testing.T) {
	e := setup(t)
	d := seedAR(e)

	// Paging: 5 invoices, newest first, two per page.
	items, page := e.list("/ar/invoices?limit=2")
	count(t, "total_count", page["total_count"], 5)
	if len(items) != 2 || items[0].(map[string]any)["invoice_no"] != "B-2" || page["next_cursor"] == nil {
		t.Fatalf("page 1: %v", page)
	}
	seen := 2
	for page["next_cursor"] != nil {
		items, page = e.list("/ar/invoices?limit=2&cursor=" + url.QueryEscape(page["next_cursor"].(string)))
		seen += len(items)
	}
	count(t, "paged rows", seen, 5)

	// Status counts ignore the status filter; totals leave out void.
	_, page = e.list("/ar/invoices?limit=100&status=paid")
	sc := page["status_counts"].(map[string]any)
	for k, want := range map[string]int{"all": 5, "posted": 2, "partial": 1, "paid": 1, "void": 1, "overdue": 2} {
		count(t, "status_counts."+k, sc[k], want)
	}
	count(t, "paid total_count", page["total_count"], 1)
	_, page = e.list("/ar/invoices?limit=100")
	totals := page["totals"].([]any)
	if len(totals) != 2 {
		t.Fatalf("totals: %v", totals)
	}
	cad, usd := totals[0].(map[string]any), totals[1].(map[string]any)
	if cad["currency"] != "CAD" || usd["currency"] != "USD" {
		t.Fatalf("totals order: %v", totals)
	}
	num(t, "CAD total", cad["total"], "1800")
	num(t, "CAD balance", cad["balance"], "1100")
	num(t, "USD balance", usd["balance"], "200")

	for q, want := range map[string]int{
		"status=overdue":                  2,
		"status=posted,partial":           3,
		"status=overdue,paid":             3,
		"q=acme":                          3,
		"q=po-77":                         1,
		"q=ALPHA":                         1,
		"q=100%25":                        0,
		"q=1,000.00":                      countTotal(e, "1000"),
		"q=%24200":                        countTotal(e, "200"),
		"q=100.52":                        0,
		"party=" + d.beta:                 2,
		"currency=usd":                    1,
		"from=2026-02-01&to=2026-03-01":   2,
		"due_to=2026-12-31":               2,
		"due_from=2026-03-01&status=paid": 1,
	} {
		_, page := e.list("/ar/invoices?limit=100&" + q)
		count(t, q, page["total_count"], want)
	}

	items, _ = e.list("/ar/invoices?limit=1&sort=-total")
	if items[0].(map[string]any)["invoice_no"] != "A-1" {
		t.Fatalf("sort=-total: %v", items)
	}
	items, _ = e.list("/ar/invoices?limit=1&sort=balance&status=posted,partial,paid")
	if items[0].(map[string]any)["invoice_no"] != "B-2" {
		t.Fatalf("sort=balance: %v", items)
	}
	items, _ = e.list("/ar/invoices?limit=5&sort=number")
	if items[0].(map[string]any)["invoice_no"] != "A-1" || items[4].(map[string]any)["invoice_no"] != "B-2" {
		t.Fatalf("sort=number: %v", items)
	}
	e.errCode(400, "ar.bad_query", "GET", "/ar/invoices?limit=10&status=bogus", nil)
	e.errCode(400, "ar.bad_query", "GET", "/ar/invoices?limit=10&sort=bogus", nil)
	e.errCode(400, "ar.bad_query", "GET", "/ar/invoices?from=2026-1-1", nil)
	e.errCode(400, "ar.bad_query", "GET", "/ar/invoices?limit=10&cursor=zzz", nil)

	// Without limit / cursor the old bare array is kept (existing callers).
	code, out := e.call("GET", "/ar/invoices", nil)
	if arr, ok := out.([]any); code != 200 || !ok || len(arr) != 5 {
		t.Fatalf("legacy list: %d %v", code, out)
	}
	code, out = e.call("GET", "/ar/receipts", nil)
	if arr, ok := out.([]any); code != 200 || !ok || len(arr) != 3 {
		t.Fatalf("legacy receipts: %d %v", code, out)
	}

	// Receipts: derived allocation statuses; balance = unallocated.
	items, page = e.list("/ar/receipts?limit=100&status=unallocated")
	if len(items) != 1 || items[0].(map[string]any)["payment_no"] != "R-3" {
		t.Fatalf("unallocated receipts: %v", items)
	}
	sc = page["status_counts"].(map[string]any)
	for k, want := range map[string]int{"all": 3, "posted": 3, "void": 0, "unallocated": 1, "allocated": 2} {
		count(t, "receipt status_counts."+k, sc[k], want)
	}
	items, _ = e.list("/ar/receipts?limit=100&q=chq-1")
	if len(items) != 1 {
		t.Fatalf("receipt q: %v", items)
	}
	r2 := items[0].(map[string]any)
	if r2["account_code"] != "1010" || r2["method"] != "cheque" || r2["memo"] != "march" {
		t.Fatalf("receipt fields: %v", r2)
	}

	// AP list mirrors AR (vendor_ref is searchable).
	vend := e.party("vendor", "Vendor Co", nil)
	e.ok(201, "POST", "/ap/bills", map[string]any{
		"bill_no": "VB-1", "vendor_id": vend, "currency": "CAD", "bill_date": "2026-04-01", "due_date": "2026-04-30",
		"vendor_ref": "SUP-998", "idempotency_key": "bill:vb1",
		"lines": []map[string]any{{"account_code": "6000", "qty": "1", "unit_price": "80"}},
	})
	items, page = e.list("/ap/bills?limit=10&q=sup-998")
	if len(items) != 1 || items[0].(map[string]any)["vendor_ref"] != "SUP-998" {
		t.Fatalf("ap bills q: %v", page)
	}
	count(t, "ap overdue", page["status_counts"].(map[string]any)["overdue"], 1)
	for q, want := range map[string]int{"80": 1, "80.00": 1, "%2480": 1, "80.01": 0, "180": 0} {
		_, page = e.list("/ap/bills?limit=10&q=" + q)
		count(t, "ap bills of "+q, page["total_count"], want)
	}
}

func TestDetails(t *testing.T) {
	e := setup(t)
	cust := e.party("customer", "Detail Co", nil)
	inv := e.ok(201, "POST", "/ar/invoices", map[string]any{
		"invoice_no": "D-1", "contact_id": cust, "currency": "CAD", "issue_date": "2026-05-01", "due_date": "2026-05-31",
		"reference": "PO-1", "memo": "two lines", "idempotency_key": "inv:d1",
		"lines": []map[string]any{
			{"account_code": "4000", "description": "Widget", "qty": "2", "unit_price": "50", "tax_code_id": "GST"},
			{"account_code": "4000", "description": "Install", "qty": "1", "unit_price": "200", "tax_code_id": "PST"},
		},
	})["ID"].(string)
	e.receipt("D-R1", cust, "CAD", "2026-05-10", "100", []map[string]any{{"doc_id": inv, "amount": "100"}}, nil)

	d := e.ok(200, "GET", "/ar/invoices/"+inv, nil)
	if d["invoice_no"] != "D-1" || d["contact_name"] != "Detail Co" || d["reference"] != "PO-1" ||
		d["memo"] != "two lines" || d["status"] != "partial" || d["gl_entry_id"] == "" {
		t.Fatalf("invoice header: %v", d)
	}
	num(t, "subtotal", d["subtotal"], "300")
	num(t, "tax_total", d["tax_total"], "19")
	num(t, "total", d["total"], "319")
	num(t, "balance", d["balance"], "219")
	lines := d["lines"].([]any)
	if len(lines) != 2 {
		t.Fatalf("lines: %v", lines)
	}
	l0, l1 := lines[0].(map[string]any), lines[1].(map[string]any)
	if l0["account_name"] != "Sales" || l0["description"] != "Widget" || l0["tax_code_id"] != "GST" {
		t.Fatalf("line 0: %v", l0)
	}
	num(t, "line 0 amount", l0["amount"], "100")
	num(t, "line 0 tax", l0["tax_amount"], "5")
	num(t, "line 1 tax", l1["tax_amount"], "14")
	tb := d["tax_breakdown"].([]any)
	if len(tb) != 2 || tb[0].(map[string]any)["code"] != "GST" {
		t.Fatalf("tax_breakdown: %v", tb)
	}
	num(t, "GST", tb[0].(map[string]any)["amount"], "5")
	num(t, "PST", tb[1].(map[string]any)["amount"], "14")
	if allocs := d["allocations"].([]any); len(allocs) != 1 {
		t.Fatalf("invoice allocations: %v", allocs)
	}
	if d["source"] != nil || len(d["derived"].([]any)) != 0 {
		t.Fatalf("source/derived: %v %v", d["source"], d["derived"])
	}

	items, _ := e.list("/ar/receipts?limit=10")
	rid := items[0].(map[string]any)["id"].(string)
	r := e.ok(200, "GET", "/ar/receipts/"+rid, nil)
	if r["payment_no"] != "D-R1" || r["account_code"] != "1050" || r["account_name"] != "Undeposited Funds" {
		t.Fatalf("receipt detail: %v", r)
	}
	num(t, "receipt allocated", r["allocated"], "100")
	num(t, "receipt unallocated", r["unallocated"], "0")
	if allocs := r["allocations"].([]any); len(allocs) != 1 || allocs[0].(map[string]any)["doc_no"] != "D-1" {
		t.Fatalf("receipt allocations: %v", allocs)
	}

	e.errCode(404, "ar.not_found", "GET", "/ar/invoices/00000000-0000-0000-0000-000000000001", nil)
	e.errCode(404, "ar.not_found", "GET", "/ar/invoices/not-a-uuid", nil)
	e.errCode(404, "ar.not_found", "GET", "/ar/receipts/00000000-0000-0000-0000-000000000001", nil)

	// AP bill: recoverable GST, non-recoverable PST.
	vend := e.party("vendor", "Supplier", nil)
	bill := e.ok(201, "POST", "/ap/bills", map[string]any{
		"bill_no": "SB-1", "vendor_id": vend, "currency": "CAD", "bill_date": "2026-05-02", "due_date": "2026-06-01",
		"vendor_ref": "INV-77", "idempotency_key": "bill:sb1",
		"lines": []map[string]any{
			{"account_code": "6000", "qty": "1", "unit_price": "100", "tax_code_id": "GST"},
			{"account_code": "6000", "qty": "1", "unit_price": "100", "tax_code_id": "PST"},
		},
	})["ID"].(string)
	b := e.ok(200, "GET", "/ap/bills/"+bill, nil)
	if b["bill_no"] != "SB-1" || b["vendor_name"] != "Supplier" || b["vendor_ref"] != "INV-77" || b["status"] != "posted" {
		t.Fatalf("bill header: %v", b)
	}
	tb = b["tax_breakdown"].([]any)
	g, p := tb[0].(map[string]any), tb[1].(map[string]any)
	num(t, "bill GST recoverable", g["recoverable"], "5")
	num(t, "bill PST recoverable", p["recoverable"], "0")
	num(t, "bill total", b["total"], "212")
}

func TestNumbering(t *testing.T) {
	e := setup(t)
	cust := e.party("customer", "Numbered", nil)
	next := func(typ string) string {
		return e.ok(200, "GET", "/ar/next-number?type="+typ, nil)["number"].(string)
	}
	post := func(no string) (int, map[string]any) {
		code, out := e.call("POST", "/ar/invoices", map[string]any{
			"invoice_no": no, "contact_id": cust, "currency": "CAD", "issue_date": "2026-06-01",
			"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "10"}},
		})
		m, _ := out.(map[string]any)
		return code, m
	}
	if n := next("invoice"); n != "INV-000001" {
		t.Fatalf("first preview %s", n)
	}
	// Preview reserves nothing.
	if n := next("invoice"); n != "INV-000001" {
		t.Fatalf("second preview %s", n)
	}
	// Empty number: the sequence assigns and advances.
	if code, out := post(""); code != 201 || out["InvoiceNo"] != "INV-000001" {
		t.Fatalf("auto number: %d %v", code, out)
	}
	if n := next("invoice"); n != "INV-000002" {
		t.Fatalf("after auto %s", n)
	}
	// A hand-typed number does not move the sequence…
	if code, _ := post("INV-000004"); code != 201 {
		t.Fatal("typed number")
	}
	if n := next("invoice"); n != "INV-000002" {
		t.Fatalf("after typed %s", n)
	}
	// …posting the previewed number does, skipping numbers already used.
	if code, _ := post("INV-000002"); code != 201 {
		t.Fatal("preview number")
	}
	if code, _ := post("INV-000003"); code != 201 {
		t.Fatal("preview number 3")
	}
	if n := next("invoice"); n != "INV-000005" {
		t.Fatalf("after skip %s", n)
	}
	// A used number is a 409.
	e.errCode(409, "ar.number_taken", "POST", "/ar/invoices", map[string]any{
		"invoice_no": "INV-000001", "currency": "CAD", "issue_date": "2026-06-01",
		"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "10"}},
	})

	// Two concurrent posts of the same preview: one wins, one is a 409.
	n := next("invoice")
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rec := httptest.NewRecorder()
			b, _ := json.Marshal(map[string]any{
				"invoice_no": n, "currency": "CAD", "issue_date": "2026-06-01",
				"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "10"}},
			})
			e.router.ServeHTTP(rec, httptest.NewRequest("POST", "/api/c/"+cid+"/ar/invoices", strings.NewReader(string(b))))
			codes[i] = rec.Code
		}(i)
	}
	wg.Wait()
	if !(codes[0] == 201 && codes[1] == 409 || codes[0] == 409 && codes[1] == 201) {
		t.Fatalf("concurrent posts: %v", codes)
	}

	if n := next("receipt"); n != "RCPT-000001" {
		t.Fatalf("receipt preview %s", n)
	}
	e.errCode(400, "ar.bad_type", "GET", "/ar/next-number?type=bogus", nil)

	// A company with history starts after its largest "prefix + digits" number.
	if _, err := e.db.Exec(`INSERT INTO ap.bills (company_id, bill_no, currency, bill_date)
		VALUES ($1, 'BILL-000041', 'CAD', '2026-01-05'), ($1, 'BILL-X9', 'CAD', '2026-01-05')`, cid); err != nil {
		t.Fatal(err)
	}
	if n := e.ok(200, "GET", "/ap/next-number?type=bill", nil)["number"]; n != "BILL-000042" {
		t.Fatalf("bill preview from history %v", n)
	}
	if n := e.ok(200, "GET", "/ap/next-number?type=payment", nil)["number"]; n != "PAY-000001" {
		t.Fatalf("payment preview %v", n)
	}
}

func TestPaymentAccount(t *testing.T) {
	e := setup(t)
	cust := e.party("customer", "Payer", nil)
	glDebit := func(no, account string) string {
		var amt string
		if err := e.db.QueryRow(`
			SELECT COALESCE(sum(l.debit), 0)::text FROM gl.journal_lines l
			JOIN gl.accounts a ON a.id = l.account_id
			JOIN gl.journal_entries j ON j.id = l.entry_id
			JOIN ar.payments p ON p.gl_entry_id = j.id
			WHERE p.payment_no = $1 AND a.code = $2`, no, account).Scan(&amt); err != nil {
			t.Fatal(err)
		}
		return amt
	}
	// No account_code: undeposited funds 1050 (bank plan v0.15).
	e.receipt("P-1", cust, "CAD", "2026-07-01", "25", nil, nil)
	num(t, "P-1 debit 1050", glDebit("P-1", "1050"), "25")
	num(t, "P-1 debit 1000", glDebit("P-1", "1000"), "0")
	e.receipt("P-2", cust, "CAD", "2026-07-01", "30", nil, map[string]any{"account_code": "1010", "method": "transfer"})
	num(t, "P-2 debit 1010", glDebit("P-2", "1010"), "30")
	num(t, "P-2 debit 1000", glDebit("P-2", "1000"), "0")

	bad := func(extra map[string]any, code string) {
		body := map[string]any{"payment_no": "P-X", "contact_id": cust, "currency": "CAD",
			"payment_date": "2026-07-01", "amount": "5"}
		for k, v := range extra {
			body[k] = v
		}
		e.errCode(422, code, "POST", "/ar/receipts", body)
	}
	bad(map[string]any{"account_code": "4000"}, "ar.bad_account") // income
	bad(map[string]any{"account_code": "1200"}, "ar.bad_account") // AR control
	bad(map[string]any{"account_code": "9999"}, "ar.bad_account") // missing
	bad(map[string]any{"method": "barter"}, "ar.bad_method")

	// A bank-module account takes receipts and payments (COA audit D1); a
	// USD bank account only takes USD ones.
	if _, err := e.db.Exec(`
		INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable, control_module) VALUES
		  ($1, '1020', 'Chequing', 'asset', 'CAD', TRUE, 'bank'),
		  ($1, '1021', 'US account', 'asset', 'USD', TRUE, 'bank')`, cid); err != nil {
		t.Fatal(err)
	}
	e.receipt("P-3", cust, "CAD", "2026-07-01", "12", nil, map[string]any{"account_code": "1020"})
	num(t, "P-3 debit 1020", glDebit("P-3", "1020"), "12")
	bad(map[string]any{"account_code": "1021"}, "ar.bad_account") // CAD receipt, USD account

	// AP mirrors it: credit the chosen account.
	vend := e.party("vendor", "Payee", nil)
	e.ok(201, "POST", "/ap/payments", map[string]any{"payment_no": "AP-1", "vendor_id": vend, "currency": "CAD",
		"payment_date": "2026-07-02", "amount": "40", "account_code": "1010", "reference": "WIRE-9", "method": "transfer"})
	items, _ := e.list("/ap/payments?limit=10&q=wire-9")
	if len(items) != 1 || items[0].(map[string]any)["account_code"] != "1010" {
		t.Fatalf("ap payment: %v", items)
	}
	e.errCode(422, "ap.bad_account", "POST", "/ap/payments", map[string]any{"payment_no": "AP-2", "vendor_id": vend,
		"currency": "CAD", "payment_date": "2026-07-02", "amount": "1", "account_code": "2100"})
}

func TestPartyFields(t *testing.T) {
	e := setup(t)
	id := e.party("customer", "Fielded", map[string]any{
		"contact_name": "Jo", "payment_terms_days": 45, "credit_limit": "1500.50",
		"shipping_address": "1 Dock St", "default_account": "4000", "default_tax_code": "GST",
	})
	p := e.ok(200, "GET", "/parties/"+id, nil)
	if p["contact_name"] != "Jo" || fmt.Sprint(p["payment_terms_days"]) != "45" || p["shipping_address"] != "1 Dock St" ||
		p["default_account"] != "4000" || p["default_tax_code"] != "GST" {
		t.Fatalf("created: %v", p)
	}
	num(t, "credit_limit", p["credit_limit"], "1500.5")

	// An old-style PATCH (original fields only) keeps the new fields.
	p = e.ok(200, "PATCH", "/parties/"+id, map[string]any{"type": "customer", "name": "Fielded 2", "currency": "CAD"})
	if p["name"] != "Fielded 2" || p["contact_name"] != "Jo" || fmt.Sprint(p["payment_terms_days"]) != "45" {
		t.Fatalf("legacy patch: %v", p)
	}
	// null clears a nullable field.
	p = e.ok(200, "PATCH", "/parties/"+id, map[string]any{"type": "customer", "name": "Fielded 2", "currency": "CAD",
		"credit_limit": nil, "payment_terms_days": 10})
	if p["credit_limit"] != nil || fmt.Sprint(p["payment_terms_days"]) != "10" {
		t.Fatalf("clear limit: %v", p)
	}
	e.errCode(400, "parties.invalid", "PATCH", "/parties/"+id, map[string]any{"type": "customer", "name": "x",
		"payment_terms_days": 400})
	e.errCode(400, "parties.invalid", "POST", "/parties", map[string]any{"type": "customer", "name": "Neg",
		"credit_limit": "-1"})

	// Deactivated parties stay readable, list on request, and re-activate.
	e.ok(200, "DELETE", "/parties/"+id, nil)
	if p := e.ok(200, "GET", "/parties/"+id, nil); p["is_active"] != false {
		t.Fatalf("after delete: %v", p)
	}
	code, out := e.call("GET", "/parties?kind=customer", nil)
	if arr, ok := out.([]any); code != 200 || !ok || len(arr) != 0 {
		t.Fatalf("legacy list shows inactive: %v", out)
	}
	items, page := e.list("/parties?kind=customer&limit=10&status=inactive")
	if len(items) != 1 {
		t.Fatalf("inactive list: %v", page)
	}
	count(t, "inactive count", page["status_counts"].(map[string]any)["inactive"], 1)
	if p := e.ok(200, "POST", "/parties/"+id+"/activate", nil); p["is_active"] != true {
		t.Fatalf("activate: %v", p)
	}
	e.errCode(404, "parties.not_found", "GET", "/parties/00000000-0000-0000-0000-000000000009", nil)
	e.errCode(404, "parties.not_found", "POST", "/parties/00000000-0000-0000-0000-000000000009/activate", nil)

	// Re-activating into a name now taken by another active party: 409.
	dup := e.party("vendor", "Dup", nil)
	e.ok(200, "DELETE", "/parties/"+dup, nil)
	e.party("vendor", "Dup", nil)
	e.errCode(409, "parties.name_conflict", "POST", "/parties/"+dup+"/activate", nil)

	items, _ = e.list("/parties?kind=all&limit=10&q=dup&status=all&sort=-name")
	if len(items) != 2 {
		t.Fatalf("q/all: %v", items)
	}
}

func TestPartyBalances(t *testing.T) {
	e := setup(t)
	d := seedAR(e)
	other := e.party("customer", "Quiet Co", nil)
	e.ok(200, "DELETE", "/parties/"+other, nil)

	items, page := e.list("/ar/customers?limit=10")
	if len(items) != 2 {
		t.Fatalf("customers: %v", page)
	}
	acme := items[0].(map[string]any)
	if acme["name"] != "Acme Ltd" {
		t.Fatalf("sort by name: %v", items)
	}
	// CAD only (the party currency): 600 + 500 open, void A-3 left out.
	num(t, "acme balance", acme["balance"], "1100")
	num(t, "acme overdue", acme["overdue"], "600")
	num(t, "acme credit_limit", acme["credit_limit"], "5000")
	beta := items[1].(map[string]any)
	num(t, "beta balance", beta["balance"], "0")
	// Its USD invoice of 200, late, less the USD receipt of 50.
	wantOthers := func(what string, v any) {
		t.Helper()
		l, _ := v.([]any)
		if len(l) != 1 || l[0].(map[string]any)["currency"] != "USD" {
			t.Fatalf("%s others: %v", what, v)
		}
		num(t, what+" USD balance", l[0].(map[string]any)["balance"], "150")
		num(t, what+" USD overdue", l[0].(map[string]any)["overdue"], "200")
	}
	wantOthers("list", beta["others"])
	if l, ok := acme["others"].([]any); !ok || len(l) != 0 {
		t.Fatalf("acme others: %v", acme["others"])
	}
	count(t, "customers total_count", page["total_count"], 2)
	totals := page["totals"].([]any)
	if len(totals) != 2 || totals[0].(map[string]any)["currency"] != "CAD" || totals[1].(map[string]any)["currency"] != "USD" {
		t.Fatalf("customer totals: %v", totals)
	}
	num(t, "CAD total", totals[0].(map[string]any)["balance"], "1100")
	num(t, "USD total", totals[1].(map[string]any)["balance"], "150")
	sc := page["status_counts"].(map[string]any)
	for k, want := range map[string]int{"all": 2, "inactive": 1, "has_balance": 2, "overdue": 2} {
		count(t, "customers status_counts."+k, sc[k], want)
	}
	items, _ = e.list("/ar/customers?limit=10&status=has_balance")
	if len(items) != 2 {
		t.Fatalf("has_balance: %v", items)
	}
	// By currency: Beta is a CAD customer that owes USD.
	for cur, want := range map[string]int{"CAD": 2, "USD": 1, "EUR": 0} {
		items, page = e.list("/ar/customers?limit=10&currency=" + cur)
		if len(items) != want {
			t.Fatalf("currency %s: %v", cur, items)
		}
		count(t, cur+" total_count", page["total_count"], want)
	}
	items, _ = e.list("/ar/customers?limit=10&status=inactive")
	if len(items) != 1 || items[0].(map[string]any)["name"] != "Quiet Co" {
		t.Fatalf("inactive customers: %v", items)
	}
	// q also finds a tax number, an address or a note.
	taxed := e.party("customer", "Taxed Co", map[string]any{"tax_reg_no": "77123RT", "address": "9 Pier Rd", "shipping_address": "Dock 4", "notes": "pays late"})
	for _, q := range []string{"77123", "pier+rd", "PAYS"} {
		if items, _ = e.list("/ar/customers?limit=10&q=" + q); len(items) != 1 {
			t.Fatalf("q %s: %v", q, items)
		}
	}
	// The export needs what the list does not show.
	for k, want := range map[string]string{"tax_reg_no": "77123RT", "address": "9 Pier Rd", "shipping_address": "Dock 4", "notes": "pays late"} {
		if got := items[0].(map[string]any)[k]; got != want {
			t.Fatalf("%s: %v, want %s", k, got, want)
		}
	}
	e.ok(200, "DELETE", "/parties/"+taxed, nil)
	items, _ = e.list("/ar/customers?limit=10&sort=-balance")
	if items[0].(map[string]any)["name"] != "Acme Ltd" {
		t.Fatalf("sort -balance: %v", items)
	}
	// "both" parties are vendors too.
	items, _ = e.list("/ap/vendors?limit=10")
	if len(items) != 1 || items[0].(map[string]any)["name"] != "Beta Inc" {
		t.Fatalf("vendors: %v", items)
	}

	s := e.ok(200, "GET", "/ar/customers/"+d.acme+"/summary?as_of=2026-12-31", nil)
	num(t, "summary balance", s["balance"], "1100")
	num(t, "summary overdue", s["overdue"], "600")
	num(t, "summary available", s["available_credit"], "3900")
	num(t, "summary ytd", s["ytd_sales"], "1500")
	if s["ytd_from"] != "2026-01-01" || s["last_payment_date"] != "2026-02-15" || s["currency"] != "CAD" {
		t.Fatalf("summary: %v", s)
	}
	open := s["open_docs"].([]any)
	if len(open) != 2 || open[0].(map[string]any)["number"] != "A-1" || open[0].(map[string]any)["status"] != "partial" {
		t.Fatalf("open_docs: %v", open)
	}
	// as_of leaves out later documents and payments.
	s = e.ok(200, "GET", "/ar/customers/"+d.acme+"/summary?as_of=2026-01-31", nil)
	num(t, "early balance", s["balance"], "600")
	if s["last_payment_date"] != nil {
		t.Fatalf("early last payment: %v", s["last_payment_date"])
	}
	// Beta's USD receipt is outside its CAD balance; not a vendor-only party.
	s = e.ok(200, "GET", "/ar/customers/"+d.beta+"/summary", nil)
	num(t, "beta unallocated", s["unallocated"], "0")
	wantOthers("summary", s["others"])
	if s["credit_limit"] != nil || s["available_credit"] != nil {
		t.Fatalf("no limit: %v", s)
	}
	vend := e.party("vendor", "Only Vendor", nil)
	e.errCode(404, "ar.not_found", "GET", "/ar/customers/"+vend+"/summary", nil)
	e.errCode(400, "ar.bad_query", "GET", "/ar/customers/"+d.acme+"/summary?as_of=12/31/2026", nil)
	e.ok(200, "GET", "/ap/vendors/"+d.beta+"/summary", nil)
}
