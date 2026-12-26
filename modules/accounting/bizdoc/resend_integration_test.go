package bizdoc_test

import (
	"fmt"
	"maps"
	"sync"
	"testing"
)

type body = map[string]any

func with(b body, k string, v any) body {
	c := maps.Clone(b)
	c[k] = v
	return c
}

// rows counts a table's rows and the company's ledger entries.
func (e *env) rows(table string) [2]int {
	e.t.Helper()
	var n [2]int
	for i, tb := range []string{table, "gl.journal_entries"} {
		if err := e.db.QueryRow(`SELECT count(*) FROM ` + tb).Scan(&n[i]); err != nil {
			e.t.Fatal(err)
		}
	}
	return n
}

// TestResend: a form posted again after a lost response gets the document it
// already made, takes no second number, and is refused with other contents.
func TestResend(t *testing.T) {
	e := setup(t)
	cust := e.party("customer", "Resend Co", nil)
	vend := e.party("vendor", "Resend Supply", nil)
	line := func(acct, price string) []body { return []body{{"account_code": acct, "qty": "1", "unit_price": price}} }
	open := e.invoice("OPEN-1", cust, "CAD", "2026-04-01", "2099-01-01", "500", nil)

	for _, x := range []struct {
		path, table, id, no string
		first               body
		changed             []body
	}{
		{"/ar/invoices", "ar.invoices", "ID", "InvoiceNo",
			body{"contact_id": cust, "currency": "CAD", "issue_date": "2026-04-02", "lines": line("4000", "10")},
			[]body{{"lines": line("4000", "11")}, {"contact_id": ""}, {"issue_date": "2026-04-03"}, {"invoice_no": "OTHER"}}},
		{"/ar/credits", "ar.credits", "id", "credit_no",
			body{"contact_id": cust, "currency": "CAD", "issue_date": "2026-04-02", "lines": line("4000", "10")},
			[]body{{"lines": line("4000", "11")}}},
		{"/ar/receipts", "ar.payments", "ID", "PaymentNo",
			body{"contact_id": cust, "currency": "CAD", "payment_date": "2026-04-02", "amount": "100",
				"allocations": []body{{"doc_id": open, "amount": "60"}}},
			[]body{{"amount": "101"}, {"allocations": []body{}}, {"allocations": []body{{"doc_id": open, "amount": "61"}}}}},
		{"/ap/bills", "ap.bills", "ID", "BillNo",
			body{"vendor_id": vend, "currency": "CAD", "bill_date": "2026-04-02", "lines": line("6000", "10")},
			[]body{{"lines": line("6000", "11")}, {"vendor_id": ""}}},
		{"/ap/credits", "ap.credits", "id", "credit_no",
			body{"vendor_id": vend, "currency": "CAD", "issue_date": "2026-04-02", "lines": line("6000", "10")},
			[]body{{"lines": line("6000", "11")}}},
		{"/ap/payments", "ap.payments", "ID", "PaymentNo",
			body{"vendor_id": vend, "currency": "CAD", "payment_date": "2026-04-02", "amount": "40"},
			[]body{{"amount": "41"}}},
	} {
		t.Run(x.path, func(t *testing.T) {
			e.t = t
			b := with(x.first, "idempotency_key", "resend:"+x.path)
			made := e.ok(201, "POST", x.path, b)
			before := e.rows(x.table)
			again := e.ok(200, "POST", x.path, b)
			if again[x.id] != made[x.id] || again[x.no] != made[x.no] || fmt.Sprint(again["Allocated"]) != fmt.Sprint(made["Allocated"]) {
				t.Errorf("again %v, want %v", again, made)
			}
			// The number a form shows after a reload is as good as none.
			field := map[string]string{"InvoiceNo": "invoice_no", "BillNo": "bill_no", "PaymentNo": "payment_no"}[x.no]
			if field != "" {
				e.ok(200, "POST", x.path, with(b, field, made[x.no]))
			}
			for _, c := range x.changed {
				d := maps.Clone(b)
				maps.Copy(d, c)
				e.errCode(409, "doc.already_recorded", "POST", x.path, d)
			}
			if now := e.rows(x.table); now != before {
				t.Errorf("rows %v, want %v", now, before)
			}
			// The next new document follows without a gap.
			next := e.ok(201, "POST", x.path, with(with(x.first, "idempotency_key", "next:"+x.path), "allocations", nil))
			if a, b := next[x.no].(string), made[x.no].(string); fmt.Sprintf("%06d", atoi(b)+1) != a[len(a)-6:] {
				t.Errorf("next number %s after %s", a, b)
			}
		})
	}
	e.t = t

	t.Run("void is not returned", func(t *testing.T) {
		b := body{"contact_id": cust, "currency": "CAD", "issue_date": "2026-04-02", "lines": line("4000", "7"), "idempotency_key": "void-me"}
		id := e.ok(201, "POST", "/ar/invoices", b)["ID"].(string)
		e.ok(200, "POST", "/ar/invoices/"+id+"/void", body{"reason": "test"})
		e.errCode(409, "doc.already_recorded", "POST", "/ar/invoices", b)
	})

	t.Run("at the same time", func(t *testing.T) {
		b := body{"contact_id": cust, "currency": "CAD", "issue_date": "2026-04-02", "lines": line("4000", "8"), "idempotency_key": "race"}
		before := e.rows("ar.invoices")
		ids, wg := make([]any, 5), sync.WaitGroup{}
		for i := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, out := e.call("POST", "/ar/invoices", b)
				ids[i] = out.(map[string]any)["ID"]
			}()
		}
		wg.Wait()
		for _, id := range ids {
			if id == nil || id != ids[0] {
				t.Fatalf("ids %v", ids)
			}
		}
		if now := e.rows("ar.invoices"); now[0] != before[0]+1 || now[1] != before[1]+1 {
			t.Errorf("rows %v after %v, want one more of each", now, before)
		}
	})
}

func atoi(no string) (n int) {
	fmt.Sscanf(no[len(no)-6:], "%d", &n)
	return n
}

// TestResendAllocation: an allocation sent twice counts once when it says
// what was left to allocate, and credits applied alone do too.
func TestResendAllocation(t *testing.T) {
	e := setup(t)
	cust := e.party("customer", "Alloc Co", nil)
	inv := e.invoice("A-1", cust, "CAD", "2026-04-01", "2099-01-01", "1000", nil)
	r := e.receipt("R-1", cust, "CAD", "2026-04-02", "1000", nil, nil)["ID"].(string)
	req := body{"allocations": []body{{"doc_id": inv, "amount": "400"}}, "expected_unallocated": "1000.00"}
	path := "/ar/receipts/" + r + "/allocations"
	e.ok(200, "POST", path, req)
	e.errCode(409, "ar.alloc.changed", "POST", path, req)
	num(t, "paid", e.ok(200, "GET", "/ar/invoices/"+inv, nil)["amount_paid"], "400")
	// Without it, as before: the amount is added.
	e.ok(200, "POST", path, body{"allocations": []body{{"doc_id": inv, "amount": "100"}}})
	num(t, "paid", e.ok(200, "GET", "/ar/invoices/"+inv, nil)["amount_paid"], "500")
	e.errCode(422, "ar.alloc.bad_amount", "POST", path, with(req, "expected_unallocated", "x"))

	c := e.ok(201, "POST", "/ar/credits", body{"contact_id": cust, "currency": "CAD", "issue_date": "2026-04-03",
		"lines": []body{{"account_code": "4000", "qty": "1", "unit_price": "300"}}})["id"].(string)
	only := body{"contact_id": cust, "currency": "CAD", "payment_date": "2026-04-04", "amount": "0", "idempotency_key": "only",
		"credit_applications": []body{{"credit_id": c, "doc_id": inv, "amount": "100", "expected_unallocated": "300"}}}
	e.ok(201, "POST", "/ar/receipts", only)
	e.errCode(409, "ar.alloc.changed", "POST", "/ar/receipts", only)
	num(t, "paid with credit", e.ok(200, "GET", "/ar/invoices/"+inv, nil)["amount_paid"], "600")
}

// TestLineDecimals: a quantity or price with more decimals than are stored,
// or that is not a number, is refused instead of posting another amount.
func TestLineDecimals(t *testing.T) {
	e := setup(t)
	for _, x := range []struct{ path, date, acct string }{
		{"/ar/invoices", "issue_date", "4000"}, {"/ar/credits", "issue_date", "4000"},
		{"/ap/bills", "bill_date", "6000"}, {"/ap/credits", "issue_date", "6000"},
	} {
		doc := func(qty, price string) body {
			return body{"currency": "CAD", x.date: "2026-04-01", "lines": []body{{"account_code": x.acct, "qty": qty, "unit_price": price}}}
		}
		e.errCode(422, "doc.too_many_decimals", "POST", x.path, doc("1000", "1.23456"))
		e.errCode(422, "doc.too_many_decimals", "POST", x.path, doc("1.00001", "1"))
		e.errCode(422, "doc.bad_number", "POST", x.path, doc("1", "$5"))
		out := e.ok(201, "POST", x.path, doc("1000", "1.234500"))
		total := out["Total"]
		if total == nil {
			total = out["total"]
		}
		num(t, x.path, total, "1234.5")
	}
}
