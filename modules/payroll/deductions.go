package payroll

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"citus/core/platform"
)

// DeductionType is a deduction other than CPP, EI and income tax. None of
// them changes CPP or EI.
type DeductionType struct {
	Code string `json:"code"`
	// PreTax deductions lower the income that tax is withheld on (T4127
	// factors F and U1).
	PreTax bool `json:"pre_tax"`
	// Advance repayments clear the employee advances account; the others are
	// owed to whoever the money was withheld for.
	Advance bool   `json:"advance"`
	name    string // on the ledger entry
}

// DeductionTypes is the catalogue, in the order it is offered. Codes are
// stored in the database: never rename or reuse one.
var DeductionTypes = []DeductionType{
	{Code: "rrsp", PreTax: true, name: "RRSP"},
	{Code: "rpp", PreTax: true, name: "Registered pension plan"},
	{Code: "union_dues", PreTax: true, name: "Union dues"},
	{Code: "benefits", name: "Benefit premiums"},
	{Code: "advance", Advance: true, name: "Advances repaid"},
	{Code: "garnishment", name: "Garnishments"},
	{Code: "other_deduction", name: "Other deductions"},
}

func deductionType(code string) (DeductionType, bool) {
	for _, t := range DeductionTypes {
		if t.Code == code {
			return t, true
		}
	}
	return DeductionType{}, false
}

// RecurringDeduction is taken from an employee on every regular pay: a fixed
// amount or a percentage of pay without tips, until LimitTotal is reached.
type RecurringDeduction struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	Amount     decimal.Decimal `json:"amount"`
	Percent    decimal.Decimal `json:"percent"`
	LimitTotal decimal.Decimal `json:"limit_total"` // 0 = no end
	Memo       string          `json:"memo"`
	// Taken is what finalized pay runs have deducted so far.
	Taken decimal.Decimal `json:"taken"`
}

// Deduction is one deduction of a pay line.
type Deduction struct {
	Type   string          `json:"type"`
	Amount decimal.Decimal `json:"amount"`
	// Wanted is more than Amount when the pay was too small to take it all.
	Wanted      decimal.Decimal `json:"wanted"`
	Memo        string          `json:"memo"`
	RecurringID string          `json:"recurring_id"`
	// Auto rows follow the employee's recurring deduction while the run is a
	// draft; an amount typed over one is kept.
	Auto bool `json:"auto"`

	percent decimal.Decimal
}

// LineDeductions replaces every deduction of one pay line, or with Reset sets
// them back to the employee's recurring ones.
type LineDeductions struct {
	LineID     string      `json:"line_id"`
	Reset      bool        `json:"reset"`
	Deductions []Deduction `json:"deductions"`
}

func normalizeRecurring(ds []RecurringDeduction) error {
	if len(ds) > 20 {
		return fail("deduction.too_many", "an employee takes at most 20 recurring deductions")
	}
	for i := range ds {
		d := &ds[i]
		d.Memo = strings.TrimSpace(d.Memo)
		if _, ok := deductionType(d.Type); !ok {
			return fail("deduction.bad_type", "unknown deduction type %q", d.Type)
		}
		if d.Amount.IsPositive() == d.Percent.IsPositive() || d.Amount.IsNegative() || d.Percent.IsNegative() {
			return fail("deduction.amount_or_percent", "a recurring deduction is either an amount or a percentage")
		}
		if !validMoney(d.Amount) || !validMoney(d.LimitTotal) ||
			d.Percent.GreaterThan(hundred) || !d.Percent.Equal(d.Percent.Round(3)) {
			return fail("deduction.bad_amount", "deduction amounts must be non-negative with at most two decimals")
		}
	}
	return nil
}

func validMoney(v decimal.Decimal) bool {
	return !v.IsNegative() && !v.GreaterThan(maxAmount) && v.Equal(round2(v))
}

var hundred = decimal.NewFromInt(100)

// recurring returns an employee's recurring deductions; Taken leaves out the
// run exceptRun ("" for none).
func (s *Service) recurring(ctx context.Context, tx platform.Tx, employeeID, exceptRun string) ([]RecurringDeduction, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT d.id::text, d.type, d.amount, d.percent, d.limit_total, d.memo,
		       COALESCE((SELECT SUM(x.amount) FROM payroll.run_deductions x
		         JOIN payroll.run_lines l ON l.id = x.line_id
		         JOIN payroll.runs r ON r.id = l.run_id
		         WHERE x.recurring_id = d.id AND r.status = 'finalized' AND r.id::text <> $3), 0)
		FROM payroll.employee_deductions d
		WHERE d.company_id = $1 AND d.employee_id = $2 ORDER BY d.seq`,
		string(tx.CompanyID()), employeeID, exceptRun)
	if err != nil {
		return nil, fmt.Errorf("payroll: read recurring deductions: %w", err)
	}
	defer rows.Close()
	out := []RecurringDeduction{}
	for rows.Next() {
		var d RecurringDeduction
		if err := rows.Scan(&d.ID, &d.Type, &d.Amount, &d.Percent, &d.LimitTotal, &d.Memo, &d.Taken); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// saveRecurring replaces an employee's recurring deductions. Kept ones keep
// their ID, which ties them to what was already taken.
func (s *Service) saveRecurring(ctx context.Context, tx platform.Tx, employeeID string, ds []RecurringDeduction) error {
	cid := string(tx.CompanyID())
	old, err := s.recurring(ctx, tx, employeeID, "")
	if err != nil {
		return err
	}
	for _, o := range old {
		if !slices.ContainsFunc(ds, func(d RecurringDeduction) bool { return d.ID == o.ID }) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM payroll.employee_deductions
				WHERE company_id = $1 AND id = $2`, cid, o.ID); err != nil {
				return fmt.Errorf("payroll: delete recurring deduction: %w", err)
			}
		}
	}
	for i, d := range ds {
		args := []any{cid, employeeID, i + 1, d.Type, d.Amount.String(), d.Percent.String(), d.LimitTotal.String(), d.Memo}
		q := `INSERT INTO payroll.employee_deductions (company_id, employee_id, seq, type, amount, percent, limit_total, memo)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
		if slices.ContainsFunc(old, func(o RecurringDeduction) bool { return o.ID == d.ID }) {
			q = `UPDATE payroll.employee_deductions SET seq = $3, type = $4, amount = $5, percent = $6,
				limit_total = $7, memo = $8 WHERE company_id = $1 AND employee_id = $2 AND id = $9`
			args = append(args, d.ID)
		}
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return fmt.Errorf("payroll: save recurring deduction: %w", err)
		}
	}
	return nil
}

// SetDeductions replaces the deductions of the given lines of a draft run and
// recalculates it.
func (s *Service) SetDeductions(ctx context.Context, tx platform.Tx, runID string, in []LineDeductions) (Run, error) {
	if _, err := s.draft(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	for _, ld := range in {
		employeeID, err := s.lineEmployee(ctx, tx, runID, ld.LineID)
		if err != nil {
			return Run{}, err
		}
		rec, err := s.recurring(ctx, tx, employeeID, runID)
		if err != nil {
			return Run{}, err
		}
		if ld.Reset {
			ld.Deductions = autoDeductions(rec)
		}
		if len(ld.Deductions) > 30 {
			return Run{}, fail("deduction.too_many", "a pay line takes at most 30 deductions")
		}
		for i := range ld.Deductions {
			d := &ld.Deductions[i]
			d.Memo = strings.TrimSpace(d.Memo)
			if _, ok := deductionType(d.Type); !ok {
				return Run{}, fail("deduction.bad_type", "unknown deduction type %q", d.Type)
			}
			if !validMoney(d.Amount) {
				return Run{}, fail("deduction.bad_amount", "deduction amounts must be non-negative with at most two decimals")
			}
			known := slices.ContainsFunc(rec, func(r RecurringDeduction) bool { return r.ID == d.RecurringID && r.Type == d.Type })
			if !known {
				d.RecurringID, d.Auto = "", false
			}
			d.Wanted = d.Amount
		}
		if err := s.replaceDeductions(ctx, tx, ld.LineID, ld.Deductions); err != nil {
			return Run{}, err
		}
	}
	if err := s.calculate(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, runID)
}

// autoDeductions is one row per recurring deduction; calculate fills in the
// amounts.
func autoDeductions(rec []RecurringDeduction) []Deduction {
	var out []Deduction
	for _, r := range rec {
		out = append(out, Deduction{Type: r.Type, Memo: r.Memo, RecurringID: r.ID, Auto: true})
	}
	return out
}

func (s *Service) replaceDeductions(ctx context.Context, tx platform.Tx, lineID string, ds []Deduction) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM payroll.run_deductions WHERE company_id = $1 AND line_id = $2`,
		string(tx.CompanyID()), lineID); err != nil {
		return fmt.Errorf("payroll: clear deductions: %w", err)
	}
	for i, d := range ds {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO payroll.run_deductions (company_id, line_id, seq, type, amount, wanted, memo, recurring_id, auto)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8,'')::uuid, $9)`,
			string(tx.CompanyID()), lineID, i+1, d.Type, d.Amount.String(), d.Wanted.String(), d.Memo,
			d.RecurringID, d.Auto); err != nil {
			return fmt.Errorf("payroll: save deduction: %w", err)
		}
	}
	return nil
}

// deductions returns the deductions of every line of a run, by line ID.
func (s *Service) deductions(ctx context.Context, tx platform.Tx, runID string) (map[string][]Deduction, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT x.line_id::text, x.type, x.amount, x.wanted, x.memo, COALESCE(x.recurring_id::text, ''), x.auto
		FROM payroll.run_deductions x JOIN payroll.run_lines l ON l.id = x.line_id
		WHERE x.company_id = $1 AND l.run_id = $2 ORDER BY x.line_id, x.seq`,
		string(tx.CompanyID()), runID)
	if err != nil {
		return nil, fmt.Errorf("payroll: read deductions: %w", err)
	}
	defer rows.Close()
	out := map[string][]Deduction{}
	for rows.Next() {
		var id string
		var d Deduction
		if err := rows.Scan(&id, &d.Type, &d.Amount, &d.Wanted, &d.Memo, &d.RecurringID, &d.Auto); err != nil {
			return nil, err
		}
		out[id] = append(out[id], d)
	}
	return out, rows.Err()
}

// refreshAuto sets every auto row to what its recurring deduction asks of
// this pay. Rows whose recurring deduction is gone are dropped.
func refreshAuto(ds []Deduction, rec []RecurringDeduction, x lineSums) []Deduction {
	var out []Deduction
	for _, d := range ds {
		if d.Auto {
			i := slices.IndexFunc(rec, func(r RecurringDeduction) bool { return r.ID == d.RecurringID })
			if i < 0 {
				continue
			}
			r := rec[i]
			d.Type, d.Memo, d.percent, d.Amount = r.Type, r.Memo, r.Percent, r.Amount
			if r.Percent.IsPositive() {
				d.Amount = round2(x.withoutTips().Mul(r.Percent).Div(hundred))
			}
			if r.LimitTotal.IsPositive() {
				d.Amount = decimal.Min(d.Amount, decimal.Max(r.LimitTotal.Sub(r.Taken), decimal.Zero))
			}
		}
		d.Wanted = d.Amount
		out = append(out, d)
	}
	return out
}

func sumDeductions(ds []Deduction) decimal.Decimal {
	t := decimal.Zero
	for _, d := range ds {
		t = t.Add(d.Amount)
	}
	return t
}

// cutAuto lowers auto rows by up to over in all, last row first, after-tax
// ones before the ones that lower tax. It reports whether it changed anything.
func cutAuto(ds []Deduction, over decimal.Decimal) bool {
	changed := false
	for _, preTax := range []bool{false, true} {
		for i := len(ds) - 1; i >= 0 && over.IsPositive(); i-- {
			t, _ := deductionType(ds[i].Type)
			if !ds[i].Auto || t.PreTax != preTax || !ds[i].Amount.IsPositive() {
				continue
			}
			by := decimal.Min(over, ds[i].Amount)
			ds[i].Amount, over, changed = ds[i].Amount.Sub(by), over.Sub(by), true
		}
	}
	return changed
}

// splitPreTax divides the pre-tax deductions between the periodic pay, where
// they are annualised (plans: F, union dues: U1), and the bonus (F3), where
// they count once. A percentage follows the pay it is taken from; a recurring
// amount belongs to the periodic pay; a one-off amount to the bonus, if there
// is one.
func splitPreTax(ds []Deduction, x lineSums) (plans, dues, bonus decimal.Decimal) {
	regularLeft, bonusLeft := x.gross.Sub(x.bonus), x.bonus
	for _, d := range ds {
		if t, _ := deductionType(d.Type); !t.PreTax {
			continue
		}
		var b decimal.Decimal
		switch {
		case d.percent.IsPositive() && x.withoutTips().IsPositive():
			b = round2(d.Amount.Mul(x.bonus).Div(x.withoutTips()))
		case d.RecurringID != "":
			b = d.Amount.Sub(regularLeft)
		default:
			b = d.Amount
		}
		b = decimal.Max(decimal.Min(b, d.Amount, bonusLeft), decimal.Zero)
		p := d.Amount.Sub(b)
		regularLeft, bonusLeft = regularLeft.Sub(p), bonusLeft.Sub(b)
		bonus = bonus.Add(b)
		if d.Type == "union_dues" {
			dues = dues.Add(p)
		} else {
			plans = plans.Add(p)
		}
	}
	return plans, dues, bonus
}
