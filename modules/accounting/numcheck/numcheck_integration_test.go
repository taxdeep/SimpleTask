package numcheck_test

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"citus/core/audit"
	currencytest "citus/core/currency/currencytest"
	"citus/core/engine"
	"citus/core/fieldcrypt"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/parties"
	"citus/core/platform"
	platform_store "citus/core/platform/store"
	"citus/core/setup"
	"citus/core/testdb"
	"citus/modules/accounting/ap"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/bank"
	bankmig "citus/modules/accounting/bank/migrations"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/cheques"
	"citus/modules/accounting/numcheck"
	"citus/modules/payroll"
	paymig "citus/modules/payroll/migrations"
)

type obj = map[string]any

type env struct {
	t      *testing.T
	db     *sql.DB
	cid    string
	router *chi.Mux
	seq    int
}

func newEnv(t *testing.T) *env {
	pool := testdb.Fresh(t)
	adm, err := setup.NewService(pool).CreateFirstAdmin(context.Background(),
		"owner@example.com", "correct-horse-battery-9", "Numbers", "CAD")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	db := platform.NewDB(pool, platform.DBConfig{})
	cipher, err := fieldcrypt.New(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	store := gl_store.New()
	eng := engine.New(db, engine.WithGLPoster(gl_service.NewService(store)), engine.WithGLReports(store),
		engine.WithCurrency(currencytest.Identity{}))
	log := audit.NewService(platform_store.New())
	r := chi.NewRouter()
	parties.NewServer(parties.NewService(), db).Register(r)
	ap.NewServer(ap.NewService(eng), db).Register(r)
	bank.NewServer(bank.NewService(eng), db).Register(r)
	payroll.NewServer(payroll.NewService(eng, log, cipher), db).Register(r)
	cheques.NewServer(cheques.NewService(log), db).Register(r)
	groups := []bizdoc.NumberGroup{{Module: "ar", Seq: ar.Numbers}, {Module: "ap", Seq: ap.Numbers},
		{Module: "bank", Seq: bank.Numbers}, {Module: "payroll", Seq: payroll.Numbers}}
	bizdoc.NewNumberingServer(db, log, groups...).Register(r)
	numcheck.NewServer(db, groups...).Register(r)
	return &env{t: t, db: pool, cid: adm.CompanyID, router: r}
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

func (e *env) account(name string) (id, code string) {
	e.t.Helper()
	a := e.ok("POST", "/bank/accounts", obj{"name": name, "currency": "CAD", "opening_balance": "0"})
	return a["id"].(string), a["gl_code"].(string)
}

func (e *env) entry(account, date, amount string) obj {
	return obj{"account_id": account, "date": date, "description": "x", "amount": amount,
		"counter_account": "6000", "idempotency_key": e.key()}
}

func (e *env) transfer(from, to, date string) obj {
	return obj{"from_account_id": from, "to_account_id": to, "date": date, "amount": "5", "idempotency_key": e.key()}
}

func (e *env) run(date string) string {
	e.t.Helper()
	return e.ok("POST", "/payroll/runs", obj{"pay_frequency": 26, "period_start": "2026-01-01",
		"period_end": "2026-01-14", "pay_date": date, "allow_overlap": true})["id"].(string)
}

func (e *env) finalize(run string) string {
	e.t.Helper()
	return e.ok("POST", "/payroll/runs/"+run+"/finalize?allow_overlap=true", nil)["run_no"].(string)
}

// check is the numbering check as text, a line per series.
func (e *env) check() (map[string]string, []any) {
	e.t.Helper()
	r := e.ok("GET", "/numbering/check", nil)
	out := map[string]string{}
	for _, x := range r["series"].([]any) {
		s := x.(obj)
		line := fmt.Sprintf("%v..%v n%v miss%v", s["first"], s["last"], s["count"], s["missing"])
		for _, g := range s["gaps"].([]any) {
			line += fmt.Sprintf(" %v-%v", g.(obj)["from"], g.(obj)["to"])
		}
		for _, v := range s["voids"].([]any) {
			line += fmt.Sprintf(" void %v", v.(obj)["number"])
		}
		out[fmt.Sprintf("%v %v", s["kind"], s["lead"])] = line
	}
	return out, r["duplicates"].([]any)
}

func (e *env) want(got any, want string) {
	e.t.Helper()
	if fmt.Sprint(got) != want {
		e.t.Fatalf("got %v, want %s", got, want)
	}
}

func (e *env) source(entry any) (src string) {
	e.t.Helper()
	if err := e.db.QueryRow(`SELECT source_id FROM gl.journal_entries WHERE id = $1`, entry).Scan(&src); err != nil {
		e.t.Fatal(err)
	}
	return src
}

func TestBankNumbers(t *testing.T) {
	e := newEnv(t)
	a, _ := e.account("Operating")
	b, _ := e.account("Savings")
	first := e.ok("POST", "/bank/transactions", e.entry(a, "2026-03-01", "100"))
	e.want(first["doc_no"], "BNK-000001")
	e.want(e.source(first["gl_entry_id"]), "BNK-000001")
	e.want(e.ok("POST", "/bank/transfers", e.transfer(a, b, "2026-03-02"))["doc_no"], "TRF-000001")

	// A refused entry and one sent twice take no number.
	bad := e.entry(a, "2026-03-03", "9")
	bad["counter_account"] = "nope"
	if code, _ := e.call("POST", "/bank/transactions", bad); code < 400 {
		t.Fatal("posted to an unknown account")
	}
	again := e.entry(a, "2026-03-03", "9")
	e.want(e.ok("POST", "/bank/transactions", again)["doc_no"], "BNK-000002")
	e.want(e.ok("POST", "/bank/transactions", again)["doc_no"], "BNK-000002")

	// A deposit of a receipt, voided and made again: a new number.
	udf := obj{"account_id": a, "date": "2026-03-04", "description": "till", "amount": "-20",
		"counter_account": e.undeposited(), "idempotency_key": e.key()}
	e.ok("POST", "/bank/transactions", udf)
	deposit := func() obj {
		_, items := e.call("GET", "/bank/undeposited", nil)
		line := items.([]any)[0].(obj)["line_id"]
		return e.ok("POST", "/bank/deposits", obj{"account_id": a, "date": "2026-03-05", "line_ids": []any{line}, "idempotency_key": e.key()})
	}
	d := deposit()
	e.want(d["doc_no"], "DEP-000001")
	v := e.ok("POST", "/bank/transactions/"+d["id"].(string)+"/void", nil)
	e.want(v["doc_no"], "DEP-000001")
	var rev string
	if err := e.db.QueryRow(`SELECT void_entry_id::text FROM bank.transactions WHERE id = $1`, d["id"]).Scan(&rev); err != nil {
		t.Fatal(err)
	}
	e.want(e.source(rev), "void DEP-000001")
	e.want(deposit()["doc_no"], "DEP-000002")

	// The register shows them.
	_, reg := e.call("GET", "/bank/accounts/"+a+"/register", nil)
	e.want(reg.([]any)[0].(obj)["doc_no"], "DEP-000002")

	// By year, from the settings page.
	e.ok("PUT", "/numbering", obj{"items": []obj{{"module": "bank", "type": "transfer", "prefix": "TRF-", "digits": 4, "yearly": true}}})
	e.want(e.ok("POST", "/bank/transfers", e.transfer(a, b, "2026-03-06"))["doc_no"], "TRF-2026-0001")

	// Many at once: no number twice, none skipped.
	var wg sync.WaitGroup
	bodies := make([]obj, 6)
	for i := range bodies {
		bodies[i] = e.entry(a, "2026-03-07", "1")
	}
	for _, body := range bodies {
		wg.Add(1)
		go func() { defer wg.Done(); e.call("POST", "/bank/transactions", body) }()
	}
	wg.Wait()

	// Cheques 7, 8 (void) and 11.
	for _, no := range []string{"7", "8", "11"} {
		w := e.entry(a, "2026-03-08", "-1")
		w["cheque_no"] = no
		tx := e.ok("POST", "/bank/transactions", w)
		if no == "8" {
			e.ok("POST", "/bank/transactions/"+tx["id"].(string)+"/void", nil)
		}
	}
	got, dups := e.check()
	e.want(got["bank.entry BNK-"], "BNK-000001..BNK-000012 n12 miss0 void BNK-000011")
	e.want(got["bank.deposit DEP-"], "DEP-000001..DEP-000002 n2 miss0 void DEP-000001")
	e.want(got["bank.transfer TRF-"], "TRF-000001..TRF-000001 n1 miss0")
	e.want(got["bank.transfer TRF-2026-"], "TRF-2026-0001..TRF-2026-0001 n1 miss0")
	e.want(got["cheque "], "7..11 n3 miss2 9-10 void 8")
	if j := got["journal JE-2026-"]; !strings.HasSuffix(j, "miss0") {
		t.Errorf("journal: %s", j)
	}
	if len(dups) != 0 {
		t.Errorf("duplicates: %v", dups)
	}
}

func (e *env) undeposited() (code string) {
	e.t.Helper()
	if err := e.db.QueryRow(`SELECT a.code FROM gl.account_roles r JOIN gl.accounts a ON a.id = r.account_id WHERE r.role = 'undeposited_funds'`).Scan(&code); err != nil {
		e.t.Fatal(err)
	}
	return code
}

func TestDuplicateVendorInvoices(t *testing.T) {
	e := newEnv(t)
	vendor := func(name string) string {
		return e.ok("POST", "/parties", obj{"type": "vendor", "name": name, "currency": "CAD"})["id"].(string)
	}
	bill := func(vendor, ref string) string {
		b := e.ok("POST", "/ap/bills", obj{"vendor_id": vendor, "vendor_ref": ref, "currency": "CAD", "bill_date": "2026-03-01",
			"due_date": "2026-03-31", "idempotency_key": e.key(), "lines": []obj{{"account_code": "6000", "qty": "1", "unit_price": "10"}}})
		for _, k := range []string{"id", "ID"} {
			if id, ok := b[k].(string); ok {
				return id
			}
		}
		t.Fatalf("bill %v", b)
		return ""
	}
	p, q := vendor("Paper Co"), vendor("Quill")
	bill(p, "A-77")
	second := bill(p, " #a-77 ")
	bill(q, "A-77")
	bill(p, "")
	bill(p, "")
	got, dups := e.check()
	if len(dups) != 1 || dups[0].(obj)["vendor"] != "Paper Co" || len(dups[0].(obj)["bills"].([]any)) != 2 {
		t.Fatalf("duplicates: %v", dups)
	}
	e.want(got["ap.bill BILL-"], "BILL-000001..BILL-000005 n5 miss0")
	e.ok("POST", "/ap/bills/"+second+"/void", obj{"reason": "twice"})
	if _, dups := e.check(); len(dups) != 0 {
		t.Fatalf("after voiding one: %v", dups)
	}
}

func TestPayRunNumbers(t *testing.T) {
	e := newEnv(t)
	e.ok("POST", "/payroll/employees", obj{"employee_no": "001", "first_name": "A", "last_name": "B",
		"province": "BC", "pay_frequency": 26, "pay_type": "salary", "annual_salary": "52000", "hire_date": "2025-01-01"})
	row := func() obj {
		for _, x := range e.ok("GET", "/numbering", nil)["items"].([]any) {
			if r := x.(obj); r["module"] == "payroll" {
				return r
			}
		}
		t.Fatal("no payroll row")
		return nil
	}
	if r := row(); r["yearly"] != true || r["digits"] != float64(3) || r["next"] != float64(1) || !strings.HasSuffix(fmt.Sprint(r["number"]), "-001") {
		t.Fatalf("before the first run: %v", r)
	}

	// A draft thrown away takes no number.
	e.ok("DELETE", "/payroll/runs/"+e.run("2026-01-16"), nil)
	one := e.run("2026-01-16")
	e.want(e.finalize(one), "PR-2026-001")
	two := e.run("2026-01-30")
	e.want(e.finalize(two), "PR-2026-002")
	e.want(e.source(e.ok("GET", "/payroll/runs/"+two, nil)["gl_entry_id"]), "PR-2026-002")

	// Reopened and finalized again: the same number.
	e.ok("POST", "/payroll/runs/"+two+"/reopen", nil)
	e.want(e.finalize(two), "PR-2026-002")

	// Reopened and dropped: void, and the number is not used again.
	e.ok("POST", "/payroll/runs/"+two+"/reopen", nil)
	e.ok("DELETE", "/payroll/runs/"+two, nil)
	e.want(e.ok("GET", "/payroll/runs/"+two, nil)["status"], "void")
	e.refused("payroll.run.void", "POST", "/payroll/runs/"+two+"/finalize", nil)
	e.refused("payroll.run.void", "DELETE", "/payroll/runs/"+two, nil)
	e.refused("payroll.run.not_finalized", "POST", "/payroll/runs/"+two+"/reopen", nil)
	e.want(e.finalize(e.run("2026-01-30")), "PR-2026-003")
	got, _ := e.check()
	e.want(got["payroll.run PR-2026-"], "PR-2026-001..PR-2026-003 n3 miss0 void PR-2026-002")
	var logged int
	if err := e.db.QueryRow(`SELECT count(*) FROM platform.audit_log WHERE action = 'payroll.run.void'`).Scan(&logged); err != nil || logged != 1 {
		t.Errorf("audit records: %d %v", logged, err)
	}
}

// TestBackfill runs the migrations' own statements on a company with history.
func TestBackfill(t *testing.T) {
	e := newEnv(t)
	a, _ := e.account("Operating")
	b, _ := e.account("Savings")
	late := e.ok("POST", "/bank/transactions", e.entry(a, "2026-03-09", "1"))["id"].(string)
	early := e.ok("POST", "/bank/transactions", e.entry(a, "2026-03-01", "2"))["id"].(string)
	e.ok("POST", "/bank/transactions/"+early+"/void", nil)
	move := e.ok("POST", "/bank/transfers", e.transfer(a, b, "2026-03-02"))["id"].(string)
	e.ok("POST", "/payroll/employees", obj{"employee_no": "001", "first_name": "A", "last_name": "B",
		"province": "BC", "pay_frequency": 26, "pay_type": "salary", "annual_salary": "52000", "hire_date": "2025-01-01"})
	run := e.run("2026-01-16")
	e.finalize(run)
	draft := e.run("2026-01-30")
	for _, m := range []struct {
		read func(string) ([]byte, error)
		name string
	}{{bankmig.FS.ReadFile, "0009_bank_numbers.sql"}, {paymig.FS.ReadFile, "0007_run_numbers.sql"}} {
		sqlText, err := m.read(m.name)
		if err != nil {
			t.Fatal(err)
		}
		up, down, _ := strings.Cut(string(sqlText), "-- +goose Down")
		if _, err := e.db.Exec(down + up); err != nil {
			t.Fatalf("%s again: %v", m.name, err)
		}
	}
	for id, want := range map[string]string{early: "BNK-000001", late: "BNK-000002", move: "TRF-000001"} {
		var no string
		if err := e.db.QueryRow(`SELECT doc_no FROM bank.transactions WHERE id = $1`, id).Scan(&no); err != nil || no != want {
			t.Errorf("%s: %s %v", want, no, err)
		}
	}
	e.want(e.ok("GET", "/payroll/runs/"+run, nil)["run_no"], "PR-2026-001")
	e.want(e.ok("GET", "/payroll/runs/"+draft, nil)["run_no"], "")
	// And the next ones go on from there.
	e.want(e.ok("POST", "/bank/transactions", e.entry(a, "2026-02-01", "1"))["doc_no"], "BNK-000003")
	e.want(e.finalize(draft), "PR-2026-002")
}
