package payroll_test

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"citus/core/platform"
	"citus/modules/payroll"
)

func hourly(no, rate, hours string) payroll.Employee {
	return payroll.Employee{EmployeeNo: no, FirstName: "Hour", LastName: no, Province: "BC", PayFrequency: 26,
		PayType: "hourly", HourlyRate: dec(rate), DefaultHours: dec(hours), HireDate: "2024-01-01", AutoOvertime: true}
}

func (f *fixture) newRun(in payroll.RunInput) payroll.Run {
	f.t.Helper()
	in.PayFrequency, in.AllowOverlap = 26, true
	var r payroll.Run
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		r, err = f.svc.CreateRun(ctx, tx, in)
		return err
	}))
	return r
}

func (f *fixture) balance(code string) decimal.Decimal {
	f.t.Helper()
	var v decimal.Decimal
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(l.base_debit - l.base_credit), 0)
			FROM gl.accounts a LEFT JOIN gl.journal_lines l ON l.account_id = a.id
			WHERE a.company_id = $1 AND a.code = $2`, string(f.cid), code).Scan(&v)
	}))
	return v
}

func (f *fixture) update(e payroll.Employee) payroll.Employee {
	f.t.Helper()
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		e, err = f.svc.UpdateEmployee(ctx, tx, e.ID, e)
		return err
	}))
	return e
}

func (f *fixture) setDeductions(r payroll.Run, ld payroll.LineDeductions) (payroll.Run, error) {
	var out payroll.Run
	err := f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		out, err = f.svc.SetDeductions(ctx, tx, r.ID, []payroll.LineDeductions{ld})
		return err
	})
	return out, err
}

func (f *fixture) setDays(r payroll.Run, no string, days ...payroll.DayHours) (payroll.Run, error) {
	var out payroll.Run
	err := f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		out, err = f.svc.SetDays(ctx, tx, r.ID, []payroll.LineDays{{LineID: lineFor(r, no).ID, Days: days}})
		return err
	})
	return out, err
}

func statutory(l payroll.Line) decimal.Decimal {
	return l.CPP.Add(l.CPP2).Add(l.EI).Add(l.FederalTax).Add(l.ProvincialTax)
}

func TestVacationPay(t *testing.T) {
	f := newFixture(t)
	a := hourly("ACC", "25", "80")
	a.VacationMethod, a.VacationRate, a.VacationOpening = "accrue", dec("4"), dec("100")
	a = f.employee(a)
	p := hourly("PAY", "25", "80")
	p.VacationMethod, p.VacationRate = "each_pay", dec("6")
	f.employee(p)

	r, err := f.run("2026-01-16")
	f.must(err)
	hours := payroll.Earning{Type: "regular", Hours: dec("80"), Rate: dec("25")}
	r, err = f.setEarnings(r, "ACC", hours, amount("tips", "500"), amount("bonus", "300"), amount("bonus_performance", "200"))
	f.must(err)
	l := lineFor(r, "ACC")
	// Not on tips or a discretionary bonus: 4% × (2,000 + 200).
	eqd(t, "accrued", l.VacationAccrued, "88")
	eqd(t, "balance with the opening", l.VacationBalance, "188")
	eqd(t, "an accrual is not pay", l.Gross, "3000")

	l = lineFor(r, "PAY")
	eqd(t, "paid with the pay", l.Gross, "2120")
	eqd(t, "taxed as a bonus", l.Bonus, "120")
	if len(l.Earnings) != 2 || l.Earnings[1].Source != "vacation" {
		t.Errorf("earnings: %+v", l.Earnings)
	}
	// Saving what the screen shows does not double the computed row.
	r, err = f.setEarnings(r, "PAY", l.Earnings...)
	f.must(err)
	eqd(t, "still one", lineFor(r, "PAY").Gross, "2120")

	r, err = f.finalize(r.ID)
	f.must(err)
	eqd(t, "expense", f.balance("6130"), "88")
	eqd(t, "owed", f.balance("2330"), "-88")
	eqd(t, "wages", f.balance("6100"), "4620") // 2,500 + 2,120

	// Time off is paid out of the balance and earns vacation pay itself.
	r2 := f.newRun(payroll.RunInput{PeriodStart: "2026-01-15", PeriodEnd: "2026-01-28", PayDate: "2026-01-30"})
	r2, err = f.setEarnings(r2, "ACC", payroll.Earning{Type: "regular", Hours: dec("74"), Rate: dec("25")},
		payroll.Earning{Type: "vacation_taken", Hours: dec("6"), Rate: dec("25")})
	f.must(err)
	l = lineFor(r2, "ACC")
	eqd(t, "used", l.VacationUsed, "150")
	eqd(t, "balance", l.VacationBalance, "118") // 188 + 80 − 150
	r2, err = f.finalize(r2.ID)
	f.must(err)
	eqd(t, "owed after time off", f.balance("2330"), "-18") // the opening 100 is not in the books here
	eqd(t, "wages without vacation taken", f.balance("6100"), "8590")

	// Leaving: the balance is paid on its own and ends at zero.
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		a, err = f.svc.GetEmployee(ctx, tx, a.ID)
		return err
	}))
	a.TerminationDate = "2026-01-29"
	f.update(a)
	r3 := f.newRun(payroll.RunInput{Type: "off_cycle", PeriodStart: "2026-01-29", PeriodEnd: "2026-01-31", PayDate: "2026-02-03"})
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		r3, err = f.svc.AddEmployee(ctx, tx, r3.ID, a.ID)
		return err
	}))
	r3, err = f.setEarnings(r3, "ACC", amount("vacation_pay", "118"))
	f.must(err)
	l = lineFor(r3, "ACC")
	eqd(t, "final balance", l.VacationBalance, "0")
	eqd(t, "nothing more accrues", l.VacationAccrued, "0")
	if l.TerminationDate != "2026-01-29" {
		t.Errorf("termination date %q", l.TerminationDate)
	}

	bad := hourly("BAD", "25", "80")
	bad.VacationMethod = "accrue"
	err = f.tx(func(ctx context.Context, tx platform.Tx) error {
		_, err := f.svc.CreateEmployee(ctx, tx, bad)
		return err
	})
	f.wantCode(err, "payroll.employee.bad_vacation_rate")
}

func TestDeductions(t *testing.T) {
	f := newFixture(t)
	f.employee(salaried("REF", "BC", "78000")) // the same pay with no deductions
	e := salaried("DED", "BC", "78000")
	e.Deductions = []payroll.RecurringDeduction{
		{Type: "rrsp", Percent: dec("5")},
		{Type: "union_dues", Amount: dec("40")},
		{Type: "benefits", Amount: dec("30.25")},
		{Type: "advance", Amount: dec("100"), LimitTotal: dec("150"), Memo: "December advance"},
	}
	e = f.employee(e)
	if len(e.Deductions) != 4 || e.Deductions[3].ID == "" {
		t.Fatalf("recurring: %+v", e.Deductions)
	}

	r, err := f.run("2026-01-16")
	f.must(err)
	ref, l := lineFor(r, "REF"), lineFor(r, "DED")
	eqd(t, "5% of 3,000", l.Deductions[0].Amount, "150")
	eqd(t, "all of them", l.OtherDeductions, "320.25")
	eqd(t, "CPP unchanged", l.CPP, ref.CPP.String())
	eqd(t, "EI unchanged", l.EI, ref.EI.String())
	// 190 comes off the income taxed at 20.5% and 7.7%.
	saved := ref.FederalTax.Add(ref.ProvincialTax).Sub(l.FederalTax).Sub(l.ProvincialTax)
	if saved.LessThan(dec("50")) || saved.GreaterThan(dec("56")) {
		t.Errorf("tax saved = %s, want about 53.58", saved)
	}
	eqd(t, "net", l.Net, l.Gross.Sub(statutory(l)).Sub(l.OtherDeductions).String())

	r, err = f.finalize(r.ID)
	f.must(err)
	eqd(t, "owed to others", f.balance("2340"), "-220.25")
	eqd(t, "advances cleared", f.balance("1250"), "-100")
	eqd(t, "net payable", f.balance("2310"), r.Totals.Net.Neg().String())
	eqd(t, "withheld", r.Totals.Withheld, "220.25")

	// The advance stops at its limit; an amount typed over a row stays.
	r2, err := f.run("2026-01-30")
	f.must(err)
	l = lineFor(r2, "DED")
	eqd(t, "what is left of the advance", l.Deductions[3].Amount, "50")
	ds := append([]payroll.Deduction{}, l.Deductions[1:]...)
	ds[0].Auto, ds[0].Amount = false, dec("45")
	r2, err = f.setDeductions(r2, payroll.LineDeductions{LineID: l.ID, Deductions: ds})
	f.must(err)
	l = lineFor(r2, "DED")
	eqd(t, "without RRSP, dues typed over", l.OtherDeductions, "125.25")
	r2, err = f.setDeductions(r2, payroll.LineDeductions{LineID: l.ID, Reset: true})
	f.must(err)
	eqd(t, "back to the employee's own", lineFor(r2, "DED").OtherDeductions, "270.25")

	// A small pay: automatic rows shrink, last first, and net stops at zero.
	r2, err = f.setEarnings(r2, "DED", amount("regular", "200"), amount("reimbursement", "15"))
	f.must(err)
	l = lineFor(r2, "DED")
	eqd(t, "200 covers everything", l.OtherDeductions, "130.25") // 10 + 40 + 30.25 + 50
	r2, err = f.setEarnings(r2, "DED", amount("regular", "100"), amount("reimbursement", "15"))
	f.must(err)
	l = lineFor(r2, "DED")
	eqd(t, "only the reimbursement is left", l.Net, "15")
	eqd(t, "wanted", l.Deductions[3].Wanted, "50")
	if !l.Deductions[3].Amount.LessThan(dec("50")) || !l.Deductions[1].Amount.Equal(dec("40")) {
		t.Errorf("cut rows: %+v", l.Deductions)
	}
	// Tips already in the employee's hands leave less than CPP and EI need.
	r2, err = f.setEarnings(r2, "DED", amount("regular", "20"), amount("tips_paid", "150"))
	f.must(err)
	l = lineFor(r2, "DED")
	eqd(t, "net never below zero", l.Net, "0")
	// A typed amount is not cut.
	_, err = f.setDeductions(r2, payroll.LineDeductions{LineID: l.ID, Deductions: []payroll.Deduction{{Type: "garnishment", Amount: dec("500")}}})
	f.wantCode(err, "payroll.run.negative_net")
	_, err = f.setDeductions(r2, payroll.LineDeductions{LineID: l.ID, Deductions: []payroll.Deduction{{Type: "gift", Amount: dec("5")}}})
	f.wantCode(err, "payroll.deduction.bad_type")

	// Removing a recurring deduction takes it out of drafts only.
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		cur, err := f.svc.GetEmployee(ctx, tx, e.ID)
		if err != nil {
			return err
		}
		eqd(t, "taken so far", cur.Deductions[3].Taken, "100")
		cur.Deductions = cur.Deductions[1:3]
		if _, err = f.svc.UpdateEmployee(ctx, tx, e.ID, cur); err != nil {
			return err
		}
		r2, err = f.svc.Recalculate(ctx, tx, r2.ID)
		if err != nil {
			return err
		}
		if n := len(lineFor(r2, "DED").Deductions); n != 2 {
			t.Errorf("draft deductions = %d, want 2", n)
		}
		old, err := f.svc.GetRun(ctx, tx, r.ID)
		if err != nil {
			return err
		}
		eqd(t, "the finalized pay keeps them", lineFor(old, "DED").OtherDeductions, "320.25")
		st, err := f.svc.PayStubs(ctx, tx, r.ID)
		if err != nil {
			return err
		}
		for _, x := range st.Stubs {
			if x.Line.EmployeeNo == "DED" {
				eqd(t, "stub YTD", x.YTD.Deductions["rrsp"], "150")
			}
		}
		return nil
	}))
}

// An RRSP contribution made out of a bonus lowers the tax on that bonus once;
// it is not annualised as if it came off every pay.
func TestOneOffPensionContributionFromBonus(t *testing.T) {
	f := newFixture(t)
	f.employee(salaried("E1", "BC", "78000"))
	r, err := f.run("2026-01-16")
	f.must(err)
	plain := lineFor(r, "E1")
	pay := payroll.Earning{Type: "regular", Amount: dec("3000")}
	r, err = f.setEarnings(r, "E1", pay, amount("bonus", "5000"))
	f.must(err)
	bonus := lineFor(r, "E1")
	r, err = f.setDeductions(r, payroll.LineDeductions{LineID: bonus.ID, Deductions: []payroll.Deduction{{Type: "rrsp", Amount: dec("5000")}}})
	f.must(err)
	l := lineFor(r, "E1")
	tax := func(x payroll.Line) decimal.Decimal { return x.FederalTax.Add(x.ProvincialTax) }
	// The whole bonus went to the plan: nearly no tax is left on it, and the
	// tax on the salary did not move.
	onBonus := tax(l).Sub(tax(plain))
	if onBonus.Abs().GreaterThan(dec("5")) || tax(bonus).Sub(tax(plain)).LessThan(dec("1200")) {
		t.Errorf("tax on the bonus: %s with RRSP, %s without", onBonus, tax(bonus).Sub(tax(plain)))
	}
	eqd(t, "CPP still on the bonus", l.CPP, bonus.CPP.String())
}

func TestDailyHours(t *testing.T) {
	f := newFixture(t)
	f.employee(hourly("H1", "20", "80"))
	f.employee(salaried("S1", "BC", "52000"))
	r, err := f.run("2026-01-16") // Thursday 1 to Wednesday 14 January
	f.must(err)
	day := func(d, h string) payroll.DayHours { return payroll.DayHours{Date: d, Hours: dec(h)} }

	r, err = f.setEarnings(r, "H1", payroll.Earning{Type: "regular", Hours: dec("80"), Rate: dec("20")}, amount("tips", "90"))
	f.must(err)
	r, err = f.setDays(r, "H1", day("2026-01-05", "13"), day("2026-01-06", "8"), day("2026-01-11", "8"),
		day("2026-01-12", "8"), day("2026-01-13", "8"), day("2026-01-14", "8"))
	f.must(err)
	l := lineFor(r, "H1")
	eqd(t, "hours", l.Hours, "53")
	// 48 × 20 + 4 × 30 + 1 × 40, and the tips typed in before
	eqd(t, "gross", l.Gross, "1210")
	if len(l.Earnings) != 4 || l.Earnings[0].Source != "days" || l.Earnings[3].Type != "tips" || len(l.Days) != 6 {
		t.Errorf("earnings %+v, days %+v", l.Earnings, l.Days)
	}
	r, err = f.finalize(r.ID)
	f.must(err)

	// The week of 11 January goes on in the next run: 32 hours are used up.
	r2 := f.newRun(payroll.RunInput{PeriodStart: "2026-01-15", PeriodEnd: "2026-01-28", PayDate: "2026-01-30"})
	r2, err = f.setDays(r2, "H1", day("2026-01-15", "8"), day("2026-01-16", "8"))
	f.must(err)
	l = lineFor(r2, "H1")
	eqd(t, "8 regular and 8 overtime", l.Gross, "400")
	// Clearing the days goes back to the usual hours.
	r2, err = f.setDays(r2, "H1")
	f.must(err)
	eqd(t, "usual hours again", lineFor(r2, "H1").Gross, "1600")

	_, err = f.setDays(r2, "H1", day("2026-02-15", "8"))
	f.wantCode(err, "payroll.day.outside_period")
	_, err = f.setDays(r2, "H1", day("2026-01-15", "25"))
	f.wantCode(err, "payroll.day.bad_hours")
	_, err = f.setDays(r2, "S1", day("2026-01-15", "8"))
	f.wantCode(err, "payroll.day.not_hourly")
}
