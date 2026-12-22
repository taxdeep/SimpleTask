package gl_store_test

import (
	"context"
	"errors"
	"testing"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

// amountsOf returns an account's column amounts as strings.
func amountsOf(t *testing.T, accts []glapi.AccountAmounts, code string) []string {
	t.Helper()
	for _, a := range accts {
		if a.Code == code {
			out := make([]string, len(a.Amounts))
			for i, m := range a.Amounts {
				out[i] = m.String()
			}
			return out
		}
	}
	t.Fatalf("account %s missing", code)
	return nil
}

func wantAmounts(t *testing.T, label string, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s = %v, want %v", label, got, want)
		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s = %v, want %v", label, got, want)
			return
		}
	}
}

// wantPositionBalanced asserts every column of a position sums to zero.
func wantPositionBalanced(t *testing.T, label string, p glapi.Position) {
	t.Helper()
	for i := range p.PriorEarnings {
		sum := p.PriorEarnings[i]
		for _, a := range p.Accounts {
			sum = sum.Add(a.Amounts[i])
		}
		if !sum.IsZero() {
			t.Errorf("%s column %d sums to %s", label, i, sum)
		}
	}
}

func TestDateRangeReports(t *testing.T) {
	f := newReportFixture(t)
	ctx := context.Background()
	f.post("2026-01-10", "1000", "4000", "1000")
	f.post("2026-01-20", "6000", "1000", "300")
	f.monthClose(2026, 1)
	f.post("2026-02-05", "1000", "4000", "200")

	activity := func(ranges ...glapi.DateRange) (out []glapi.AccountAmounts) {
		f.tx(func(tx platform.Tx) error {
			var err error
			out, err = f.store.Activity(ctx, tx, ranges)
			return err
		})
		return out
	}
	position := func(dates ...platform.Date) (p glapi.Position) {
		f.tx(func(tx platform.Tx) error {
			var err error
			p, err = f.store.Position(ctx, tx, dates)
			return err
		})
		return p
	}
	ledger := func(code string, r glapi.DateRange) (l glapi.AccountLedger) {
		f.tx(func(tx platform.Tx) error {
			var err error
			l, err = f.store.AccountLedger(ctx, tx, code, r)
			return err
		})
		return l
	}

	t.Run("activity by month leaves closing entries out", func(t *testing.T) {
		a := activity(
			glapi.DateRange{From: "2026-01-01", To: "2026-01-31"},
			glapi.DateRange{From: "2026-02-01", To: "2026-02-28"},
			glapi.DateRange{From: "2026-01-01", To: "2026-12-31"},
			glapi.DateRange{To: "2026-01-15"})
		wantAmounts(t, "4000", amountsOf(t, a, "4000"), "-1000", "-200", "-1200", "-1000")
		wantAmounts(t, "6000", amountsOf(t, a, "6000"), "300", "0", "300", "0")
		wantAmounts(t, "3100", amountsOf(t, a, "3100"), "0", "0", "0", "0")
		wantAmounts(t, "1000", amountsOf(t, a, "1000"), "700", "200", "900", "1000")
	})

	t.Run("position mid-year: this year's closings shown as net income", func(t *testing.T) {
		p := position("2026-01-31", "2026-02-28", "2026-01-15")
		wantAmounts(t, "1000", amountsOf(t, p.Accounts, "1000"), "700", "900", "1000")
		wantAmounts(t, "3100", amountsOf(t, p.Accounts, "3100"), "0", "0", "0")
		wantAmounts(t, "4000", amountsOf(t, p.Accounts, "4000"), "-1000", "-1200", "-1000")
		if p.FiscalYears[0] != 2026 || !p.PriorEarnings[1].IsZero() {
			t.Errorf("fiscal years %v, prior %v", p.FiscalYears, p.PriorEarnings)
		}
		wantPositionBalanced(t, "2026", p)
	})

	t.Run("next year before year-end close carries prior earnings", func(t *testing.T) {
		p := position("2027-01-31")
		wantAmounts(t, "3100", amountsOf(t, p.Accounts, "3100"), "-700") // 2026's January close
		wantAmounts(t, "4000", amountsOf(t, p.Accounts, "4000"), "0")
		if p.FiscalYears[0] != 2027 || p.PriorEarnings[0].String() != "-200" {
			t.Errorf("fiscal year %v, prior %v", p.FiscalYears, p.PriorEarnings)
		}
		wantPositionBalanced(t, "2027 before close", p)
	})

	f.tx(func(tx platform.Tx) error {
		_, err := f.svc.YearEndClose(ctx, tx, 2026)
		return err
	})
	f.post("2027-01-15", "1000", "4000", "50")

	t.Run("after year-end close", func(t *testing.T) {
		p := position("2026-12-31", "2027-01-31")
		// As of 2026-12-31 the year's own closings are left out: retained
		// earnings untouched, the profit shows as income.
		wantAmounts(t, "3200", amountsOf(t, p.Accounts, "3200"), "0", "-900")
		wantAmounts(t, "3100", amountsOf(t, p.Accounts, "3100"), "0", "0")
		wantAmounts(t, "4000", amountsOf(t, p.Accounts, "4000"), "-1200", "-50")
		wantAmounts(t, "1000", amountsOf(t, p.Accounts, "1000"), "900", "950")
		if !p.PriorEarnings[1].IsZero() {
			t.Errorf("prior earnings after close = %s", p.PriorEarnings[1])
		}
		wantPositionBalanced(t, "after close", p)

		a := activity(glapi.DateRange{From: "2026-01-01", To: "2026-12-31"})
		wantAmounts(t, "4000 FY2026", amountsOf(t, a, "4000"), "-1200")
	})

	t.Run("ledger", func(t *testing.T) {
		l := ledger("1000", glapi.DateRange{From: "2026-02-01", To: "2026-12-31"})
		if l.Opening.String() != "700" || len(l.Lines) != 1 || l.Closing.String() != "900" {
			t.Errorf("1000 ledger = opening %s, %d lines, closing %s", l.Opening, len(l.Lines), l.Closing)
		}
		if l.Account.Group != glapi.GroupCash || l.Currency != "CAD" {
			t.Errorf("account = %+v %s", l.Account, l.Currency)
		}
		l = ledger("4000", glapi.DateRange{From: "2026-01-01", To: "2026-12-31"})
		if !l.Opening.IsZero() || len(l.Lines) != 2 || l.Closing.String() != "-1200" || l.Credit.String() != "1200" {
			t.Errorf("4000 ledger = opening %s, %d lines, closing %s", l.Opening, len(l.Lines), l.Closing)
		}
		if l.Lines[0].EntryDate != "2026-01-10" || l.Lines[1].Balance.String() != "-1200" {
			t.Errorf("4000 lines = %+v", l.Lines)
		}
		// Retained earnings as of 2026-12-31 matches the balance sheet (0);
		// as of 2027 it holds the year-end close.
		if l := ledger("3200", glapi.DateRange{To: "2026-12-31"}); !l.Closing.IsZero() {
			t.Errorf("3200 to 2026-12-31 = %s", l.Closing)
		}
		if l := ledger("3200", glapi.DateRange{To: "2027-01-31"}); l.Closing.String() != "-900" {
			t.Errorf("3200 to 2027-01-31 = %s", l.Closing)
		}
		f.tx(func(tx platform.Tx) error {
			_, err := f.store.AccountLedger(ctx, tx, "9999", glapi.DateRange{To: "2026-12-31"})
			if !errors.Is(err, glapi.ErrAccountNotFound) {
				t.Errorf("unknown account err = %v", err)
			}
			return nil
		})
	})
}

func TestReportGroupsAndSubAccounts(t *testing.T) {
	f := newReportFixture(t)
	ctx := context.Background()
	refused := func(t *testing.T, err error, code string) {
		t.Helper()
		var ie *gl_domain.InputError
		if !errors.As(err, &ie) || ie.Code != code {
			t.Errorf("err = %v, want %s", err, code)
		}
	}
	list := func() map[string]glapi.ChartAccount {
		out := map[string]glapi.ChartAccount{}
		f.tx(func(tx platform.Tx) error {
			l, err := f.store.List(ctx, tx)
			for _, a := range l {
				out[a.Code] = a
			}
			return err
		})
		return out
	}

	t.Run("default chart groups are inferred", func(t *testing.T) {
		got := list()
		want := map[string]glapi.ReportGroup{
			"1000": glapi.GroupCash, "1050": glapi.GroupCash, "1200": glapi.GroupReceivable,
			"1300": glapi.GroupCurrentAsset, "2100": glapi.GroupPayable, "2200": glapi.GroupCurrentLiability,
			"3200": glapi.GroupEquity, "4000": glapi.GroupIncome, "6000": glapi.GroupExpense,
			"7900": glapi.GroupOtherExpense,
		}
		for code, g := range want {
			if got[code].ReportGroup != g {
				t.Errorf("%s group = %q, want %q", code, got[code].ReportGroup, g)
			}
		}
	})

	create := func(in glapi.ChartInput) (glapi.ChartAccount, error) {
		var a glapi.ChartAccount
		err := f.db.InTx(ctx, f.cid, func(tx platform.Tx) error {
			var err error
			a, err = f.store.Create(ctx, tx, in)
			return err
		})
		return a, err
	}
	update := func(code string, in glapi.ChartInput) (glapi.ChartAccount, error) {
		var a glapi.ChartAccount
		err := f.db.InTx(ctx, f.cid, func(tx platform.Tx) error {
			var err error
			a, err = f.store.Update(ctx, tx, code, in)
			return err
		})
		return a, err
	}

	t.Run("new accounts: inferred or chosen group", func(t *testing.T) {
		a, err := create(glapi.ChartInput{Code: "5000", Name: "Cost of Sales", Type: glapi.AccountExpense, IsPostable: true})
		if err != nil || a.ReportGroup != glapi.GroupCostOfSales {
			t.Errorf("5000 = %+v, %v", a, err)
		}
		a, err = create(glapi.ChartInput{Code: "1500", Name: "Computers", Type: glapi.AccountAsset, IsPostable: true})
		if err != nil || a.ReportGroup != glapi.GroupFixedAsset {
			t.Errorf("1500 = %+v, %v", a, err)
		}
		a, err = create(glapi.ChartInput{Code: "4100", Name: "Interest", Type: glapi.AccountIncome,
			IsPostable: true, ReportGroup: glapi.GroupOtherIncome})
		if err != nil || a.ReportGroup != glapi.GroupOtherIncome {
			t.Errorf("4100 = %+v, %v", a, err)
		}
		_, err = create(glapi.ChartInput{Code: "1600", Name: "Bad", Type: glapi.AccountAsset,
			IsPostable: true, ReportGroup: glapi.GroupCostOfSales})
		refused(t, err, "gl.bad_report_group")
	})

	t.Run("sub-accounts", func(t *testing.T) {
		if _, err := create(glapi.ChartInput{Code: "6500", Name: "Payroll Expenses", Type: glapi.AccountExpense, IsPostable: true}); err != nil {
			t.Fatal(err)
		}
		a, err := create(glapi.ChartInput{Code: "6510", Name: "IT", Type: glapi.AccountExpense,
			IsPostable: true, ParentCode: "6500", ReportGroup: glapi.GroupOtherExpense})
		if err != nil || a.ParentCode != "6500" || a.ReportGroup != glapi.GroupExpense {
			t.Errorf("6510 = %+v, %v (takes the parent's group)", a, err)
		}
		_, err = create(glapi.ChartInput{Code: "6511", Name: "Deep", Type: glapi.AccountExpense, IsPostable: true, ParentCode: "6510"})
		refused(t, err, "gl.parent_is_sub")
		_, err = create(glapi.ChartInput{Code: "4200", Name: "Wrong type", Type: glapi.AccountIncome, IsPostable: true, ParentCode: "6500"})
		refused(t, err, "gl.parent_type")
		_, err = create(glapi.ChartInput{Code: "6600", Name: "No parent", Type: glapi.AccountExpense, IsPostable: true, ParentCode: "9999"})
		refused(t, err, "gl.bad_parent")
		_, err = update("6500", glapi.ChartInput{Name: "Payroll Expenses", IsPostable: true, ParentCode: "6000"})
		refused(t, err, "gl.parent_has_children")
		_, err = update("6500", glapi.ChartInput{Name: "Payroll Expenses", IsPostable: true, ParentCode: "6500"})
		refused(t, err, "gl.parent_has_children")
		_, err = update("6000", glapi.ChartInput{Name: "Expenses", IsPostable: true, ParentCode: "6000"})
		refused(t, err, "gl.bad_parent")
		_, err = update("6500", glapi.ChartInput{Name: "Payroll", Type: glapi.AccountAsset, IsPostable: true})
		refused(t, err, "gl.account_has_children")

		// The parent's group carries to its sub-accounts.
		if _, err := update("6500", glapi.ChartInput{Name: "Payroll Expenses", IsPostable: true, ReportGroup: glapi.GroupCostOfSales}); err != nil {
			t.Fatal(err)
		}
		if g := list()["6510"].ReportGroup; g != glapi.GroupCostOfSales {
			t.Errorf("6510 group after parent change = %q", g)
		}
		// An update that leaves group and parent out keeps them.
		a, err = update("6510", glapi.ChartInput{Name: "IT / Product", IsPostable: true, ParentCode: "6500"})
		if err != nil || a.ParentCode != "6500" || a.Name != "IT / Product" {
			t.Errorf("rename = %+v, %v", a, err)
		}

		err = f.db.InTx(ctx, f.cid, func(tx platform.Tx) error { return f.store.Deactivate(ctx, tx, "6500") })
		refused(t, err, "gl.account_has_children")

		// Moving it back to top level.
		a, err = update("6510", glapi.ChartInput{Name: "IT / Product", IsPostable: true})
		if err != nil || a.ParentCode != "" || a.ReportGroup != glapi.GroupCostOfSales {
			t.Errorf("detach = %+v, %v", a, err)
		}

		// A type change re-infers the group.
		if _, err := create(glapi.ChartInput{Code: "6700", Name: "Misc", Type: glapi.AccountExpense, IsPostable: true}); err != nil {
			t.Fatal(err)
		}
		a, err = update("6700", glapi.ChartInput{Name: "Misc", Type: glapi.AccountIncome, IsPostable: true})
		if err != nil || a.ReportGroup != glapi.GroupIncome {
			t.Errorf("type change = %+v, %v", a, err)
		}
	})
}
