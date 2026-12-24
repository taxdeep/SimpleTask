package fx_test

// Period-end revaluation on a provisioned company, over the real routes.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"citus/core/currency"
	currency_store "citus/core/currency/store"
	"citus/core/engine"
	glapi "citus/core/gl/api"
	gl_http "citus/core/gl/http"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
	"citus/core/setup"
	"citus/core/testdb"
	"citus/modules/accounting/ap"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/bank"
	"citus/modules/accounting/fx"
	"citus/modules/accounting/tax"
	tax_store "citus/modules/accounting/tax/store"
)

type obj = map[string]any

type env struct {
	t      *testing.T
	pool   *sql.DB
	db     *platform.DB
	cid    string
	router *chi.Mux
	poster glapi.Poster
	seq    int
}

func newEnv(t *testing.T) *env {
	pool := testdb.Fresh(t)
	adm, err := setup.NewService(pool).CreateFirstAdmin(context.Background(),
		"owner@example.com", "correct-horse-battery-9", "FX Books", "CAD")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	db := platform.NewDB(pool, platform.DBConfig{})
	store := gl_store.New()
	gl := gl_service.NewService(store)
	eng := engine.New(db, engine.WithGLPoster(gl), engine.WithGLReports(store),
		engine.WithCurrency(currency.NewService(currency_store.New())), engine.WithTax(tax.NewCalculator(tax_store.New())))
	r := chi.NewRouter()
	ar.NewServer(ar.NewService(eng), db).Register(r)
	ap.NewServer(ap.NewService(eng), db).Register(r)
	bank.NewServer(bank.NewService(eng), db).Register(r)
	gl_http.NewServer(gl, store, db).Register(r)
	gl_http.NewChartServer(store, db).Register(r)
	gl_http.NewPeriodServer(store, gl, gl, db).Register(r)
	fx.NewRevaluationServer(fx.NewRevaluer(eng), db).Register(r)
	e := &env{t: t, pool: pool, db: db, cid: adm.CompanyID, router: r, poster: gl}
	e.exec(`UPDATE tenancy.companies SET allowed_currencies = 'USD,EUR' WHERE id = $1`, e.cid)
	return e
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if err := e.db.InTx(context.Background(), platform.CompanyID(e.cid), func(tx platform.Tx) error {
		_, err := tx.ExecContext(context.Background(), q, args...)
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) rate(cur, on, rate string) {
	e.t.Helper()
	e.exec(`INSERT INTO currency.rates (company_id, foreign_cur, base_cur, rate_type, effective_date, rate)
		VALUES ($1, $2, 'CAD', 'closing', $3, $4)`, e.cid, cur, on, rate)
}

func (e *env) call(method, path string, body any) (int, any) {
	b, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, httptest.NewRequest(method, "/api/c/"+e.cid+path, strings.NewReader(string(b))))
	var out any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (e *env) ok(method, path string, body any) obj {
	e.t.Helper()
	code, out := e.call(method, path, body)
	if code >= 300 {
		e.t.Fatalf("%s %s: %d %v", method, path, code, out)
	}
	m, _ := out.(obj)
	return m
}

func (e *env) refused(code, method, path string, body any) {
	e.t.Helper()
	status, out := e.call(method, path, body)
	if m, _ := out.(obj); status != 422 || m["code"] != code {
		e.t.Fatalf("%s %s: %d %v, want 422 %s", method, path, status, out, code)
	}
}

func (e *env) key() string { e.seq++; return fmt.Sprint("k", e.seq) }

// doc posts an invoice, bill or credit of one line and returns its id.
func (e *env) doc(path, on, cur, amount, account, taxCode string, more obj) string {
	e.t.Helper()
	b := obj{"issue_date": on, "bill_date": on, "due_date": on, "currency": cur, "idempotency_key": e.key(),
		"lines": []obj{{"account_code": account, "qty": "1", "unit_price": amount, "tax_code_id": taxCode}}}
	for k, v := range more {
		b[k] = v
	}
	return id(e.ok("POST", path, b))
}

// pay posts a receipt or payment settling part of a document.
func (e *env) pay(path, on, cur, amount, account, docID, part string, more obj) string {
	e.t.Helper()
	b := obj{"payment_date": on, "currency": cur, "amount": amount, "account_code": account, "idempotency_key": e.key()}
	if docID != "" {
		b["allocations"] = []obj{{"doc_id": docID, "amount": part}}
	}
	for k, v := range more {
		b[k] = v
	}
	return id(e.ok("POST", path, b))
}

func id(m obj) string {
	if s, ok := m["ID"].(string); ok {
		return s
	}
	return m["id"].(string)
}

func (e *env) bank(name, cur string) (bankID, code string) {
	e.t.Helper()
	a := e.ok("POST", "/bank/accounts", obj{"name": name, "currency": cur, "opening_balance": "0"})
	return a["id"].(string), a["gl_code"].(string)
}

func (e *env) spend(bankID, on, amount, counter string, more obj) {
	e.t.Helper()
	b := obj{"account_id": bankID, "date": on, "amount": amount, "counter_account": counter, "description": "x", "idempotency_key": e.key()}
	for k, v := range more {
		b[k] = v
	}
	e.ok("POST", "/bank/transactions", b)
}

// bal is an account's base balance on a day, debit positive.
func (e *env) bal(code, on string) string {
	e.t.Helper()
	var s string
	if err := e.db.InTx(context.Background(), platform.CompanyID(e.cid), func(tx platform.Tx) error {
		return tx.QueryRowContext(context.Background(), `
			SELECT COALESCE(sum(l.base_debit - l.base_credit), 0)::numeric(20,2)::text
			FROM gl.journal_lines l JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted'
			JOIN gl.accounts a ON a.id = l.account_id
			WHERE a.company_id = $1 AND a.code = $2 AND e.entry_date <= $3::date`, e.cid, code, on).Scan(&s)
	}); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) want(what, got, want string) {
	e.t.Helper()
	if got != want {
		e.t.Fatalf("%s: %s, want %s", what, got, want)
	}
}

// row prints values with a space between them.
func row(v ...any) string { return strings.TrimSuffix(fmt.Sprintln(v...), "\n") }

func (e *env) preview(on, query string) (obj, map[string]obj) {
	e.t.Helper()
	p := e.ok("GET", "/fx/revaluations/preview?date="+on+query, nil)
	lines := map[string]obj{}
	for _, x := range p["lines"].([]any) {
		l := x.(obj)
		lines[l["key"].(string)] = l
	}
	return p, lines
}

func (e *env) revalue(on, expected string, more obj) obj {
	e.t.Helper()
	b := obj{"date": on, "expected": expected}
	for k, v := range more {
		b[k] = v
	}
	return e.ok("POST", "/fx/revaluations", b)
}

const reval = "/fx/revaluations"

// The worked example of docs/fx-revaluation.md: +50 at month end, taken back
// the next day, and +70 realized by the receipt. The total is 70, not 120.
func TestRevaluationExample(t *testing.T) {
	e := newEnv(t)
	_, usd := e.bank("USD Chequing", "USD")
	inv := e.doc("/ar/invoices", "2026-10-01", "USD", "1000", "4000", "", obj{"exchange_rate": "1.35"})
	e.rate("USD", "2026-10-30", "1.40") // a Friday: the 31st has no rate of its own

	p, lines := e.preview("2026-10-31", "")
	l := lines["1200:USD"]
	e.want("line", row(l["foreign"], l["book"], l["rate"], l["rate_date"], l["value"], l["gain"], l["included"]),
		"1000 1350 1.4 2026-10-30 1400 50 true")
	e.want("document", row(l["documents"].([]any)[0].(obj)["id"]), inv)
	e.want("dates", row(p["date"], p["reversal_date"], p["problem"], p["existing"]), "2026-10-31 2026-11-01  ")

	e.refused("fx.changed", "POST", reval, obj{"date": "2026-10-31", "expected": "49"})
	run := e.revalue("2026-10-31", "50", nil)
	e.want("AR at month end", e.bal("1200", "2026-10-31"), "1400.00")
	e.want("7910 at month end", e.bal("7910", "2026-10-31"), "-50.00")
	e.want("AR next day", e.bal("1200", "2026-11-01"), "1350.00")
	e.want("7910 next day", e.bal("7910", "2026-11-01"), "0.00")
	e.refused("fx.already_revalued", "POST", reval, obj{"date": "2026-10-31", "expected": "50"})

	e.pay("/ar/receipts", "2026-11-15", "USD", "1000", usd, inv, "1000", obj{"exchange_rate": "1.42"})
	e.want("AR paid", e.bal("1200", "2026-12-31"), "0.00")
	e.want("realized", e.bal("7900", "2026-12-31"), "-70.00")
	e.want("unrealized", e.bal("7910", "2026-12-31"), "0.00")

	// The receipt is dated after the run, so the run still holds.
	if got := e.ok("GET", reval+"/"+id(run), nil); got["stale"] != false {
		t.Fatalf("stale after a later receipt: %v", got)
	}
	// On the date itself the invoice still counts as open.
	_, lines = e.preview("2026-10-31", "")
	e.want("still open then", row(lines["1200:USD"]["foreign"]), "1000")
}

// Balances, documents, choices, undo and staleness.
func TestRevaluationScope(t *testing.T) {
	e := newEnv(t)
	bankID, usd := e.bank("USD Chequing", "USD")
	e.rate("USD", "2026-10-01", "1.30")
	e.rate("USD", "2026-10-30", "1.40")
	// Bank: 1000 in at 1.30, 400 out at 1.35 → 600 USD carried at 760.
	e.spend(bankID, "2026-10-02", "1000", "3900", nil)
	e.spend(bankID, "2026-10-05", "-400", "6000", obj{"exchange_rate": "1.35"})
	// AR: an invoice with GST, partly received at two rates, once before and
	// once after the date; a credit and an unapplied receipt; a void one.
	inv := e.doc("/ar/invoices", "2026-10-06", "USD", "100", "4000", "GST5", obj{"exchange_rate": "1.3333"})
	e.pay("/ar/receipts", "2026-10-20", "USD", "33.33", usd, inv, "33.33", obj{"exchange_rate": "1.37"})
	e.pay("/ar/receipts", "2026-11-05", "USD", "20", usd, inv, "20", obj{"exchange_rate": "1.41"})
	e.doc("/ar/credits", "2026-10-21", "USD", "10", "4000", "", obj{"exchange_rate": "1.36"})
	e.pay("/ar/receipts", "2026-10-22", "USD", "7", usd, "", "", obj{"exchange_rate": "1.38"})
	void := e.doc("/ar/invoices", "2026-10-07", "USD", "999", "4000", "", nil)
	e.ok("POST", "/ar/invoices/"+void+"/void", obj{"reason": "typo"})
	e.doc("/ar/invoices", "2026-10-08", "CAD", "500", "4000", "", nil) // not foreign
	// AP: a bill at 1.30, half paid.
	bill := e.doc("/ap/bills", "2026-10-09", "USD", "200", "6000", "", obj{"exchange_rate": "1.30"})
	e.pay("/ap/payments", "2026-10-25", "USD", "100", usd, bill, "100", obj{"exchange_rate": "1.39"})
	// A foreign asset that is not money, and a loan that is.
	e.ok("POST", "/gl/accounts", obj{"code": "1510", "name": "US Machine", "type": "asset", "currency": "USD", "is_postable": true})
	e.ok("POST", "/gl/accounts", obj{"code": "2610", "name": "US Loan", "type": "liability", "currency": "USD", "is_postable": true})
	e.spend(bankID, "2026-10-10", "-50", "1510", obj{"exchange_rate": "1.30"})
	e.spend(bankID, "2026-10-10", "300", "2610", obj{"exchange_rate": "1.30"})

	p, lines := e.preview("2026-10-31", "")
	e.want("lines", row(len(lines)), "5")
	// The documents add up to the control accounts, less the CAD invoice.
	arBook, _ := platform.NewMoneyFromString(lines["1200:USD"]["book"].(string))
	cad := platform.NewMoneyFromInt(500)
	e.want("AR ties to the ledger", arBook.Add(cad).Decimal().StringFixed(2), e.bal("1200", "2026-10-31"))
	apBook, _ := platform.NewMoneyFromString(lines["2100:USD"]["book"].(string))
	e.want("AP ties to the ledger", apBook.Decimal().StringFixed(2), e.bal("2100", "2026-10-31"))
	e.want("AR open", row(lines["1200:USD"]["foreign"]), "54.67") // 105 − 33.33 − 10 − 7
	e.want("AP open", row(lines["2100:USD"]["foreign"], lines["2100:USD"]["gain"]), "-100 -10")
	e.want("loan", row(lines["2610:USD"]["gain"], lines["2610:USD"]["included"]), "-30 true")
	e.want("machine", row(lines["1510:USD"]["gain"], lines["1510:USD"]["included"]), "5 false")

	total := platform.ZeroMoney()
	for _, l := range lines {
		if l["included"] == true {
			g, _ := platform.NewMoneyFromString(l["gain"].(string))
			total = total.Add(g)
		}
	}
	_, regBefore := e.call("GET", "/bank/accounts/"+bankID+"/register", nil)
	machine, usdBase := e.bal("1510", "2026-10-31"), e.bal(usd, "2026-10-31")
	run := e.revalue("2026-10-31", total.String(), nil)
	for _, l := range lines {
		want := l["value"]
		if l["included"] != true {
			want = l["book"]
		}
		m, _ := platform.NewMoneyFromString(want.(string))
		if l["key"] == "1200:USD" {
			m = m.Add(cad)
		}
		e.want("revalued "+l["key"].(string), e.bal(l["account_code"].(string), "2026-10-31"), m.Decimal().StringFixed(2))
	}
	e.want("machine untouched", e.bal("1510", "2026-10-31"), machine)
	e.want("taken back", e.bal(usd, "2026-11-01"), usdBase)
	e.want("7910", e.bal("7910", "2026-10-31"), platform.ZeroMoney().Sub(total).Decimal().StringFixed(2))

	// The bank sees nothing of it.
	if _, reg := e.call("GET", "/bank/accounts/"+bankID+"/register", nil); fmt.Sprint(reg) != fmt.Sprint(regBefore) {
		t.Fatalf("the register changed:\n%v\n%v", regBefore, reg)
	}
	rec := e.ok("POST", "/bank/accounts/"+bankID+"/reconciliations", obj{"statement_date": "2026-11-30", "statement_balance": "0"})
	rep := e.ok("GET", "/bank/reconciliations/"+id(rec), nil)
	for _, x := range rep["outstanding"].([]any) {
		if x.(obj)["source"] == "fx" {
			t.Fatalf("a revaluation line is offered for reconciliation: %v", x)
		}
	}

	// Later entries dated before the run make it stale; the check says so.
	e.want("check", row(e.ok("GET", reval+"/check?date=2026-10-31", nil)), row(obj{"needed": false, "run": id(run), "stale": false}))
	e.spend(bankID, "2026-10-30", "-1", "6000", obj{"exchange_rate": "1.38"})
	if e.ok("GET", reval+"/check?date=2026-10-31", nil)["stale"] != true {
		t.Fatal("not stale after a back-dated entry")
	}

	// Undo leaves every balance as it was, on both dates.
	undone := e.ok("POST", reval+"/"+id(run)+"/undo", nil)
	e.want("status", row(undone["status"], undone["stale"]), "undone false")
	e.want("7910 undone", e.bal("7910", "2026-10-31")+" "+e.bal("7910", "2026-12-31"), "0.00 0.00")
	e.want("loan undone", e.bal("2610", "2026-10-31")+" "+e.bal("2610", "2026-12-31"), "-390.00 -390.00")
	e.refused("fx.already_undone", "POST", reval+"/"+id(run)+"/undo", nil)
	if e.ok("GET", reval+"/check?date=2026-10-31", nil)["needed"] != true {
		t.Fatal("a revaluation should be needed again")
	}

	// A typed rate, the machine included, the loan left out; the next month
	// starts from that choice.
	only := obj{"rates": obj{"USD": "1.50"}, "include": []string{"1510:USD"}, "exclude": []string{"2610:USD", "1200:USD", "2100:USD"}}
	_, lines = e.preview("2026-10-31", "&rate=USD:1.50")
	sum := platform.ZeroMoney()
	for _, k := range []string{"1510:USD", usd + ":USD"} {
		g, _ := platform.NewMoneyFromString(lines[k]["gain"].(string))
		sum = sum.Add(g)
	}
	run = e.revalue("2026-10-31", sum.String(), only)
	l := run["lines"].([]any)
	if len(l) != 5 {
		t.Fatalf("lines of the run: %v", l)
	}
	e.rate("USD", "2026-11-30", "1.45")
	_, lines = e.preview("2026-11-30", "")
	e.want("choice kept", row(lines["1510:USD"]["included"], lines["2610:USD"]["included"], lines[usd+":USD"]["included"]), "true false true")
	if p["base"] != "CAD" {
		t.Fatalf("base: %v", p["base"])
	}
	_, list := e.call("GET", reval, nil)
	e.want("runs", row(len(list.([]any))), "2")
}

// An emptied account keeps no base amount, and that entry is not taken back.
func TestRevaluationResidual(t *testing.T) {
	e := newEnv(t)
	bankID, usd := e.bank("USD Chequing", "USD")
	e.spend(bankID, "2026-10-02", "100", "3900", obj{"exchange_rate": "1.30"})
	e.spend(bankID, "2026-10-09", "-100", "6000", obj{"exchange_rate": "1.40"})
	e.want("left over", e.bal(usd, "2026-10-31"), "-10.00")
	// No rate is stored: a residual needs none.
	run := e.revalue("2026-10-31", "10", nil)
	e.want("run", row(run["unrealized"], run["residual"], run["entry_id"], run["reversal_entry_id"]), "0 10  ")
	e.want("cleared", e.bal(usd, "2026-10-31")+" "+e.bal(usd, "2026-12-31"), "0.00 0.00")
	e.want("realized gain", e.bal("7900", "2026-12-31"), "-10.00")
	e.refused("fx.nothing", "POST", reval, obj{"date": "2026-11-30", "expected": "0"})
	e.ok("POST", reval+"/"+id(run)+"/undo", nil)
	e.want("back", e.bal(usd, "2026-12-31"), "-10.00")
}

// What is refused, and by the database when the application is bypassed.
func TestRevaluationRules(t *testing.T) {
	e := newEnv(t)
	bankID, usd := e.bank("USD Chequing", "USD")
	e.spend(bankID, "2026-10-02", "100", "3900", obj{"exchange_rate": "1.30"})
	p, lines := e.preview("2026-10-31", "")
	e.want("no rate", row(lines[usd+":USD"]["rate"], lines[usd+":USD"]["gain"], p["problem"]), " 0 ")
	e.refused("fx.rate_missing", "POST", reval, obj{"date": "2026-10-31", "expected": "0"})
	e.refused("gl.bad_rate", "POST", reval, obj{"date": "2026-10-31", "expected": "0", "rates": obj{"USD": "-1"}})
	e.refused("fx.future_date", "GET", reval+"/preview?date=2999-12-31", nil)
	e.refused("gl.bad_date", "GET", reval+"/preview?date=x", nil)
	if code, _ := e.call("GET", reval+"/nope", nil); code != 404 {
		t.Fatalf("unknown run: %d", code)
	}
	e.refused("gl.bad_rate", "POST", "/ar/invoices", obj{"issue_date": "2026-10-02", "currency": "USD", "exchange_rate": "abc",
		"idempotency_key": e.key(), "lines": []obj{{"account_code": "4000", "qty": "1", "unit_price": "1"}}})
	e.refused("gl.bad_rate", "POST", "/bank/transactions", obj{"account_id": bankID, "date": "2026-10-02", "amount": "5",
		"counter_account": "3900", "exchange_rate": "0", "idempotency_key": e.key()})

	// No other module may post a line without an original amount, and the fx
	// module may post nothing else to a control account.
	money := func(s string) platform.Money { m, _ := platform.NewMoneyFromString(s); return m }
	one := money("1")
	post := func(source string, lines ...glapi.Line) error {
		return e.db.InTx(context.Background(), platform.CompanyID(e.cid), func(tx platform.Tx) error {
			_, err := e.poster.Post(context.Background(), tx, glapi.PostRequest{Source: glapi.SourceRef{Module: source, ID: "x"},
				EntryDate: "2026-10-31", EntryType: glapi.EntryNormal, IdempotencyKey: e.key(), Lines: lines})
			return err
		})
	}
	cad := glapi.Line{AccountCode: "7910", Currency: "CAD", Rate: one, Credit: money("5"), BaseCredit: money("5")}
	bare := glapi.Line{AccountCode: usd, Currency: "USD", Rate: one, BaseDebit: money("5")}
	if err := post("gl", bare, cad); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("base-only line from gl: %v", err)
	}
	if err := post("fx", glapi.Line{AccountCode: "1200", Currency: "CAD", Rate: one, Debit: money("5"), BaseDebit: money("5")}, cad); err == nil ||
		!strings.Contains(err.Error(), "control account") {
		t.Fatalf("fx on a control account: %v", err)
	}
	if err := post("fx", bare, cad); err != nil {
		t.Fatalf("base-only line from fx: %v", err)
	}
	err := e.db.InTx(context.Background(), platform.CompanyID(e.cid), func(tx platform.Tx) error {
		ctx := context.Background()
		var entry string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO gl.journal_entries (company_id, fiscal_year, entry_no, entry_date, period_id, source_module)
			SELECT $1, fiscal_year, 9999, '2026-10-31', id, 'gl' FROM gl.periods
			WHERE company_id = $1 AND DATE '2026-10-31' BETWEEN start_date AND end_date RETURNING id::text`, e.cid).Scan(&entry); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gl.journal_lines (company_id, entry_id, account_id, currency, base_debit, base_credit)
			SELECT $1, $2::uuid, id, currency, CASE code WHEN $3 THEN 5 ELSE 0 END, CASE code WHEN $3 THEN 0 ELSE 5 END
			FROM gl.accounts WHERE company_id = $1 AND code IN ($3, '7910')`, e.cid, entry, usd); err != nil {
			t.Fatal(err)
		}
		_, err := tx.ExecContext(ctx, `UPDATE gl.journal_entries SET status = 'posted' WHERE id = $1::uuid`, entry)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "base-only line") {
		t.Fatalf("the database accepted a base-only line from gl: %v", err)
	}

	// Closed months: neither a run nor its undoing.
	e.rate("USD", "2026-10-30", "1.40")
	_, lines = e.preview("2026-10-31", "")
	run := e.revalue("2026-10-31", lines[usd+":USD"]["gain"].(string), nil)
	_, periods := e.call("GET", "/gl/periods", nil)
	lock := func(end string) {
		for _, x := range periods.([]any) {
			if q := x.(obj); q["end_date"] == end {
				e.ok("POST", "/gl/periods/"+q["id"].(string)+"/month-end-close", nil)
				return
			}
		}
		t.Fatalf("no period ending %s", end)
	}
	lock("2026-10-31")
	e.want("the close takes the revaluation along", e.bal("7910", "2026-10-31"), "0.00")
	e.refused("gl.reverse_period_not_open", "POST", reval+"/"+id(run)+"/undo", nil)
	e.rate("USD", "2026-09-30", "1.30")
	e.refused("fx.next_period_not_open", "POST", reval, obj{"date": "2026-09-30", "expected": "0"})
	if p, _ := e.preview("2026-10-15", ""); p["problem"] != "fx.period_not_open" {
		t.Fatalf("problem: %v", p["problem"])
	}
}

// A document posts at the rate it was given, and its detail shows it.
func TestDocumentRates(t *testing.T) {
	e := newEnv(t)
	bankID, usd := e.bank("USD Chequing", "USD")
	e.rate("USD", "2026-10-01", "1.30")
	shows := func(what, path, want string) {
		t.Helper()
		e.want(what, row(e.ok("GET", path, nil)["exchange_rate"]), want)
	}
	inv := e.doc("/ar/invoices", "2026-10-02", "USD", "100", "4000", "", obj{"exchange_rate": " 1.234567 "})
	shows("invoice", "/ar/invoices/"+inv, "1.234567")
	e.want("AR", e.bal("1200", "2026-10-02"), "123.46")
	shows("invoice at the day's rate", "/ar/invoices/"+e.doc("/ar/invoices", "2026-10-02", "USD", "1", "4000", "", nil), "1.3")
	shows("a rate means nothing in CAD", "/ar/invoices/"+e.doc("/ar/invoices", "2026-10-02", "CAD", "1", "4000", "", obj{"exchange_rate": "5"}), "1")
	shows("credit", "/ar/credits/"+e.doc("/ar/credits", "2026-10-02", "USD", "1", "4000", "", obj{"exchange_rate": "1.31"}), "1.31")
	shows("receipt", "/ar/receipts/"+e.pay("/ar/receipts", "2026-10-02", "USD", "5", usd, "", "", obj{"exchange_rate": "1.32"}), "1.32")
	shows("bill", "/ap/bills/"+e.doc("/ap/bills", "2026-10-02", "USD", "1", "6000", "", obj{"exchange_rate": "1.33"}), "1.33")
	shows("vendor credit", "/ap/credits/"+e.doc("/ap/credits", "2026-10-02", "USD", "1", "6000", "", obj{"exchange_rate": "1.34"}), "1.34")
	shows("payment", "/ap/payments/"+e.pay("/ap/payments", "2026-10-02", "USD", "5", usd, "", "", obj{"exchange_rate": "1.35"}), "1.35")
	chq := e.ok("POST", "/bank/cheques", obj{"account_id": bankID, "date": "2026-10-02", "payee": "Paper Co", "cheque_no": "1",
		"exchange_rate": "1.36", "idempotency_key": e.key(), "lines": []obj{{"account_code": "6000", "amount": "10"}}})
	shows("cheque", "/bank/cheques/"+id(chq), "1.36")
	e.want("cheque at once", row(chq["exchange_rate"]), "1.36")
}
