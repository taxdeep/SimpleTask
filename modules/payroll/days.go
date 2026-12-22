package payroll

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/shopspring/decimal"

	"citus/core/platform"
)

// DayHours is the time worked on one day.
type DayHours struct {
	Date  string          `json:"date"`
	Hours decimal.Decimal `json:"hours"`
}

// LineDays replaces the daily hours of one pay line; no days goes back to
// entering the hours as one total.
type LineDays struct {
	LineID string     `json:"line_id"`
	Days   []DayHours `json:"days"`
}

// hourTypes are the earnings that daily hours turn into.
var hourTypes = []string{"regular", "overtime", "doubletime"}

// SetDays replaces the daily hours of the given lines of a draft run and
// recalculates it. The first time, they take the place of the line's regular
// and overtime earnings.
func (s *Service) SetDays(ctx context.Context, tx platform.Tx, runID string, in []LineDays) (Run, error) {
	r, err := s.draft(ctx, tx, runID)
	if err != nil {
		return Run{}, err
	}
	es, err := s.earnings(ctx, tx, runID)
	if err != nil {
		return Run{}, err
	}
	had, err := s.dayHours(ctx, tx, runID)
	if err != nil {
		return Run{}, err
	}
	for _, ld := range in {
		employeeID, err := s.lineEmployee(ctx, tx, runID, ld.LineID)
		if err != nil {
			return Run{}, err
		}
		e, err := s.GetEmployee(ctx, tx, employeeID)
		if err != nil {
			return Run{}, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM payroll.run_day_hours WHERE company_id = $1 AND line_id = $2`,
			string(tx.CompanyID()), ld.LineID); err != nil {
			return Run{}, fmt.Errorf("payroll: clear days: %w", err)
		}
		seen := map[string]bool{}
		for _, d := range ld.Days {
			if _, err := parseDate(d.Date, "the day"); err != nil {
				return Run{}, err
			}
			switch {
			case d.Date < r.PeriodStart || d.Date > r.PeriodEnd:
				return Run{}, fail("day.outside_period", "%s is outside the pay period", d.Date)
			case d.Hours.IsNegative() || d.Hours.GreaterThan(decimal.NewFromInt(24)) || !d.Hours.Equal(round2(d.Hours)):
				return Run{}, fail("day.bad_hours", "hours in a day are 0 to 24 with at most two decimals")
			case seen[d.Date]:
				return Run{}, fail("day.duplicate", "%s is entered twice", d.Date)
			case d.Hours.IsPositive() && e.PayType != "hourly":
				return Run{}, fail("day.not_hourly", "%s %s is not paid by the hour", e.FirstName, e.LastName)
			}
			seen[d.Date] = true
			if d.Hours.IsZero() {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO payroll.run_day_hours (company_id, line_id, work_date, hours)
				VALUES ($1, $2, $3::date, $4)`, string(tx.CompanyID()), ld.LineID, d.Date, d.Hours.String()); err != nil {
				return Run{}, fmt.Errorf("payroll: save day: %w", err)
			}
		}
		byDay := slices.ContainsFunc(ld.Days, func(d DayHours) bool { return d.Hours.IsPositive() })
		kept := manualEarnings(es[ld.LineID])
		if was := len(had[ld.LineID]) > 0; byDay && !was {
			kept = slices.DeleteFunc(kept, func(x Earning) bool { return slices.Contains(hourTypes, x.Type) })
		} else if !byDay && was && r.Type == runRegular {
			kept = append(defaultEarnings(e), kept...)
		}
		if err := s.replaceEarnings(ctx, tx, ld.LineID, kept); err != nil {
			return Run{}, err
		}
	}
	if err := s.calculate(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, runID)
}

// manualEarnings are the rows typed in, without the computed ones.
func manualEarnings(es []Earning) []Earning {
	var out []Earning
	for _, x := range es {
		if x.Source == "" {
			out = append(out, x)
		}
	}
	return out
}

// dayHours returns the daily hours of every line of a run, by line ID.
func (s *Service) dayHours(ctx context.Context, tx platform.Tx, runID string) (map[string][]DayHours, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT d.line_id::text, d.work_date::text, d.hours
		FROM payroll.run_day_hours d JOIN payroll.run_lines l ON l.id = d.line_id
		WHERE d.company_id = $1 AND l.run_id = $2 ORDER BY d.line_id, d.work_date`,
		string(tx.CompanyID()), runID)
	if err != nil {
		return nil, fmt.Errorf("payroll: read days: %w", err)
	}
	defer rows.Close()
	out := map[string][]DayHours{}
	for rows.Next() {
		var id string
		var d DayHours
		if err := rows.Scan(&id, &d.Date, &d.Hours); err != nil {
			return nil, err
		}
		out[id] = append(out[id], d)
	}
	return out, rows.Err()
}

// withDays returns the earnings with the hour rows recomputed from the daily
// hours. Without daily hours they are returned as they are.
func (s *Service) withDays(ctx context.Context, tx platform.Tx, r Run, e Employee, es []Earning, days []DayHours) ([]Earning, error) {
	rest := slices.DeleteFunc(slices.Clone(es), func(x Earning) bool { return x.Source == sourceDays })
	if len(days) == 0 {
		return rest, nil
	}
	regular, overtime, double := decimal.Zero, decimal.Zero, decimal.Zero
	if e.AutoOvertime && e.Province == "BC" {
		// The week the period starts in may have begun in an earlier pay run.
		earlier, err := s.weekBefore(ctx, tx, e.ID, r)
		if err != nil {
			return nil, err
		}
		regular, overtime, double = splitOvertimeBC(earlier, days)
	} else {
		for _, d := range days {
			regular = regular.Add(d.Hours)
		}
	}
	var out []Earning
	for i, h := range []decimal.Decimal{regular, overtime, double} {
		if h.IsPositive() {
			t, _ := earningType(hourTypes[i])
			rate := e.HourlyRate.Mul(t.Multiplier).Round(4)
			out = append(out, Earning{Type: t.Code, Hours: h, Rate: rate, Amount: round2(h.Mul(rate)), Source: sourceDays})
		}
	}
	return append(out, rest...), nil
}

// weekBefore returns the daily hours an earlier run recorded for the days
// between the Sunday on or before the period start and the period start.
func (s *Service) weekBefore(ctx context.Context, tx platform.Tx, employeeID string, r Run) ([]DayHours, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT d.work_date::text, MAX(d.hours)
		FROM payroll.run_day_hours d JOIN payroll.run_lines l ON l.id = d.line_id
		WHERE d.company_id = $1 AND l.employee_id = $2 AND l.run_id <> $3
		  AND d.work_date >= $4::date AND d.work_date < $5::date
		GROUP BY d.work_date ORDER BY d.work_date`,
		string(tx.CompanyID()), employeeID, r.ID, weekStart(r.PeriodStart), r.PeriodStart)
	if err != nil {
		return nil, fmt.Errorf("payroll: read earlier days: %w", err)
	}
	defer rows.Close()
	var out []DayHours
	for rows.Next() {
		var d DayHours
		if err := rows.Scan(&d.Date, &d.Hours); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// weekStart is the Sunday on or before a date: a BC work week runs from
// Sunday to Saturday.
func weekStart(date string) string {
	d := mustDate(date)
	return d.AddDate(0, 0, -int(d.Weekday()-time.Sunday)).Format("2006-01-02")
}

// splitOvertimeBC applies section 40 of the BC Employment Standards Act: over
// 8 hours in a day is ×1.5 and over 12 is ×2; over 40 hours in a week is ×1.5,
// counting only the first 8 hours of each day. Days are in date order; earlier
// ones only count toward the week.
func splitOvertimeBC(earlier, days []DayHours) (regular, overtime, double decimal.Decimal) {
	eight, twelve, forty := decimal.NewFromInt(8), decimal.NewFromInt(12), decimal.NewFromInt(40)
	week := map[string]decimal.Decimal{}
	for _, d := range earlier {
		w := weekStart(d.Date)
		week[w] = week[w].Add(decimal.Min(d.Hours, eight))
	}
	for _, d := range days {
		w := weekStart(d.Date)
		first := decimal.Min(d.Hours, eight)
		straight := decimal.Min(first, decimal.Max(forty.Sub(week[w]), decimal.Zero))
		week[w] = week[w].Add(first)
		dt := decimal.Max(d.Hours.Sub(twelve), decimal.Zero)
		regular = regular.Add(straight)
		double = double.Add(dt)
		overtime = overtime.Add(d.Hours.Sub(straight).Sub(dt))
	}
	return regular, overtime, double
}
