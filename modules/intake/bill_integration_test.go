package intake_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"citus/core/contracts"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
	"citus/modules/accounting/books"
	"citus/modules/intake"
)

const paperBill = `PAPER & CO LTD                      INVOICE INV-00123456
12 King St, Toronto                  GST/HST 123456789 RT0001
Date Nov 9, 2026                     Net 30
Bill to: Intake Inc.
2  Copy paper, box      50.00     100.00
Shipping                           15.00
Subtotal                          115.00
HST 13%                            14.95
Total CAD                         129.95
Please pay to account 9988776655`

// aBill is the model's answer for a bill; edit changes it.
func aBill(edit func(m map[string]any)) string {
	m := map[string]any{"type": "invoice",
		"vendor":  map[string]any{"name": "Paper & Co Ltd.", "tax_number": "****6789 RT0001", "address": "12 King St, Toronto"},
		"bill_to": "Intake Inc.", "number": "INV-****3456", "date": "2026-11-09", "due_date": "", "terms_days": 30, "currency": "CAD",
		"lines": []any{
			map[string]any{"page": 1, "description": "Copy paper, box", "qty": "2", "unit_price": "50.00", "amount": "100.00", "taxed": true},
			map[string]any{"page": 1, "description": "Shipping", "amount": 15.00, "taxed": true}},
		"subtotal": "115.00", "taxes": []any{map[string]any{"type": "HST", "amount": "14.95"}}, "total": "129.95"}
	if edit != nil {
		edit(m)
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// clerk is a model that answers about bills with bill and about accounts
// with the account 6000 for every line.
func clerk(t *testing.T, bill func(n int) string) *model {
	bills := 0
	return newModel(t, func(_ int, q string) (int, string) {
		if strings.Contains(q, "You propose accounts") {
			return 200, `{"lines":[{"n":1,"account":"6000","confidence":0.9},{"n":2,"account":"6000","confidence":0.5}]}`
		}
		bills++
		return 200, bill(bills)
	})
}

func (f *fixture) as(roles ...string) context.Context {
	return platform.ContextAsPerson(platform.ContextWithUserID(context.Background(), f.uid), roles...)
}

func (f *fixture) bill(name string, b []byte) intake.Review {
	f.t.Helper()
	id, err := f.svc.Upload(f.as("viewer", "accountant"), f.cid, "bill", name, b, "")
	if err != nil {
		f.t.Fatal(err)
	}
	f.svc.Process(context.Background(), f.cid, id)
	r := f.get(id)
	if r.Bill == nil {
		f.t.Fatalf("not read: %+v", r.Document)
	}
	return r
}

func (f *fixture) actions() string {
	f.t.Helper()
	var b strings.Builder
	f.tx(func(tx platform.Tx) error {
		list, err := f.ai.Records(f.as("viewer", "accountant"), tx, 0)
		slices.Reverse(list)
		for _, a := range list {
			changed := "as proposed"
			if string(a.Approved) == "null" {
				changed = "not approved"
			} else if string(a.Approved) != string(a.Input) {
				changed = "changed"
			}
			fmt.Fprintf(&b, "%s %s %s %s [%s]\n", a.Action, a.Status, a.MadeNo, changed, a.ErrorCode)
		}
		return err
	})
	return b.String()
}

// draft is a proposal as text.
func draft(r intake.Review) string {
	var b strings.Builder
	x := r.Bill
	vendor := "-"
	if x.Draft.VendorID != "" {
		vendor = x.VendorBy
	}
	fmt.Fprintf(&b, "%s vendor:%s credit:%v %s %s..%s %s total %s off %s %v\n", r.Status, vendor, x.Draft.Credit, x.Draft.Ref,
		x.Draft.Date, x.Draft.Due, x.Draft.Currency, x.Total.Decimal().StringFixed(2), x.Difference.Decimal().StringFixed(2), x.Reasons)
	for i, l := range x.Draft.Lines {
		fmt.Fprintf(&b, "%s x %s %s: %s by %s, %s\n", l.Qty, l.UnitPrice, l.Description, l.Account, x.LineBy[i], l.TaxCode)
	}
	for _, t := range x.Draft.Taxes {
		fmt.Fprintf(&b, "%s = %s\n", t.Code, t.Amount)
	}
	return b.String()
}

func wantAny(t *testing.T, what string, err error, code string) {
	t.Helper()
	got := ""
	var r *intake.Refusal
	var a *contracts.AIError
	var g *gl_domain.InputError
	switch {
	case errors.As(err, &r):
		got = r.Code
	case errors.As(err, &a):
		got = a.Code
	case errors.As(err, &g):
		got = g.Code
	}
	if got != code {
		t.Fatalf("%s: want %s, got %q (%v)", what, code, got, err)
	}
}

// TestBill follows a bill from the upload to the books and back: the model
// proposes, only a person with the right role can approve, the ledger refuses
// a model, and all of it is on record.
func TestBill(t *testing.T) {
	mod := clerk(t, func(n int) string {
		if n == 1 {
			return aBill(func(m map[string]any) { m["date"] = "Nov 9" })
		}
		return aBill(nil)
	})
	f := setup(t, mod)
	vendor := f.party("vendor", "Papeterie")
	f.party("vendor", "Paper Moon")
	f.tx(func(tx platform.Tx) error {
		if _, err := tx.ExecContext(context.Background(), `INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable, control_module)
			SELECT company_id, '6100', 'Postage', type, currency, is_postable, '' FROM gl.accounts WHERE code = '6000'`); err != nil {
			return err
		}
		_, err := tx.ExecContext(context.Background(), `UPDATE parties.parties SET tax_reg_no = '123456789RT0001' WHERE id = $1::uuid`, vendor)
		return err
	})
	r := f.bill("paper.pdf", pdf(paperBill))
	want(t, "proposal", draft(r), `
review vendor:tax_number credit:false INV-00123456 2026-11-09..2026-12-09 CAD total 129.95 off 0.00 [low_confidence]
2 x 50 Copy paper, box: 6000 by ai, HST13_ON
1 x 15 Shipping: 6000 by ai, HST13_ON`)
	if r.Bill.Read.Vendor.TaxNumber != "123456789 RT0001" {
		t.Errorf("tax number: %s", r.Bill.Read.Vendor.TaxNumber)
	}
	if all := strings.Join(mod.questions(), "\n"); strings.Contains(all, "9988776655") || strings.Contains(all, "123456789") {
		t.Error("a long number was sent to the model")
	}
	if f.ledger("2100") != "0" || f.ledger("6000") != "0" {
		t.Fatal("reading a bill changed the books")
	}

	// Nobody but a signed-in person with the role gets it into the books.
	d := intake.Decision{Bill: r.Bill.Draft}
	d.Bill.Lines = slices.Clone(d.Bill.Lines)
	d.Bill.Lines[1].Account = "6100"
	post := func(ctx context.Context, d intake.Decision) (intake.Review, error) {
		return f.svc.PostBill(ctx, f.cid, r.ID, d)
	}
	_, err := post(platform.ContextWithUserID(context.Background(), f.uid), d)
	wantAny(t, "a job of the program", err, "ai.needs_person")
	_, err = post(platform.ContextAsAI(f.as("viewer", "accountant", "admin")), d)
	wantAny(t, "a model", err, "ai.needs_person")
	_, err = post(f.as("viewer"), d)
	wantAny(t, "a viewer", err, "ai.not_allowed")
	err = f.try(func(tx platform.Tx) error {
		_, err := books.New(f.eng, f.ar, f.ap, f.bank).PostBill(platform.ContextAsAI(f.as("accountant")), tx, d.Bill, "")
		return err
	})
	wantAny(t, "around the approval", err, "gl.needs_approval")

	me := f.as("viewer", "accountant")
	wrong := d
	wrong.Bill.Lines = d.Bill.Lines[:1]
	_, err = post(me, wrong)
	wantAny(t, "another total", err, "intake.total_differs")
	bad := d
	bad.Bill.Lines = slices.Clone(d.Bill.Lines)
	bad.Bill.Lines[0].Account = "9999"
	if _, err = post(me, bad); err == nil {
		t.Fatal("posted to an account that does not exist")
	}
	if f.ledger("2100") != "0" {
		t.Fatal("a refused approval changed the books")
	}
	got, err := post(me, d)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "done" || got.Bill.PostedNo == "" || got.Bill.EntryID == "" {
		t.Fatalf("posted: %+v", got.Bill)
	}
	want(t, "ledger", f.ledger("2100")+" "+f.ledger("6000")+" "+f.ledger("6100")+" "+f.ledger("1300"), "-129.95 100 15 14.95")
	want(t, "record", f.actions(), "bill.post done "+got.Bill.PostedNo+" changed []")
	_, err = post(me, d)
	wantAny(t, "twice", err, "intake.line_posted")
	f.tx(func(tx platform.Tx) error {
		src, err := f.svc.Sources(me, tx, got.Bill.EntryID)
		if len(src) != 1 || src[0].DocumentID != r.ID {
			t.Errorf("sources: %+v", src)
		}
		return err
	})
	err = f.try(func(tx platform.Tx) error { _, err := f.svc.Discard(me, tx, r.ID); return err })
	wantAny(t, "discard a posted bill", err, "intake.has_posted")

	// The same bill again: known accounts, no question about them, a warning.
	asked := len(mod.questions())
	again := f.bill("copy.pdf", pdf(paperBill+" COPY"))
	want(t, "again", draft(again), `
review vendor:remembered credit:false INV-00123456 2026-11-09..2026-12-09 CAD total 129.95 off 0.00 [duplicate]
2 x 50 Copy paper, box: 6000 by history, HST13_ON
1 x 15 Shipping: 6100 by history, HST13_ON`)
	if n := len(mod.questions()) - asked; n != 1 {
		t.Errorf("asked %d questions", n)
	}
	_, err = f.svc.PostBill(me, f.cid, again.ID, intake.Decision{Bill: again.Bill.Draft})
	wantAny(t, "duplicate", err, "intake.duplicate")
	f.tx(func(tx platform.Tx) error { _, err := f.svc.Discard(me, tx, again.ID); return err })

	// Taken back, it waits again; a new approval posts a new bill.
	f.tx(func(tx platform.Tx) error {
		back, err := f.svc.UndoBill(me, tx, r.ID)
		if back.Status != "review" || back.Bill.PostedID != "" {
			t.Errorf("taken back: %+v", back.Bill)
		}
		return err
	})
	if f.ledger("2100") != "0" {
		t.Fatal("taking it back left something in the books")
	}
	if got, err = post(me, d); err != nil {
		t.Fatal(err)
	}
	// Voided on the bill's own page.
	f.tx(func(tx platform.Tx) error { return f.ap.VoidBill(me, tx, got.Bill.PostedID, "wrong") })
	f.tx(func(tx platform.Tx) error {
		back, err := f.svc.Refresh(me, tx, r.ID)
		if back.Status != "review" {
			t.Errorf("voided elsewhere: %s", back.Status)
		}
		return err
	})
	want(t, "record", f.actions(), `
bill.post undone BILL-000001 changed []
bill.post closed  not approved []
bill.post undone BILL-000002 changed []
bill.post proposed  not approved []`)

	// The record cannot be touched.
	for _, q := range []string{`DELETE FROM ai.actions`, `UPDATE ai.actions SET input = '{}'`, `UPDATE ai.actions SET approved = '{}' WHERE approved IS NOT NULL`} {
		if err := f.try(func(tx platform.Tx) error { _, err := tx.ExecContext(me, q); return err }); err == nil {
			t.Errorf("possible: %s", q)
		}
	}
}

// TestBillShapes: what a bill can look like, and what code makes of it.
func TestBillShapes(t *testing.T) {
	line := func(d, amount string, taxed bool) any {
		return map[string]any{"description": d, "amount": amount, "taxed": taxed}
	}
	tax := func(kv ...string) (out []any) {
		for i := 0; i < len(kv); i += 2 {
			out = append(out, map[string]any{"type": kv[i], "amount": kv[i+1]})
		}
		return out
	}
	shape := func(name string, lines, taxes []any, subtotal, total string, more ...any) func(map[string]any) {
		return func(m map[string]any) {
			m["vendor"], m["number"], m["lines"], m["taxes"], m["subtotal"], m["total"], m["terms_days"] = map[string]any{"name": name}, "7", lines, taxes, subtotal, total, ""
			for i := 0; i < len(more); i += 2 {
				m[more[i].(string)] = more[i+1]
			}
		}
	}
	cases := []struct {
		name string
		edit func(map[string]any)
		want string
	}{
		{"two taxes, off by a cent", shape("Pacific", []any{line("Desk", "100.10", true)}, tax("GST", "5.00", "PST", "7.01"), "100.10", "112.11"), `
review vendor:- credit:false 7 2026-11-09.. CAD total 112.11 off 0.00 [no_vendor]
1 x 100.1 Desk: 6000 by ai, GST_PST_BC
GST5 = 5.00`},
		{"one line without tax", shape("Rogers Communications Inc", []any{line("Plan", "100.00", true), line("Postage", "10.00", false)}, tax("TPS", "5.00"), "110.00", "115.00"), `
review vendor:similar credit:false 7 2026-11-09.. CAD total 115.00 off 0.00 [check_vendor low_confidence]
1 x 100 Plan: 6000 by ai, GST5
1 x 10 Postage: 6000 by ai,`},
		{"tax in the prices, paid", shape("Rogers", []any{line("Toner", "22.60", true), line("Pens", "11.30", true)}, tax("HST", "3.90"), "", "33.90", "type", "receipt", "paid", true), `
review vendor:name credit:false 7 2026-11-09.. CAD total 33.90 off 0.00 [low_confidence paid tax_included]
1 x 20 Toner: 6000 by ai, HST13_ON
1 x 10 Pens: 6000 by ai, HST13_ON`},
		{"credit note printed with a minus", shape("Rogers", []any{line("Returned", "-50.00", true)}, tax("HST", "-6.50"), "-50.00", "-56.50"), `
review vendor:name credit:true 7 2026-11-09.. CAD total 56.50 off 0.00 []
1 x 50 Returned: 6000 by ai, HST13_ON`},
		{"does not add up", shape("Rogers", []any{line("Phone", "90.00", true)}, tax("HST", "13.00"), "100.00", "113.00", "unsure", []any{"lines"}, "other_bills", 2), `
review vendor:name credit:false 7 2026-11-09.. CAD total 90.00 off -23.00 [tax_unclear lines_off unsure several_bills]
1 x 90 Phone: 6000 by ai,`},
		{"no tax", shape("Rogers", []any{line("Insurance", "80.00", true)}, nil, "", "80.00", "currency", "", "date", "2024-01-05"), `
review vendor:name credit:false 7 2024-01-05.. CAD total 80.00 off 0.00 [period_closed date_old]
1 x 80 Insurance: 6000 by ai,`},
		{"not a bill", func(m map[string]any) { m["type"] = "statement"; m["total"] = "" }, `
review vendor:- credit:false  ..  total 0.00 off 0.00 [not_a_bill]`},
	}
	at := 0
	mod := clerk(t, func(int) string { return aBill(cases[at].edit) })
	f := setup(t, mod)
	f.party("vendor", "Rogers")
	for i, c := range cases {
		at = i
		// A picture: there is no text to look the amounts up in.
		r := f.bill(c.name+".pdf", pdf("scan "+c.name))
		want(t, c.name, draft(r), c.want)
	}

	// A file read as the wrong kind is read again as the other.
	last := f.get(func() string {
		var id string
		f.tx(func(tx platform.Tx) error {
			list, err := f.svc.List(context.Background(), tx)
			id = list[0].ID
			if list[1].Brief == nil || list[1].Brief.Vendor != "Rogers" || list[1].Brief.Total != "80" {
				t.Errorf("list: %+v", list[1].Brief)
			}
			return err
		})
		return id
	}())
	_, err := f.svc.PostBill(f.as("accountant"), f.cid, last.ID, intake.Decision{})
	wantAny(t, "post a statement as a bill", err, "intake.not_a_bill")
	f.tx(func(tx platform.Tx) error { return f.svc.Retry(context.Background(), tx, last.ID, "statement") })
	if r := f.get(last.ID); r.Kind != "statement" || r.Status != "queued" || r.Bill != nil {
		t.Errorf("read again as a statement: %+v", r.Document)
	}
	_, err = f.svc.Upload(context.Background(), f.cid, "bill", "x.csv", []byte("Date,Amount\n2026-01-01,1\n"), "")
	wantAny(t, "a CSV file as a bill", err, "intake.bill_file")
}
