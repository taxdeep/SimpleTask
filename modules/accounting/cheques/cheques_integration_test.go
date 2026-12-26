package cheques_test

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
	"citus/modules/accounting/bank"
	bankmig "citus/modules/accounting/bank/migrations"
	"citus/modules/accounting/cheques"
	"citus/modules/accounting/tax"
	tax_store "citus/modules/accounting/tax/store"
	"citus/modules/payroll"
)

type env struct {
	t      *testing.T
	db     *sql.DB
	cid    string
	router *chi.Mux
	seq    int
}

// newEnv provisions a company with the real routes of every module that
// writes cheques.
func newEnv(t *testing.T) *env {
	pool := testdb.Fresh(t)
	adm, err := setup.NewService(pool).CreateFirstAdmin(context.Background(),
		"owner@example.com", "correct-horse-battery-9", "Cheque Books", "CAD")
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
		engine.WithCurrency(currencytest.Identity{}), engine.WithTax(tax.NewCalculator(tax_store.New())))
	log := audit.NewService(platform_store.New())
	r := chi.NewRouter()
	parties.NewServer(parties.NewService(), db).Register(r)
	ap.NewServer(ap.NewService(eng), db).Register(r)
	bank.NewServer(bank.NewService(eng), db).Register(r)
	payroll.NewServer(payroll.NewService(eng, log, cipher), db).Register(r)
	cheques.NewServer(cheques.NewService(log), db).Register(r)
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

func (e *env) ok(method, path string, body any) map[string]any {
	e.t.Helper()
	code, out := e.call(method, path, body)
	if code >= 300 {
		e.t.Fatalf("%s %s: %d %v", method, path, code, out)
	}
	m, _ := out.(map[string]any)
	return m
}

func (e *env) refused(code, method, path string, body any) string {
	e.t.Helper()
	status, out := e.call(method, path, body)
	m, _ := out.(map[string]any)
	if status != 422 || m["code"] != code {
		e.t.Fatalf("%s %s: %d %v, want 422 %s", method, path, status, out, code)
	}
	return fmt.Sprint(m["message"])
}

func (e *env) key() string { e.seq++; return fmt.Sprint("k", e.seq) }

func (e *env) account(name, kind string) (id, code string) {
	e.t.Helper()
	a := e.ok("POST", "/bank/accounts", map[string]any{"name": name, "currency": "CAD", "opening_balance": "0", "kind": kind})
	return a["id"].(string), a["gl_code"].(string)
}

func (e *env) payment(account, vendor, no, amount string) map[string]any {
	return map[string]any{"vendor_id": vendor, "currency": "CAD", "payment_date": "2026-03-02", "amount": amount,
		"account_code": account, "method": "cheque", "reference": no, "idempotency_key": e.key()}
}

func (e *env) withdrawal(accountID, no, amount string) map[string]any {
	return map[string]any{"account_id": accountID, "date": "2026-03-03", "description": "Landlord", "amount": amount,
		"counter_account": "6000", "cheque_no": no, "idempotency_key": e.key()}
}

func (e *env) next(account string) string {
	e.t.Helper()
	_, out := e.call("GET", "/cheques/books", nil)
	for _, x := range out.([]any) {
		if b := x.(map[string]any); b["account"] == account {
			return b["next"].(string)
		}
	}
	e.t.Fatalf("no book for %s: %v", account, out)
	return ""
}

func (e *env) wantNext(account, want string) {
	e.t.Helper()
	if n := e.next(account); n != want {
		e.t.Fatalf("next cheque of %s is %q, want %q", account, n, want)
	}
}

// register returns the cheques of an account by number.
func (e *env) register(account string) map[string]map[string]any {
	e.t.Helper()
	out := map[string]map[string]any{}
	for _, x := range e.ok("GET", "/cheques?limit=500&account="+account, nil)["items"].([]any) {
		c := x.(map[string]any)
		out[c["number"].(string)] = c
	}
	return out
}

func (e *env) wantStatus(account, number, want string) map[string]any {
	e.t.Helper()
	c := e.register(account)[number]
	if c == nil || c["status"] != want {
		e.t.Fatalf("cheque %s: %v, want %s", number, c, want)
	}
	return c
}

func TestChequesAcrossDocuments(t *testing.T) {
	e := newEnv(t)
	bankID, code := e.account("Operating", "bank")
	otherID, other := e.account("Savings", "bank")
	cardID, card := e.account("Visa", "credit_card")
	vendor := e.ok("POST", "/parties", map[string]any{"type": "vendor", "name": "Paper Co", "currency": "CAD"})["id"].(string)

	e.wantNext(code, "") // no cheque yet
	pay := e.ok("POST", "/ap/payments", e.payment(code, vendor, " 000123 ", "50"))["ID"].(string)
	e.wantNext(code, "000124")
	c := e.wantStatus(code, "000123", "issued")
	if c["payee"] != "Paper Co" || c["amount"] != "50.0000" || c["doc_id"] != pay || c["source"] != "ap" {
		t.Fatalf("registered as %v", c)
	}

	// The same number, however it is written and whatever writes it.
	if msg := e.refused("cheque.number_taken", "POST", "/ap/payments", e.payment(code, vendor, "123", "10")); !strings.Contains(msg, "Paper Co") {
		t.Errorf("message does not say who used it: %s", msg)
	}
	e.refused("cheque.number_taken", "POST", "/bank/transactions", e.withdrawal(bankID, "0123", "-10"))
	e.refused("cheque.bad_number", "POST", "/ap/payments", e.payment(code, vendor, "CHQ-9", "10"))
	e.refused("cheque.bad_number", "POST", "/ap/payments", e.payment(code, vendor, "000", "10"))
	e.refused("cheque.not_bank", "POST", "/ap/payments", e.payment(card, vendor, "9", "10"))
	e.refused("cheque.not_bank", "POST", "/bank/transactions", e.withdrawal(cardID, "9", "-10"))
	e.refused("bank.cheque_deposit", "POST", "/bank/transactions", e.withdrawal(bankID, "9", "10"))
	// Another account has its own numbers; another method and no number at
	// all are not registered.
	e.ok("POST", "/bank/transactions", e.withdrawal(otherID, "123", "-10"))
	e.wantNext(other, "124")
	wire := e.payment(code, vendor, "000123", "10")
	wire["method"] = "transfer"
	e.ok("POST", "/ap/payments", wire)
	e.ok("POST", "/ap/payments", e.payment(code, vendor, "", "10"))
	e.wantNext(code, "000124")

	// A refused document leaves nothing behind.
	if n := len(e.register(code)); n != 1 {
		t.Fatalf("%d cheques registered, want 1", n)
	}

	// Voided: the number stays used.
	e.ok("POST", "/ap/payments/"+pay+"/void", map[string]any{"reason": "torn"})
	void := e.wantStatus(code, "000123", "void")
	e.refused("cheque.number_taken", "POST", "/ap/payments", e.payment(code, vendor, "123", "10"))
	tx := e.ok("POST", "/bank/transactions", e.withdrawal(bankID, "000124", "-75"))
	if tx["reference"] != "000124" {
		t.Errorf("reference = %v", tx["reference"])
	}
	_, reg := e.call("GET", "/bank/accounts/"+bankID+"/register", nil)
	if l := reg.([]any)[0].(map[string]any); l["cheque_no"] != "000124" {
		t.Errorf("bank register line: %v", l)
	}
	e.ok("POST", "/bank/transactions/"+tx["id"].(string)+"/void", nil)
	e.wantStatus(code, "000124", "void")

	// Spoiled forms, a lower number, and what comes next.
	spoil := func(no string) map[string]any {
		return map[string]any{"account": code, "number": no, "date": "2026-03-04", "memo": "printer jam"}
	}
	e.ok("POST", "/cheques/spoiled", spoil("000126"))
	e.wantNext(code, "000127")
	e.ok("POST", "/ap/payments", e.payment(code, vendor, "000125", "10"))
	e.wantNext(code, "000127")
	e.refused("cheque.number_taken", "POST", "/cheques/spoiled", spoil("125"))
	bad := spoil("200")
	bad["date"] = "soon"
	e.refused("cheque.bad_date", "POST", "/cheques/spoiled", bad)

	// A new book; used numbers are stepped over.
	e.refused("cheque.number_taken", "PUT", "/cheques/books/"+code, map[string]any{"next": "125"})
	e.ok("PUT", "/cheques/books/"+code, map[string]any{"next": "000122"})
	e.ok("POST", "/ap/payments", e.payment(code, vendor, "000122", "10"))
	e.wantNext(code, "000127")

	// Only a void number can be given free.
	e.refused("cheque.not_void", "DELETE", "/cheques/"+e.wantStatus(code, "000125", "issued")["id"].(string), nil)
	e.ok("DELETE", "/cheques/"+void["id"].(string), nil)
	e.refused("cheque.not_found", "DELETE", "/cheques/"+void["id"].(string), nil)
	e.ok("POST", "/ap/payments", e.payment(code, vendor, "123", "10"))
	var logged int
	if err := e.db.QueryRow(`SELECT count(*) FROM platform.audit_log WHERE action IN ('cheque.set_next', 'cheque.release')`).Scan(&logged); err != nil || logged != 2 {
		t.Errorf("audit records: %d %v", logged, err)
	}

	p := e.ok("GET", "/cheques?status=void&account="+code, nil)
	if p["total"] != float64(2) {
		t.Errorf("void cheques: %v", p)
	}
	if p := e.ok("GET", "/cheques?q=paper&limit=1&account="+code, nil); p["total"] != float64(3) || len(p["items"].([]any)) != 1 {
		t.Errorf("search by payee: %v", p)
	}

	// Two people take the next number at once: one gets it.
	bodies := []map[string]any{e.payment(code, vendor, "000127", "11"), e.withdrawal(bankID, "127", "-11")}
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, path := range []string{"/ap/payments", "/bank/transactions"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = e.call("POST", path, bodies[i])
		}()
	}
	wg.Wait()
	if codes[0]+codes[1] != 201+422 {
		t.Errorf("concurrent use of one number: %v", codes)
	}
}

func TestPayrollCheques(t *testing.T) {
	e := newEnv(t)
	bankID, code := e.account("Operating", "bank")
	for _, no := range []string{"E1", "E2"} {
		e.ok("POST", "/payroll/employees", map[string]any{"employee_no": no, "first_name": "Emp", "last_name": no,
			"province": "BC", "pay_frequency": 26, "pay_type": "salary", "annual_salary": "52000", "hire_date": "2025-01-01"})
	}
	newRun := func(date string) map[string]any {
		return e.ok("POST", "/payroll/runs", map[string]any{"pay_frequency": 26, "period_start": "2026-01-01",
			"period_end": "2026-01-14", "pay_date": date, "allow_overlap": true})
	}
	run := newRun("2026-01-16")
	path := "/payroll/runs/" + run["id"].(string)
	line := func(i int) map[string]any { return run["lines"].([]any)[i].(map[string]any) }
	pays := func(account, a, b string) map[string]any {
		return map[string]any{"cheque_account": account, "payments": []map[string]any{
			{"line_id": line(0)["id"], "method": "cheque", "ref": a}, {"line_id": line(1)["id"], "method": "cheque", "ref": b}}}
	}
	e.ok("POST", "/bank/transactions", e.withdrawal(bankID, "100", "-5"))

	// A draft is checked, but takes no number yet.
	e.refused("cheque.number_taken", "PUT", path+"/payments", pays(code, "100", "101"))
	e.refused("cheque.bad_account", "PUT", path+"/payments", pays("9999", "101", "102"))
	e.refused("payroll.payment.duplicate_cheque", "PUT", path+"/payments", pays(code, "101", "101"))
	e.ok("PUT", path+"/payments", pays(code, "101", "102"))
	e.wantNext(code, "101")
	run = e.ok("POST", path+"/finalize?allow_overlap=true", nil)
	e.wantNext(code, "103")
	c := e.wantStatus(code, "101", "issued")
	if c["payee"] != "" || c["amount"] != "" || c["source"] != "payroll" || c["doc_id"] != run["id"] {
		t.Fatalf("a pay cheque shows %v", c)
	}
	if msg := e.refused("cheque.number_taken", "POST", "/bank/transactions", e.withdrawal(bankID, "101", "-5")); strings.Contains(msg, "Emp") {
		t.Errorf("message names the employee: %s", msg)
	}

	// The two cheques were handed out the other way round; then one is
	// written again.
	e.ok("PUT", path+"/payments", pays(code, "102", "101"))
	e.wantStatus(code, "101", "issued")
	e.wantStatus(code, "102", "issued")
	e.ok("PUT", path+"/payments", pays(code, "103", "101"))
	e.wantStatus(code, "102", "void")
	e.wantStatus(code, "103", "issued")

	// The withdrawal of a pay cheque is that cheque, not a second one.
	net := line(0)["net"].(string)
	tx := e.ok("POST", "/bank/transactions", e.withdrawal(bankID, "103", "-"+net))
	if c := e.wantStatus(code, "103", "issued"); c["entry_id"] != tx["gl_entry_id"] || c["amount"] != "" {
		t.Errorf("paid cheque: %v", c)
	}
	e.refused("cheque.number_taken", "POST", "/bank/transactions", e.withdrawal(bankID, "103", "-"+net))
	e.ok("POST", "/bank/transactions/"+tx["id"].(string)+"/void", nil)
	if c := e.wantStatus(code, "103", "issued"); c["entry_id"] != "" {
		t.Errorf("after voiding the withdrawal: %v", c)
	}

	// Reopened: void, still held for the same run.
	e.ok("POST", path+"/reopen", nil)
	e.wantStatus(code, "101", "void")
	e.wantStatus(code, "103", "void")
	e.refused("cheque.number_taken", "POST", "/bank/transactions", e.withdrawal(bankID, "103", "-5"))
	e.ok("POST", path+"/finalize?allow_overlap=true", nil)
	e.wantStatus(code, "101", "issued")
	e.wantStatus(code, "102", "void")
	e.wantStatus(code, "103", "issued")

	// The next run starts on the same account.
	if r := newRun("2026-01-30"); r["cheque_account"] != code {
		t.Errorf("cheque account of the next run: %v", r["cheque_account"])
	}
}

// TestBackfill runs the migration's own statements on a company that already
// paid vendors by cheque.
func TestBackfill(t *testing.T) {
	e := newEnv(t)
	_, code := e.account("Operating", "bank")
	vendor := e.ok("POST", "/parties", map[string]any{"type": "vendor", "name": "Paper Co", "currency": "CAD"})["id"].(string)
	b, err := bankmig.FS.ReadFile("0008_bank_cheques.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, _ := strings.Cut(string(b), "-- +goose Down")
	first := e.ok("POST", "/ap/payments", e.payment(code, vendor, "000041", "10"))["ID"].(string)
	e.ok("POST", "/ap/payments/"+first+"/void", map[string]any{"reason": "x"})
	var ids []string
	for i := range 4 {
		ids = append(ids, e.ok("POST", "/ap/payments", e.payment(code, vendor, fmt.Sprint(50+i), "10"))["ID"].(string))
	}
	// As it could have been typed before there was a register.
	for i, ref := range []string{"41", "CHQ-7", "000", "123456789012345"} {
		if _, err := e.db.Exec(`UPDATE ap.payments SET reference = $1 WHERE id = $2`, ref, ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.db.Exec(down + up); err != nil {
		t.Fatalf("migrate again: %v", err)
	}
	reg := e.register(code)
	if len(reg) != 1 || reg["41"] == nil || reg["41"]["status"] != "issued" || reg["41"]["payee"] != "Paper Co" {
		t.Fatalf("backfilled %v", reg)
	}
	e.wantNext(code, "42")
}
