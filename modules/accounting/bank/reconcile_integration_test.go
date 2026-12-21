package bank_test

import (
	"context"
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
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
	engsetup "citus/core/setup"
	"citus/core/testdb"
	"citus/modules/accounting/ap"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/bank"
)

type recFixture struct {
	t    *testing.T
	db   *platform.DB
	cid  platform.CompanyID
	bank *bank.Service
	ar   *ar.Service
	ap   *ap.Service
	n    int
}

// newRecFixture provisions a real company (full migrations, default chart,
// fiscal 2026 periods) on its own database.
func newRecFixture(t *testing.T) *recFixture {
	pool := testdb.Fresh(t)
	adm, err := engsetup.NewService(pool).CreateFirstAdmin(context.Background(),
		"owner@example.com", "correct-horse-battery-9", "Bank Books", "CAD")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	db := platform.NewDB(pool, platform.DBConfig{})
	glStore := gl_store.New()
	eng := engine.New(db, engine.WithCurrency(currency.NewService(currency_store.New())), engine.WithGLPoster(gl_service.NewService(glStore)), engine.WithGLReports(glStore))
	return &recFixture{t: t, db: db, cid: platform.CompanyID(adm.CompanyID),
		bank: bank.NewService(eng), ar: ar.NewService(eng), ap: ap.NewService(eng)}
}

func (f *recFixture) tx(fn func(tx platform.Tx) error) error {
	return f.db.InTx(context.Background(), f.cid, fn)
}

func (f *recFixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatalf("%v", err)
	}
}

func (f *recFixture) account(name, currency, opening string) bank.Account {
	var a bank.Account
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		a, err = f.bank.CreateAccount(context.Background(), tx, bank.AccountInput{
			Name: name, Currency: currency, OpeningBalance: rm(opening), OpeningDate: "2026-01-01"})
		return err
	}))
	// The list carries the GL code.
	f.must(f.tx(func(tx platform.Tx) error {
		list, err := f.bank.ListAccounts(context.Background(), tx, f.cid)
		for _, x := range list {
			if x.ID == a.ID {
				a = x
			}
		}
		return err
	}))
	return a
}

func (f *recFixture) bankTx(acc bank.Account, date, amount, counter string) {
	f.n++
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := f.bank.PostTransaction(context.Background(), tx, bank.TransactionInput{
			AccountID: acc.ID, Date: platform.Date(date), Description: fmt.Sprintf("tx %d", f.n),
			Amount: rm(amount), CounterAccount: counter, IdemKey: fmt.Sprintf("btx:%d", f.n)})
		return err
	}))
}

// receipt records an AR receipt; it lands in cash 1000 ("undeposited funds").
func (f *recFixture) receipt(date, amount string) error {
	f.n++
	return f.tx(func(tx platform.Tx) error {
		_, err := f.ar.RecordReceipt(context.Background(), tx, ar.PaymentInput{
			PaymentNo: fmt.Sprintf("R-%d", f.n), Currency: "CAD", PaymentDate: platform.Date(date),
			Amount: rm(amount), IdemKey: fmt.Sprintf("rcpt:%d", f.n)})
		return err
	})
}

func (f *recFixture) start(acc bank.Account, date, balance string) (bank.Reconciliation, error) {
	var r bank.Reconciliation
	err := f.tx(func(tx platform.Tx) error {
		var err error
		r, err = f.bank.StartReconciliation(context.Background(), tx, acc.ID, date, rm(balance))
		return err
	})
	return r, err
}

func (f *recFixture) report(id string) bank.RecReport {
	f.t.Helper()
	var rep bank.RecReport
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		rep, err = f.bank.ReconciliationReport(context.Background(), tx, id)
		return err
	}))
	return rep
}

func (f *recFixture) clear(id string, cleared bool, lines ...bank.RecLine) (bank.Reconciliation, error) {
	ids := make([]string, len(lines))
	for i, l := range lines {
		ids[i] = l.LineID
	}
	var r bank.Reconciliation
	err := f.tx(func(tx platform.Tx) error {
		var err error
		r, err = f.bank.SetCleared(context.Background(), tx, id, ids, cleared)
		return err
	})
	return r, err
}

func (f *recFixture) do(fn func(context.Context, platform.Tx, string) (bank.Reconciliation, error), id string) (bank.Reconciliation, error) {
	var r bank.Reconciliation
	err := f.tx(func(tx platform.Tx) error {
		var err error
		r, err = fn(context.Background(), tx, id)
		return err
	})
	return r, err
}

func wantRecCode(t *testing.T, label string, err error, code string) {
	t.Helper()
	re, ok := err.(*bank.RecError)
	if !ok {
		t.Errorf("%s: err = %v, want %s", label, err, code)
		return
	}
	if re.Code != code {
		t.Errorf("%s: code = %s (%s), want %s", label, re.Code, re.Message, code)
	}
}

// byAmount finds a line by its signed amount.
func byAmount(t *testing.T, lines []bank.RecLine, amount string) bank.RecLine {
	t.Helper()
	for _, l := range lines {
		if l.Amount.Equal(rm(amount)) {
			return l
		}
	}
	t.Fatalf("no line of %s in %+v", amount, lines)
	return bank.RecLine{}
}

func amounts(lines []bank.RecLine) string {
	s := make([]string, len(lines))
	for i, l := range lines {
		s[i] = l.Amount.String()
	}
	return strings.Join(s, ",")
}

func TestBankReconciliation(t *testing.T) {
	f := newRecFixture(t)
	svc := f.bank
	acc := f.account("Chequing", "CAD", "1000")
	f.bankTx(acc, "2026-03-02", "500", "4000")
	f.bankTx(acc, "2026-03-10", "-200", "6000")
	// Customer receipts land in cash 1000; the 250 is then deposited to the
	// bank (a bank transaction from 1000), the 100 is not deposited yet.
	f.must(f.receipt("2026-03-18", "250"))
	f.must(f.receipt("2026-03-21", "100"))
	f.bankTx(acc, "2026-03-20", "250", "1000")
	f.bankTx(acc, "2026-04-05", "300", "4000")

	// March statement: the bank has the opening, +500 and -200, not yet the receipt.
	r1, err := f.start(acc, "2026-03-31", "1300")
	f.must(err)
	if !r1.OpeningBalance.IsZero() || r1.Status != "draft" {
		t.Fatalf("first reconciliation: %+v", r1)
	}
	rep := f.report(r1.ID)
	if got := amounts(rep.Outstanding); got != "1000,500,-200,250" {
		t.Fatalf("candidates = %s, want opening, +500, -200 and the deposit (not April, not undeposited cash)", got)
	}

	t.Run("rules while drafting", func(t *testing.T) {
		_, err := f.start(acc, "2026-04-30", "0")
		wantRecCode(t, "second draft", err, "bank.recon.draft_exists")

		// A line dated after the statement cannot be ticked.
		var april bank.RecLine
		f.must(f.tx(func(tx platform.Tx) error {
			return tx.QueryRowContext(context.Background(), `
				SELECT l.id::text FROM gl.journal_lines l JOIN gl.journal_entries e ON e.id = l.entry_id
				JOIN gl.accounts a ON a.id = l.account_id
				WHERE a.code = $1 AND e.entry_date = '2026-04-05'`, acc.GLCode).Scan(&april.LineID)
		}))
		_, err = f.clear(r1.ID, true, april)
		wantRecCode(t, "after statement", err, "bank.recon.line_not_available")
		_, err = f.clear(r1.ID, true, bank.RecLine{LineID: "00000000-0000-0000-0000-0000000000aa"})
		wantRecCode(t, "unknown line", err, "bank.recon.line_not_available")
		// All or nothing: a good line goes back out with the bad one.
		r, err := f.clear(r1.ID, true, byAmount(t, rep.Outstanding, "500"), april)
		wantRecCode(t, "mixed", err, "bank.recon.line_not_available")
		if r, _ = f.do(recOf(svc), r1.ID); r.ClearedCount != 0 {
			t.Errorf("a failed clear left %d lines ticked", r.ClearedCount)
		}

		r, err = f.clear(r1.ID, true, byAmount(t, rep.Outstanding, "1000"), byAmount(t, rep.Outstanding, "500"))
		f.must(err)
		if r.Difference.String() != "-200" || r.ClearedDeposits.String() != "1500" {
			t.Errorf("after two ticks: deposits %s, difference %s; want 1500, -200", r.ClearedDeposits, r.Difference)
		}
		_, err = f.do(svc.CompleteReconciliation, r1.ID)
		wantRecCode(t, "unbalanced", err, "bank.recon.not_balanced")
	})

	t.Run("complete and report", func(t *testing.T) {
		r, err := f.clear(r1.ID, true, byAmount(t, rep.Outstanding, "-200"))
		f.must(err)
		if !r.Difference.IsZero() || r.ClearedWithdrawals.String() != "200" {
			t.Fatalf("balanced draft: %+v", r)
		}
		r, err = f.do(svc.CompleteReconciliation, r1.ID)
		f.must(err)
		if r.Status != "completed" || r.CompletedAt == "" {
			t.Fatalf("completed: %+v", r)
		}
		rep := f.report(r1.ID)
		if amounts(rep.Lines) != "1000,500,-200" || amounts(rep.Outstanding) != "250" {
			t.Errorf("report: cleared %s, outstanding %s", amounts(rep.Lines), amounts(rep.Outstanding))
		}
		// Book balance at 31 March = statement + outstanding deposits.
		if rep.BookBalance.String() != "1550" || rep.StatementBalance.Add(rep.OutstandingDeposits).Sub(rep.OutstandingPayments).String() != "1550" {
			t.Errorf("book %s, statement %s, outstanding +%s -%s", rep.BookBalance, rep.StatementBalance, rep.OutstandingDeposits, rep.OutstandingPayments)
		}
		_, err = f.clear(r1.ID, false, rep.Lines[0])
		wantRecCode(t, "edit completed", err, "bank.recon.not_draft")
	})

	var r2 bank.Reconciliation
	t.Run("next statement carries over", func(t *testing.T) {
		_, err := f.start(acc, "2026-03-31", "0")
		wantRecCode(t, "same date", err, "bank.recon.date_not_after_last")
		r2, err = f.start(acc, "2026-04-30", "1850")
		f.must(err)
		if r2.OpeningBalance.String() != "1300" {
			t.Errorf("opening = %s, want last statement's 1300", r2.OpeningBalance)
		}
		rep2 := f.report(r2.ID)
		if amounts(rep2.Outstanding) != "250,300" {
			t.Errorf("April candidates = %s, want the March and April deposits", amounts(rep2.Outstanding))
		}
		// A line reconciled in March cannot be ticked again.
		_, err = f.clear(r2.ID, true, byAmount(t, f.report(r1.ID).Lines, "500"))
		wantRecCode(t, "already reconciled", err, "bank.recon.line_not_available")
		_, err = f.clear(r2.ID, true, rep2.Outstanding...)
		f.must(err)
		r2, err = f.do(svc.CompleteReconciliation, r2.ID)
		f.must(err)
		// March's report still shows the March deposit as outstanding at 31 March.
		if got := amounts(f.report(r1.ID).Outstanding); got != "250" {
			t.Errorf("March outstanding after April = %s, want 250", got)
		}
	})

	t.Run("reopen and discard", func(t *testing.T) {
		_, err := f.do(svc.ReopenReconciliation, r1.ID)
		wantRecCode(t, "reopen older", err, "bank.recon.not_latest")
		r, err := f.do(svc.ReopenReconciliation, r2.ID)
		f.must(err)
		if r.Status != "draft" || r.ClearedCount != 2 {
			t.Fatalf("reopened: %+v", r)
		}
		f.must(f.tx(func(tx platform.Tx) error { return svc.DiscardReconciliation(context.Background(), tx, r2.ID) }))
		_, err = f.do(recOf(svc), r2.ID)
		wantRecCode(t, "discarded", err, "bank.recon.not_found")
		// Its lines are free again, and March is now the latest.
		r3, err := f.start(acc, "2026-04-30", "1850")
		f.must(err)
		if got := amounts(f.report(r3.ID).Outstanding); got != "250,300" {
			t.Errorf("after discard, candidates = %s", got)
		}
		f.must(f.tx(func(tx platform.Tx) error { return svc.DiscardReconciliation(context.Background(), tx, r3.ID) }))
		_, err = f.do(svc.ReopenReconciliation, r1.ID)
		f.must(err)
	})

	t.Run("update statement", func(t *testing.T) {
		r, err := f.tx2(func(tx platform.Tx) (bank.Reconciliation, error) {
			return svc.UpdateStatement(context.Background(), tx, r1.ID, "2026-03-30", rm("1300"))
		})
		f.must(err)
		if r.StatementDate != "2026-03-30" || !r.Difference.IsZero() {
			t.Errorf("updated: %+v", r)
		}
	})

	t.Run("history", func(t *testing.T) {
		var list []bank.Reconciliation
		f.must(f.tx(func(tx platform.Tx) error {
			var err error
			list, err = svc.ListReconciliations(context.Background(), tx, acc.ID)
			return err
		}))
		if len(list) != 1 || list[0].ID != r1.ID || list[0].Status != "draft" {
			t.Errorf("history = %+v", list)
		}
	})
}

// TestBankAccountOpenToManualEntries pins the posting rule of bank accounts:
// the bank module owns them, but any source may post (a manual entry for a
// shareholder loan deposited, as in QuickBooks / Sage), and the balance and
// the reconciliation read those lines too. AR / AP control accounts stay
// closed to manual entries.
func TestBankAccountOpenToManualEntries(t *testing.T) {
	f := newRecFixture(t)
	acc := f.account("Chequing", "CAD", "0")
	post := func(key, debitAcct, creditAcct string) error {
		return f.tx(func(tx platform.Tx) error {
			_, err := gl_service.NewService(gl_store.New()).Post(context.Background(), tx, glapi.PostRequest{
				IdempotencyKey: key, Source: glapi.SourceRef{Module: "gl", ID: "manual"},
				EntryDate: "2026-03-01", EntryType: glapi.EntryNormal,
				Lines: []glapi.Line{
					{AccountCode: debitAcct, Debit: rm("1500"), BaseDebit: rm("1500"), Currency: "CAD", Rate: rm("1")},
					{AccountCode: creditAcct, Credit: rm("1500"), BaseCredit: rm("1500"), Currency: "CAD", Rate: rm("1")},
				}})
			return err
		})
	}
	// Shareholder loan deposited straight into the bank account.
	f.must(post("manual:loan", acc.GLCode, "3200"))
	// AR's control account is still posted by AR only.
	if err := post("manual:ar", "1200", "4000"); err == nil || !strings.Contains(err.Error(), "control account") {
		t.Fatalf("manual entry to AR control: err = %v, want refused", err)
	}
	f.must(f.receipt("2026-03-01", "75"))
	f.bankTx(acc, "2026-03-02", "75", "1000") // deposit the receipt
	var bal string
	f.must(f.tx(func(tx platform.Tx) error {
		list, err := f.bank.ListAccounts(context.Background(), tx, f.cid)
		for _, a := range list {
			if a.ID == acc.ID {
				bal = a.Balance.String()
			}
		}
		return err
	}))
	if bal != "1575" {
		t.Errorf("bank balance = %s, want 1575 (manual 1500 + deposit 75)", bal)
	}
	// The manual line is on the reconciliation like any other.
	r, err := f.start(acc, "2026-03-31", "1575")
	f.must(err)
	rep := f.report(r.ID)
	found := false
	for _, l := range append(rep.Lines, rep.Outstanding...) {
		if l.Amount.String() == "1500" {
			found = true
		}
	}
	if !found {
		t.Errorf("reconciliation lines %+v / outstanding %+v lack the manual 1500", rep.Lines, rep.Outstanding)
	}
}

func TestReconciliationHTTP(t *testing.T) {
	f := newRecFixture(t)
	acc := f.account("Chequing", "CAD", "100")
	router := chi.NewRouter()
	bank.NewServer(f.bank, f.db).Register(router)
	base := "/api/c/" + string(f.cid) + "/bank"
	do := func(method, path, body string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, base+path, strings.NewReader(body)))
		var obj map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &obj)
		return rec.Code, obj
	}
	code, r := do("POST", "/accounts/"+acc.ID+"/reconciliations", `{"statement_date":"2026-01-31","statement_balance":"100"}`)
	if code != 201 {
		t.Fatalf("start: %d %v", code, r)
	}
	id := r["id"].(string)
	if code, obj := do("POST", "/reconciliations/"+id+"/complete", ""); code != 422 || obj["code"] != "bank.recon.not_balanced" {
		t.Errorf("complete unbalanced: %d %v", code, obj)
	}
	_, rep := do("GET", "/reconciliations/"+id, "")
	out := rep["outstanding"].([]any)
	line := out[0].(map[string]any)["line_id"].(string)
	if code, obj := do("POST", "/reconciliations/"+id+"/clear", `{"line_ids":["`+line+`"],"cleared":true}`); code != 200 || obj["difference"] != "0" {
		t.Errorf("clear: %d %v", code, obj)
	}
	if code, obj := do("POST", "/reconciliations/"+id+"/complete", ""); code != 200 || obj["status"] != "completed" {
		t.Errorf("complete: %d %v", code, obj)
	}
	if code, obj := do("GET", "/reconciliations/not-a-uuid", ""); code != 404 || obj["code"] != "bank.recon.not_found" {
		t.Errorf("unknown: %d %v", code, obj)
	}
	if code, obj := do("POST", "/accounts/"+acc.ID+"/reconciliations", `{"statement_date":"2026-02-28","statement_balance":"x"}`); code != 422 || obj["code"] != "bank.recon.bad_balance" {
		t.Errorf("bad balance: %d %v", code, obj)
	}
	if code, obj := do("POST", "/accounts/"+acc.ID+"/reconciliations", `{"statement_date":"2026-02-28","statement_balance":"100","service_charge":"abc","service_charge_account":"6000"}`); code != 422 || obj["code"] != "bank.recon.bad_adjustment" {
		t.Errorf("bad adjustment: %d %v", code, obj)
	}
	if code, list := do("GET", "/accounts/"+acc.ID+"/reconciliations", ""); code != 200 || list != nil {
		// list is an array; decoding into a map fails and leaves nil
		t.Errorf("history: %d", code)
	}
}

// recOf adapts the report call to the (ctx, tx, id) → Reconciliation shape.
func recOf(svc *bank.Service) func(context.Context, platform.Tx, string) (bank.Reconciliation, error) {
	return func(ctx context.Context, tx platform.Tx, id string) (bank.Reconciliation, error) {
		rep, err := svc.ReconciliationReport(ctx, tx, id)
		return rep.Reconciliation, err
	}
}

func (f *recFixture) tx2(fn func(tx platform.Tx) (bank.Reconciliation, error)) (bank.Reconciliation, error) {
	var r bank.Reconciliation
	err := f.tx(func(tx platform.Tx) error {
		var err error
		r, err = fn(tx)
		return err
	})
	return r, err
}

func rm(s string) platform.Money {
	v, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic(s)
	}
	return v
}

// TestReconciliationAdjustments: service charge and interest from the
// statement are posted on completion and cleared by that statement (never
// left outstanding); reopening reverses them inside the same statement and
// completing again re-posts them; the next statement starts clean.
func TestReconciliationAdjustments(t *testing.T) {
	f := newRecFixture(t)
	acc := f.account("Chequing", "CAD", "100") // +100 on 2026-01-01
	f.bankTx(acc, "2026-01-10", "50", "4000")  // +50
	adj := bank.Adjustments{ServiceCharge: rm("5"), ServiceChargeAccount: "6000",
		InterestEarned: rm("2"), InterestAccount: "4000"}
	startAdj := func(date, bal string, a bank.Adjustments) (bank.Reconciliation, error) {
		return f.tx2(func(tx platform.Tx) (bank.Reconciliation, error) {
			return f.bank.StartReconciliation(context.Background(), tx, acc.ID, date, rm(bal), a)
		})
	}

	// Validation.
	_, err := startAdj("2026-01-31", "147", bank.Adjustments{ServiceCharge: rm("5")})
	wantRecCode(t, "charge without account", err, "bank.recon.adjustment_account_required")
	_, err = startAdj("2026-01-31", "147", bank.Adjustments{ServiceCharge: rm("5"), ServiceChargeAccount: "4000"})
	wantRecCode(t, "charge to an income account", err, "bank.recon.bad_adjustment_account")
	_, err = startAdj("2026-01-31", "147", bank.Adjustments{InterestEarned: rm("-2"), InterestAccount: "4000"})
	wantRecCode(t, "negative interest", err, "bank.recon.bad_adjustment")

	// Statement: 100 + 50 - 5 fee + 2 interest = 147.
	r, err := startAdj("2026-01-31", "147", adj)
	f.must(err)
	rep := f.report(r.ID)
	r, err = f.clear(r.ID, true, rep.Outstanding...)
	f.must(err)
	if !r.Difference.IsZero() || !r.AdjustedBalance.Equal(rm("147")) {
		t.Fatalf("before completion: adjusted %s difference %s", r.AdjustedBalance, r.Difference)
	}
	check := func(label string, wantLines string, wantBook string) {
		t.Helper()
		rep := f.report(r.ID)
		if amounts(rep.Lines) != wantLines || len(rep.Outstanding) != 0 || !rep.Difference.IsZero() ||
			!rep.BookBalance.Equal(rm(wantBook)) {
			t.Errorf("%s: lines [%s] (want [%s]) outstanding [%s] difference %s book %s (want %s)",
				label, amounts(rep.Lines), wantLines, amounts(rep.Outstanding), rep.Difference, rep.BookBalance, wantBook)
		}
		// Book = statement + outstanding deposits - outstanding withdrawals.
		if rep.Status == "completed" && !rep.BookBalance.Equal(rep.StatementBalance.Add(rep.OutstandingDeposits).Sub(rep.OutstandingPayments)) {
			t.Errorf("%s: book %s != statement %s + outstanding", label, rep.BookBalance, rep.StatementBalance)
		}
	}
	r, err = f.do(f.bank.CompleteReconciliation, r.ID)
	f.must(err)
	check("completed", "100,50,-5,2", "147")
	if !r.ClearedBalance.Equal(rm("147")) || !r.AdjustedBalance.Equal(rm("147")) {
		t.Errorf("completed: cleared %s adjusted %s, want 147", r.ClearedBalance, r.AdjustedBalance)
	}

	// Reopen: the adjustments are reversed inside this statement (net zero)
	// and count as pending again.
	r, err = f.do(f.bank.ReopenReconciliation, r.ID)
	f.must(err)
	if r.Status != "draft" || !r.Difference.IsZero() {
		t.Fatalf("reopened: status %s difference %s", r.Status, r.Difference)
	}
	check("reopened", "100,50,-5,2,5,-2", "150")
	// ...and it can be completed again (fresh postings, not an idempotency clash).
	r, err = f.do(f.bank.CompleteReconciliation, r.ID)
	if err != nil {
		t.Fatalf("complete again: %v", err)
	}
	check("completed again", "100,50,-5,2,5,-2,-5,2", "147")

	// Next statement: nothing happened, so it balances with nothing to tick.
	next, err := f.start(acc, "2026-02-28", "147")
	f.must(err)
	if rep := f.report(next.ID); len(rep.Outstanding) != 0 || !rep.Difference.IsZero() {
		t.Errorf("next statement: outstanding [%s] difference %s", amounts(rep.Outstanding), rep.Difference)
	}
	if _, err := f.do(f.bank.CompleteReconciliation, next.ID); err != nil {
		t.Errorf("complete next: %v", err)
	}
}
