package payroll

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"citus/core/platform"
)

// How often an employer sends source deductions to the CRA; the CRA tells
// each employer which one applies.
const (
	remitQuarterly  = "quarterly"
	remitRegular    = "regular"    // monthly
	remitThreshold1 = "threshold1" // twice a month
	remitThreshold2 = "threshold2" // up to four times a month
)

// RemitterTypes are the accepted FilingDetails.RemitterType values.
var RemitterTypes = []string{remitQuarterly, remitRegular, remitThreshold1, remitThreshold2}

// Remittance is a payment made to the CRA.
type Remittance struct {
	ID        string          `json:"id"`
	PeriodEnd string          `json:"period_end"`
	PaidOn    string          `json:"paid_on"`
	Amount    decimal.Decimal `json:"amount"`
	Reference string          `json:"reference"`
}

// RemittancePeriod is what one remitting period owes, from the finalized pay
// runs paid in it.
type RemittancePeriod struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Due   string `json:"due"`
	// Gross and Employees (paid on the last payday of the period) are asked for
	// on the remittance form.
	Gross     decimal.Decimal `json:"gross"`
	Employees int             `json:"employees"`
	CPP       decimal.Decimal `json:"cpp"` // CPP and CPP2, employee and employer
	EI        decimal.Decimal `json:"ei"`  // employee and employer
	Tax       decimal.Decimal `json:"tax"`
	Total     decimal.Decimal `json:"total"`
	Paid      decimal.Decimal `json:"paid"`
	Payments  []Remittance    `json:"payments"`
}

// Remittances is a calendar year of remitting periods.
type Remittances struct {
	Year         int                `json:"year"`
	RemitterType string             `json:"remitter_type"`
	Periods      []RemittancePeriod `json:"periods"`
	// Account and Balance are the remittances payable account as it stands in
	// the ledger now (positive = still owed).
	Account string          `json:"account"`
	Balance decimal.Decimal `json:"balance"`
}

func iso(t time.Time) string { return t.Format("2006-01-02") }

// easter returns Easter Sunday (Meeus/Jones/Butcher).
func easter(y int) time.Time {
	a, b, c := y%19, y/100, y%100
	d, e := b/4, b%4
	g := (8*b + 13) / 25
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	n := h + l - 7*m + 114
	return day(y, time.Month(n/31), n%31+1)
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// craHoliday reports whether the CRA lists the day as a public holiday
// (outside Quebec) for moving due dates.
func craHoliday(t time.Time) bool {
	y, m, d := t.Date()
	switch iso(t)[5:] {
	case "01-01", "07-01", "09-30", "11-11", "12-25", "12-26":
		return true
	}
	if t.Weekday() == time.Monday {
		switch {
		case m == time.May && d >= 18 && d <= 24, // Victoria Day
			m == time.August && d <= 7,             // Civic Holiday
			m == time.September && d <= 7,          // Labour Day
			m == time.October && d >= 8 && d <= 14: // Thanksgiving
			return true
		}
	}
	e := easter(y)
	return t.Equal(e.AddDate(0, 0, -2)) || t.Equal(e.AddDate(0, 0, 1))
}

func businessDay(t time.Time) bool {
	return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday && !craHoliday(t)
}

// nextBusinessDay returns t, or the first business day after it.
func nextBusinessDay(t time.Time) time.Time {
	for !businessDay(t) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// remittancePeriods lists the remitting periods of a year with their due
// dates. A pay belongs to the period its pay date is in.
func remittancePeriods(kind string, year int) []RemittancePeriod {
	var out []RemittancePeriod
	add := func(from, to, due time.Time) {
		out = append(out, RemittancePeriod{Start: iso(from), End: iso(to), Due: iso(nextBusinessDay(due)),
			Payments: []Remittance{}})
	}
	for m := time.January; m <= time.December; m++ {
		first, last := day(year, m, 1), day(year, m+1, 0)
		switch kind {
		case remitQuarterly:
			if m%3 == 0 {
				add(day(year, m-2, 1), last, day(year, m+1, 15))
			}
		case remitThreshold1:
			add(first, day(year, m, 15), day(year, m, 25))
			add(day(year, m, 16), last, day(year, m+1, 10))
		case remitThreshold2:
			for _, p := range [][2]time.Time{{first, day(year, m, 7)}, {day(year, m, 8), day(year, m, 14)},
				{day(year, m, 15), day(year, m, 21)}, {day(year, m, 22), last}} {
				// The third working day after the period ends.
				due := p[1]
				for range 3 {
					due = nextBusinessDay(due.AddDate(0, 0, 1))
				}
				add(p[0], p[1], due)
			}
		default:
			add(first, last, day(year, m+1, 15))
		}
	}
	return out
}

// ListRemittances returns what each remitting period of a year owes and what
// was recorded as paid.
func (s *Service) ListRemittances(ctx context.Context, tx platform.Tx, year int) (Remittances, error) {
	if err := checkYear(year); err != nil {
		return Remittances{}, err
	}
	st, err := s.GetSettings(ctx, tx)
	if err != nil {
		return Remittances{}, err
	}
	d, err := s.GetFilingDetails(ctx, tx)
	if err != nil {
		return Remittances{}, err
	}
	out := Remittances{Year: year, RemitterType: d.RemitterType, Account: st.RemittancePayableAccount,
		Periods: remittancePeriods(d.RemitterType, year)}
	period := func(date string) *RemittancePeriod {
		i := slices.IndexFunc(out.Periods, func(p RemittancePeriod) bool { return date <= p.End })
		return &out.Periods[i]
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT r.pay_date::text, COUNT(DISTINCT l.employee_id), SUM(l.gross),
		       SUM(l.cpp + l.cpp2 + l.employer_cpp + l.employer_cpp2), SUM(l.ei + l.employer_ei),
		       SUM(l.federal_tax + l.provincial_tax)
		FROM payroll.runs r JOIN payroll.run_lines l ON l.run_id = r.id
		WHERE r.company_id = $1 AND r.status = 'finalized' AND EXTRACT(YEAR FROM r.pay_date) = $2
		GROUP BY r.pay_date ORDER BY r.pay_date`, string(tx.CompanyID()), year)
	if err != nil {
		return Remittances{}, fmt.Errorf("payroll: read remittances owed: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var pay string
		var n int
		var gross, cpp, ei, tax decimal.Decimal
		if err := rows.Scan(&pay, &n, &gross, &cpp, &ei, &tax); err != nil {
			return Remittances{}, err
		}
		p := period(pay)
		p.Gross, p.CPP, p.EI, p.Tax = p.Gross.Add(gross), p.CPP.Add(cpp), p.EI.Add(ei), p.Tax.Add(tax)
		p.Total = p.CPP.Add(p.EI).Add(p.Tax)
		p.Employees = n // rows are in pay-date order: the last payday stays
	}
	if err := rows.Err(); err != nil {
		return Remittances{}, err
	}
	paid, err := s.payments(ctx, tx, year)
	if err != nil {
		return Remittances{}, err
	}
	for _, r := range paid {
		// The remitter type may have changed since, so go by date.
		p := period(r.PeriodEnd)
		p.Payments, p.Paid = append(p.Payments, r), p.Paid.Add(r.Amount)
	}

	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(l.base_credit - l.base_debit), 0)
		FROM gl.journal_lines l
		JOIN gl.journal_entries e ON e.id = l.entry_id
		JOIN gl.accounts a ON a.id = l.account_id
		WHERE a.company_id = $1 AND a.code = $2 AND e.status = 'posted'`,
		string(tx.CompanyID()), out.Account).Scan(&out.Balance); err != nil {
		return Remittances{}, fmt.Errorf("payroll: remittances payable balance: %w", err)
	}
	return out, nil
}

// payments returns the recorded payments for the remitting periods of a year.
func (s *Service) payments(ctx context.Context, tx platform.Tx, year int) ([]Remittance, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id::text, period_end::text, paid_on::text, amount, reference
		FROM payroll.remittances WHERE company_id = $1 AND EXTRACT(YEAR FROM period_end) = $2
		ORDER BY paid_on, created_at`, string(tx.CompanyID()), year)
	if err != nil {
		return nil, fmt.Errorf("payroll: read remittances paid: %w", err)
	}
	defer rows.Close()
	var out []Remittance
	for rows.Next() {
		var r Remittance
		if err := rows.Scan(&r.ID, &r.PeriodEnd, &r.PaidOn, &r.Amount, &r.Reference); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AddRemittance records a payment to the CRA. It posts nothing: the payment
// itself is entered in the bank module against remittances payable.
func (s *Service) AddRemittance(ctx context.Context, tx platform.Tx, in Remittance) (Remittances, error) {
	end, err := parseDate(in.PeriodEnd, "period end")
	if err != nil {
		return Remittances{}, err
	}
	if _, err := parseDate(in.PaidOn, "payment date"); err != nil {
		return Remittances{}, err
	}
	if err := checkYear(end.Year()); err != nil {
		return Remittances{}, err
	}
	in.Reference = strings.TrimSpace(in.Reference)
	if !in.Amount.IsPositive() || !validMoney(in.Amount) {
		return Remittances{}, fail("remittance.bad_amount", "the amount must be positive with at most two decimals")
	}
	if len(in.Reference) > 100 {
		return Remittances{}, fail("remittance.bad_reference", "the reference is too long")
	}
	// One at a time, so that a form sent twice is seen as the same payment. Two
	// real payments of one amount on one day differ in their reference.
	if err := serialize(ctx, tx); err != nil {
		return Remittances{}, fmt.Errorf("payroll: lock remittances: %w", err)
	}
	var twice bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM payroll.remittances
		WHERE company_id = $1 AND period_end = $2::date AND paid_on = $3::date AND amount = $4 AND reference = $5)`,
		string(tx.CompanyID()), in.PeriodEnd, in.PaidOn, in.Amount.String(), in.Reference).Scan(&twice); err != nil {
		return Remittances{}, fmt.Errorf("payroll: look for the same remittance: %w", err)
	}
	if twice {
		return Remittances{}, fail("remittance.duplicate", "this payment is already recorded")
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO payroll.remittances (company_id, period_end, paid_on, amount, reference, created_by)
		VALUES ($1, $2::date, $3::date, $4, $5, NULLIF($6,'')::uuid)`,
		string(tx.CompanyID()), in.PeriodEnd, in.PaidOn, in.Amount.String(), in.Reference,
		string(tx.UserID())); err != nil {
		return Remittances{}, fmt.Errorf("payroll: save remittance: %w", err)
	}
	return s.ListRemittances(ctx, tx, end.Year())
}

// DeleteRemittance removes a recorded payment and returns its year.
func (s *Service) DeleteRemittance(ctx context.Context, tx platform.Tx, id string) (Remittances, error) {
	var year int
	if isUUID(id) {
		rows, err := tx.QueryContext(ctx, `DELETE FROM payroll.remittances WHERE company_id = $1 AND id = $2
			RETURNING EXTRACT(YEAR FROM period_end)::int`, string(tx.CompanyID()), id)
		if err != nil {
			return Remittances{}, fmt.Errorf("payroll: delete remittance: %w", err)
		}
		for rows.Next() {
			if err := rows.Scan(&year); err != nil {
				rows.Close()
				return Remittances{}, err
			}
		}
		rows.Close()
	}
	if year == 0 {
		return Remittances{}, fail("remittance.not_found", "payment not found")
	}
	return s.ListRemittances(ctx, tx, year)
}

func checkYear(y int) error {
	if y < 2000 || y > 2100 {
		return fail("filing.bad_year", "invalid year")
	}
	return nil
}
