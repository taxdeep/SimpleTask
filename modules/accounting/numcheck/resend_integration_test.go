package numcheck_test

import (
	"maps"
	"sync"
	"testing"
)

// again posts a request twice more and wants the first transaction back;
// each change to it is refused.
func (e *env) again(path string, b obj, made obj, changes ...obj) {
	e.t.Helper()
	count := func() (n [2]int) {
		if err := e.db.QueryRow(`SELECT (SELECT count(*) FROM bank.transactions), (SELECT count(*) FROM gl.journal_entries)`).
			Scan(&n[0], &n[1]); err != nil {
			e.t.Fatal(err)
		}
		return n
	}
	before := count()
	for range 2 {
		code, out := e.call("POST", path, b)
		if m, _ := out.(obj); code != 200 || m["id"] != made["id"] || m["doc_no"] != made["doc_no"] || m["replayed"] != true {
			e.t.Fatalf("again: %d %v, want 200 and %v", code, out, made["doc_no"])
		}
	}
	for _, c := range changes {
		d := maps.Clone(b)
		maps.Copy(d, c)
		e.refused("bank.duplicate", "POST", path, d)
	}
	if now := count(); now != before {
		e.t.Fatalf("rows %v, want %v", now, before)
	}
}

// TestBankResend: a bank form posted again after a lost response gets the
// transaction it already made.
func TestBankResend(t *testing.T) {
	e := newEnv(t)
	a, _ := e.account("Operating")
	b, _ := e.account("Savings")

	entry := e.entry(a, "2026-03-01", "-31.31")
	entry["cheque_no"] = "000050"
	e.again("/bank/transactions", entry, e.ok("POST", "/bank/transactions", entry),
		obj{"amount": "-31.32"}, obj{"account_id": b}, obj{"date": "2026-03-02"}, obj{"counter_account": "4000"})

	split := obj{"account_id": a, "date": "2026-03-01", "idempotency_key": e.key(), "lines": []any{
		obj{"account": "6000", "amount": "-60"}, obj{"account": "4000", "amount": "-40"}}}
	e.again("/bank/transactions", split, e.ok("POST", "/bank/transactions", split),
		obj{"lines": []any{obj{"account": "6000", "amount": "-60"}}})

	tr := e.transfer(a, b, "2026-03-02")
	e.again("/bank/transfers", tr, e.ok("POST", "/bank/transfers", tr), obj{"amount": "6"}, obj{"from_account_id": b, "to_account_id": a})

	e.ok("POST", "/bank/transactions", obj{"account_id": a, "date": "2026-03-04", "description": "till", "amount": "-20",
		"counter_account": e.undeposited(), "idempotency_key": e.key()})
	_, items := e.call("GET", "/bank/undeposited", nil)
	line := items.([]any)[0].(obj)["line_id"]
	dep := obj{"account_id": a, "date": "2026-03-05", "line_ids": []any{line}, "idempotency_key": e.key()}
	e.again("/bank/deposits", dep, e.ok("POST", "/bank/deposits", dep), obj{"account_id": b}, obj{"date": "2026-03-06"})

	chq := obj{"account_id": a, "date": "2026-03-06", "payee": "Bob", "cheque_no": "000051", "idempotency_key": e.key(),
		"lines": []any{obj{"account_code": "6000", "amount": "12"}}}
	e.again("/bank/cheques", chq, e.ok("POST", "/bank/cheques", chq), obj{"payee": "Rob"}, obj{"cheque_no": "000052"},
		obj{"lines": []any{obj{"account_code": "6000", "amount": "13"}}})

	// A voided one is not given back as if it stood.
	gone := e.entry(a, "2026-03-07", "5")
	e.ok("POST", "/bank/transactions/"+e.ok("POST", "/bank/transactions", gone)["id"].(string)+"/void", nil)
	e.refused("bank.duplicate", "POST", "/bank/transactions", gone)

	// At the same time.
	at := e.entry(a, "2026-03-08", "6")
	nos, wg := make([]any, 5), sync.WaitGroup{}
	for i := range nos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, out := e.call("POST", "/bank/transactions", at)
			nos[i] = out.(obj)["doc_no"]
		}()
	}
	wg.Wait()
	for _, n := range nos {
		if n == nil || n != nos[0] {
			t.Fatalf("numbers %v", nos)
		}
	}
}

// TestOpeningBalance: an opening balance that is not an amount creates no
// account; it used to open at zero.
func TestOpeningBalance(t *testing.T) {
	e := newEnv(t)
	for _, bad := range []string{"10,000.00", "abc"} {
		if code, out := e.call("POST", "/bank/accounts", obj{"name": "Main", "currency": "CAD", "opening_balance": bad}); code != 400 {
			t.Errorf("%s: %d %v", bad, code, out)
		}
	}
	out := e.ok("POST", "/bank/accounts", obj{"name": "Main", "currency": "CAD", "opening_balance": "10000.00"})
	e.want(out["balance"], "10000")
}
