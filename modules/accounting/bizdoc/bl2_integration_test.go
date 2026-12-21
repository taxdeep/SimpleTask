// Integration tests for business line phase BL-2 (BL-02 TASK-B111–B114 and
// the credit_applications part of B105): credit notes and vendor credits,
// void, a document's gl entries, and the line settings.
package bizdoc_test

import (
	"net/http"
	"testing"
)

func (e *env) allocs(path string) []any {
	e.t.Helper()
	_, out := e.call("GET", path, nil)
	arr, _ := out.([]any)
	return arr
}

// glLines flattens the lines of one entry kind of GET …/{id}/gl into
// "account:debit:credit" amounts by account.
func glSums(t *testing.T, gl map[string]any, kind string) map[string][2]string {
	t.Helper()
	out := map[string][2]string{}
	for _, e := range gl["entries"].([]any) {
		ent := e.(map[string]any)
		if ent["kind"] != kind {
			continue
		}
		for _, l := range ent["lines"].([]any) {
			m := l.(map[string]any)
			out[m["account_code"].(string)] = [2]string{m["debit"].(string), m["credit"].(string)}
		}
	}
	return out
}

func TestCreditNotes(t *testing.T) {
	e := setup(t)
	cust := e.party("customer", "Credit Co", nil)
	i1 := e.ok(201, "POST", "/ar/invoices", map[string]any{
		"invoice_no": "C-I1", "contact_id": cust, "currency": "CAD", "issue_date": "2026-04-01", "due_date": "2099-01-01",
		"lines": []map[string]any{
			{"account_code": "4000", "qty": "1", "unit_price": "100", "tax_code_id": "GST"},
			{"account_code": "4000", "qty": "1", "unit_price": "900"},
		},
	})["ID"].(string)

	// Issued against an invoice: customer and currency default to the
	// invoice's, and the credit is allocated to it at once.
	c1 := e.ok(201, "POST", "/ar/credits", map[string]any{
		"source_id": i1, "issue_date": "2026-04-05", "reference": "RMA-1", "memo": "returned",
		"lines": []map[string]any{{"account_code": "4000", "qty": "2", "unit_price": "100", "tax_code_id": "GST"}},
	})
	if c1["credit_no"] != "CN-000001" {
		t.Fatalf("credit: %v", c1)
	}
	num(t, "c1 total", c1["total"], "210")
	num(t, "c1 allocated", c1["allocated"], "210")
	c1id := c1["id"].(string)

	inv := e.ok(200, "GET", "/ar/invoices/"+i1, nil)
	num(t, "i1 paid", inv["amount_paid"], "210")
	if inv["status"] != "partial" {
		t.Fatalf("i1 status %v", inv["status"])
	}
	if a := inv["allocations"].([]any); len(a) != 1 || a[0].(map[string]any)["kind"] != "credit" ||
		a[0].(map[string]any)["payment_no"] != "CN-000001" {
		t.Fatalf("i1 allocations: %v", a)
	}

	d := e.ok(200, "GET", "/ar/credits/"+c1id, nil)
	if d["credit_no"] != "CN-000001" || d["contact_id"] != cust || d["source_number"] != "C-I1" ||
		d["source_id"] != i1 || d["reference"] != "RMA-1" || d["status"] != "posted" {
		t.Fatalf("credit detail: %v", d)
	}
	num(t, "c1 detail allocated", d["allocated"], "210")
	num(t, "c1 detail unallocated", d["unallocated"], "0")
	if _, ok := d["amount_paid"]; ok {
		t.Fatalf("credit detail keeps invoice keys: %v", d)
	}
	num(t, "c1 tax", d["tax_breakdown"].([]any)[0].(map[string]any)["amount"], "10")
	g := glSums(t, e.ok(200, "GET", "/ar/credits/"+c1id+"/gl", nil), "original")
	num(t, "credit debits income", g["4000"][0], "200")
	num(t, "credit debits output tax", g["2200"][0], "10")
	num(t, "credit credits AR", g["1200"][1], "210")

	// Against a paid invoice the credit stays unused (customer credit).
	i2 := e.invoice("C-I2", cust, "CAD", "2026-04-02", "2099-01-01", "100", nil)
	e.receipt("C-R1", cust, "CAD", "2026-04-03", "100", []map[string]any{{"doc_id": i2, "amount": "100"}}, nil)
	c2 := e.ok(201, "POST", "/ar/credits", map[string]any{
		"source_id": i2, "issue_date": "2026-04-06",
		"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "50"}},
	})
	num(t, "c2 allocated", c2["allocated"], "0")
	c2id := c2["id"].(string)
	items, page := e.list("/ar/credits?limit=10")
	if len(items) != 2 {
		t.Fatalf("credits: %v", page)
	}
	sc := page["status_counts"].(map[string]any)
	count(t, "credits unallocated", sc["unallocated"], 1)
	count(t, "credits allocated", sc["allocated"], 1)
	items, _ = e.list("/ar/credits?limit=10&q=c-i1")
	if len(items) != 1 || items[0].(map[string]any)["source_number"] != "C-I1" {
		t.Fatalf("credits q by source: %v", items)
	}
	// The unused credit lowers the customer's balance: 1005 − 210 − 50.
	items, _ = e.list("/ar/customers?limit=10")
	num(t, "balance with credit", items[0].(map[string]any)["balance"], "745")
	num(t, "unallocated with credit", items[0].(map[string]any)["unallocated"], "50")

	// Allocate it later, then undo.
	e.ok(200, "POST", "/ar/credits/"+c2id+"/allocations", map[string]any{
		"allocations": []map[string]any{{"doc_id": i1, "amount": "50"}}})
	num(t, "i1 paid after c2", e.ok(200, "GET", "/ar/invoices/"+i1, nil)["amount_paid"], "260")
	if a := e.allocs("/ar/allocations?credit_id=" + c2id); len(a) != 1 {
		t.Fatalf("credit_id allocations: %v", a)
	}
	byDoc := e.allocs("/ar/allocations?doc_id=" + i1)
	if len(byDoc) != 2 {
		t.Fatalf("doc_id allocations: %v", byDoc)
	}
	aid := ""
	for _, a := range byDoc {
		if m := a.(map[string]any); m["payment_id"] == c2id {
			aid = m["id"].(string)
		}
	}
	if code, _ := e.call("DELETE", "/ar/allocations/"+aid, nil); code != http.StatusNoContent {
		t.Fatalf("delete credit allocation: %d", code)
	}
	num(t, "i1 paid after undo", e.ok(200, "GET", "/ar/invoices/"+i1, nil)["amount_paid"], "210")

	e.errCode(422, "ar.bad_source", "POST", "/ar/credits", map[string]any{
		"source_id": i1, "currency": "USD", "issue_date": "2026-04-06",
		"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "5"}}})
	e.errCode(422, "ar.bad_source", "POST", "/ar/credits", map[string]any{
		"source_id": "00000000-0000-0000-0000-000000000001", "issue_date": "2026-04-06",
		"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "5"}}})

	// A receipt that also applies a credit, in one request.
	r := e.receipt("C-R2", cust, "CAD", "2026-04-10", "100", []map[string]any{{"doc_id": i1, "amount": "100"}},
		map[string]any{"credit_applications": []map[string]any{{"credit_id": c2id, "doc_id": i1, "amount": "50"}}})
	num(t, "credit applied", r["CreditApplied"], "50")
	num(t, "i1 paid after receipt+credit", e.ok(200, "GET", "/ar/invoices/"+i1, nil)["amount_paid"], "360")

	// Receipt + credit over the invoice balance: the whole request fails.
	i3 := e.invoice("C-I3", cust, "CAD", "2026-04-11", "2099-01-01", "100", nil)
	c3 := e.ok(201, "POST", "/ar/credits", map[string]any{"contact_id": cust, "currency": "CAD", "issue_date": "2026-04-11",
		"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "80"}}})["id"].(string)
	before := e.ok(200, "GET", "/ar/next-number?type=receipt", nil)["number"]
	_, page = e.list("/ar/receipts?limit=1")
	receipts := page["total_count"]
	e.errCode(422, "ar.alloc.exceeds_balance", "POST", "/ar/receipts", map[string]any{
		"contact_id": cust, "currency": "CAD", "payment_date": "2026-04-12", "amount": "50",
		"allocations":         []map[string]any{{"doc_id": i3, "amount": "50"}},
		"credit_applications": []map[string]any{{"credit_id": c3, "doc_id": i3, "amount": "80"}}})
	num(t, "i3 untouched", e.ok(200, "GET", "/ar/invoices/"+i3, nil)["amount_paid"], "0")
	if _, page = e.list("/ar/receipts?limit=1"); page["total_count"] != receipts {
		t.Fatalf("receipt created despite failure: %v", page["total_count"])
	}
	if n := e.ok(200, "GET", "/ar/next-number?type=receipt", nil)["number"]; n != before {
		t.Fatalf("number consumed despite failure: %v -> %v", before, n)
	}
	// Amount 0: only apply the credit, no receipt.
	r = e.ok(201, "POST", "/ar/receipts", map[string]any{"contact_id": cust, "currency": "CAD", "payment_date": "2026-04-12",
		"amount": "0", "credit_applications": []map[string]any{{"credit_id": c3, "doc_id": i3, "amount": "80"}}})
	if r["ID"] != "" || r["Status"] != "credit_only" {
		t.Fatalf("credit-only receipt: %v", r)
	}
	num(t, "i3 paid by credit", e.ok(200, "GET", "/ar/invoices/"+i3, nil)["amount_paid"], "80")
	if _, page = e.list("/ar/receipts?limit=1"); page["total_count"] != receipts {
		t.Fatalf("credit-only created a receipt: %v", page["total_count"])
	}
	e.errCode(422, "ar.alloc.exceeds_unallocated", "POST", "/ar/receipts", map[string]any{"contact_id": cust,
		"currency": "CAD", "payment_date": "2026-04-12", "amount": "0",
		"credit_applications": []map[string]any{{"credit_id": c3, "doc_id": i3, "amount": "1"}}})

	// AP mirror: a vendor credit reverses recoverable tax to input tax.
	vend := e.party("vendor", "Credit Vendor", nil)
	bill := e.ok(201, "POST", "/ap/bills", map[string]any{"bill_no": "VB-9", "vendor_id": vend, "currency": "CAD",
		"bill_date": "2026-04-01", "due_date": "2099-01-01",
		"lines": []map[string]any{{"account_code": "6000", "qty": "1", "unit_price": "100", "tax_code_id": "GST"}}})["ID"].(string)
	vc := e.ok(201, "POST", "/ap/credits", map[string]any{"source_id": bill, "issue_date": "2026-04-02", "vendor_ref": "VCN-1",
		"lines": []map[string]any{{"account_code": "6000", "qty": "1", "unit_price": "100", "tax_code_id": "GST"}}})
	if vc["credit_no"] != "VC-000001" {
		t.Fatalf("vendor credit: %v", vc)
	}
	num(t, "vc allocated", vc["allocated"], "105")
	if b := e.ok(200, "GET", "/ap/bills/"+bill, nil); b["status"] != "paid" {
		t.Fatalf("bill after vendor credit: %v", b["status"])
	}
	vd := e.ok(200, "GET", "/ap/credits/"+vc["id"].(string), nil)
	if vd["vendor_ref"] != "VCN-1" || vd["vendor_name"] != "Credit Vendor" || vd["source_number"] != "VB-9" {
		t.Fatalf("vendor credit detail: %v", vd)
	}
	num(t, "vc recoverable", vd["tax_breakdown"].([]any)[0].(map[string]any)["recoverable"], "5")
	g = glSums(t, e.ok(200, "GET", "/ap/credits/"+vc["id"].(string)+"/gl", nil), "original")
	num(t, "vc debits AP", g["2100"][0], "105")
	num(t, "vc credits expense", g["6000"][1], "100")
	num(t, "vc credits input tax", g["1300"][1], "5")
}

func TestVoid(t *testing.T) {
	e := setup(t)
	cust := e.party("customer", "Void Co", nil)
	void := func(path, reason string) (int, map[string]any) {
		code, out := e.call("POST", path+"/void", map[string]any{"reason": reason})
		m, _ := out.(map[string]any)
		return code, m
	}
	i1 := e.invoice("V-1", cust, "CAD", "2026-05-01", "2099-01-01", "300", nil)
	e.errCode(422, "ar.void_reason_required", "POST", "/ar/invoices/"+i1+"/void", map[string]any{"reason": "  "})
	if code, out := void("/ar/invoices/"+i1, "typo"); code != 200 || out["status"] != "void" {
		t.Fatalf("void: %d %v", code, out)
	}
	d := e.ok(200, "GET", "/ar/invoices/"+i1, nil)
	if d["status"] != "void" || d["void_reason"] != "typo" || d["voided_at"] == nil {
		t.Fatalf("voided invoice: %v", d)
	}
	gl := e.ok(200, "GET", "/ar/invoices/"+i1+"/gl", nil)
	entries := gl["entries"].([]any)
	if len(entries) != 2 || entries[1].(map[string]any)["date"] != "2026-05-01" {
		t.Fatalf("gl entries: %v", entries)
	}
	orig, rev := glSums(t, gl, "original"), glSums(t, gl, "reversal")
	num(t, "orig AR debit", orig["1200"][0], "300")
	num(t, "reversal AR credit", rev["1200"][1], "300")
	num(t, "reversal income debit", rev["4000"][0], "300")
	var net string
	if err := e.db.QueryRow(`SELECT COALESCE(sum(l.debit - l.credit), 0)::text FROM gl.journal_lines l
		JOIN gl.accounts a ON a.id = l.account_id WHERE a.code = '1200'`).Scan(&net); err != nil {
		t.Fatal(err)
	}
	num(t, "AR back to zero", net, "0")
	_, page := e.list("/ar/invoices?limit=10")
	if len(page["totals"].([]any)) != 0 {
		t.Fatalf("void counted in totals: %v", page["totals"])
	}
	e.errCode(409, "doc.already_void", "POST", "/ar/invoices/"+i1+"/void", map[string]any{"reason": "again"})

	// Allocations block the void until they are removed.
	i2 := e.invoice("V-2", cust, "CAD", "2026-05-02", "2099-01-01", "100", nil)
	e.receipt("V-R1", cust, "CAD", "2026-05-03", "60", []map[string]any{{"doc_id": i2, "amount": "60"}}, nil)
	items, _ := e.list("/ar/receipts?limit=10")
	rid := items[0].(map[string]any)["id"].(string)
	e.errCode(409, "doc.has_allocations", "POST", "/ar/invoices/"+i2+"/void", map[string]any{"reason": "x"})
	e.errCode(409, "doc.has_allocations", "POST", "/ar/receipts/"+rid+"/void", map[string]any{"reason": "x"})
	aid := e.allocs("/ar/allocations?payment_id=" + rid)[0].(map[string]any)["id"].(string)
	if code, _ := e.call("DELETE", "/ar/allocations/"+aid, nil); code != http.StatusNoContent {
		t.Fatal("unallocate")
	}
	if code, _ := void("/ar/receipts/"+rid, "bounced"); code != 200 {
		t.Fatal("void receipt")
	}
	if r := e.ok(200, "GET", "/ar/receipts/"+rid, nil); r["status"] != "void" || r["void_reason"] != "bounced" {
		t.Fatalf("voided receipt: %v", r)
	}
	if len(e.ok(200, "GET", "/ar/receipts/"+rid+"/gl", nil)["entries"].([]any)) != 2 {
		t.Fatal("receipt gl entries")
	}
	if inv := e.ok(200, "GET", "/ar/invoices/"+i2, nil); inv["status"] != "posted" {
		t.Fatalf("invoice after receipt void: %v", inv["status"])
	}

	// Credit notes: allocated ones cannot be voided, unused ones can.
	c := e.ok(201, "POST", "/ar/credits", map[string]any{"source_id": i2, "issue_date": "2026-05-04",
		"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "10"}}})["id"].(string)
	e.errCode(409, "doc.has_allocations", "POST", "/ar/credits/"+c+"/void", map[string]any{"reason": "x"})
	c2 := e.ok(201, "POST", "/ar/credits", map[string]any{"contact_id": cust, "currency": "CAD", "issue_date": "2026-05-04",
		"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "10"}}})["id"].(string)
	if code, _ := void("/ar/credits/"+c2, "dup"); code != 200 {
		t.Fatal("void credit")
	}

	// A period that is not open refuses the void.
	i3 := e.invoice("V-3", cust, "CAD", "2026-06-10", "2099-01-01", "100", nil)
	if _, err := e.db.Exec(`UPDATE gl.periods SET status = 'locked' WHERE start_date = '2026-06-01'`); err != nil {
		t.Fatal(err)
	}
	e.errCode(409, "period.not_open", "POST", "/ar/invoices/"+i3+"/void", map[string]any{"reason": "late"})
	e.errCode(404, "ar.not_found", "POST", "/ar/invoices/00000000-0000-0000-0000-000000000001/void", map[string]any{"reason": "x"})
	e.errCode(404, "ar.not_found", "GET", "/ar/invoices/00000000-0000-0000-0000-000000000001/gl", nil)

	// AP mirror.
	vend := e.party("vendor", "Void Vendor", nil)
	b := e.ok(201, "POST", "/ap/bills", map[string]any{"bill_no": "VB-1", "vendor_id": vend, "currency": "CAD",
		"bill_date": "2026-05-05", "lines": []map[string]any{{"account_code": "6000", "qty": "1", "unit_price": "40"}}})["ID"].(string)
	if code, _ := void("/ap/bills/"+b, "wrong vendor"); code != 200 {
		t.Fatal("void bill")
	}
	rev = glSums(t, e.ok(200, "GET", "/ap/bills/"+b+"/gl", nil), "reversal")
	num(t, "bill reversal debits AP", rev["2100"][0], "40")
}

func TestSettings(t *testing.T) {
	e := setup(t)
	s := e.ok(200, "GET", "/ar/settings", nil)
	if s["saved"] != false || s["default_bank_account"] != "1000" || s["default_account"] != "4000" ||
		s["statement_note"] != "" {
		t.Fatalf("defaults: %v", s)
	}
	count(t, "default terms", s["default_terms_days"], 30)
	nums := s["numbering"].([]any)
	if len(nums) != 3 || nums[0].(map[string]any)["prefix"] != "INV-" || nums[2].(map[string]any)["type"] != "credit" {
		t.Fatalf("numbering: %v", nums)
	}

	s = e.ok(200, "PUT", "/ar/settings", map[string]any{
		"default_terms_days": 45, "default_bank_account": "1010", "statement_note": "Thank you",
		"numbering": []map[string]any{{"type": "invoice", "prefix": "F-", "digits": 4, "next": 7}},
	})
	if s["saved"] != true || s["default_bank_account"] != "1010" || s["statement_note"] != "Thank you" {
		t.Fatalf("saved: %v", s)
	}
	count(t, "terms", s["default_terms_days"], 45)
	if n := e.ok(200, "GET", "/ar/next-number?type=invoice", nil)["number"]; n != "F-0007" {
		t.Fatalf("prefix change not reflected: %v", n)
	}
	// Fields not sent keep their value.
	s = e.ok(200, "PUT", "/ar/settings", map[string]any{"quote_valid_days": 14, "version": s["version"]})
	if s["default_bank_account"] != "1010" {
		t.Fatalf("partial put: %v", s)
	}
	count(t, "quote days", s["quote_valid_days"], 14)

	// The default bank account is used when a receipt names none.
	cust := e.party("customer", "Settings Co", nil)
	e.receipt("S-R1", cust, "CAD", "2026-07-01", "20", nil, nil)
	items, _ := e.list("/ar/receipts?limit=10")
	if items[0].(map[string]any)["account_code"] != "1010" {
		t.Fatalf("default bank account not used: %v", items[0])
	}

	e.errCode(422, "ar.invalid_settings", "PUT", "/ar/settings", map[string]any{"default_bank_account": "4000"})
	e.errCode(422, "ar.invalid_settings", "PUT", "/ar/settings", map[string]any{"default_terms_days": 400})
	e.errCode(422, "ar.invalid_settings", "PUT", "/ar/settings", map[string]any{"default_account": "9999"})
	e.errCode(422, "ar.invalid_settings", "PUT", "/ar/settings",
		map[string]any{"numbering": []map[string]any{{"type": "bogus", "prefix": "X", "digits": 4, "next": 1}}})
	e.errCode(422, "ar.invalid_settings", "PUT", "/ar/settings",
		map[string]any{"numbering": []map[string]any{{"type": "invoice", "prefix": "X", "digits": 0, "next": 1}}})
	e.errCode(409, "ar.settings_changed", "PUT", "/ar/settings", map[string]any{"version": 0, "statement_note": "x"})

	a := e.ok(200, "GET", "/ap/settings", nil)
	if a["default_account"] != "6000" || a["numbering"].([]any)[2].(map[string]any)["prefix"] != "VC-" {
		t.Fatalf("ap settings: %v", a)
	}
	if _, ok := a["quote_valid_days"]; ok {
		t.Fatalf("ap settings has AR fields: %v", a)
	}
}
