package payroll

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"

	"citus/core/platform"
)

// How an employee gets vacation pay.
const (
	vacationNone    = "none"     // salaried: the salary goes on during a vacation
	vacationEachPay = "each_pay" // a percentage paid with every pay
	vacationAccrue  = "accrue"   // a balance owed, paid when vacation is taken
)

// VacationMethods are the accepted Employee.VacationMethod values.
var VacationMethods = []string{vacationNone, vacationEachPay, vacationAccrue}

// vacationBase is the part of a pay that earns vacation pay. Vacation pay
// already paid counts as wages too, except the final payout to someone who has
// left.
func vacationBase(es []Earning, e Employee, r Run) decimal.Decimal {
	left := e.TerminationDate != "" && e.TerminationDate <= r.PayDate
	base := decimal.Zero
	for _, x := range es {
		t, _ := earningType(x.Type)
		if !t.Vacationable || x.Source == sourceVacation || (left && x.Type == "vacation_pay") {
			continue
		}
		base = base.Add(x.Amount)
	}
	return base
}

// withVacationPay returns the earnings with the automatic vacation pay row of
// an employee paid it with every pay, recomputed; for others, without one.
func withVacationPay(es []Earning, e Employee, r Run) []Earning {
	var out []Earning
	for _, x := range es {
		if x.Source != sourceVacation {
			out = append(out, x)
		}
	}
	if e.VacationMethod != vacationEachPay {
		return out
	}
	if amt := percentOf(vacationBase(out, e, r), e.VacationRate); amt.IsPositive() {
		out = append(out, Earning{Type: "vacation_pay", Amount: amt, Source: sourceVacation})
	}
	return out
}

func percentOf(v, percent decimal.Decimal) decimal.Decimal {
	return round2(v.Mul(percent).Div(hundred))
}

// vacation is what a pay does to the vacation pay owed to an employee.
type vacation struct{ accrued, used, balance decimal.Decimal }

// vacationOwed works out the accrual and the payout of a pay. An employee on
// accrual may be paid more than is owed (vacation in advance); anyone else
// only draws down a balance left from before.
func (s *Service) vacationOwed(ctx context.Context, tx platform.Tx, e Employee, r Run, es []Earning) (vacation, error) {
	before := e.VacationOpening
	var sum decimal.Decimal
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(l.vacation_accrued - l.vacation_used), 0)
		FROM payroll.run_lines l JOIN payroll.runs o ON o.id = l.run_id
		WHERE l.company_id = $1 AND l.employee_id = $2 AND o.id <> $3 AND o.status = 'finalized'`,
		string(tx.CompanyID()), e.ID, r.ID).Scan(&sum); err != nil {
		return vacation{}, fmt.Errorf("payroll: vacation balance: %w", err)
	}
	before = before.Add(sum)

	var v vacation
	for _, x := range es {
		if x.Source != sourceVacation && (x.Type == "vacation_pay" || x.Type == "vacation_taken") {
			v.used = v.used.Add(x.Amount)
		}
	}
	if e.VacationMethod == vacationAccrue {
		v.accrued = percentOf(vacationBase(es, e, r), e.VacationRate)
	} else {
		v.used = decimal.Min(v.used, decimal.Max(before, decimal.Zero))
	}
	v.balance = before.Add(v.accrued).Sub(v.used)
	return v, nil
}
