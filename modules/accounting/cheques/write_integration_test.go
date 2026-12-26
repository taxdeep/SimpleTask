package cheques_test

import (
	"fmt"
	"net/url"
	"sort"
	"testing"
)

// gl returns the journal of a written cheque as "code debit credit" lines.
func (e *env) gl(id string, entry int) []string {
	e.t.Helper()
	entries := e.ok("GET", "/bank/cheques/"+id+"/gl", nil)["entries"].([]any)
	if len(entries) <= entry {
		e.t.Fatalf("cheque %s has %d entries", id, len(entries))
	}
	var out []string
	for _, x := range entries[entry].(map[string]any)["lines"].([]any) {
		l := x.(map[string]any)
		out = append(out, fmt.Sprintf("%s %s %s", l["account_code"], l["base_debit"], l["base_credit"]))
	}
	sort.Strings(out)
	return out
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

func TestWriteCheque(t *testing.T) {
	e := newEnv(t)
	bankID, code := e.account("Operating", "bank")
	cardID, _ := e.account("Visa", "credit_card")
	vendor := e.ok("POST", "/parties", map[string]any{"type": "vendor", "name": "Paper Co", "currency": "CAD",
		"address": "1 Main St\nVancouver BC"})["id"].(string)
	line := func(account, amount, tax string) map[string]any {
		return map[string]any{"account_code": account, "description": "Paper", "amount": amount, "tax_code": tax}
	}
	cheque := func(no string, more map[string]any, lines ...map[string]any) map[string]any {
		b := map[string]any{"account_id": bankID, "date": "2026-03-03", "payee_id": vendor, "cheque_no": no,
			"lines": lines, "idempotency_key": e.key()}
		for k, v := range more {
			b[k] = v
		}
		return b
	}
	const path = "/bank/cheques"

	e.refused("bank.cheque_number_required", "POST", path, cheque(" ", nil, line("6000", "10", "")))
	first := cheque("000100", map[string]any{"memo": "March"}, line("6000", "100", "GST5"), line("6000", "50", ""))
	c := e.ok("POST", path, first)
	same(t, "first", []any{c["number"], c["payee"], c["subtotal"], c["total"], c["account_code"], c["tax_included"]},
		[]any{"000100", "Paper Co", "150", "155", code, false})
	same(t, "tax", c["taxes"].([]any)[0].(map[string]any)["amount"], "5.0000")
	same(t, "line as entered", c["lines"].([]any)[0].(map[string]any)["amount"], "100")
	id := c["id"].(string)
	gl := e.gl(id, 0)
	if len(gl) != 4 || gl[0] != code+" 0.0000 155.0000" {
		t.Errorf("journal: %v", gl)
	}
	r := e.wantStatus(code, "000100", "issued")
	same(t, "register", []any{r["payee"], r["amount"], r["memo"], r["doc_id"], r["source"]}, []any{"Paper Co", "155.0000", "March", id, "bank"})
	for q, want := range map[string]int{"155.00": 1, "$155": 1, "55": 0} {
		same(t, "register search "+q, len(e.ok("GET", "/cheques?account="+code+"&q="+url.QueryEscape(q), nil)["items"].([]any)), want)
	}
	same(t, "sent again", e.ok("POST", path, first)["id"], id)
	e.refused("cheque.number_taken", "POST", path, cheque("100", nil, line("6000", "10", "")))

	// Tax included, with the vendor's own tax amount: the total stays.
	c = e.ok("POST", path, cheque("000101", map[string]any{"tax_included": true,
		"tax_overrides": []any{map[string]any{"code": "GST5", "amount": "5.02"}}}, line("6000", "105", "GST5")))
	same(t, "included", []any{c["number"], c["subtotal"], c["total"], c["lines"].([]any)[0].(map[string]any)["amount"]},
		[]any{"000101", "99.98", "105", "105"})
	// The same override on an amount before tax moves the total.
	c = e.ok("POST", path, cheque("000102", map[string]any{
		"tax_overrides": []any{map[string]any{"code": "GST5", "amount": "5.02"}}}, line("6000", "100", "GST5")))
	same(t, "override", []any{c["subtotal"], c["total"]}, []any{"100", "105.02"})
	e.refused("tax.override_unknown", "POST", path, cheque("000103", map[string]any{
		"tax_overrides": []any{map[string]any{"code": "PST7_BC", "amount": "1"}}}, line("6000", "100", "GST5")))

	// A deduction, and a payee used once.
	once := map[string]any{"payee_id": "", "payee": " Bob the Plumber "}
	c = e.ok("POST", path, cheque("000103", once, line("6000", "80", ""), line("4000", "-30", "")))
	same(t, "deduction", []any{c["payee"], c["payee_id"], c["total"]}, []any{"Bob the Plumber", "", "50"})
	same(t, "deduction journal", e.gl(c["id"].(string), 0),
		[]string{code + " 0.0000 50.0000", "4000 0.0000 30.0000", "6000 80.0000 0.0000"})

	// GST is claimed back, PST is part of the cost.
	c = e.ok("POST", path, cheque("000104", map[string]any{"tax_included": true}, line("6000", "112", "GST_PST_BC")))
	same(t, "two taxes", []any{c["subtotal"], c["total"], len(c["taxes"].([]any))}, []any{"100", "112", 2})
	if gl := e.gl(c["id"].(string), 0); len(gl) != 4 || gl[0] != code+" 0.0000 112.0000" || gl[2] != "6000 100.0000 0.0000" || gl[3] != "6000 7.0000 0.0000" {
		t.Errorf("two taxes: %v", gl)
	}

	// Refusals.
	e.refused("bank.payee_required", "POST", path, cheque("000105", map[string]any{"payee_id": "", "payee": " "}, line("6000", "10", "")))
	e.refused("bank.payee_unknown", "POST", path, cheque("000105", map[string]any{"payee_id": bankID}, line("6000", "10", "")))
	e.refused("bank.counter_required", "POST", path, cheque("000105", nil, line("", "10", "")))
	e.refused("bank.counter_is_bank", "POST", path, cheque("000105", nil, line(code, "10", "")))
	e.refused("bank.amount_required", "POST", path, cheque("000105", nil, line("6000", "0", "")))
	e.refused("bank.cheque_not_positive", "POST", path, cheque("000105", nil))
	e.refused("bank.cheque_not_positive", "POST", path, cheque("000105", nil, line("6000", "10", ""), line("6000", "-10", "")))
	e.refused("cheque.not_bank", "POST", path, cheque("5", map[string]any{"account_id": cardID}, line("6000", "10", "")))
	e.wantNext(code, "000105")

	// What is printed: the cheque and, on the stubs, its lines and their tax.
	p := e.ok("GET", "/cheques/print?source=bank&doc="+id, nil)
	same(t, "printout", []any{p["number"], p["date"], p["payee"], p["payee_address"], p["amount"], p["memo"], p["company"], p["status"]},
		[]any{"000100", "2026-03-03", "Paper Co", "1 Main St\nVancouver BC", "155.0000", "March", "Cheque Books", "issued"})
	var stub []any
	for _, x := range p["items"].([]any) {
		stub = append(stub, x.(map[string]any)["reference"], x.(map[string]any)["amount"])
	}
	same(t, "stub", stub, []any{"6000", "100.0000", "6000", "50.0000", "GST5", "5.0000"})

	// Void: reversed, and the number stays used.
	e.ok("POST", "/bank/transactions/"+id+"/void", nil)
	c = e.ok("GET", path+"/"+id, nil)
	same(t, "void", []any{c["status"], c["number"], c["total"]}, []any{"void", "000100", "155"})
	if gl := e.gl(id, 1); len(gl) != 4 || gl[0] != code+" 155.0000 0.0000" {
		t.Errorf("reversal: %v", gl)
	}
	e.wantStatus(code, "000100", "void")
	same(t, "void printout", e.ok("GET", "/cheques/print?source=bank&doc="+id, nil)["status"], "void")

	// One entered on the bank page opens on the same page; another bank
	// entry is no cheque.
	tx := e.ok("POST", "/bank/transactions", e.withdrawal(bankID, "000200", "-75"))
	c = e.ok("GET", path+"/"+tx["id"].(string), nil)
	same(t, "bank page", []any{c["number"], c["payee"], c["total"], c["subtotal"], c["tax_included"]}, []any{"000200", "Landlord", "75", "", true})
	plain := e.ok("POST", "/bank/transactions", e.withdrawal(bankID, "", "-75"))
	for _, x := range []string{plain["id"].(string), "nope"} {
		if s, _ := e.call("GET", path+"/"+x, nil); s != 404 {
			t.Errorf("cheque %s: %d", x, s)
		}
	}
}

func TestPrintVendorPayment(t *testing.T) {
	e := newEnv(t)
	_, code := e.account("Operating", "bank")
	vendor := e.ok("POST", "/parties", map[string]any{"type": "vendor", "name": "Paper Co", "currency": "CAD"})["id"].(string)
	var alloc []any
	for i, amount := range []string{"100", "40"} {
		b := e.ok("POST", "/ap/bills", map[string]any{"vendor_id": vendor, "vendor_ref": fmt.Sprint("PC-", i), "currency": "CAD",
			"bill_date": fmt.Sprint("2026-02-0", i+1), "due_date": "2026-03-01", "idempotency_key": e.key(),
			"lines": []any{map[string]any{"account_code": "6000", "qty": "1", "unit_price": amount}}})
		alloc = append(alloc, map[string]any{"doc_id": b["ID"], "amount": "40"})
	}
	body := e.payment(code, vendor, "000500", "90")
	body["allocations"] = alloc
	pay := e.ok("POST", "/ap/payments", body)["ID"].(string)
	p := e.ok("GET", "/cheques/print?source=ap&doc="+pay, nil)
	var stub []any
	for _, x := range p["items"].([]any) {
		m := x.(map[string]any)
		stub = append(stub, m["date"], m["reference"], m["original"], m["amount"])
	}
	same(t, "stub", stub, []any{"2026-02-01", "PC-0", "100.0000", "40.0000", "2026-02-02", "PC-1", "40.0000", "40.0000"})
	same(t, "amount", p["amount"], "90.0000")
	for _, q := range []string{"source=payroll&doc=" + pay, "source=ap&doc=" + vendor, "source=ap&doc=x"} {
		if s, _ := e.call("GET", "/cheques/print?"+q, nil); s < 400 || s == 500 {
			t.Errorf("print %s: %d", q, s)
		}
	}
}
