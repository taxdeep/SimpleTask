package settle_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
	"testing"

	"github.com/go-chi/chi/v5"

	"simpletask/accounting/internal/engine"
	gl_service "simpletask/accounting/internal/engine/gl/service"
	gl_store "simpletask/accounting/internal/engine/gl/store"
	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/engine/setup"
	"simpletask/accounting/internal/engine/testdb"
	"simpletask/accounting/internal/modules/ap"
	"simpletask/accounting/internal/modules/ar"
	"simpletask/accounting/internal/modules/parties"
	"simpletask/accounting/internal/modules/settle"
)

type fixture struct {
	t   *testing.T
	db  *platform.DB
	cid platform.CompanyID
	ar  *ar.Service
	ap  *ap.Service
	n   int
}

// newFixture provisions a real company (full migrations, default chart with
// 1200 AR / 2100 AP control, current fiscal periods).
func newFixture(t *testing.T) *fixture {
	pool := testdb.Fresh(t)
	adm, err := setup.NewService(pool).CreateFirstAdmin(context.Background(),
		"owner@example.com", "correct-horse-battery-9", "Settle Books", "CAD")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	db := platform.NewDB(pool, platform.DBConfig{})
	glStore := gl_store.New()
	eng := engine.New(db, engine.WithGLPoster(gl_service.NewService(glStore)), engine.WithGLReports(glStore))
	return &fixture{t: t, db: db, cid: platform.CompanyID(adm.CompanyID), ar: ar.NewService(eng), ap: ap.NewService(eng)}
}

func (f *fixture) tx(fn func(tx platform.Tx) error) error {
	return f.db.InTx(context.Background(), f.cid, fn)
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatalf("%v", err)
	}
}

func (f *fixture) party(typ, name string) string {
	var id string
	f.must(f.tx(func(tx platform.Tx) error {
		p, err := parties.NewService().Create(context.Background(), tx, f.cid, parties.PartyInput{Type: typ, Name: name, Currency: "CAD"})
		id = p.ID
		return err
	}))
	return id
}

func (f *fixture) invoice(contact, amount string) string {
	f.n++
	var id string
	f.must(f.tx(func(tx platform.Tx) error {
		inv, err := f.ar.PostInvoice(context.Background(), tx, ar.InvoiceInput{
			InvoiceNo: fmt.Sprintf("INV-%d", f.n), ContactID: contact, Currency: "CAD",
			IssueDate: "2026-03-01", IdemKey: fmt.Sprintf("inv:%d", f.n),
			Lines: []ar.InvoiceLineInput{{AccountCode: "4000", Qty: m("1"), UnitPrice: m(amount)}},
		})
		id = inv.ID
		return err
	}))
	return id
}

func (f *fixture) receipt(contact, amount string, in ar.PaymentInput) (ar.Payment, error) {
	f.n++
	var out ar.Payment
	err := f.tx(func(tx platform.Tx) error {
		in.PaymentNo = fmt.Sprintf("RCPT-%d", f.n)
		in.ContactID, in.Currency, in.PaymentDate, in.Amount = contact, "CAD", "2026-03-05", m(amount)
		in.IdemKey = fmt.Sprintf("rcpt:%d", f.n)
		var err error
		out, err = f.ar.RecordReceipt(context.Background(), tx, in)
		return err
	})
	return out, err
}

func (f *fixture) allocate(spec settle.Spec, paymentID string, items ...settle.Item) error {
	return f.tx(func(tx platform.Tx) error { return settle.Allocate(context.Background(), tx, spec, paymentID, items) })
}

// doc returns amount_paid and the list status of an invoice/bill.
func (f *fixture) doc(spec settle.Spec, id string) (paid, status string) {
	f.t.Helper()
	f.must(f.tx(func(tx platform.Tx) error {
		return tx.QueryRowContext(context.Background(), fmt.Sprintf(
			`SELECT d.amount_paid::text, %s FROM %s d WHERE d.id = $1`, settle.DisplayStatusSQL("d"), spec.Docs),
			id).Scan(&paid, &status)
	}))
	return trimZeros(paid), status
}

func (f *fixture) count(q string, args ...any) int {
	f.t.Helper()
	var n int
	f.must(f.tx(func(tx platform.Tx) error { return tx.QueryRowContext(context.Background(), q, args...).Scan(&n) }))
	return n
}

// checkInvariants: every document's amount_paid equals its allocations, and
// no payment is allocated beyond its amount.
func (f *fixture) checkInvariants(spec settle.Spec) {
	f.t.Helper()
	if n := f.count(fmt.Sprintf(`SELECT count(*) FROM %s d WHERE d.amount_paid <>
		COALESCE((SELECT sum(amount) FROM %s a WHERE a.%s = d.id), 0)`, spec.Docs, spec.Allocs, spec.DocFK)); n != 0 {
		f.t.Errorf("%s: %d documents whose amount_paid != their allocations", spec.Module, n)
	}
	if n := f.count(fmt.Sprintf(`SELECT count(*) FROM %s p WHERE p.amount <
		COALESCE((SELECT sum(amount) FROM %s a WHERE a.payment_id = p.id), 0)`, spec.Payments, spec.Allocs)); n != 0 {
		f.t.Errorf("%s: %d payments allocated beyond their amount", spec.Module, n)
	}
}

func wantCode(t *testing.T, label string, err error, code string) {
	t.Helper()
	e, ok := settle.AsError(err)
	if !ok {
		t.Errorf("%s: err = %v, want rule violation %s", label, err, code)
		return
	}
	if e.Code != code {
		t.Errorf("%s: code = %s (%s), want %s", label, e.Code, e.Message, code)
	}
}

func TestARAllocation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	S := ar.Settle
	alice, bob := f.party("customer", "Alice"), f.party("customer", "Bob")
	i1, i2, i3 := f.invoice(alice, "300"), f.invoice(alice, "200"), f.invoice(bob, "100")
	iUSD := f.invoice(alice, "50")
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE ar.invoices SET currency='USD' WHERE id=$1`, iUSD)
		return err
	}))
	entries := func() int { return f.count(`SELECT count(*) FROM gl.journal_entries`) }

	// A receipt with no invoice stays fully unapplied.
	r1, err := f.receipt(alice, "600", ar.PaymentInput{})
	f.must(err)
	if !r1.Allocated.IsZero() {
		t.Fatalf("r1 allocated %s, want 0", r1.Allocated)
	}
	i5 := f.invoice(alice, "500")
	glBefore := entries() // allocation must not add to this

	t.Run("allocate full and partial", func(t *testing.T) {
		f.must(f.allocate(S, r1.ID, settle.Item{DocID: i1, Amount: m("300")}, settle.Item{DocID: i2, Amount: m("150")}))
		if p, s := f.doc(S, i1); p != "300" || s != "paid" {
			t.Errorf("i1 = %s %s, want 300 paid", p, s)
		}
		if p, s := f.doc(S, i2); p != "150" || s != "partial" {
			t.Errorf("i2 = %s %s, want 150 partial", p, s)
		}
	})

	t.Run("rules", func(t *testing.T) {
		wantCode(t, "other customer", f.allocate(S, r1.ID, settle.Item{DocID: i3, Amount: m("10")}), "alloc.party_mismatch")
		wantCode(t, "other currency", f.allocate(S, r1.ID, settle.Item{DocID: iUSD, Amount: m("10")}), "alloc.currency_mismatch")
		wantCode(t, "over balance", f.allocate(S, r1.ID, settle.Item{DocID: i2, Amount: m("50.01")}), "alloc.exceeds_balance")
		wantCode(t, "over unallocated", f.allocate(S, r1.ID, settle.Item{DocID: i5, Amount: m("150.01")}), "alloc.exceeds_unallocated")
		wantCode(t, "zero", f.allocate(S, r1.ID, settle.Item{DocID: i5, Amount: m("0")}), "alloc.bad_amount")
		wantCode(t, "negative", f.allocate(S, r1.ID, settle.Item{DocID: i5, Amount: m("-5")}), "alloc.bad_amount")
		wantCode(t, "no items", f.allocate(S, r1.ID), "alloc.empty")
		wantCode(t, "bad payment id", f.allocate(S, "nope", settle.Item{DocID: i5, Amount: m("1")}), "alloc.payment_not_found")
		wantCode(t, "unknown payment", f.allocate(S, "00000000-0000-0000-0000-0000000000aa", settle.Item{DocID: i5, Amount: m("1")}), "alloc.payment_not_found")
		wantCode(t, "unknown doc", f.allocate(S, r1.ID, settle.Item{DocID: "00000000-0000-0000-0000-0000000000aa", Amount: m("1")}), "alloc.doc_not_found")
		// Two items for one document are merged before the balance check.
		wantCode(t, "merged over balance", f.allocate(S, r1.ID, settle.Item{DocID: i2, Amount: m("30")}, settle.Item{DocID: i2, Amount: m("30")}), "alloc.exceeds_balance")
		// All or nothing: the valid first item is rolled back with the bad one.
		wantCode(t, "atomic", f.allocate(S, r1.ID, settle.Item{DocID: i5, Amount: m("100")}, settle.Item{DocID: i3, Amount: m("10")}), "alloc.party_mismatch")
		if p, _ := f.doc(S, i5); p != "0" {
			t.Errorf("i5 paid %s after a failed allocation, want 0", p)
		}
		// A void receipt cannot be allocated.
		f.must(f.tx(func(tx platform.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE ar.payments SET status='void' WHERE id=$1`, r1.ID)
			return err
		}))
		wantCode(t, "void payment", f.allocate(S, r1.ID, settle.Item{DocID: i5, Amount: m("1")}), "alloc.payment_not_open")
		f.must(f.tx(func(tx platform.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE ar.payments SET status='posted' WHERE id=$1`, r1.ID)
			return err
		}))
	})

	t.Run("repeat allocation merges into one row", func(t *testing.T) {
		f.must(f.allocate(S, r1.ID, settle.Item{DocID: i2, Amount: m("20")}))
		f.must(f.allocate(S, r1.ID, settle.Item{DocID: i2, Amount: m("30")}))
		if p, s := f.doc(S, i2); p != "200" || s != "paid" {
			t.Errorf("i2 = %s %s, want 200 paid", p, s)
		}
		if n := f.count(`SELECT count(*) FROM ar.payment_allocations WHERE payment_id=$1 AND invoice_id=$2`, r1.ID, i2); n != 1 {
			t.Errorf("r1→i2 rows = %d, want 1", n)
		}
	})

	var allocI1 string
	t.Run("list", func(t *testing.T) {
		var byPay, byDoc []settle.Allocation
		f.must(f.tx(func(tx platform.Tx) error {
			var err error
			if byPay, err = settle.List(ctx, tx, S, r1.ID, ""); err != nil {
				return err
			}
			byDoc, err = settle.List(ctx, tx, S, "", i2)
			return err
		}))
		if len(byPay) != 2 || len(byDoc) != 1 || trimZeros(byDoc[0].Amount) != "200" {
			t.Fatalf("by payment %+v, by doc %+v", byPay, byDoc)
		}
		for _, a := range byPay {
			if a.DocID == i1 {
				allocI1 = a.ID
			}
		}
	})

	t.Run("unallocate", func(t *testing.T) {
		f.must(f.tx(func(tx platform.Tx) error { return settle.Unallocate(ctx, tx, S, allocI1) }))
		if p, s := f.doc(S, i1); p != "0" || s != "posted" {
			t.Errorf("i1 = %s %s, want 0 posted", p, s)
		}
		err := f.tx(func(tx platform.Tx) error { return settle.Unallocate(ctx, tx, S, allocI1) })
		wantCode(t, "twice", err, "alloc.not_found")
	})

	if got := entries(); got != glBefore {
		t.Errorf("allocation posted to the GL: %d entries, want %d", got, glBefore)
	}

	t.Run("receipt for one invoice applies at most its balance", func(t *testing.T) {
		i6 := f.invoice(alice, "500")
		r, err := f.receipt(alice, "1000", ar.PaymentInput{InvoiceID: i6})
		f.must(err)
		if r.Allocated.String() != "500" {
			t.Errorf("allocated %s, want 500 (the rest stays unapplied)", r.Allocated)
		}
		if p, s := f.doc(S, i6); p != "500" || s != "paid" {
			t.Errorf("i6 = %s %s, want 500 paid", p, s)
		}
	})

	t.Run("receipt with bad allocations is not recorded", func(t *testing.T) {
		before := f.count(`SELECT count(*) FROM ar.payments`)
		gl := entries()
		_, err := f.receipt(alice, "100", ar.PaymentInput{Allocations: []settle.Item{{DocID: i3, Amount: m("100")}}})
		wantCode(t, "receipt", err, "alloc.party_mismatch")
		if f.count(`SELECT count(*) FROM ar.payments`) != before || entries() != gl {
			t.Errorf("failed receipt left a payment or GL entry behind")
		}
	})

	t.Run("concurrent allocations cannot over-settle", func(t *testing.T) {
		i7 := f.invoice(alice, "300")
		ra, err := f.receipt(alice, "300", ar.PaymentInput{})
		f.must(err)
		rb, err := f.receipt(alice, "300", ar.PaymentInput{})
		f.must(err)
		// Deterministic race: A allocates and holds its transaction open; B
		// allocates the same invoice meanwhile; then A commits. Under the row
		// locks B waits for A and then sees no balance left. Without them B reads
		// the invoice before A commits and also succeeds.
		var wg sync.WaitGroup
		errs := make([]error, 2)
		allocated, release := make(chan struct{}), make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			errs[0] = f.tx(func(tx platform.Tx) error {
				err := settle.Allocate(ctx, tx, S, ra.ID, []settle.Item{{DocID: i7, Amount: m("300")}})
				close(allocated)
				<-release
				return err
			})
		}()
		<-allocated
		go func() {
			defer wg.Done()
			errs[1] = f.allocate(S, rb.ID, settle.Item{DocID: i7, Amount: m("300")})
		}()
		time.Sleep(300 * time.Millisecond) // let B reach (and block on) the invoice
		close(release)
		wg.Wait()
		ok := 0
		for _, e := range errs {
			if e == nil {
				ok++
			} else {
				wantCode(t, "loser", e, "alloc.exceeds_balance")
			}
		}
		if ok != 1 {
			t.Errorf("%d concurrent allocations succeeded, want exactly 1 (%v)", ok, errs)
		}
		if p, _ := f.doc(S, i7); p != "300" {
			t.Errorf("i7 paid %s, want 300", p)
		}
	})

	f.checkInvariants(S)
}

func TestAPAllocation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	S := ap.Settle
	v := f.party("vendor", "Paper Co")
	bill := func(no, amount string) string {
		var id string
		f.must(f.tx(func(tx platform.Tx) error {
			b, err := f.ap.PostBill(ctx, tx, ap.BillInput{
				BillNo: no, VendorID: v, Currency: "CAD", BillDate: "2026-03-01", IdemKey: "bill:" + no,
				Lines: []ap.BillLineInput{{AccountCode: "6000", Qty: m("1"), UnitPrice: m(amount)}},
			})
			id = b.ID
			return err
		}))
		return id
	}
	b1, b2 := bill("B1", "100"), bill("B2", "80")

	var pay ap.Payment
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		pay, err = f.ap.RecordPayment(ctx, tx, ap.PaymentInput{
			PaymentNo: "P1", VendorID: v, Currency: "CAD", PaymentDate: "2026-03-05",
			Amount: m("150"), BillID: b1, IdemKey: "pay:P1",
		})
		return err
	}))
	if pay.Allocated.String() != "100" {
		t.Errorf("allocated %s, want 100", pay.Allocated)
	}
	f.must(f.allocate(S, pay.ID, settle.Item{DocID: b2, Amount: m("50")}))
	if p, s := f.doc(S, b2); p != "50" || s != "partial" {
		t.Errorf("b2 = %s %s, want 50 partial", p, s)
	}
	wantCode(t, "no unallocated left", f.allocate(S, pay.ID, settle.Item{DocID: b2, Amount: m("0.01")}), "alloc.exceeds_unallocated")
	f.checkInvariants(S)
}

// TestAllocationHTTP drives the mounted routes (no company guard here; it is
// tested in internal/engine/http).
func TestAllocationHTTP(t *testing.T) {
	f := newFixture(t)
	alice := f.party("customer", "Alice")
	inv := f.invoice(alice, "100")
	r, err := f.receipt(alice, "200", ar.PaymentInput{})
	f.must(err)

	router := chi.NewRouter()
	router.Route("/api/c/{companyID}/ar", func(rt chi.Router) { settle.Mount(rt, f.db, ar.Settle, "receipts") })
	base := "/api/c/" + string(f.cid) + "/ar"
	do := func(method, path, body string) (int, map[string]any, []byte) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, base+path, strings.NewReader(body)))
		var obj map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &obj)
		return rec.Code, obj, rec.Body.Bytes()
	}
	alloc := func(amount string) (int, map[string]any, []byte) {
		return do("POST", "/receipts/"+r.ID+"/allocations", fmt.Sprintf(`{"allocations":[{"doc_id":%q,"amount":%q}]}`, inv, amount))
	}

	if code, obj, _ := alloc("abc"); code != 422 || obj["code"] != "ar.alloc.bad_amount" {
		t.Errorf("bad amount: %d %v", code, obj)
	}
	if code, obj, _ := alloc("100.01"); code != 422 || obj["code"] != "ar.alloc.exceeds_balance" {
		t.Errorf("over balance: %d %v", code, obj)
	}
	code, _, body := alloc("40")
	var list []settle.Allocation
	if code != 200 || json.Unmarshal(body, &list) != nil || len(list) != 1 || list[0].DocNo == "" {
		t.Fatalf("allocate: %d %s", code, body)
	}
	if code, _, body := do("GET", "/allocations?doc_id="+inv, ""); code != 200 || !strings.Contains(string(body), list[0].ID) {
		t.Errorf("list by doc: %d %s", code, body)
	}
	if code, _, _ := do("DELETE", "/allocations/"+list[0].ID, ""); code != 204 {
		t.Errorf("delete: %d", code)
	}
	if code, obj, _ := do("DELETE", "/allocations/"+list[0].ID, ""); code != 404 || obj["code"] != "ar.alloc.not_found" {
		t.Errorf("delete again: %d %v", code, obj)
	}
	if code, obj, _ := do("POST", "/receipts/not-a-uuid/allocations", `{"allocations":[{"doc_id":"x","amount":"1"}]}`); code != 404 || obj["code"] != "ar.alloc.payment_not_found" {
		t.Errorf("unknown receipt: %d %v", code, obj)
	}
}

func m(s string) platform.Money {
	v, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic(s)
	}
	return v
}

// trimZeros turns NUMERIC text like "150.0000" into "150".
func trimZeros(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}
