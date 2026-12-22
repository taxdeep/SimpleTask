package payroll

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"citus/core/platform"
)

// How an earning type is taxed.
const (
	taxPeriodic = "periodic" // annualised as regular pay
	taxBonus    = "bonus"    // T4127 bonus method
	taxNone     = "none"     // no CPP, EI or income tax
)

// Which account an earning type is posted to.
const (
	postWages         = "wages"
	postTips          = "tips"          // clears tips payable; tips are not a wage expense
	postReimbursement = "reimbursement" // repays an expense the employee paid
)

// EarningType says how one kind of earning is entered, taxed and posted.
// Every taxable type is both pensionable and insurable. Tips that customers
// pay straight to the employee ("direct tips") have no type on purpose: the
// employer neither withholds on them nor reports them.
type EarningType struct {
	Code string `json:"code"`
	// Hourly types take hours × rate; the default rate is Multiplier × the
	// employee's hourly rate. The others take an amount.
	Hourly     bool            `json:"hourly"`
	Multiplier decimal.Decimal `json:"multiplier"`
	Tax        string          `json:"tax"`
	Post       string          `json:"post"`
	// AlreadyPaid amounts were handed over before the pay run (tips paid out in
	// cash at the end of a shift): deductions apply, net pay excludes them.
	AlreadyPaid bool `json:"already_paid"`
	// Vacationable earnings are wages that vacation pay is a percentage of.
	// Tips, reimbursements and purely discretionary bonuses are not.
	Vacationable bool `json:"vacationable"`
}

func hourlyType(code, multiplier string) EarningType {
	return EarningType{Code: code, Hourly: true, Multiplier: decimal.RequireFromString(multiplier),
		Tax: taxPeriodic, Post: postWages, Vacationable: true}
}

// EarningTypes is the catalogue, in the order it is offered. Codes are stored
// in payroll.run_earnings.type: never rename or reuse one.
var EarningTypes = []EarningType{
	hourlyType("regular", "1"),
	hourlyType("overtime", "1.5"),
	hourlyType("doubletime", "2"),
	hourlyType("stat_holiday", "1"),
	hourlyType("sick", "1"),
	hourlyType("vacation_taken", "1"),
	{Code: "tips", Tax: taxPeriodic, Post: postTips},
	{Code: "tips_paid", Tax: taxPeriodic, Post: postTips, AlreadyPaid: true},
	{Code: "commission", Tax: taxPeriodic, Post: postWages, Vacationable: true},
	{Code: "commission_irregular", Tax: taxBonus, Post: postWages, Vacationable: true},
	{Code: "bonus", Tax: taxBonus, Post: postWages},
	{Code: "bonus_performance", Tax: taxBonus, Post: postWages, Vacationable: true},
	{Code: "retro", Tax: taxBonus, Post: postWages, Vacationable: true},
	{Code: "vacation_pay", Tax: taxBonus, Post: postWages, Vacationable: true},
	{Code: "other", Tax: taxPeriodic, Post: postWages, Vacationable: true},
	{Code: "reimbursement", Tax: taxNone, Post: postReimbursement},
}

func earningType(code string) (EarningType, bool) {
	for _, t := range EarningTypes {
		if t.Code == code {
			return t, true
		}
	}
	return EarningType{}, false
}

// Earning is one amount a pay line is made of. With a rate, the amount is
// hours × rate; without one it is entered (salary, tips, bonus…) and hours,
// if any, are for the record.
type Earning struct {
	Type   string          `json:"type"`
	Hours  decimal.Decimal `json:"hours"`
	Rate   decimal.Decimal `json:"rate"`
	Amount decimal.Decimal `json:"amount"`
	Memo   string          `json:"memo"`
	// Source is "" for an earning typed in; the others are computed with the
	// run and cannot be edited.
	Source string `json:"source"`
}

const (
	sourceDays     = "days"     // from the daily hours
	sourceVacation = "vacation" // vacation pay paid with every pay
)

// LineEarnings replaces every earning of one pay line.
type LineEarnings struct {
	LineID   string    `json:"line_id"`
	Earnings []Earning `json:"earnings"`
}

var (
	maxHours  = decimal.NewFromInt(100_000)
	maxAmount = decimal.NewFromInt(100_000_000)
)

// normalizeEarning validates an earning and computes its amount.
func normalizeEarning(e *Earning) error {
	t, ok := earningType(e.Type)
	if !ok {
		return fail("earning.bad_type", "unknown earning type %q", e.Type)
	}
	e.Memo = strings.TrimSpace(e.Memo)
	if !t.Hourly && (!e.Hours.IsZero() || !e.Rate.IsZero()) {
		return fail("earning.no_hours", "%s takes an amount, not hours", e.Type)
	}
	switch {
	case e.Hours.IsNegative() || e.Hours.GreaterThan(maxHours) || !e.Hours.Equal(e.Hours.Round(5)):
		return fail("earning.bad_hours", "hours must be non-negative with at most five decimals")
	case e.Rate.IsNegative() || e.Rate.GreaterThan(maxAmount) || !e.Rate.Equal(e.Rate.Round(4)):
		return fail("earning.bad_rate", "the rate must be non-negative with at most four decimals")
	}
	if e.Rate.IsPositive() {
		e.Amount = round2(e.Hours.Mul(e.Rate))
	}
	if e.Amount.IsNegative() || e.Amount.GreaterThan(maxAmount) || !e.Amount.Equal(round2(e.Amount)) {
		return fail("earning.bad_amount", "amounts must be non-negative with at most two decimals")
	}
	return nil
}

// SetEarnings replaces the earnings typed in on the given lines of a draft run
// and recalculates it. Computed ones (with a Source) are ignored in the input
// and kept.
func (s *Service) SetEarnings(ctx context.Context, tx platform.Tx, runID string, in []LineEarnings) (Run, error) {
	if _, err := s.draft(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	for _, le := range in {
		if len(le.Earnings) > 50 {
			return Run{}, fail("earning.too_many", "a pay line takes at most 50 earnings")
		}
		typed := manualEarnings(le.Earnings)
		for i := range typed {
			if err := normalizeEarning(&typed[i]); err != nil {
				return Run{}, err
			}
		}
		if _, err := s.lineEmployee(ctx, tx, runID, le.LineID); err != nil {
			return Run{}, err
		}
		// calculate brings the computed rows back.
		if err := s.replaceEarnings(ctx, tx, le.LineID, typed); err != nil {
			return Run{}, err
		}
	}
	if err := s.calculate(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, runID)
}

// lineEmployee returns the employee of a line of the run.
func (s *Service) lineEmployee(ctx context.Context, tx platform.Tx, runID, lineID string) (string, error) {
	var id string
	err := sql.ErrNoRows
	if isUUID(lineID) {
		err = tx.QueryRowContext(ctx, `SELECT employee_id::text FROM payroll.run_lines
			WHERE company_id = $1 AND run_id = $2 AND id = $3`,
			string(tx.CompanyID()), runID, lineID).Scan(&id)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", fail("line.not_found", "pay line not found")
	}
	if err != nil {
		return "", fmt.Errorf("payroll: find line: %w", err)
	}
	return id, nil
}

func (s *Service) replaceEarnings(ctx context.Context, tx platform.Tx, lineID string, es []Earning) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM payroll.run_earnings WHERE company_id = $1 AND line_id = $2`,
		string(tx.CompanyID()), lineID); err != nil {
		return fmt.Errorf("payroll: clear earnings: %w", err)
	}
	for i, e := range es {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO payroll.run_earnings (company_id, line_id, seq, type, hours, rate, amount, memo, source)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			string(tx.CompanyID()), lineID, i+1, e.Type, e.Hours.String(), e.Rate.String(),
			e.Amount.String(), e.Memo, e.Source); err != nil {
			return fmt.Errorf("payroll: save earning: %w", err)
		}
	}
	return nil
}

// earnings returns the earnings of every line of a run, by line ID.
func (s *Service) earnings(ctx context.Context, tx platform.Tx, runID string) (map[string][]Earning, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT x.line_id::text, x.type, x.hours, x.rate, x.amount, x.memo, x.source
		FROM payroll.run_earnings x JOIN payroll.run_lines l ON l.id = x.line_id
		WHERE x.company_id = $1 AND l.run_id = $2 ORDER BY x.line_id, x.seq`,
		string(tx.CompanyID()), runID)
	if err != nil {
		return nil, fmt.Errorf("payroll: read earnings: %w", err)
	}
	defer rows.Close()
	out := map[string][]Earning{}
	for rows.Next() {
		var id string
		var e Earning
		if err := rows.Scan(&id, &e.Type, &e.Hours, &e.Rate, &e.Amount, &e.Memo, &e.Source); err != nil {
			return nil, err
		}
		out[id] = append(out[id], e)
	}
	return out, rows.Err()
}

// defaultEarnings is what an employee is usually paid in a regular run.
func defaultEarnings(e Employee) []Earning {
	if e.PayType == "hourly" {
		return []Earning{{Type: "regular", Hours: e.DefaultHours, Rate: e.HourlyRate,
			Amount: round2(e.DefaultHours.Mul(e.HourlyRate))}}
	}
	return []Earning{{Type: "regular",
		Amount: round2(e.AnnualSalary.Div(decimal.NewFromInt(int64(e.PayFrequency))))}}
}

// lineSums are a pay line's earnings added up the ways the tax, the net pay
// and the ledger need them.
type lineSums struct {
	hours      decimal.Decimal
	gross      decimal.Decimal // every taxable amount
	bonus      decimal.Decimal // part of gross taxed with the bonus method
	tips       decimal.Decimal // part of gross, paid out by this run
	tipsPaid   decimal.Decimal // part of gross, already in the employee's hands
	nonTaxable decimal.Decimal // on top of gross
}

// withoutTips is the pay that a percentage deduction is taken of.
func (x lineSums) withoutTips() decimal.Decimal { return x.gross.Sub(x.tips).Sub(x.tipsPaid) }

func sumEarnings(es []Earning, offCycle bool) lineSums {
	var x lineSums
	for _, e := range es {
		t, _ := earningType(e.Type)
		x.hours = x.hours.Add(e.Hours)
		if t.Tax == taxNone {
			x.nonTaxable = x.nonTaxable.Add(e.Amount)
			continue
		}
		x.gross = x.gross.Add(e.Amount)
		if t.Tax == taxBonus || offCycle {
			x.bonus = x.bonus.Add(e.Amount)
		}
		switch {
		case t.AlreadyPaid:
			x.tipsPaid = x.tipsPaid.Add(e.Amount)
		case t.Post == postTips:
			x.tips = x.tips.Add(e.Amount)
		}
	}
	return x
}
