package payroll

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"citus/core/audit"
	"citus/core/platform"
)

// ROE is a record of employment. It starts from the finalized pay runs and
// stays editable: runs before payroll moved here, a salaried employee's hours
// and the reason for leaving are not in them. Field comments give the block.
type ROE struct {
	ID           string `json:"id"`
	EmployeeID   string `json:"employee_id"`
	EmployeeNo   string `json:"employee_no"` // 3
	EmployeeName string `json:"employee_name"`
	Status       string `json:"status"`    // draft | issued
	SerialNo     string `json:"serial_no"` // 1, given by ROE Web
	Version      int64  `json:"version"`
	ROEData
	// TotalHours is block 15A; Block15B what ROE Web will work out.
	TotalHours int             `json:"total_hours"`
	Block15B   decimal.Decimal `json:"block_15b"`
	Issues     []Issue         `json:"issues"`
}

// ROEData is the editable part of a record of employment.
type ROEData struct {
	Amends     string `json:"amends"`      // 2, the serial number of the ROE it replaces
	PeriodType string `json:"period_type"` // 6: W, B, S, M; E and O for unusual month days
	FirstDay   string `json:"first_day"`   // 10
	LastDay    string `json:"last_day"`    // 11
	PeriodEnd  string `json:"period_end"`  // 12
	Occupation string `json:"occupation"`  // 13
	Recall     string `json:"recall"`      // 14: Y, N, U
	RecallDate string `json:"recall_date"` // 14
	// Periods are 15A and 15C, the most recent first.
	Periods        []ROEPeriod     `json:"periods"`
	Reason         string          `json:"reason"`          // 16
	VacationCode   string          `json:"vacation_code"`   // 17A: "" or 1–4
	VacationAmount decimal.Decimal `json:"vacation_amount"` // 17A
	VacationStart  string          `json:"vacation_start"`
	VacationEnd    string          `json:"vacation_end"`
	Holidays       []ROEAmount     `json:"holidays"` // 17B, by date (Start)
	Other          []ROEAmount     `json:"other"`    // 17C
	Comments       string          `json:"comments"` // 18
}

// ROEPeriod is one pay period.
type ROEPeriod struct {
	End    string          `json:"end"`
	Amount decimal.Decimal `json:"amount"` // insurable earnings
	Hours  decimal.Decimal `json:"hours"`  // insurable hours
	// Known is false for a period no finalized pay run covers.
	Known bool `json:"known"`
}

// ROEAmount is a line of block 17B or 17C.
type ROEAmount struct {
	Code   string          `json:"code"`
	Start  string          `json:"start"`
	End    string          `json:"end"`
	Amount decimal.Decimal `json:"amount"`
}

const (
	roeDraft  = "draft"
	roeIssued = "issued"
)

// roePeriodTypes gives how many pay periods 15A and 15C go back, and how many
// 15B adds up.
var roePeriodTypes = map[string]struct{ periods, sum, frequency int }{
	"W": {53, 27, 52}, "B": {27, 14, 26}, "S": {25, 13, 24}, "E": {25, 13, 24},
	"M": {13, 7, 12}, "O": {13, 7, 12},
}

// ROEReasons are the codes of block 16.
var ROEReasons = []string{"A00", "A01", "B00", "D00", "E00", "E02", "E03", "E04", "E05", "E06", "E09",
	"E10", "E11", "F00", "G00", "G07", "H00", "J00", "K00", "K12", "K13", "K14", "K15", "K16", "K17",
	"M00", "M08", "N00", "P00", "Z00"}

// roeMonies are the codes of block 17C: whether they are insurable, and so
// part of the most recent pay period's earnings, and the dates they take.
var roeMonies = map[string]struct{ insurable, start, end bool }{
	"B05": {true, true, false}, "B06": {true, true, true}, "B07": {true, true, false},
	"B08": {true, false, false}, "B09": {true, false, false}, "B10": {true, false, false},
	"B11": {true, false, false}, "E00": {false, false, false}, "G00": {true, false, false},
	"H00": {false, true, true}, "I00": {true, true, false}, "J00": {true, false, false},
	"O00": {true, true, true}, "Q00": {true, false, false}, "R00": {false, false, false},
	"S00": {true, true, true}, "T00": {true, false, false}, "U12": {false, false, false},
	"U13": {false, false, false}, "U14": {false, false, false}, "U15": {false, false, false},
	"Y00": {true, false, false},
}

// ROESummary is a row of the list.
type ROESummary struct {
	ID           string `json:"id"`
	EmployeeID   string `json:"employee_id"`
	EmployeeName string `json:"employee_name"`
	Status       string `json:"status"`
	SerialNo     string `json:"serial_no"`
	LastDay      string `json:"last_day"`
	Reason       string `json:"reason"`
	Due          string `json:"due"`
}

// roeDue is the last day to send it: five calendar days after the pay period
// ends; for a monthly pay, that or 15 days after the last day, if sooner.
func roeDue(d ROEData) string {
	if d.PeriodEnd == "" || d.LastDay == "" {
		return ""
	}
	due := mustDate(d.PeriodEnd).AddDate(0, 0, 5)
	if early := mustDate(d.LastDay).AddDate(0, 0, 15); (d.PeriodType == "M" || d.PeriodType == "O") && early.Before(due) {
		due = early
	}
	return iso(due)
}

// ListROEs returns every record of employment, newest first.
func (s *Service) ListROEs(ctx context.Context, tx platform.Tx) ([]ROESummary, error) {
	out := []ROESummary{}
	err := each(ctx, tx, `
		SELECT o.id::text, o.employee_id::text, e.first_name || ' ' || e.last_name, o.status, o.serial_no, o.data
		FROM payroll.roes o JOIN payroll.employees e ON e.id = o.employee_id
		WHERE o.company_id = $1 ORDER BY o.last_day DESC, o.created_at DESC`,
		[]any{string(tx.CompanyID())}, func(r scanner) error {
			var x ROESummary
			var raw []byte
			if err := r.Scan(&x.ID, &x.EmployeeID, &x.EmployeeName, &x.Status, &x.SerialNo, &raw); err != nil {
				return err
			}
			var d ROEData
			if err := json.Unmarshal(raw, &d); err != nil {
				return err
			}
			x.LastDay, x.Reason, x.Due = d.LastDay, d.Reason, roeDue(d)
			out = append(out, x)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("payroll: list roes: %w", err)
	}
	return out, nil
}

// GetROE returns one record of employment with what is wrong with it.
func (s *Service) GetROE(ctx context.Context, tx platform.Tx, id string) (ROE, error) {
	var x ROE
	var raw []byte
	err := sql.ErrNoRows
	if isUUID(id) {
		err = tx.QueryRowContext(ctx, `SELECT id::text, employee_id::text, status, serial_no, version, data
			FROM payroll.roes WHERE company_id = $1 AND id = $2`, string(tx.CompanyID()), id).
			Scan(&x.ID, &x.EmployeeID, &x.Status, &x.SerialNo, &x.Version, &raw)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ROE{}, fail("roe.not_found", "record of employment not found")
	}
	if err != nil {
		return ROE{}, fmt.Errorf("payroll: read roe: %w", err)
	}
	if err := json.Unmarshal(raw, &x.ROEData); err != nil {
		return ROE{}, fmt.Errorf("payroll: read roe: %w", err)
	}
	return x, s.finishROE(ctx, tx, &x)
}

// finishROE fills in what follows from the data: names, totals and issues.
func (s *Service) finishROE(ctx context.Context, tx platform.Tx, x *ROE) error {
	e, err := s.GetEmployee(ctx, tx, x.EmployeeID)
	if err != nil {
		return err
	}
	d, err := s.GetFilingDetails(ctx, tx)
	if err != nil {
		return err
	}
	x.EmployeeNo, x.EmployeeName = e.EmployeeNo, e.FirstName+" "+e.LastName
	hours := decimal.Zero
	x.Block15B = decimal.Zero
	for i, p := range x.Periods {
		hours = hours.Add(p.Hours)
		if i < roePeriodTypes[x.PeriodType].sum {
			x.Block15B = x.Block15B.Add(p.Amount)
		}
	}
	x.TotalHours = int(hours.Ceil().IntPart())
	x.Issues = append(d.issues(), roeIssues(x.ROEData, x.TotalHours, e)...)
	return nil
}

// roeIssues checks a record against the rules of ROE Web.
func roeIssues(d ROEData, hours int, e Employee) []Issue {
	out := []Issue{}
	bad := func(code, detail string) { out = append(out, Issue{Level: levelError, Code: code, Detail: detail}) }
	warn := func(code, detail string) { out = append(out, Issue{Level: levelWarning, Code: code, Detail: detail}) }

	for _, v := range []string{e.FirstName, e.LastName, e.AddressLine, e.City, d.Occupation, d.Comments} {
		if !latin(v) {
			bad("not_latin", v)
		}
	}
	if e.SINLast3 == "" {
		bad("no_sin", "")
	}
	if e.AddressLine == "" || e.City == "" || e.PostalCode == "" {
		bad("no_address", "")
	}
	if d.Reason == "" {
		bad("roe_no_reason", "")
	}

	first, last, end := mustDate(d.FirstDay), mustDate(d.LastDay), mustDate(d.PeriodEnd)
	reach := map[string]int{"W": 6, "B": 13, "S": 15, "E": 15, "M": 30, "O": 30}[d.PeriodType]
	switch {
	case last.Before(first):
		bad("roe_dates", "")
	case end.Before(last) || end.After(last.AddDate(0, 0, reach)):
		bad("roe_period_end", "")
	}
	if last.After(time.Now().AddDate(0, 0, 14)) {
		bad("roe_too_early", "")
	}

	switch {
	case d.Recall == "Y" && slices.Contains([]string{"E", "G", "M"}, clip(d.Reason, 1)):
		bad("roe_recall_not_allowed", "")
	case d.Recall == "Y" && (d.RecallDate == "" || !mustDate(d.RecallDate).After(last)):
		bad("roe_recall_date", "")
	}
	if (d.Reason == "K00" || d.Reason == "K15") && d.Comments == "" {
		bad("roe_comment_required", "")
	}

	if hours < 1 {
		bad("roe_no_hours", "")
	} else if hours > 8904 {
		bad("roe_too_many_hours", "")
	}
	// The first pay period holds the insurable amounts paid on leaving.
	extra := decimal.Zero
	if d.VacationCode == "2" {
		extra = extra.Add(d.VacationAmount)
	}
	for _, o := range d.Other {
		if roeMonies[o.Code].insurable {
			extra = extra.Add(o.Amount)
		}
	}
	if len(d.Periods) == 0 || d.Periods[0].Amount.LessThan(decimal.NewFromInt(1)) {
		bad("roe_first_period_empty", "")
	} else if !d.Periods[0].Amount.GreaterThan(extra) && extra.IsPositive() {
		bad("roe_first_period_small", "")
	}
	missing := 0
	for _, p := range d.Periods {
		if !p.Known && p.Amount.IsZero() {
			missing++
		}
	}
	if missing > 0 {
		warn("roe_missing_periods", fmt.Sprint(missing))
	}
	if d.VacationCode > "1" && !d.VacationAmount.IsPositive() {
		bad("roe_vacation_amount", "")
	}
	for _, o := range slices.Concat(d.Holidays, d.Other) {
		if !o.Amount.IsPositive() {
			bad("roe_empty_amount", o.Code)
		}
	}
	return out
}

// roePay is one employee's pay in a finalized run, as far as EI goes.
type roePay struct {
	runType, start, end, pay string
	frequency                int
	insurable, hours, payout decimal.Decimal
}

func (s *Service) roePays(ctx context.Context, tx platform.Tx, employeeID string) ([]roePay, error) {
	var codes []string
	for _, t := range EarningTypes {
		if t.Tax != taxNone {
			codes = append(codes, t.Code)
		}
	}
	var out []roePay
	err := each(ctx, tx, `
		SELECT r.run_type, r.period_start::text, r.period_end::text, r.pay_date::text, r.pay_frequency, l.insurable,
		       COALESCE((SELECT SUM(x.hours) FROM payroll.run_earnings x
		         WHERE x.line_id = l.id AND x.type = ANY(string_to_array($3, ','))), 0),
		       COALESCE((SELECT SUM(x.amount) FROM payroll.run_earnings x
		         WHERE x.line_id = l.id AND x.type = 'vacation_pay' AND x.source = ''), 0)
		FROM payroll.run_lines l JOIN payroll.runs r ON r.id = l.run_id
		WHERE l.company_id = $1 AND l.employee_id = $2 AND r.status = 'finalized'
		ORDER BY r.period_end, r.pay_date`,
		[]any{string(tx.CompanyID()), employeeID, strings.Join(codes, ",")}, func(r scanner) error {
			var p roePay
			if err := r.Scan(&p.runType, &p.start, &p.end, &p.pay, &p.frequency, &p.insurable, &p.hours, &p.payout); err != nil {
				return err
			}
			if p.insurable.IsZero() { // exempt from EI: no insurable hours either
				p.hours = decimal.Zero
			}
			out = append(out, p)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("payroll: read pay for roe: %w", err)
	}
	return out, nil
}

func monthEnd(t time.Time) bool { return t.AddDate(0, 0, 1).Day() == 1 }

// guessPeriodType names block 6 from the pay frequency and the days the pay
// periods end on.
func guessPeriodType(frequency int, ends []string) string {
	odd := slices.ContainsFunc(ends, func(e string) bool {
		t := mustDate(e)
		return !monthEnd(t) && (frequency == 12 || t.Day() != 15)
	})
	switch frequency {
	case 52:
		return "W"
	case 26:
		return "B"
	case 24:
		if odd {
			return "E"
		}
		return "S"
	default:
		if odd {
			return "O"
		}
		return "M"
	}
}

// step returns the end of the pay period before (dir -1) or after (dir 1) the
// one ending on t.
func step(kind string, t time.Time, dir int) time.Time {
	sameDay := func(t time.Time, months int) time.Time {
		if monthEnd(t) {
			return day(t.Year(), t.Month()+time.Month(months)+1, 0)
		}
		return day(t.Year(), t.Month()+time.Month(months), min(t.Day(), day(t.Year(), t.Month()+time.Month(months)+1, 0).Day()))
	}
	switch kind {
	case "W":
		return t.AddDate(0, 0, 7*dir)
	case "B":
		return t.AddDate(0, 0, 14*dir)
	case "S", "E":
		// Two ends a month, half a month apart; the 15th goes with the last day.
		switch d := t.Day(); {
		case kind == "S" && dir < 0 && !monthEnd(t), kind == "E" && dir < 0 && d == 15:
			return day(t.Year(), t.Month(), 0)
		case kind == "S" && dir < 0:
			return day(t.Year(), t.Month(), 15)
		case kind == "S" && monthEnd(t):
			return day(t.Year(), t.Month()+1, 15)
		case kind == "S":
			return day(t.Year(), t.Month()+1, 0)
		case dir < 0 && d > 15:
			return day(t.Year(), t.Month(), d-15)
		case dir < 0:
			return day(t.Year(), t.Month()-1, min(d+15, day(t.Year(), t.Month(), 0).Day()))
		case d > 15:
			return day(t.Year(), t.Month()+1, d-15)
		default:
			return day(t.Year(), t.Month(), min(d+15, day(t.Year(), t.Month()+1, 0).Day()))
		}
	default:
		return sameDay(t, dir)
	}
}

// ROEInput starts a record of employment; what is left blank is worked out.
type ROEInput struct {
	EmployeeID string `json:"employee_id"`
	LastDay    string `json:"last_day"`
	PeriodEnd  string `json:"period_end"`
	PeriodType string `json:"period_type"`
}

// CreateROE drafts a record of employment from the finalized pay runs.
//
// Regular pay belongs to the pay period it is for. A payment outside the
// normal pay belongs to the period it is paid in; one made after the last
// period, to that period.
func (s *Service) CreateROE(ctx context.Context, tx platform.Tx, in ROEInput) (ROE, error) {
	e, err := s.GetEmployee(ctx, tx, in.EmployeeID)
	if err != nil {
		return ROE{}, err
	}
	d, err := s.draftROE(ctx, tx, e, in)
	if err != nil {
		return ROE{}, err
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return ROE{}, err
	}
	var id string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO payroll.roes (company_id, employee_id, last_day, data, created_by)
		VALUES ($1, $2, $3::date, $4, NULLIF($5,'')::uuid) RETURNING id::text`,
		string(tx.CompanyID()), e.ID, d.LastDay, string(raw), string(tx.UserID())).Scan(&id); err != nil {
		return ROE{}, fmt.Errorf("payroll: create roe: %w", err)
	}
	return s.GetROE(ctx, tx, id)
}

func (s *Service) draftROE(ctx context.Context, tx platform.Tx, e Employee, in ROEInput) (ROEData, error) {
	for _, v := range []string{in.LastDay, in.PeriodEnd} {
		if v != "" {
			if _, err := parseDate(v, "date"); err != nil {
				return ROEData{}, err
			}
		}
	}
	pays, err := s.roePays(ctx, tx, e.ID)
	if err != nil {
		return ROEData{}, err
	}
	var ends []string // of regular pay periods
	frequency := e.PayFrequency
	for _, p := range pays {
		if p.runType == runRegular {
			ends, frequency = append(ends, p.end), p.frequency
		}
	}

	d := ROEData{LastDay: in.LastDay, PeriodType: in.PeriodType, FirstDay: e.HireDate, Occupation: clip(e.JobTitle, 40),
		Recall: "U", Periods: []ROEPeriod{}, Holidays: []ROEAmount{}, Other: []ROEAmount{}}
	if d.PeriodType == "" {
		d.PeriodType = guessPeriodType(frequency, ends)
	}
	rule, ok := roePeriodTypes[d.PeriodType]
	if !ok {
		return ROEData{}, fail("roe.bad_period_type", "unknown pay period type %q", d.PeriodType)
	}
	if d.LastDay == "" {
		if d.LastDay = e.TerminationDate; d.LastDay == "" && len(ends) > 0 {
			d.LastDay = ends[len(ends)-1]
		}
	}
	if d.LastDay == "" {
		return ROEData{}, fail("roe.last_day_required", "enter the last day the employee was paid for")
	}
	if d.LastDay < d.FirstDay {
		return ROEData{}, fail("roe.bad_last_day", "the last day is before the hire date")
	}
	// A record issued before covers the time up to it.
	var prior string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(last_day)::text, '') FROM payroll.roes
		WHERE company_id = $1 AND employee_id = $2 AND status = 'issued' AND last_day < $3::date`,
		string(tx.CompanyID()), e.ID, d.LastDay).Scan(&prior); err != nil {
		return ROEData{}, fmt.Errorf("payroll: prior roe: %w", err)
	}
	if prior >= d.FirstDay {
		d.FirstDay = iso(mustDate(prior).AddDate(0, 0, 1))
	}

	if d.PeriodEnd = in.PeriodEnd; d.PeriodEnd == "" {
		d.PeriodEnd = periodEndFor(d.PeriodType, ends, d.LastDay)
	}
	if d.PeriodEnd < d.LastDay {
		return ROEData{}, fail("roe.bad_period_end", "the final pay period ends before the last day paid")
	}

	// Pay periods, most recent first, back to the first day.
	for t := mustDate(d.PeriodEnd); len(d.Periods) < rule.periods && iso(t) >= d.FirstDay; {
		d.Periods = append(d.Periods, ROEPeriod{End: iso(t)})
		prev := step(d.PeriodType, t, -1)
		// Real pay periods win over the calendar.
		for _, e := range ends {
			if m := mustDate(e); m.Before(t) && m.After(prev.AddDate(0, 0, -5)) && m.Before(prev.AddDate(0, 0, 5)) {
				prev = m
				break
			}
		}
		t = prev
	}
	payout := decimal.Zero
	for _, p := range pays {
		on := p.end
		if p.runType != runRegular {
			on = p.pay
		}
		if on < d.FirstDay {
			continue
		}
		i := 0
		for i+1 < len(d.Periods) && on <= d.Periods[i+1].End {
			i++
		}
		if len(d.Periods) == rule.periods && i == len(d.Periods)-1 && on <= iso(step(d.PeriodType, mustDate(d.Periods[i].End), -1)) {
			continue // before the oldest period that counts
		}
		x := &d.Periods[i]
		x.Amount, x.Hours = x.Amount.Add(p.insurable), x.Hours.Add(p.hours)
		x.Known = x.Known || p.runType == runRegular
		if i == 0 {
			payout = payout.Add(p.payout)
		}
	}

	switch {
	case payout.IsPositive() && e.TerminationDate != "":
		d.VacationCode, d.VacationAmount = "2", payout
	case e.VacationMethod == vacationEachPay:
		d.VacationCode = "1"
	}
	return d, nil
}

// periodEndFor returns the end of the pay period that last is in: from the
// nearest known period end, or the calendar when there is none.
func periodEndFor(kind string, ends []string, last string) string {
	t := mustDate(last)
	if len(ends) > 0 {
		at := mustDate(ends[len(ends)-1])
		for at.Before(t) {
			at = step(kind, at, 1)
		}
		for {
			prev := step(kind, at, -1)
			for _, e := range ends { // the real one, if there is a pay for it
				if m := mustDate(e); m.Before(at) && m.After(prev) && !m.Before(t) {
					prev = m
				}
			}
			if prev.Before(t) {
				return iso(at)
			}
			at = prev
		}
	}
	switch {
	case kind == "S" && t.Day() <= 15:
		return iso(day(t.Year(), t.Month(), 15))
	case kind == "S" || kind == "M":
		return iso(day(t.Year(), t.Month()+1, 0))
	case kind == "W" || kind == "B":
		return iso(t.AddDate(0, 0, (6-int(t.Weekday()))%7)) // that Saturday
	}
	return last
}

var serialRE = regexp.MustCompile(`^[A-Z][0-9]{8}$`)

// normalizeROE checks the form of what was typed in. What is only missing is
// listed as an issue instead, so a draft can be saved half done.
func normalizeROE(d *ROEData) error {
	d.Amends, d.Occupation = compact(d.Amends), strings.TrimSpace(d.Occupation)
	d.Comments = strings.Join(strings.Fields(d.Comments), " ")
	rule, ok := roePeriodTypes[d.PeriodType]
	switch {
	case !ok:
		return fail("roe.bad_period_type", "unknown pay period type %q", d.PeriodType)
	case d.Amends != "" && !serialRE.MatchString(d.Amends):
		return fail("roe.bad_serial", "an ROE serial number is a letter and eight digits")
	case d.Reason != "" && !slices.Contains(ROEReasons, d.Reason):
		return fail("roe.bad_reason", "unknown reason code %q", d.Reason)
	case !slices.Contains([]string{"Y", "N", "U"}, d.Recall):
		return fail("roe.bad_recall", "the expected recall is Y, N or U")
	case len([]rune(d.Occupation)) > 40:
		return fail("roe.bad_occupation", "the occupation takes at most 40 letters")
	case len([]rune(d.Comments)) > 160:
		return fail("roe.bad_comments", "the comments take at most 160 letters")
	case len(d.Periods) > rule.periods:
		return fail("roe.too_many_periods", "this pay period type takes at most %d periods", rule.periods)
	case len(d.Holidays) > 10 || len(d.Other) > 3:
		return fail("roe.too_many_amounts", "at most ten holidays and three other amounts")
	case !slices.Contains([]string{"", "1", "2", "3", "4"}, d.VacationCode):
		return fail("roe.bad_vacation_code", "unknown vacation pay code %q", d.VacationCode)
	}
	if d.Recall != "Y" {
		d.RecallDate = ""
	}
	// Dates and amounts that a code does not take would be refused.
	switch d.VacationCode {
	case "", "1":
		d.VacationAmount, d.VacationStart, d.VacationEnd = decimal.Zero, "", ""
	case "2":
		d.VacationStart, d.VacationEnd = "", ""
	case "4":
		d.VacationEnd = ""
	}
	for _, v := range []string{d.FirstDay, d.LastDay, d.PeriodEnd} {
		if _, err := parseDate(v, "date"); err != nil {
			return err
		}
	}
	dates := []string{d.RecallDate, d.VacationStart, d.VacationEnd}
	amounts := []decimal.Decimal{d.VacationAmount}
	for i, p := range d.Periods {
		dates, amounts = append(dates, p.End), append(amounts, p.Amount)
		if p.Hours.IsNegative() || p.Hours.GreaterThan(decimal.NewFromInt(1000)) {
			return fail("roe.bad_hours", "the hours of a pay period must be between 0 and 1000")
		}
		if i > 0 && p.End >= d.Periods[i-1].End {
			return fail("roe.bad_periods", "pay periods go from the most recent to the oldest")
		}
	}
	for i := range d.Holidays {
		h := &d.Holidays[i]
		h.Code, h.End = "", ""
		dates, amounts = append(dates, h.Start), append(amounts, h.Amount)
	}
	for i := range d.Other {
		o := &d.Other[i]
		m, ok := roeMonies[o.Code]
		if !ok {
			return fail("roe.bad_money_code", "unknown code %q", o.Code)
		}
		if !m.start {
			o.Start = ""
		}
		if !m.end {
			o.End = ""
		}
		dates, amounts = append(dates, o.Start, o.End), append(amounts, o.Amount)
	}
	for _, v := range dates {
		if v != "" {
			if _, err := parseDate(v, "date"); err != nil {
				return err
			}
		}
	}
	for _, v := range amounts {
		if !validMoney(v) || v.GreaterThanOrEqual(decimal.NewFromInt(10_000_000)) {
			return fail("roe.bad_amount", "amounts must be non-negative with at most two decimals")
		}
	}
	return nil
}

// UpdateROE saves a record of employment. An issued one can only be set back
// to draft; a mistake in it is corrected with a new record that amends it.
func (s *Service) UpdateROE(ctx context.Context, tx platform.Tx, id string, in ROE) (ROE, error) {
	old, err := s.GetROE(ctx, tx, id)
	if err != nil {
		return ROE{}, err
	}
	in.SerialNo = compact(in.SerialNo)
	switch {
	case in.Status != roeDraft && in.Status != roeIssued:
		return ROE{}, fail("roe.bad_status", "the status is draft or issued")
	case in.Status == roeIssued && !serialRE.MatchString(in.SerialNo):
		return ROE{}, fail("roe.bad_serial", "an ROE serial number is a letter and eight digits")
	}
	if in.Status == roeDraft {
		in.SerialNo = ""
	}
	d := in.ROEData
	if old.Status == roeIssued || in.Status == roeIssued {
		d = old.ROEData
	} else if err := normalizeROE(&d); err != nil {
		return ROE{}, err
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return ROE{}, err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE payroll.roes SET status = $3, serial_no = $4, last_day = $5::date, data = $6, version = version + 1
		WHERE company_id = $1 AND id = $2 AND version = $7`,
		string(tx.CompanyID()), id, in.Status, in.SerialNo, d.LastDay, string(raw), in.Version)
	if err != nil {
		return ROE{}, fmt.Errorf("payroll: save roe: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ROE{}, fail("roe.version_conflict", "the record was changed by someone else; reload and try again")
	}
	return s.GetROE(ctx, tx, id)
}

// AmendROE starts a record that replaces an issued one.
func (s *Service) AmendROE(ctx context.Context, tx platform.Tx, id string) (ROE, error) {
	old, err := s.GetROE(ctx, tx, id)
	if err != nil {
		return ROE{}, err
	}
	if old.Status != roeIssued {
		return ROE{}, fail("roe.not_issued", "only an issued record of employment is amended")
	}
	old.Amends = old.SerialNo
	raw, err := json.Marshal(old.ROEData)
	if err != nil {
		return ROE{}, err
	}
	var next string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO payroll.roes (company_id, employee_id, last_day, data, created_by)
		VALUES ($1, $2, $3::date, $4, NULLIF($5,'')::uuid) RETURNING id::text`,
		string(tx.CompanyID()), old.EmployeeID, old.LastDay, string(raw), string(tx.UserID())).Scan(&next); err != nil {
		return ROE{}, fmt.Errorf("payroll: amend roe: %w", err)
	}
	return s.GetROE(ctx, tx, next)
}

// DeleteROE discards a draft.
func (s *Service) DeleteROE(ctx context.Context, tx platform.Tx, id string) error {
	x, err := s.GetROE(ctx, tx, id)
	if err != nil {
		return err
	}
	if x.Status != roeDraft {
		return fail("roe.already_issued", "an issued record of employment cannot be deleted")
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM payroll.roes WHERE company_id = $1 AND id = $2`,
		string(tx.CompanyID()), id)
	return err
}

// ROEFile writes the payroll extract to upload to ROE Web. It holds the SIN,
// so each download is audited.
func (s *Service) ROEFile(ctx context.Context, tx platform.Tx, id string) (Download, error) {
	x, err := s.GetROE(ctx, tx, id)
	if err != nil {
		return Download{}, err
	}
	if hasErrors(x.Issues) {
		return Download{}, fail("roe.has_errors", "fix the errors listed on the record of employment first")
	}
	e, err := s.GetEmployee(ctx, tx, x.EmployeeID)
	if err != nil {
		return Download{}, err
	}
	d, err := s.GetFilingDetails(ctx, tx)
	if err != nil {
		return Download{}, err
	}
	sin, err := s.sin(ctx, tx, e.ID)
	if err != nil {
		return Download{}, err
	}
	body, err := roeXML(x, e, d, sin)
	if err != nil {
		return Download{}, err
	}
	name := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(e.EmployeeNo, "")
	return Download{Name: "ROE_" + name + "_" + strings.ReplaceAll(x.LastDay, "-", "") + ".BLK",
			Type: "application/octet-stream", Body: body},
		s.audit.Record(ctx, tx, audit.Entry{Action: "payroll.roe.download", Entity: "payroll.roes", EntityID: id})
}
