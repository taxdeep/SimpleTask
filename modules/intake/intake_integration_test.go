package intake_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"citus/core/attachments"
	"citus/core/audit"
	"citus/core/contracts"
	"citus/core/currency"
	currency_store "citus/core/currency/store"
	"citus/core/engine"
	"citus/core/engineapi"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
	platform_store "citus/core/platform/store"
	engsetup "citus/core/setup"
	"citus/core/testdb"
	"citus/modules/accounting/ap"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/bank"
	"citus/modules/accounting/books"
	"citus/modules/accounting/tax"
	tax_store "citus/modules/accounting/tax/store"
	"citus/modules/ai"
	"citus/modules/intake"
)

// TestMain also plays the poppler programs: the tests run this binary as
// pdftotext and pdftoppm. The "PDF" is text after its first line; a page
// starting with "scan" is a picture.
func TestMain(m *testing.M) {
	if os.Getenv("INTAKE_FAKE_TOOL") == "" {
		os.Setenv("INTAKE_FAKE_TOOL", "1")
		os.Exit(m.Run())
	}
	args := os.Args[1:]
	file := args[len(args)-2]
	b, err := os.ReadFile(file)
	if err != nil {
		os.Exit(9)
	}
	_, text, _ := strings.Cut(string(b), "\n")
	if strings.Contains(text, "LOCKED") {
		fmt.Fprintln(os.Stderr, "Command Line Error: Incorrect password")
		os.Exit(1)
	}
	if slices.Contains(args, "-jpeg") {
		for i := range strings.Split(text, "\f") {
			_ = os.WriteFile(fmt.Sprintf("%s-%02d.jpg", args[len(args)-1], i+1), []byte("jpeg"), 0o600)
		}
		os.Exit(0)
	}
	if strings.HasPrefix(text, "scan") {
		text = strings.Repeat("\f", strings.Count(text, "\f")+1)
	}
	fmt.Print(text)
	os.Exit(0)
}

func pdf(pages ...string) []byte { return []byte("%PDF-1.4\n" + strings.Join(pages, "\f")) }

// model is a stand-in for an OpenAI-compatible service.
type model struct {
	mu    sync.Mutex
	asked []string // what each question said
	reply func(n int, q string) (status int, text string)
	srv   *httptest.Server
}

func newModel(t *testing.T, reply func(n int, q string) (int, string)) *model {
	m := &model{reply: reply}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer sk-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		m.mu.Lock()
		m.asked = append(m.asked, string(b))
		n := len(m.asked)
		m.mu.Unlock()
		status, text := m.reply(n, string(b))
		w.WriteHeader(status)
		if status != http.StatusOK {
			fmt.Fprintf(w, `{"error":{"message":%q}}`, text)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]string{"content": text}, "finish_reason": "stop"}},
			"usage":   map[string]int{"prompt_tokens": 1000, "completion_tokens": 100}})
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *model) questions() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.asked)
}

type fixture struct {
	t     *testing.T
	db    *platform.DB
	eng   engineapi.Engine
	cid   platform.CompanyID
	uid   platform.UserID
	svc   *intake.Service
	ai    *ai.Service
	bank  *bank.Service
	ar    *ar.Service
	ap    *ap.Service
	files string
	n     int
}

var migrating sync.Mutex

func setup(t *testing.T, m *model) *fixture {
	t.Parallel()
	pool := func() *sql.DB {
		migrating.Lock() // goose keeps its settings in globals
		defer migrating.Unlock()
		return testdb.Fresh(t)
	}()
	adm, err := engsetup.NewService(pool).CreateFirstAdmin(context.Background(), "owner@example.com", "correct-horse-battery-9", "Intake", "CAD")
	if err != nil {
		t.Fatal(err)
	}
	db := platform.NewDB(pool, platform.DBConfig{})
	gls := gl_store.New()
	eng := engine.New(db, engine.WithCurrency(currency.NewService(currency_store.New())), engine.WithGLPoster(gl_service.NewService(gls)),
		engine.WithGLReports(gls), engine.WithTax(tax.NewCalculator(tax_store.New())))
	f := &fixture{t: t, db: db, eng: eng, cid: platform.CompanyID(adm.CompanyID), uid: platform.UserID(adm.UserID), bank: bank.NewService(eng), ar: ar.NewService(eng), ap: ap.NewService(eng), files: t.TempDir()}
	var own ai.ServerModel
	if m != nil {
		own = ai.ServerModel{BaseURL: m.srv.URL + "/v1/", Key: "sk-test", Model: "test-model"}
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	auditSvc := audit.NewService(platform_store.New())
	f.ai = ai.NewService(db, nil, auditSvc, own, intake.AIFeature)
	f.ai.RetryWait = time.Millisecond
	booksSvc := books.New(eng, f.ar, f.ap, f.bank)
	f.ai.Offer(booksSvc.Actions()...)
	f.svc = intake.NewService(db, booksSvc, attachments.NewStore(f.files), auditSvc,
		f.ai, f.ai, intake.Tools{PDFToText: self, PDFToPPM: self})
	f.allow(ai.Settings{Enabled: true, MonthlyTokens: 1_000_000})
	return f
}

// allow sets what the company lets AI do.
func (f *fixture) allow(set ai.Settings) {
	f.t.Helper()
	f.tx(func(tx platform.Tx) error {
		_, err := f.ai.SaveSettings(context.Background(), tx, set)
		return err
	})
}

func (f *fixture) try(fn func(tx platform.Tx) error) error {
	return f.db.InTx(context.Background(), f.cid, fn)
}

func (f *fixture) tx(fn func(tx platform.Tx) error) {
	f.t.Helper()
	if err := f.try(fn); err != nil {
		f.t.Fatal(err)
	}
}

func m(s string) platform.Money {
	v, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic(s)
	}
	return v
}

func (f *fixture) account(name, number, kind, opening string) string {
	f.t.Helper()
	var id string
	f.tx(func(tx platform.Tx) error {
		a, err := f.bank.CreateAccount(context.Background(), tx, bank.AccountInput{Name: name, AccountNumber: number, Kind: kind,
			Currency: "CAD", OpeningBalance: m(opening), OpeningDate: "2026-01-01"})
		id = a.ID
		return err
	})
	return id
}

func (f *fixture) party(typ, name string) string {
	f.t.Helper()
	var id string
	f.tx(func(tx platform.Tx) error {
		return tx.QueryRowContext(context.Background(), `INSERT INTO parties.parties (company_id, party_type, name) VALUES ($1, $2, $3) RETURNING id::text`,
			string(f.cid), typ, name).Scan(&id)
	})
	return id
}

// upload stores and reads a file at once.
func (f *fixture) upload(name, account string, b []byte) intake.Review {
	f.t.Helper()
	id, err := f.svc.Upload(context.Background(), f.cid, "", name, b, account)
	if err != nil {
		f.t.Fatal(err)
	}
	f.svc.Process(context.Background(), f.cid, id)
	return f.get(id)
}

func (f *fixture) get(id string) (r intake.Review) {
	f.t.Helper()
	f.tx(func(tx platform.Tx) (err error) {
		r, err = f.svc.Get(context.Background(), tx, id)
		return err
	})
	return r
}

func (f *fixture) refresh(id string) (r intake.Review) {
	f.t.Helper()
	f.tx(func(tx platform.Tx) (err error) {
		r, err = f.svc.Refresh(context.Background(), tx, id)
		return err
	})
	return r
}

func (f *fixture) edit(line string, e intake.Edit) (r intake.Review) {
	f.t.Helper()
	f.tx(func(tx platform.Tx) (err error) {
		r, err = f.svc.EditLine(context.Background(), tx, line, e)
		return err
	})
	return r
}

func (f *fixture) balance(account string) string {
	f.t.Helper()
	var out string
	f.tx(func(tx platform.Tx) error {
		a, err := f.bank.AccountByID(context.Background(), tx, account)
		out = a.Balance.String()
		return err
	})
	return out
}

func (f *fixture) ledger(code string) (out string) {
	f.t.Helper()
	f.tx(func(tx platform.Tx) error {
		return tx.QueryRowContext(context.Background(), `SELECT trim_scale(COALESCE(sum(l.base_debit - l.base_credit), 0))::text
			FROM gl.journal_lines l JOIN gl.accounts a ON a.id = l.account_id JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted'
			WHERE a.code = $1`, code).Scan(&out)
	})
	return out
}

func ticked(r intake.Review) (ids []string) {
	for _, l := range r.Lines {
		if l.Ticked {
			ids = append(ids, l.ID)
		}
	}
	return ids
}

func (f *fixture) post(r intake.Review, ids ...string) intake.Outcome {
	f.t.Helper()
	out, err := f.svc.Post(context.Background(), f.cid, r.ID, ids)
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

// view is a review as text: one line per statement line.
func view(r intake.Review) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s %v\n", r.Status, r.Source, r.Warnings)
	for _, l := range r.Lines {
		tick := " "
		if l.Ticked {
			tick = "x"
		}
		to := l.AccountCode + l.TaxCode
		for _, x := range l.Settle {
			to += x.Number
		}
		if l.OtherAccountID != "" {
			to += "own"
		}
		if len(l.ReceiptLines) > 0 {
			to += fmt.Sprintf("%d receipts", len(l.ReceiptLines))
		}
		fmt.Fprintf(&b, "[%s] %s %s %s: %s %s %s %v\n", tick, l.Date, l.Amount.Decimal().StringFixed(2), l.Description, l.Status, l.Action, to, l.Reasons)
	}
	return b.String()
}

func want(t *testing.T, what, got, want string) {
	t.Helper()
	if strings.TrimSpace(got) != strings.TrimSpace(want) {
		t.Fatalf("%s\ngot\n%s\nwant\n%s", what, got, want)
	}
}

func wantCode(t *testing.T, what string, err error, code string) {
	t.Helper()
	r, ok := err.(*intake.Refusal)
	if !ok || r.Code != "intake."+code {
		t.Fatalf("%s: want %s, got %v", what, code, err)
	}
}

func ptr[T any](v T) *T { return &v }

const td = "11/03/2026,TIM HORTONS #1234,4.50,,1995.50\n11/03/2026,TIM HORTONS #1234,4.50,,1991.00\n11/04/2026,MONTHLY ACCOUNT FEE,6.00,,1985.00\n" +
	"11/05/2026,STAPLES STORE 88,112.00,,1873.00\n"

// TestCSVWithoutModel: a CSV needs no model. Lines are booked by hand once,
// remembered per merchant, never twice, and can all be taken back.
func TestCSVWithoutModel(t *testing.T) {
	f := setup(t, nil)
	chq := f.account("Chequing", "****4567", "", "2000")
	r := f.upload("nov.csv", chq, []byte(td))
	want(t, "first reading", view(r), `
review csv []
[ ] 2026-11-03 -4.50 TIM HORTONS #1234: pending entry  [no_account]
[ ] 2026-11-03 -4.50 TIM HORTONS #1234: pending entry  [no_account]
[ ] 2026-11-04 -6.00 MONTHLY ACCOUNT FEE: pending entry  [no_account]
[ ] 2026-11-05 -112.00 STAPLES STORE 88: pending entry  [no_account]`)
	if r.Difference == nil || !r.Difference.IsZero() {
		t.Fatalf("difference %v", r.Difference)
	}

	// One choice covers both coffees.
	r = f.edit(r.Lines[0].ID, intake.Edit{AccountCode: ptr("6000")})
	f.edit(r.Lines[2].ID, intake.Edit{AccountCode: ptr("6000")})
	r = f.edit(r.Lines[3].ID, intake.Edit{Splits: ptr(splits("6000", "-100", "4000", "-12"))})
	want(t, "after choosing", view(r), `
review csv []
[x] 2026-11-03 -4.50 TIM HORTONS #1234: pending entry 6000 []
[x] 2026-11-03 -4.50 TIM HORTONS #1234: pending entry 6000 []
[x] 2026-11-04 -6.00 MONTHLY ACCOUNT FEE: pending entry 6000 []
[x] 2026-11-05 -112.00 STAPLES STORE 88: pending entry  []`)

	out := f.post(r, ticked(r)...)
	if out.Done != 4 || len(out.Failed) != 0 || out.Review.Status != "done" {
		t.Fatalf("post: %+v", out)
	}
	want(t, "bank", f.balance(chq), "1873")
	want(t, "expense", f.ledger("6000"), "115")
	// Posting again does nothing.
	if again := f.post(r, r.Lines[0].ID); again.Done != 0 || again.Failed[0].Code != "intake.not_pending" {
		t.Fatalf("posted twice: %+v", again)
	}

	// The same file, and another file with some of the same lines.
	_, err := f.svc.Upload(context.Background(), f.cid, "", "copy.csv", []byte(td), chq)
	wantCode(t, "same file", err, "file_exists")
	r2 := f.upload("nov-dec.csv", chq, []byte(td+"11/03/2026,TIM HORTONS #1234,4.50,,1868.50\n12/01/2026,TIM HORTONS #99,5.25,,1863.25\n"))
	got := map[string]int{}
	for _, l := range r2.Lines {
		got[l.Status]++
	}
	if got["duplicate"] != 4 || got["pending"] != 2 {
		t.Fatalf("overlapping file: %v\n%s", got, view(r2))
	}
	for _, l := range r2.Lines {
		if l.Status == "pending" && (l.AccountCode != "6000" || l.SuggestedBy != "rule") {
			t.Fatalf("the merchant was not remembered: %s", view(r2))
		}
	}

	// A posted document stays; taken back, it can go, and its file with it.
	discard := func(id string) error {
		return f.try(func(tx platform.Tx) error { _, err := f.svc.Discard(context.Background(), tx, id); return err })
	}
	wantCode(t, "discard posted", discard(r.ID), "has_posted")
	undone, err := f.svc.Undo(context.Background(), f.cid, r.ID, nil)
	if err != nil || undone.Done != 4 || undone.Review.Status != "review" {
		t.Fatalf("undo: %+v %v", undone, err)
	}
	want(t, "bank after undo", f.balance(chq), "2000")
	want(t, "expense after undo", f.ledger("6000"), "0")
	// Once more, under new keys.
	if out := f.post(r, r.Lines[0].ID); out.Done != 1 {
		t.Fatalf("post after undo: %+v", out)
	}
	want(t, "bank after posting again", f.balance(chq), "1995.5")

	// Voided on the bank page: the line waits again.
	posted := f.get(r.ID).Lines[0]
	f.tx(func(tx platform.Tx) error {
		_, err := f.bank.VoidTransaction(context.Background(), tx, posted.PostedID)
		return err
	})
	if l := f.refresh(r.ID).Lines[0]; l.Status != "pending" || l.Ticked || !slices.Contains(l.Reasons, "voided") {
		t.Fatalf("voided line: %+v", l)
	}
	if err := discard(r.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.try(func(tx platform.Tx) error { _, err := f.svc.Get(context.Background(), tx, r.ID); return err }); err == nil {
		t.Fatal("a discarded document is still there")
	}
}

func splits(p ...string) (out []contracts.BankSplit) {
	for i := 0; i < len(p); i += 2 {
		out = append(out, contracts.BankSplit{Account: p[i], Amount: m(p[i+1])})
	}
	return out
}

// TestMatches: what is in the books is recognized, not booked twice; bills,
// invoices, waiting receipts and own transfers are settled as such.
func TestMatches(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	chq, card := f.account("Chequing", "", "", "5000"), f.account("Visa", "1234", "credit_card", "0")
	acme, supply := f.party("customer", "Acme Widgets Inc"), f.party("vendor", "Northern Supply Ltd")
	f.tx(func(tx platform.Tx) error {
		if _, err := f.bank.PostTransaction(ctx, tx, bank.TransactionInput{AccountID: chq, Date: "2026-11-01", Description: "rent", Amount: m("-900"), CounterAccount: "6000", IdemKey: "rent"}); err != nil {
			return err
		}
		if _, err := f.ar.PostInvoice(ctx, tx, ar.InvoiceInput{ContactID: acme, Currency: "CAD", IssueDate: "2026-10-20", IdemKey: "inv",
			Lines: []ar.InvoiceLineInput{{AccountCode: "4000", Qty: m("1"), UnitPrice: m("750")}}}); err != nil {
			return err
		}
		if _, err := f.ap.PostBill(ctx, tx, ap.BillInput{VendorID: supply, Currency: "CAD", BillDate: "2026-10-25", IdemKey: "bill",
			Lines: []ap.BillLineInput{{AccountCode: "6000", Qty: m("1"), UnitPrice: m("320.10")}}}); err != nil {
			return err
		}
		for i, a := range []string{"200", "55.55"} {
			if _, err := f.ar.RecordReceipt(ctx, tx, ar.PaymentInput{ContactID: acme, Currency: "CAD", PaymentDate: "2026-11-06", Amount: m(a), IdemKey: fmt.Sprint("r", i)}); err != nil {
				return err
			}
		}
		return nil
	})
	visa := f.upload("visa.ofx", "", []byte("<OFX><CCSTMTRS><CURDEF>CAD<ACCTID>4500000000001234"+
		"<STMTTRN><DTPOSTED>20261110<TRNAMT>-60.00<FITID>a1<NAME>SHELL 0012</STMTTRN><STMTTRN><DTPOSTED>20261112<TRNAMT>400.00<FITID>a2<NAME>PAYMENT THANK YOU</STMTTRN></CCSTMTRS></OFX>"))
	if visa.AccountID != card {
		t.Fatalf("account not recognized: %+v", visa.Document)
	}
	want(t, "card", view(visa), `
review ofx []
[ ] 2026-11-10 -60.00 SHELL 0012: pending entry  [no_account]
[ ] 2026-11-12 400.00 PAYMENT THANK YOU: pending transfer own [check_transfer]`)

	r := f.upload("chq.csv", chq, []byte("Date,Description,Withdrawals,Deposits,Balance\n"+
		"2026-11-02,RENT NOV,900.00,,4100.00\n2026-11-03,DEPOSIT ACME WIDGETS,,750.00,4850.00\n2026-11-04,BILL PAYMENT NORTHERN SUPPLY,320.10,,4529.90\n"+
		"2026-11-07,BRANCH DEPOSIT,,255.55,4785.45\n2026-11-11,VISA PAYMENT,400.00,,4385.45\n2026-11-12,E-TRANSFER SENT,320.10,,4065.35\n"))
	want(t, "chequing", view(r), `
review csv []
[ ] 2026-11-02 -900.00 RENT NOV: existing entry  []
[x] 2026-11-03 750.00 DEPOSIT ACME WIDGETS: pending receipt INV-000001 []
[x] 2026-11-04 -320.10 BILL PAYMENT NORTHERN SUPPLY: pending payment BILL-000001 []
[ ] 2026-11-07 255.55 BRANCH DEPOSIT: pending deposit 2 receipts [check_deposit]
[x] 2026-11-11 -400.00 VISA PAYMENT: pending transfer own []
[ ] 2026-11-12 -320.10 E-TRANSFER SENT: pending entry  [no_account]`)
	out := f.post(r, append(ticked(r), r.Lines[3].ID)...)
	if out.Done != 4 {
		t.Fatalf("post: %+v", out.Failed)
	}
	want(t, "bank", f.balance(chq), "4385.45")
	want(t, "payable", f.ledger("2100"), "0")
	want(t, "waiting receipts", f.ledger("1050"), "0")

	// The other side of the transfer is now in the books for the card.
	visa = f.refresh(visa.ID)
	if l := visa.Lines[1]; l.Status != "existing" || l.LedgerLabel == "" {
		t.Fatalf("other side: %+v", l)
	}
	// Told that it is another one, the line is free again.
	if r := f.edit(visa.Lines[1].ID, intake.Edit{ForceNew: ptr(true)}); r.Lines[1].Status != "pending" {
		t.Fatalf("not another one: %+v", r.Lines[1])
	}
	f.edit(visa.Lines[1].ID, intake.Edit{ForceNew: ptr(false)})

	// Booked by hand after the page was opened: refused, not doubled.
	visa = f.edit(visa.Lines[0].ID, intake.Edit{AccountCode: ptr("6000")})
	f.tx(func(tx platform.Tx) error {
		_, err := f.bank.PostTransaction(ctx, tx, bank.TransactionInput{AccountID: card, Date: "2026-11-09", Description: "gas", Amount: m("-60"), CounterAccount: "6000", IdemKey: "gas"})
		return err
	})
	if out := f.post(visa, visa.Lines[0].ID); out.Done != 0 || out.Failed[0].Code != "intake.already_booked" || out.Review.Lines[0].Status != "existing" {
		t.Fatalf("booked meanwhile: %+v", out)
	}

	// Taking all of it back reopens the invoice, the bill and the receipts.
	if u, err := f.svc.Undo(ctx, f.cid, r.ID, nil); err != nil || u.Done != 4 {
		t.Fatalf("undo: %+v %v", u.Failed, err)
	}
	want(t, "bank after undo", f.balance(chq), "4100")
	want(t, "payable after undo", f.ledger("2100"), "-320.1")
	want(t, "waiting receipts after undo", f.ledger("1050"), "255.55")

	// Every entry leads back to its statement.
	f.post(r, r.Lines[1].ID)
	entry := f.get(r.ID).Lines[1].LedgerEntryID
	f.tx(func(tx platform.Tx) error {
		src, err := f.svc.Sources(ctx, tx, entry)
		if err == nil && (len(src) != 1 || src[0].FileName != "chq.csv") {
			t.Errorf("sources: %+v", src)
		}
		return err
	})

	// Closed periods are said beforehand.
	f.tx(func(tx platform.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE gl.periods SET status = 'closed' WHERE '2026-11-12' BETWEEN start_date AND end_date`)
		return err
	})
	r = f.edit(r.Lines[5].ID, intake.Edit{AccountCode: ptr("6000")})
	if l := r.Lines[5]; l.Ticked || !slices.Contains(l.Reasons, "period_closed") {
		t.Fatalf("closed period: %+v", l)
	}
	if out := f.post(r, r.Lines[5].ID); out.Done != 0 || !strings.HasPrefix(out.Failed[0].Code, "gl.period") {
		t.Fatalf("posted to a closed period: %+v", out)
	}
}

const page1 = `ROYAL BANK   Account 01234-1234567   From October 31, 2026 to November 30, 2026
Opening balance 1,000.00
Nov 03  POS PURCHASE BLUE BOTTLE #12        20.00                  980.00
Nov 05  PAYROLL DEPOSIT NORTHWIND                    2,500.00    3,480.00
`
const page2 = `Nov 20  OFFICE DEPOT CARD 4500 1234 5678 9012      56.00       3,424.00
Closing balance 3,424.00   Questions? Call 604-555-1234 any time of the day or night, seven days a week.
`

func answer(closing, third string) string {
	return "```json\n" + `{"bank":"RBC","account_last4":"4567","account_type":"bank","currency":"CAD","period_start":"2026-10-31","period_end":"2026-11-30",
	"opening_balance":"1,000.00","closing_balance":"` + closing + `","transactions":[
	{"page":1,"date":"2026-11-03","description":"POS PURCHASE BLUE BOTTLE #12","money_out":"20.00","money_in":"","balance":"980.00","confidence":0.99},
	{"page":1,"date":"2026-11-05","description":"PAYROLL DEPOSIT NORTHWIND","money_out":null,"money_in":2500.00,"balance":"3480.00","confidence":0.5},
	{"page":2,"date":"2026-11-20","description":"OFFICE DEPOT","money_out":"` + third + `","money_in":"","confidence":0.97}]}` + "\n```"
}

const suggestion = `{"lines":[{"n":1,"account":"6000","tax":"","confidence":0.95},{"n":2,"account":"4000","tax":"NOPE","confidence":0.9},{"n":3,"account":"9999","confidence":1}]}`

// TestPDF: the model reads, code checks. Numbers are masked, a wrong answer
// is asked for once more, an amount that is not on the page is not trusted.
func TestPDF(t *testing.T) {
	mod := newModel(t, func(n int, q string) (int, string) {
		switch n {
		case 1:
			return 400, "response_format is not supported"
		case 2:
			return 200, strings.Replace(answer("3,424.00", "56.00"), "2026-11-03", "03/11", 1)
		case 3:
			return 200, answer("3,424.00", "56.00")
		}
		return 200, suggestion
	})
	f := setup(t, mod)
	chq := f.account("Chequing", "01234-1234567", "", "0")
	f.account("Savings", "998", "", "0")
	r := f.upload("nov.pdf", "", pdf(page1, page2))
	if r.AccountID != chq || r.Pages != 2 || r.From != "2026-10-31" || r.BankName != "RBC" {
		t.Fatalf("header: %+v", r.Document)
	}
	want(t, "review", view(r), `
review pdf_text []
[x] 2026-11-03 -20.00 POS PURCHASE BLUE BOTTLE #12: pending entry 6000 []
[ ] 2026-11-05 2500.00 PAYROLL DEPOSIT NORTHWIND: pending entry 4000 [hard_to_read]
[ ] 2026-11-20 -56.00 OFFICE DEPOT: pending entry  [no_account]`)
	asked := mod.questions()
	if len(asked) != 4 {
		t.Fatalf("asked %d times", len(asked))
	}
	all := strings.Join(asked, "\n")
	for _, secret := range []string{"1234567", "4500 1234", "604-555", "sk-test"} {
		if strings.Contains(all, secret) {
			t.Errorf("%q was sent to the model", secret)
		}
	}
	if !strings.Contains(asked[0], "response_format") || strings.Contains(asked[1], "response_format") {
		t.Error("a service without response_format was not accommodated")
	}
	if !strings.Contains(asked[2], "cannot be used") {
		t.Error("the second try does not say what was wrong")
	}
	f.tx(func(tx platform.Tx) error {
		o, err := f.ai.Overview(context.Background(), tx)
		if o.Used != 3300 {
			t.Errorf("used %d tokens", o.Used)
		}
		return err
	})

	// The limit stops the next document before anything is sent.
	f.allow(ai.Settings{Enabled: true, MonthlyTokens: 3000})
	_, err := f.svc.Upload(context.Background(), f.cid, "", "dec.pdf", pdf(page1, page2, "December"), "")
	wantAI(t, "over the limit", err, "limit_reached")
	// A file that needs no model is read all the same.
	if r := f.upload("dec.csv", chq, []byte(td)); r.Status != "review" || r.ErrorCode != "ai.limit_reached" || len(mod.questions()) != 4 {
		t.Fatalf("over the limit: %+v", r.Document)
	}
}

// TestPDFMisread: a misread amount shows twice: it is not on the page, and
// the balance does not add up. Nothing is ticked then.
func TestPDFMisread(t *testing.T) {
	mod := newModel(t, func(n int, _ string) (int, string) {
		if n == 1 {
			return 200, answer("3,424.00", "65.00")
		}
		return 200, suggestion
	})
	f := setup(t, mod)
	f.account("Chequing", "4567", "", "0")
	r := f.upload("nov.pdf", "", pdf(page1, page2))
	want(t, "review", view(r), `
review pdf_text [balance_off]
[ ] 2026-11-03 -20.00 POS PURCHASE BLUE BOTTLE #12: pending entry 6000 [balance_off]
[ ] 2026-11-05 2500.00 PAYROLL DEPOSIT NORTHWIND: pending entry 4000 [hard_to_read balance_off]
[ ] 2026-11-20 -65.00 OFFICE DEPOT: pending entry  [no_account amount_unseen balance_off]`)
	want(t, "difference", r.Difference.String(), "9")
	r = f.edit(r.Lines[2].ID, intake.Edit{Amount: ptr("-56.00"), AccountCode: ptr("6000")})
	want(t, "corrected", view(r), `
review pdf_text []
[x] 2026-11-03 -20.00 POS PURCHASE BLUE BOTTLE #12: pending entry 6000 []
[ ] 2026-11-05 2500.00 PAYROLL DEPOSIT NORTHWIND: pending entry 4000 [hard_to_read]
[x] 2026-11-20 -56.00 OFFICE DEPOT: pending entry 6000 []`)
}

// TestScans: pictures of pages go to the model, two at a time; what cannot
// be read says why.
func TestScans(t *testing.T) {
	mod := newModel(t, func(n int, q string) (int, string) {
		switch {
		case strings.Contains(q, "Lines:"):
			return 500, "down"
		case strings.Contains(q, "Page 1:") && !strings.Contains(q, "image/png"):
			return 200, `{"account_type":"credit_card","currency":"CAD","period_start":"2026-11-01","period_end":"2026-11-30","opening_balance":"100.00","closing_balance":"30.00",
				"transactions":[{"page":2,"date":"2026-11-10","description":"PAYMENT","money_in":"100.00","money_out":"","confidence":1}]}`
		case strings.Contains(q, "Page 3:"):
			return 200, `{"transactions":[{"page":3,"date":"2026-11-12","description":"UBER","money_in":"","money_out":"30.00","confidence":1}]}`
		}
		return 400, "image input is not supported"
	})
	f := setup(t, mod)
	card := f.account("Visa", "", "credit_card", "-100")
	r := f.upload("scan.pdf", "", pdf("scan", "", ""))
	if r.AccountID != card || r.Status != "review" || r.ErrorCode != "ai.busy" || r.Opening.String() != "-100" || !r.Difference.IsZero() || r.Lines[1].Page != 3 {
		t.Fatalf("scan: %+v\n%s", r.Document, view(r))
	}
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 40)...)
	if r := f.upload("photo.png", "", png); r.Status != "failed" || r.ErrorCode != "ai.no_vision" {
		t.Fatalf("picture: %+v", r.Document)
	}
	if r := f.upload("locked.pdf", "", pdf("LOCKED")); r.ErrorCode != "intake.pdf_locked" {
		t.Fatalf("locked: %+v", r.Document)
	}
	_, err := f.svc.Upload(context.Background(), f.cid, "", "x.exe", []byte("MZ\x00\x00\x01"), "")
	if err != attachments.ErrType {
		t.Fatalf("a program was accepted: %v", err)
	}
}

// TestLayout: a person names the columns once.
func TestLayout(t *testing.T) {
	f := setup(t, nil)
	chq := f.account("Chequing", "", "", "0")
	file := func(day string) []byte {
		return []byte("when;what;how much\n" + day + ".11.2026;Shop;12,00\n")
	}
	r := f.upload("odd.csv", chq, file("14"))
	if r.Status != "mapping" || len(r.Rows) != 2 {
		t.Fatalf("odd file: %+v", r.Document)
	}
	l := intake.Layout{Delimiter: ";", FirstRow: 1, Date: 0, DateFormat: "DD.MM.YYYY", Text: []int{1}, Amount: 2, Out: -1, In: -1, Balance: -1, Cheque: -1, Flip: true}
	set := func(id string, l intake.Layout) error {
		return f.try(func(tx platform.Tx) error { return f.svc.SetLayout(context.Background(), tx, id, l) })
	}
	bad := l
	bad.DateFormat = "?"
	wantCode(t, "no such format", set(r.ID, bad), "bad_layout")
	if err := set(r.ID, l); err != nil {
		t.Fatal(err)
	}
	f.svc.Process(context.Background(), f.cid, r.ID)
	want(t, "with columns", view(f.get(r.ID)), "review csv []\n[ ] 2026-11-14 -12.00 Shop: pending entry  [no_account]")
	want(t, "the next file", view(f.upload("odd2.csv", chq, file("15"))), "review csv []\n[ ] 2026-11-15 -12.00 Shop: pending entry  [no_account]")
}

// TestOffAndApart: with AI off nothing goes out, files that need none are
// still read, and no company sees another's files.
func TestOffAndApart(t *testing.T) {
	mod := newModel(t, func(int, string) (int, string) { return 200, suggestion })
	f := setup(t, mod)
	f.allow(ai.Settings{MonthlyTokens: 1_000_000})
	chq := f.account("Chequing", "", "", "0")
	r := f.upload("nov.csv", chq, []byte(td))
	kept, _ := filepath.Glob(filepath.Join(f.files, "*", "*", "*"))
	if len(kept) != 1 || !strings.Contains(kept[0], string(f.cid)) {
		t.Fatalf("files: %v", kept)
	}
	if err := f.db.InTx(context.Background(), "00000000-0000-0000-0000-000000000001", func(tx platform.Tx) error {
		_, err := f.svc.Get(context.Background(), tx, r.ID)
		return err
	}); err == nil {
		t.Fatal("another company sees the document")
	}
	if r.Status != "review" || r.ErrorCode != "" {
		t.Fatalf("a CSV file with AI off: %+v", r.Document)
	}
	_, err := f.svc.Upload(context.Background(), f.cid, "", "nov.pdf", pdf(page1), chq)
	wantAI(t, "PDF with AI off", err, "off")
	f.allow(ai.Settings{Enabled: true, MonthlyTokens: 1_000_000, Off: []string{"intake"}})
	_, err = f.svc.Upload(context.Background(), f.cid, "", "nov.pdf", pdf(page1), chq)
	wantAI(t, "PDF with the feature off", err, "feature_off")
	if n := len(mod.questions()); n != 0 {
		t.Fatalf("%d questions were sent", n)
	}
}

func wantAI(t *testing.T, what string, err error, code string) {
	t.Helper()
	var e *contracts.AIError
	if !errors.As(err, &e) || e.Code != "ai."+code {
		t.Fatalf("%s: %v, want ai.%s", what, err, code)
	}
}
