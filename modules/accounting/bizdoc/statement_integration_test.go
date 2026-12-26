package bizdoc_test

import (
	"fmt"
	"testing"
)

// TestStatement: a customer statement as of its last day (BL-01 §2.13).
func TestStatement(t *testing.T) {
	e := setup(t)
	acme := e.party("customer", "Acme Ltd", map[string]any{"contact_name": "Wang", "address": "3 Queen St"})
	quiet := e.party("customer", "Quiet Co", nil)
	early := e.party("customer", "Early Payer", nil)
	vend := e.party("vendor", "Only Vendor", nil)

	i1 := e.invoice("S-1", acme, "CAD", "2026-01-10", "2026-02-09", "1000", map[string]any{"reference": "PO-1", "memo": "internal note"})
	i2 := e.invoice("S-2", acme, "CAD", "2026-02-10", "2026-03-12", "500", nil)
	e.invoice("S-3", acme, "USD", "2026-02-20", "2026-03-22", "200", nil)
	gone := e.invoice("S-4", acme, "CAD", "2026-02-21", "", "77", nil)
	e.ok(200, "POST", "/ar/invoices/"+gone+"/void", map[string]any{"reason": "mistake"})
	// February: 400 on S-1. March: the rest of S-1 and 100 of S-2, 50 left over.
	e.receipt("P-1", acme, "CAD", "2026-02-10", "400", []map[string]any{{"doc_id": i1, "amount": "400"}}, map[string]any{"reference": "CHQ 9"})
	e.receipt("P-2", acme, "CAD", "2026-03-05", "750", []map[string]any{{"doc_id": i1, "amount": "600"}, {"doc_id": i2, "amount": "100"}}, nil)
	e.ok(201, "POST", "/ar/credits", map[string]any{"source_id": i2, "issue_date": "2026-03-06",
		"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "30"}}})
	// Paid in February for an invoice of March.
	i5 := e.invoice("E-1", early, "CAD", "2026-03-15", "2026-04-14", "90", nil)
	e.receipt("P-3", early, "CAD", "2026-02-15", "90", []map[string]any{{"doc_id": i5, "amount": "90"}}, nil)

	type row = map[string]any
	get := func(party, from, to string, sections int) []row {
		t.Helper()
		s := e.ok(200, "GET", "/ar/statements/"+party+"?from="+from+"&to="+to, nil)
		var out []row
		for _, x := range s["sections"].([]any) {
			m := x.(row)
			out = append(out, m)
			// Every statement adds up, both ways.
			var open, aged float64
			for _, o := range m["open_items"].([]any) {
				open += f(t, o.(row)["balance"])
			}
			for _, a := range m["aging"].(row) {
				aged += f(t, a)
			}
			closing := f(t, m["closing_balance"])
			if got := f(t, m["opening_balance"]) + f(t, m["debit"]) - f(t, m["credit"]); got != closing || open != closing || aged != closing {
				t.Fatalf("%s %s: closing %v, movement %v, open %v, aging %v", to, m["currency"], closing, got, open, aged)
			}
		}
		if len(out) != sections {
			t.Fatalf("%s to %s: %d sections, want %d: %v", from, to, len(out), sections, s)
		}
		return out
	}
	lines := func(s row, want string) {
		t.Helper()
		var got string
		for _, x := range s["lines"].([]any) {
			l := x.(row)
			got += fmt.Sprintf("%v=%v ", l["number"], l["balance"])
		}
		if got != want {
			t.Fatalf("lines %q, want %q", got, want)
		}
	}

	// February, made after the March payment: that payment is not in it.
	feb := get(acme, "2026-02-01", "2026-02-28", 2)
	num(t, "opening", feb[0]["opening_balance"], "1000")
	num(t, "closing", feb[0]["closing_balance"], "1100")
	// On one day the invoice comes before the payment; the void one is left out.
	lines(feb[0], "S-2=1500 P-1=1100 ")
	first := feb[0]["open_items"].([]any)[0].(row)
	num(t, "S-1 settled by February", first["settled"], "400")
	count(t, "S-1 days overdue", first["days_overdue"], 19)
	num(t, "1-30", feb[0]["aging"].(row)["d1_30"], "600")
	num(t, "current", feb[0]["aging"].(row)["current"], "500")
	if feb[1]["currency"] != "USD" {
		t.Fatalf("second section: %v", feb[1])
	}
	num(t, "usd closing", feb[1]["closing_balance"], "200")

	mar := get(acme, "2026-03-01", "2026-03-31", 2)
	lines(mar[0], "P-2=350 CN-000001=320 ")
	num(t, "march unapplied", mar[0]["aging"].(row)["unapplied"], "-50")
	num(t, "march 1-30", mar[0]["aging"].(row)["d1_30"], "370")
	lines(mar[1], "") // nothing new in USD, still owed

	// The memo is ours: it is not sent.
	s := e.ok(200, "GET", "/ar/statements/"+acme+"?from=2026-01-01&to=2026-01-31", nil)
	if l := s["sections"].([]any)[0].(row)["lines"].([]any)[0].(row); l["reference"] != "PO-1" || l["memo"] != nil {
		t.Fatalf("line: %v", l)
	}
	if p := s["party"].(row); p["name"] != "Acme Ltd" || p["contact_name"] != "Wang" || p["address"] != "3 Queen St" {
		t.Fatalf("party: %v", p)
	}

	// Paid ahead: a negative balance, until the invoice comes.
	num(t, "paid ahead", get(early, "2026-02-01", "2026-02-28", 1)[0]["closing_balance"], "-90")
	num(t, "then even", get(early, "2026-03-01", "2026-03-31", 1)[0]["closing_balance"], "0")
	// Nothing at all is still a statement, in the customer's own currency.
	if q := get(quiet, "2026-03-01", "2026-03-31", 1)[0]; q["currency"] != "CAD" {
		t.Fatalf("quiet: %v", q)
	}

	owing := func(to, want string) {
		t.Helper()
		_, out := e.call("GET", "/ar/statements?to="+to, nil)
		var got string
		for _, x := range out.([]any) {
			m := x.(row)
			got += fmt.Sprint(m["name"], ":")
			for _, b := range m["balances"].([]any) {
				got += fmt.Sprint(b.(row)["currency"], b.(row)["balance"], " ")
			}
		}
		if got != want {
			t.Fatalf("with a balance on %s: %q, want %q", to, got, want)
		}
	}
	owing("2026-01-01", "")
	owing("2026-02-28", "Acme Ltd:CAD1100 USD200 Early Payer:CAD-90 ")
	owing("2026-03-31", "Acme Ltd:CAD320 USD200 ")

	e.errCode(404, "ar.not_found", "GET", "/ar/statements/"+vend+"?from=2026-01-01&to=2026-01-31", nil)
	e.errCode(404, "ar.not_found", "GET", "/ar/statements/nobody?from=2026-01-01&to=2026-01-31", nil)
	for _, q := range []string{"", "?to=2026-01-31", "?from=2026-02-01&to=2026-01-31", "?from=2026-02-30&to=2026-03-31", "?from=2026-01-01&to=x"} {
		e.errCode(400, "ar.bad_query", "GET", "/ar/statements/"+acme+q, nil)
	}
	e.errCode(400, "ar.bad_query", "GET", "/ar/statements", nil)
}

func f(t *testing.T, v any) float64 {
	t.Helper()
	var n float64
	if _, err := fmt.Sscan(fmt.Sprint(v), &n); err != nil {
		t.Fatalf("amount %v: %v", v, err)
	}
	return n
}
