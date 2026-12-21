package gl_store_test

import (
	"context"
	"errors"
	"testing"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
	"citus/core/testdb"
)

func cadLine(code, debit, credit string) glapi.Line {
	l := glapi.Line{AccountCode: code, Currency: "CAD", Rate: money("1"),
		Debit: platform.ZeroMoney(), Credit: platform.ZeroMoney(),
		BaseDebit: platform.ZeroMoney(), BaseCredit: platform.ZeroMoney()}
	if debit != "" {
		l.Debit, l.BaseDebit = money(debit), money(debit)
	}
	if credit != "" {
		l.Credit, l.BaseCredit = money(credit), money(credit)
	}
	return l
}

func accountNet(t *testing.T, pdb *platform.DB, code string) (string, string) {
	t.Helper()
	var d, c string
	if err := pdb.InTx(context.Background(), companyID, func(tx platform.Tx) error {
		return tx.QueryRowContext(context.Background(), `
			SELECT COALESCE(SUM(b.debit_total),0)::text, COALESCE(SUM(b.credit_total),0)::text
			FROM gl.accounts a LEFT JOIN gl.balances b ON b.account_id = a.id
			WHERE a.company_id = $1 AND a.code = $2`, string(companyID), code).Scan(&d, &c)
	}); err != nil {
		t.Fatalf("balance %s: %v", code, err)
	}
	return d, c
}

// TestLockedPeriodTakesAdjustingAndYearEnd: after the month-end close of the
// year's last period, a normal entry is refused but an adjusting one posts,
// and the year-end close still runs (its closing entry goes into the locked
// last period) — previously it failed for good.
func TestLockedPeriodTakesAdjustingAndYearEnd(t *testing.T) {
	db := testdb.Fresh(t)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seedPeriods(t, pdb, "CAD")
	store := gl_store.New()
	svc := gl_service.NewService(store)

	post := func(idem, date string, typ glapi.EntryType, lines ...glapi.Line) error {
		return pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
			_, err := svc.Post(ctx, tx, glapi.PostRequest{IdempotencyKey: idem,
				Source: glapi.SourceRef{Module: "gl", ID: "manual"}, EntryDate: platform.Date(date),
				EntryType: typ, Lines: lines})
			return err
		})
	}
	if err := post("dec:sale", "2026-12-10", glapi.EntryNormal, cadLine("1000", "300.00", ""), cadLine("4000", "", "300.00")); err != nil {
		t.Fatalf("sale: %v", err)
	}

	var p12 glapi.PeriodInfo
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		list, err := store.ListPeriods(ctx, tx)
		p12 = list[11]
		return err
	}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := svc.MonthlyClose(ctx, tx, p12.ID)
		return err
	}); err != nil {
		t.Fatalf("month close P12: %v", err)
	}

	if err := post("dec:late", "2026-12-20", glapi.EntryNormal, cadLine("6000", "10.00", ""), cadLine("1000", "", "10.00")); err == nil {
		t.Fatal("a normal entry must be refused in a locked period")
	}
	if err := post("dec:adj", "2026-12-31", glapi.EntryAdjusting, cadLine("6000", "50.00", ""), cadLine("1000", "", "50.00")); err != nil {
		t.Fatalf("an adjusting entry must post in a locked period: %v", err)
	}

	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		_, err := svc.YearEndClose(ctx, tx, 2026)
		return err
	}); err != nil {
		t.Fatalf("year-end close after P12 month-end: %v", err)
	}
	// 3100 got 300 from the month-end close; the adjusting expense (50) was
	// never month-closed. Year-end moves both: 3200 nets a 250 credit.
	d, c := accountNet(t, pdb, "3200")
	if money(c).Sub(money(d)).String() != "250" {
		t.Fatalf("3200 should net a 250 credit, got debit=%s credit=%s", d, c)
	}
	for _, code := range []string{"3100", "4000", "6000"} {
		if d, c := accountNet(t, pdb, code); d != c {
			t.Fatalf("%s should be zeroed by the year-end close, got debit=%s credit=%s", code, d, c)
		}
	}
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		list, err := store.ListPeriods(ctx, tx)
		for _, p := range list {
			if p.Status != glapi.PeriodClosed {
				t.Fatalf("period %d should be closed, got %s", p.PeriodNo, p.Status)
			}
		}
		return err
	}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if err := post("dec:adj2", "2026-12-31", glapi.EntryAdjusting, cadLine("6000", "1.00", ""), cadLine("1000", "", "1.00")); err == nil {
		t.Fatal("nothing may post into a closed period")
	}
}

// TestPostManual: manual entries cannot pick system entry types, and their
// base amounts come from the rate, not from the client.
func TestPostManual(t *testing.T) {
	db := testdb.Fresh(t)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seedPeriods(t, pdb, "CAD")
	svc := gl_service.NewService(gl_store.New())

	manual := func(idem string, typ glapi.EntryType, lines ...glapi.Line) (glapi.PostedEntry, error) {
		var out glapi.PostedEntry
		err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
			var err error
			out, err = svc.PostManual(ctx, tx, glapi.PostRequest{IdempotencyKey: idem,
				Source: glapi.SourceRef{Module: "gl", ID: "manual"}, EntryDate: "2026-03-10",
				EntryType: typ, Lines: lines})
			return err
		})
		return out, err
	}

	for _, typ := range []glapi.EntryType{glapi.EntryClosing, glapi.EntryReversal} {
		_, err := manual("m:"+string(typ), typ, cadLine("6000", "5.00", ""), cadLine("1000", "", "5.00"))
		var in *gl_domain.InputError
		if !errors.As(err, &in) || in.Code != "gl.bad_entry_type" {
			t.Fatalf("%s: want gl.bad_entry_type, got %v", typ, err)
		}
	}

	// USD 1,000 at 1.35 against CAD 1,350. The client claims base 1,000 for
	// the USD line (what the old page sent): it is ignored.
	usd := glapi.Line{AccountCode: "1000", Currency: "USD", Rate: money("1.35"),
		Debit: money("1000.00"), BaseDebit: money("1000.00")}
	cad := cadLine("4000", "", "1350.00")
	cad.Rate = money("2") // a stray rate on a base line is forced to 1
	posted, err := manual("m:usd", "", usd, cad)
	if err != nil {
		t.Fatalf("post foreign entry: %v", err)
	}
	type row struct{ cur, rate, bd, bc string }
	var rows []row
	if err := pdb.InTx(ctx, companyID, func(tx platform.Tx) error {
		rs, err := tx.QueryContext(ctx, `
			SELECT l.currency, l.fx_rate::text, l.base_debit::text, l.base_credit::text
			FROM gl.journal_lines l JOIN gl.journal_entries e ON e.id = l.entry_id
			WHERE e.id = $1 ORDER BY l.base_debit DESC`, posted.EntryID)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var r row
			if err := rs.Scan(&r.cur, &r.rate, &r.bd, &r.bc); err != nil {
				return err
			}
			rows = append(rows, r)
		}
		var typ string
		if err := tx.QueryRowContext(ctx, `SELECT entry_type::text FROM gl.journal_entries WHERE id = $1`,
			posted.EntryID).Scan(&typ); err != nil {
			return err
		}
		if typ != "normal" {
			t.Fatalf("empty entry type should post as normal, got %s", typ)
		}
		return rs.Err()
	}); err != nil {
		t.Fatalf("read lines: %v", err)
	}
	if len(rows) != 2 || rows[0].cur != "USD" || money(rows[0].bd).String() != "1350" ||
		rows[1].cur != "CAD" || money(rows[1].rate).String() != "1" || money(rows[1].bc).String() != "1350" {
		t.Fatalf("unexpected lines: %+v", rows)
	}

	// Balanced in original amounts, not in base: refused.
	if _, err := manual("m:unbal", "", glapi.Line{AccountCode: "1000", Currency: "USD", Rate: money("1.35"),
		Debit: money("1000.00")}, cadLine("4000", "", "1000.00")); err == nil {
		t.Fatal("an entry that does not balance in base currency must be refused")
	}
	// A foreign line without a rate: refused with a code.
	_, err = manual("m:norate", "", glapi.Line{AccountCode: "1000", Currency: "USD", Debit: money("1.00")},
		cadLine("4000", "", "1.00"))
	var in *gl_domain.InputError
	if !errors.As(err, &in) || in.Code != "gl.bad_rate" {
		t.Fatalf("want gl.bad_rate, got %v", err)
	}
}
