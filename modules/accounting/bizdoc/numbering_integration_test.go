package bizdoc_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"citus/core/audit"
	"citus/core/platform"
)

// auditLog keeps what was recorded, in memory.
type auditLog struct{ entries []audit.Entry }

func (a *auditLog) Append(_ context.Context, _ platform.Tx, e audit.Entry) error {
	a.entries = append(a.entries, e)
	return nil
}

// TestNumberingPage covers the numbering page: one list for AR and AP, numbers by
// year with a counter per year, going on from a typed number, and what it
// refuses.
func TestNumberingPage(t *testing.T) {
	e := setup(t)
	if _, err := e.db.Exec(`INSERT INTO gl.periods (company_id, fiscal_year, period_no, start_date, end_date, status)
		SELECT $1, 2025, m, make_date(2025, m, 1), (make_date(2025, m, 1) + interval '1 month - 1 day')::date, 'open'
		FROM generate_series(1, 12) m`, cid); err != nil {
		t.Fatal(err)
	}
	rows := func(m map[string]any) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, x := range m["items"].([]any) {
			r := x.(map[string]any)
			out[fmt.Sprint(r["module"], ".", r["type"])] = r
		}
		return out
	}
	get := func() map[string]map[string]any { return rows(e.ok(200, "GET", "/numbering", nil)) }
	item := func(typ, prefix string, yearly bool, digits int, next any) map[string]any {
		m := map[string]any{"module": "ar", "type": typ, "prefix": prefix, "yearly": yearly, "digits": digits}
		if next != nil {
			m["next"] = next
		}
		return m
	}
	put := func(items ...map[string]any) map[string]map[string]any {
		t.Helper()
		return rows(e.ok(200, "PUT", "/numbering", map[string]any{"items": items}))
	}
	refused := func(status int, code string, it map[string]any) {
		t.Helper()
		e.errCode(status, "numbering."+code, "PUT", "/numbering", map[string]any{"items": []map[string]any{it}})
	}
	post := func(want, no, date string, cont bool) {
		t.Helper()
		out := e.ok(201, "POST", "/ar/invoices", map[string]any{
			"invoice_no": no, "continue_numbering": cont, "currency": "CAD", "issue_date": date,
			"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "10"}},
		})
		if out["InvoiceNo"] != want {
			t.Fatalf("posted %v, want %s", out["InvoiceNo"], want)
		}
	}
	next := func(want, date string) {
		t.Helper()
		if n := e.ok(200, "GET", "/ar/next-number?type=invoice&date="+date, nil)["number"]; n != want {
			t.Fatalf("next for %s is %v, want %s", date, n, want)
		}
	}

	r := get()
	if len(r) != 6 || r["ar.invoice"]["number"] != "INV-000001" || r["ap.vcredit"]["number"] != "VC-000001" {
		t.Fatalf("defaults: %v", r)
	}

	// Going on from a typed number: only when asked, only forwards, and also
	// from one typed without the zeros.
	post("INV-000050", "INV-000050", "2026-06-01", false)
	next("INV-000001", "2026-06-01")
	post("INV-0100", "INV-0100", "2026-06-01", true)
	next("INV-000101", "2026-06-01")
	post("INV-000060", "INV-000060", "2026-06-01", true) // behind: stays
	post("SPECIAL-900", "SPECIAL-900", "2026-06-01", true)
	next("INV-000101", "2026-06-01")

	// By year: each year has its own counter, by the document's date.
	put(item("invoice", "INV-", true, 5, nil))
	post("INV-2026-00001", "", "2026-06-01", false)
	post("INV-2026-00002", "", "2026-07-01", false)
	post("INV-2025-00001", "", "2025-12-31", false)
	next("INV-2026-00003", "2026-01-01")
	next("INV-2025-00002", "2025-01-01")
	next("INV-2027-00001", "2027-01-01")
	post("INV-2026-00010", "INV-2026-00010", "2026-06-01", true)
	next("INV-2026-00011", "2026-06-01")
	// Last year's number on this year's document does not move this year.
	post("INV-2025-00900", "INV-2025-00900", "2026-06-01", true)
	next("INV-2026-00011", "2026-06-01")
	next("INV-2025-00002", "2025-06-01")
	e.errCode(422, "ar.bad_date", "GET", "/ar/next-number?type=invoice&date=2026-13-01", nil)
	e.errCode(422, "ar.bad_date", "POST", "/ar/invoices", map[string]any{"currency": "CAD", "issue_date": "soon",
		"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "10"}}})

	// Back to one running number: it goes on where it was.
	put(item("invoice", "INV-", false, 6, nil))
	next("INV-000101", "2026-06-01")

	// A new prefix keeps counting; a new next number must be unused.
	put(item("invoice", "S/", false, 4, nil))
	next("S/0101", "2026-06-01")
	put(item("invoice", "S/", false, 4, 7))
	post("S/0007", "", "2026-06-01", false)
	refused(409, "number_taken", item("invoice", "S/", false, 4, 7))
	next("S/0008", "2026-06-01")
	put(item("invoice", "", false, 4, 1001)) // no prefix at all
	next("1001", "2026-06-01")

	// The page showed the settings of before somebody else's change.
	stale := item("invoice", "N-", false, 4, nil)
	stale["was"] = map[string]any{"prefix": "S/", "yearly": false, "digits": 4}
	refused(409, "version_conflict", stale)
	next("1001", "2026-06-01")

	refused(422, "bad_prefix", item("invoice", "INV 1", false, 4, nil))
	refused(422, "bad_prefix", item("invoice", "INV1", false, 4, nil))
	refused(422, "bad_prefix", item("invoice", "ABCDEFGHIJKLMNOPQRSTU", false, 4, nil))
	refused(422, "bad_digits", item("invoice", "INV-", false, 0, nil))
	refused(422, "bad_next", item("invoice", "INV-", false, 4, 0))
	refused(400, "bad_type", item("bogus", "X-", false, 4, nil))
	refused(400, "bad_type", map[string]any{"module": "zz", "type": "invoice", "prefix": "X-", "digits": 4})
	// One bad row saves none of them.
	e.errCode(422, "numbering.bad_digits", "PUT", "/numbering", map[string]any{"items": []map[string]any{
		item("receipt", "R-", false, 4, nil), item("credit", "C-", false, 99, nil)}})
	if p := get()["ar.receipt"]["prefix"]; p != "RCPT-" {
		t.Fatalf("half saved: %v", p)
	}

	// Every change is recorded, a save that changes nothing is not.
	n := len(e.audit.entries)
	put(item("receipt", "RCPT-", false, 6, nil))
	if len(e.audit.entries) != n {
		t.Fatal("an unchanged row was recorded")
	}
	put(item("receipt", "R-", true, 3, 5))
	if len(e.audit.entries) != n+1 {
		t.Fatalf("%d records, want 1", len(e.audit.entries)-n)
	}
	last := e.audit.entries[n]
	b, _ := json.Marshal([]any{last.EntityID, last.Before, last.After})
	year := e.ok(200, "GET", "/numbering", nil)["year"]
	want := fmt.Sprintf(`["ar.receipt",{"digits":6,"next":1,"prefix":"RCPT-","yearly":false},{"digits":3,"next":5,"prefix":"R-","year":%v,"yearly":true}]`, year)
	if string(b) != want {
		t.Fatalf("recorded %s\nwant %s", b, want)
	}
	if got := get()["ar.receipt"]; got["number"] != fmt.Sprintf("R-%v-005", year) {
		t.Fatalf("receipt row %v", got)
	}

	// Many documents at once in a year that has no counter yet: no number
	// twice, none left out.
	put(item("credit", "CN-", true, 4, nil))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e.call("POST", "/ar/credits", map[string]any{"currency": "CAD", "issue_date": "2025-03-01",
				"lines": []map[string]any{{"account_code": "4000", "qty": "1", "unit_price": "1"}}})
		}()
	}
	wg.Wait()
	var cnt int
	var hi string
	if err := e.db.QueryRow(`SELECT count(*), max(credit_no) FROM ar.credits WHERE company_id = $1`, cid).Scan(&cnt, &hi); err != nil {
		t.Fatal(err)
	}
	if cnt != 8 || hi != "CN-2025-0008" {
		t.Fatalf("%d credits up to %s", cnt, hi)
	}
}
