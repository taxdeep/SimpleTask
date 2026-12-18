package gl_store_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	glapi "simpletask/accounting/internal/engine/gl/api"
	gl_service "simpletask/accounting/internal/engine/gl/service"
	gl_store "simpletask/accounting/internal/engine/gl/store"
	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/engine/provision"
	"simpletask/accounting/internal/engine/setup"
	"simpletask/accounting/internal/engine/testdb"
)

// reportFixture is a fully provisioned company (real migrations, default
// chart: 1000 cash, 3100 current-year earnings, 3200 retained earnings, 4000
// sales, 6000 expenses) with calendar fiscal years 2026 and 2027.
type reportFixture struct {
	t     *testing.T
	db    *platform.DB
	store *gl_store.Store
	svc   *gl_service.Service
	cid   platform.CompanyID
	n     int
}

func newReportFixture(t *testing.T) *reportFixture {
	pool := testdb.Fresh(t)
	ctx := context.Background()
	adm, err := setup.NewService(pool).CreateFirstAdmin(ctx, "owner@example.com", "correct-horse-battery-9", "Report Books", "CAD")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	f := &reportFixture{t: t, db: platform.NewDB(pool, platform.DBConfig{}), store: gl_store.New(), cid: platform.CompanyID(adm.CompanyID)}
	f.svc = gl_service.NewService(f.store)
	f.tx(func(tx platform.Tx) error {
		for _, y := range []int{2026, 2027} {
			if _, err := provision.EnsureFiscalYear(ctx, tx, adm.CompanyID, y); err != nil {
				return err
			}
		}
		return nil
	})
	return f
}

func (f *reportFixture) tx(fn func(tx platform.Tx) error) {
	f.t.Helper()
	if err := f.db.InTx(context.Background(), f.cid, fn); err != nil {
		f.t.Fatalf("tx: %v", err)
	}
}

// post posts "debit dr / credit cr, amount" on date.
func (f *reportFixture) post(date, dr, cr, amount string) {
	f.t.Helper()
	f.n++
	m := money(amount)
	f.tx(func(tx platform.Tx) error {
		_, err := f.svc.Post(context.Background(), tx, glapi.PostRequest{
			IdempotencyKey: fmt.Sprintf("test:%d", f.n),
			Source:         glapi.SourceRef{Module: "gl", ID: "manual"},
			EntryDate:      platform.Date(date),
			EntryType:      glapi.EntryNormal,
			Lines: []glapi.Line{
				{AccountCode: dr, Debit: m, BaseDebit: m, Currency: "CAD", Rate: money("1")},
				{AccountCode: cr, Credit: m, BaseCredit: m, Currency: "CAD", Rate: money("1")},
			},
		})
		return err
	})
}

func (f *reportFixture) monthClose(fy, periodNo int) {
	f.t.Helper()
	f.tx(func(tx platform.Tx) error {
		var id string
		if err := tx.QueryRowContext(context.Background(), `
			SELECT id::text FROM gl.periods WHERE company_id=$1 AND fiscal_year=$2 AND period_no=$3`,
			string(f.cid), fy, periodNo).Scan(&id); err != nil {
			return err
		}
		_, err := f.svc.MonthlyClose(context.Background(), tx, id)
		return err
	})
}

func (f *reportFixture) report(q func(glapi.ReportQuery, context.Context, platform.Tx, int) ([]glapi.BalanceRow, error), fy int) []glapi.BalanceRow {
	f.t.Helper()
	var rows []glapi.BalanceRow
	f.tx(func(tx platform.Tx) error {
		var err error
		rows, err = q(f.store, context.Background(), tx, fy)
		return err
	})
	return rows
}

// net returns debit - credit of the row with the given code (or computed
// kind), and whether it was found.
func net(rows []glapi.BalanceRow, key string) (string, bool) {
	for _, r := range rows {
		if r.AccountCode == key || (r.Computed != "" && r.Computed == key) {
			return r.Debit.Sub(r.Credit).String(), true
		}
	}
	return "", false
}

func wantNet(t *testing.T, label string, rows []glapi.BalanceRow, key, want string) {
	t.Helper()
	got, ok := net(rows, key)
	if want == "absent" {
		if ok {
			t.Errorf("%s: %s present (%s), want absent", label, key, got)
		}
		return
	}
	if !ok {
		t.Errorf("%s: %s missing (rows %+v)", label, key, rows)
		return
	}
	if got != want {
		t.Errorf("%s: %s net = %s, want %s", label, key, got, want)
	}
}

// wantBalanced asserts total debits equal total credits.
func wantBalanced(t *testing.T, label string, rows []glapi.BalanceRow) {
	t.Helper()
	sum := platform.ZeroMoney()
	for _, r := range rows {
		sum = sum.Add(r.Debit).Sub(r.Credit)
	}
	if !sum.IsZero() {
		t.Errorf("%s does not balance: debit - credit = %s", label, sum)
	}
}

func TestReportsAcrossPeriodsAndYears(t *testing.T) {
	f := newReportFixture(t)
	TB, BS, IS := glapi.ReportQuery.TrialBalance, glapi.ReportQuery.BalanceSheet, glapi.ReportQuery.IncomeStatement

	// 2026: sale 1000 and expense 300 in January, then January is month-end
	// closed (P&L net 700 moves into 3100); a further sale of 200 in February.
	f.post("2026-01-10", "1000", "4000", "1000")
	f.post("2026-01-20", "6000", "1000", "300")
	f.monthClose(2026, 1)
	f.post("2026-02-05", "1000", "4000", "200")

	t.Run("income statement is not zeroed by month-end close", func(t *testing.T) {
		is := f.report(IS, 2026)
		wantNet(t, "IS 2026", is, "4000", "-1200")
		wantNet(t, "IS 2026", is, "6000", "300")
		for _, r := range is {
			if r.AccountType != glapi.AccountIncome && r.AccountType != glapi.AccountExpense {
				t.Errorf("IS has non-P&L row %+v", r)
			}
		}
	})

	t.Run("balance sheet balances mid-year with unclosed earnings", func(t *testing.T) {
		bs := f.report(BS, 2026)
		wantNet(t, "BS 2026", bs, "1000", "900")
		wantNet(t, "BS 2026", bs, "3100", "-700")                              // January, closed
		wantNet(t, "BS 2026", bs, glapi.ComputedUnclosedEarnings, "-200") // February, not yet closed
		wantBalanced(t, "BS 2026", bs)
	})

	t.Run("pre-closing trial balance excludes the year's closings", func(t *testing.T) {
		tb := f.report(TB, 2026)
		wantNet(t, "TB 2026", tb, "4000", "-1200")
		wantNet(t, "TB 2026", tb, "3100", "0")
		wantNet(t, "TB 2026", tb, "1200", "0") // accounts with no activity are still listed
		wantNet(t, "TB 2026", tb, glapi.ComputedPriorUnclosedEarnings, "absent")
		wantBalanced(t, "TB 2026", tb)
	})

	// Before 2026 is year-end closed, 2027 reports must carry 2026's
	// remaining P&L (200) and 3100 (700) forward instead of dropping them.
	t.Run("next year carries an unclosed prior year", func(t *testing.T) {
		bs := f.report(BS, 2027)
		wantNet(t, "BS 2027", bs, "1000", "900")
		wantNet(t, "BS 2027", bs, "3100", "-700")
		wantNet(t, "BS 2027", bs, glapi.ComputedUnclosedEarnings, "-200")
		wantBalanced(t, "BS 2027", bs)

		tb := f.report(TB, 2027)
		wantNet(t, "TB 2027", tb, "4000", "0") // 2027 has no sales yet
		wantNet(t, "TB 2027", tb, glapi.ComputedPriorUnclosedEarnings, "-200")
		wantBalanced(t, "TB 2027", tb)

		is := f.report(IS, 2027)
		wantNet(t, "IS 2027", is, "4000", "0")
	})

	// Year-end close 2026, then trade in 2027.
	f.tx(func(tx platform.Tx) error {
		_, err := f.svc.YearEndClose(context.Background(), tx, 2026)
		return err
	})
	f.post("2027-01-15", "1000", "4000", "50")

	t.Run("after year-end close", func(t *testing.T) {
		// 2026 still reads the same: closing never changes earned profit.
		wantNet(t, "IS 2026 after close", f.report(IS, 2026), "4000", "-1200")
		bs26 := f.report(BS, 2026)
		wantNet(t, "BS 2026 after close", bs26, "3200", "-900")
		wantNet(t, "BS 2026 after close", bs26, "3100", "0")
		wantNet(t, "BS 2026 after close", bs26, glapi.ComputedUnclosedEarnings, "absent")
		wantBalanced(t, "BS 2026 after close", bs26)

		bs := f.report(BS, 2027)
		wantNet(t, "BS 2027", bs, "1000", "950") // cumulative across years
		wantNet(t, "BS 2027", bs, "3200", "-900")
		wantNet(t, "BS 2027", bs, glapi.ComputedUnclosedEarnings, "-50")
		wantBalanced(t, "BS 2027", bs)

		is := f.report(IS, 2027)
		wantNet(t, "IS 2027", is, "4000", "-50") // no 2026 carry-over
		wantNet(t, "IS 2027", is, "6000", "0")

		tb := f.report(TB, 2027)
		wantNet(t, "TB 2027", tb, glapi.ComputedPriorUnclosedEarnings, "absent")
		wantNet(t, "TB 2027", tb, "3200", "-900")
		wantBalanced(t, "TB 2027", tb)

		// Later-year entries never leak into an earlier year's reports.
		wantNet(t, "BS 2026 after 2027 sale", f.report(BS, 2026), "1000", "900")
	})

	t.Run("account detail per period with closings apart and running balance", func(t *testing.T) {
		var d glapi.AccountDetail
		f.tx(func(tx platform.Tx) error {
			var err error
			d, err = f.store.AccountPeriods(context.Background(), tx, "4000")
			return err
		})
		if d.AccountCode != "4000" || d.AccountType != glapi.AccountIncome {
			t.Fatalf("header = %+v", d)
		}
		type p struct{ fy, no int; credit, closingDebit, balance string }
		want := []p{
			{2026, 1, "1000", "1000", "0"},
			{2026, 2, "200", "0", "-200"},
			{2026, 12, "0", "200", "0"},
			{2027, 1, "50", "0", "-50"},
		}
		if len(d.Periods) != len(want) {
			t.Fatalf("got %d periods: %+v", len(d.Periods), d.Periods)
		}
		for i, w := range want {
			g := d.Periods[i]
			if g.FiscalYear != w.fy || g.PeriodNo != w.no || g.Credit.String() != w.credit ||
				g.ClosingDebit.String() != w.closingDebit || g.Balance.String() != w.balance {
				t.Errorf("period %d = %+v, want %+v", i, g, w)
			}
		}
		if d.Periods[0].StartDate != "2026-01-01" || d.Periods[0].EndDate != "2026-01-31" {
			t.Errorf("period dates = %s..%s", d.Periods[0].StartDate, d.Periods[0].EndDate)
		}

		f.tx(func(tx platform.Tx) error {
			_, err := f.store.AccountPeriods(context.Background(), tx, "9999")
			if !errors.Is(err, glapi.ErrAccountNotFound) {
				t.Errorf("unknown account err = %v", err)
			}
			return nil
		})
	})
}
