package payroll

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"citus/core/audit"
	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
	"citus/modules/payroll/calc"
)

// Numbers is the pay runs' number sequence.
var Numbers = bizdoc.Sequences{
	Table: "payroll.doc_sequences",
	Years: "payroll.doc_sequence_years",
	Types: map[string]bizdoc.SeqType{
		"run": {Prefix: "PR-", Docs: "payroll.runs", NumberCol: "run_no", Digits: 3, Yearly: true},
	},
	Order: []string{"run"},
}

// Run is one pay run with its lines and totals.
type Run struct {
	ID           string `json:"id"`
	Type         string `json:"run_type"` // regular | off_cycle
	PayFrequency int    `json:"pay_frequency"`
	PeriodStart  string `json:"period_start"`
	PeriodEnd    string `json:"period_end"`
	PayDate      string `json:"pay_date"`
	Memo         string `json:"memo"`
	Status       string `json:"status"` // draft | finalized | void
	// RunNo (PR-2026-001) is given when the run is first finalized, "" before.
	RunNo       string `json:"run_no"`
	GLEntryID   string `json:"gl_entry_id"`
	FinalizedAt string `json:"finalized_at"`
	Version     int64  `json:"version"`
	Totals      Totals `json:"totals"`
	Lines       []Line `json:"lines,omitempty"`
	// ChequeAccount is the bank account (GL code) the cheques are written on;
	// "" when their numbers are not registered.
	ChequeAccount string `json:"cheque_account"`
	// NextChequeNo continues the last cheque number used in another run.
	NextChequeNo string `json:"next_cheque_no,omitempty"`
}

// Line is one employee's pay in a run.
type Line struct {
	ID            string          `json:"id"`
	EmployeeID    string          `json:"employee_id"`
	EmployeeNo    string          `json:"employee_no"`
	EmployeeName  string          `json:"employee_name"`
	Province      string          `json:"province"`
	PayType       string          `json:"pay_type"`
	HourlyRate    decimal.Decimal `json:"hourly_rate"` // the employee's current rate
	Earnings      []Earning       `json:"earnings,omitempty"`
	Hours         decimal.Decimal `json:"hours"`
	Gross         decimal.Decimal `json:"gross"`       // every taxable earning
	Bonus         decimal.Decimal `json:"bonus"`       // part of gross taxed with the bonus method
	Tips          decimal.Decimal `json:"tips"`        // part of gross, paid out by this run
	TipsPaid      decimal.Decimal `json:"tips_paid"`   // part of gross, already paid in cash
	NonTaxable    decimal.Decimal `json:"non_taxable"` // on top of gross
	CPP           decimal.Decimal `json:"cpp"`
	CPP2          decimal.Decimal `json:"cpp2"`
	EI            decimal.Decimal `json:"ei"`
	FederalTax    decimal.Decimal `json:"federal_tax"`
	ProvincialTax decimal.Decimal `json:"provincial_tax"`
	Net           decimal.Decimal `json:"net"`
	EmployerCPP   decimal.Decimal `json:"employer_cpp"`
	EmployerCPP2  decimal.Decimal `json:"employer_cpp2"`
	EmployerEI    decimal.Decimal `json:"employer_ei"`
	Edition       string          `json:"edition"`
	// Deductions are the ones other than CPP, EI and income tax; their sum is
	// OtherDeductions.
	Deductions      []Deduction     `json:"deductions,omitempty"`
	OtherDeductions decimal.Decimal `json:"other_deductions"`
	Days            []DayHours      `json:"days,omitempty"`
	VacationMethod  string          `json:"vacation_method"`
	VacationAccrued decimal.Decimal `json:"vacation_accrued"`
	VacationUsed    decimal.Decimal `json:"vacation_used"`
	VacationBalance decimal.Decimal `json:"vacation_balance"` // owed after this pay
	TerminationDate string          `json:"termination_date"`
	PaymentMethod   string          `json:"payment_method"` // cheque | transfer | cash
	PaymentRef      string          `json:"payment_ref"`
	Previous        *PreviousPay    `json:"previous,omitempty"`

	withheld decimal.Decimal
}

// PreviousPay is the employee's last finalized pay of the same kind, shown
// next to this one so an unusual change stands out.
type PreviousPay struct {
	PayDate string          `json:"pay_date"`
	Hours   decimal.Decimal `json:"hours"`
	Gross   decimal.Decimal `json:"gross"`
	Net     decimal.Decimal `json:"net"`
}

// Totals sums a run's lines.
type Totals struct {
	Employees          int             `json:"employees"`
	Hours              decimal.Decimal `json:"hours"`
	Gross              decimal.Decimal `json:"gross"`
	Tips               decimal.Decimal `json:"tips"`
	TipsPaid           decimal.Decimal `json:"tips_paid"`
	NonTaxable         decimal.Decimal `json:"non_taxable"`
	EmployeeDeductions decimal.Decimal `json:"employee_deductions"` // CPP + CPP2 + EI + income tax
	Net                decimal.Decimal `json:"net"`
	OtherDeductions    decimal.Decimal `json:"other_deductions"`
	Withheld           decimal.Decimal `json:"withheld"` // part of OtherDeductions owed to others: all but advances
	VacationAccrued    decimal.Decimal `json:"vacation_accrued"`
	VacationUsed       decimal.Decimal `json:"vacation_used"`
	EmployerCost       decimal.Decimal `json:"employer_cost"` // employer CPP + CPP2 + EI
	Remittance         decimal.Decimal `json:"remittance"`    // owed to CRA: deductions + employer cost
}

func (l Line) deductions() decimal.Decimal {
	return l.CPP.Add(l.CPP2).Add(l.EI).Add(l.FederalTax).Add(l.ProvincialTax)
}

func (l Line) employerCost() decimal.Decimal {
	return l.EmployerCPP.Add(l.EmployerCPP2).Add(l.EmployerEI)
}

func totals(lines []Line) Totals {
	t := Totals{Employees: len(lines)}
	for _, l := range lines {
		t.Hours = t.Hours.Add(l.Hours)
		t.Gross = t.Gross.Add(l.Gross)
		t.Tips = t.Tips.Add(l.Tips)
		t.TipsPaid = t.TipsPaid.Add(l.TipsPaid)
		t.NonTaxable = t.NonTaxable.Add(l.NonTaxable)
		t.EmployeeDeductions = t.EmployeeDeductions.Add(l.deductions())
		t.OtherDeductions = t.OtherDeductions.Add(l.OtherDeductions)
		t.Withheld = t.Withheld.Add(l.withheld)
		t.VacationAccrued = t.VacationAccrued.Add(l.VacationAccrued)
		t.VacationUsed = t.VacationUsed.Add(l.VacationUsed)
		t.Net = t.Net.Add(l.Net)
		t.EmployerCost = t.EmployerCost.Add(l.employerCost())
	}
	t.Remittance = t.EmployeeDeductions.Add(t.EmployerCost)
	return t
}

// RunInput is what creating a run needs.
type RunInput struct {
	// Type is regular (the default) or off_cycle: a payment outside the normal
	// pay, such as a bonus, that starts empty and is taxed as a bonus.
	Type         string `json:"run_type"`
	PayFrequency int    `json:"pay_frequency"`
	PeriodStart  string `json:"period_start"`
	PeriodEnd    string `json:"period_end"`
	PayDate      string `json:"pay_date"`
	Memo         string `json:"memo"`
	// AllowOverlap creates the run although another regular one covers part of
	// the same period: the user was told and wants it (pay in two batches).
	AllowOverlap bool `json:"allow_overlap"`
}

const runCols = `id::text, run_type, pay_frequency, period_start::text, period_end::text, pay_date::text,
	memo, status, COALESCE(gl_entry_id::text, ''), COALESCE(finalized_at::text, ''), version,
	cheque_account, run_no`

func scanRun(r scanner) (Run, error) {
	var x Run
	err := r.Scan(&x.ID, &x.Type, &x.PayFrequency, &x.PeriodStart, &x.PeriodEnd, &x.PayDate,
		&x.Memo, &x.Status, &x.GLEntryID, &x.FinalizedAt, &x.Version, &x.ChequeAccount, &x.RunNo)
	return x, err
}

// ListRuns returns every run, newest pay date first, with totals.
func (s *Service) ListRuns(ctx context.Context, tx platform.Tx) ([]Run, error) {
	rows, err := tx.QueryContext(ctx, `SELECT `+runCols+` FROM payroll.runs
		WHERE company_id = $1 ORDER BY pay_date DESC, created_at DESC`, string(tx.CompanyID()))
	if err != nil {
		return nil, fmt.Errorf("payroll: list runs: %w", err)
	}
	out := []Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		lines, err := s.lines(ctx, tx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Totals = totals(lines)
	}
	return out, nil
}

// GetRun returns one run with its lines.
func (s *Service) GetRun(ctx context.Context, tx platform.Tx, id string) (Run, error) {
	r, err := s.loadRun(ctx, tx, id, false)
	if err != nil {
		return Run{}, err
	}
	if r.Lines, err = s.lines(ctx, tx, id); err != nil {
		return Run{}, err
	}
	r.Totals = totals(r.Lines)
	es, err := s.earnings(ctx, tx, id)
	if err != nil {
		return Run{}, err
	}
	ds, err := s.deductions(ctx, tx, id)
	if err != nil {
		return Run{}, err
	}
	days, err := s.dayHours(ctx, tx, id)
	if err != nil {
		return Run{}, err
	}
	prev, err := s.previousPays(ctx, tx, r)
	if err != nil {
		return Run{}, err
	}
	for i := range r.Lines {
		r.Lines[i].Earnings = es[r.Lines[i].ID]
		r.Lines[i].Deductions = ds[r.Lines[i].ID]
		r.Lines[i].Days = days[r.Lines[i].ID]
		if p, ok := prev[r.Lines[i].EmployeeID]; ok {
			r.Lines[i].Previous = &p
		}
	}
	if r.NextChequeNo, err = s.nextChequeNo(ctx, tx, id); err != nil {
		return Run{}, err
	}
	return r, nil
}

// previousPays returns each employee's last finalized pay before run r, of
// the same run type.
func (s *Service) previousPays(ctx context.Context, tx platform.Tx, r Run) (map[string]PreviousPay, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT ON (l.employee_id) l.employee_id::text, o.pay_date::text, l.hours, l.gross, l.net
		FROM payroll.run_lines l
		JOIN payroll.runs o ON o.id = l.run_id
		JOIN payroll.runs me ON me.id = $2
		WHERE l.company_id = $1 AND o.id <> me.id AND o.status = 'finalized'
		  AND o.run_type = me.run_type AND o.pay_frequency = me.pay_frequency
		  AND (o.pay_date < me.pay_date OR (o.pay_date = me.pay_date
		       AND o.finalized_at < COALESCE(me.finalized_at, 'infinity')))
		ORDER BY l.employee_id, o.pay_date DESC, o.finalized_at DESC`, string(tx.CompanyID()), r.ID)
	if err != nil {
		return nil, fmt.Errorf("payroll: previous pay: %w", err)
	}
	defer rows.Close()
	out := map[string]PreviousPay{}
	for rows.Next() {
		var id string
		var p PreviousPay
		if err := rows.Scan(&id, &p.PayDate, &p.Hours, &p.Gross, &p.Net); err != nil {
			return nil, err
		}
		out[id] = p
	}
	return out, rows.Err()
}

func (s *Service) loadRun(ctx context.Context, tx platform.Tx, id string, lock bool) (Run, error) {
	if !isUUID(id) {
		return Run{}, fail("run.not_found", "pay run not found")
	}
	q := `SELECT ` + runCols + ` FROM payroll.runs WHERE company_id = $1 AND id = $2`
	if lock {
		q += ` FOR UPDATE`
	}
	r, err := scanRun(tx.QueryRowContext(ctx, q, string(tx.CompanyID()), id))
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, fail("run.not_found", "pay run not found")
	}
	if err != nil {
		return Run{}, fmt.Errorf("payroll: read run: %w", err)
	}
	return r, nil
}

func (s *Service) lines(ctx context.Context, tx platform.Tx, runID string) ([]Line, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT l.id::text, l.employee_id::text, e.employee_no, e.first_name || ' ' || e.last_name,
		       l.province, e.pay_type, e.hourly_rate, l.hours, l.gross, l.bonus, l.tips,
		       l.tips_paid, l.non_taxable, l.payment_method, l.payment_ref, l.cpp, l.cpp2, l.ei, l.federal_tax,
		       l.provincial_tax, l.net, l.employer_cpp, l.employer_cpp2, l.employer_ei, l.edition,
		       l.other_deductions, e.vacation_method, l.vacation_accrued, l.vacation_used, l.vacation_balance,
		       COALESCE(e.termination_date::text, ''),
		       COALESCE((SELECT SUM(d.amount) FROM payroll.run_deductions d
		         WHERE d.line_id = l.id AND d.type <> 'advance'), 0)
		FROM payroll.run_lines l JOIN payroll.employees e ON e.id = l.employee_id
		WHERE l.company_id = $1 AND l.run_id = $2
		ORDER BY e.last_name, e.first_name, e.employee_no`, string(tx.CompanyID()), runID)
	if err != nil {
		return nil, fmt.Errorf("payroll: read lines: %w", err)
	}
	defer rows.Close()
	out := []Line{}
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.ID, &l.EmployeeID, &l.EmployeeNo, &l.EmployeeName, &l.Province,
			&l.PayType, &l.HourlyRate, &l.Hours, &l.Gross, &l.Bonus, &l.Tips,
			&l.TipsPaid, &l.NonTaxable, &l.PaymentMethod, &l.PaymentRef, &l.CPP, &l.CPP2, &l.EI, &l.FederalTax,
			&l.ProvincialTax, &l.Net, &l.EmployerCPP, &l.EmployerCPP2, &l.EmployerEI,
			&l.Edition, &l.OtherDeductions, &l.VacationMethod, &l.VacationAccrued, &l.VacationUsed,
			&l.VacationBalance, &l.TerminationDate, &l.withheld); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func parseDate(s, label string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, fail("run.bad_date", "%s must be YYYY-MM-DD", label)
	}
	return t, nil
}

// CreateRun starts a draft pay run. A regular run has every employee on the
// given frequency who is employed during the period, with their default pay;
// an off-cycle run starts empty.
func (s *Service) CreateRun(ctx context.Context, tx platform.Tx, in RunInput) (Run, error) {
	if in.Type == "" {
		in.Type = runRegular
	}
	if in.Type != runRegular && in.Type != runOffCycle {
		return Run{}, fail("run.bad_type", "run type must be regular or off_cycle")
	}
	if !slices.Contains(Frequencies, in.PayFrequency) {
		return Run{}, fail("run.bad_frequency", "pay frequency must be 52, 26, 24 or 12 periods a year")
	}
	start, err := parseDate(in.PeriodStart, "period start")
	if err != nil {
		return Run{}, err
	}
	end, err := parseDate(in.PeriodEnd, "period end")
	if err != nil {
		return Run{}, err
	}
	pay, err := parseDate(in.PayDate, "pay date")
	if err != nil {
		return Run{}, err
	}
	if end.Before(start) {
		return Run{}, fail("run.bad_period", "the period ends before it starts")
	}
	if _, err := calc.BookFor(pay); err != nil {
		return Run{}, fail("run.no_rates", "no CRA payroll tables for a pay date of %s", in.PayDate)
	}
	if err := s.ensureSetup(ctx, tx); err != nil {
		return Run{}, err
	}

	// Two people creating the same period take turns: the second sees the first's.
	if err := serialize(ctx, tx); err != nil {
		return Run{}, err
	}
	if in.Type == runRegular && !in.AllowOverlap {
		if err := periodTaken(ctx, tx, in); err != nil {
			return Run{}, err
		}
	}

	var id string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO payroll.runs (company_id, pay_frequency, period_start, period_end, pay_date, memo, created_by, run_type, cheque_account)
		VALUES ($1, $2, $3::date, $4::date, $5::date, $6, NULLIF($7,'')::uuid, $8,
		        COALESCE((SELECT cheque_account FROM payroll.runs WHERE company_id = $1
		                  ORDER BY created_at DESC LIMIT 1), ''))
		RETURNING id::text`,
		string(tx.CompanyID()), in.PayFrequency, in.PeriodStart, in.PeriodEnd, in.PayDate,
		in.Memo, string(tx.UserID()), in.Type).Scan(&id); err != nil {
		return Run{}, fmt.Errorf("payroll: create run: %w", err)
	}
	if in.Type == runRegular {
		all, err := s.ListEmployees(ctx, tx)
		if err != nil {
			return Run{}, err
		}
		for _, e := range all {
			if e.PayFrequency != in.PayFrequency || e.HireDate > in.PeriodEnd ||
				(e.TerminationDate != "" && e.TerminationDate < in.PeriodStart) {
				continue
			}
			if err := s.addLine(ctx, tx, id, e, true); err != nil {
				return Run{}, err
			}
		}
	}
	if err := s.calculate(ctx, tx, id); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, id)
}

// periodTaken refuses a regular run whose period another one of the same
// frequency already covers, even partly: finalizing both would pay and post
// the same work twice.
func periodTaken(ctx context.Context, tx platform.Tx, in RunInput) error {
	var id, no, start, end, pay string
	err := tx.QueryRowContext(ctx, `
		SELECT id::text, run_no, period_start::text, period_end::text, pay_date::text FROM payroll.runs
		WHERE company_id = $1 AND run_type = 'regular' AND status <> 'void' AND pay_frequency = $2
		  AND period_start <= $4::date AND period_end >= $3::date
		ORDER BY pay_date DESC, created_at DESC LIMIT 1`,
		string(tx.CompanyID()), in.PayFrequency, in.PeriodStart, in.PeriodEnd).Scan(&id, &no, &start, &end, &pay)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("payroll: runs of the period: %w", err)
	}
	what := "a draft pay run"
	if no != "" {
		what = "pay run " + no
	}
	return &Error{Code: "payroll.run.period_exists", Ref: id,
		Message: fmt.Sprintf("%s already covers %s – %s, paid %s", what, start, end, pay)}
}

// paidTwice refuses a regular run with somebody who already has a finalized
// regular pay for days of the same period.
func paidTwice(ctx context.Context, tx platform.Tx, r Run) error {
	if r.Type != runRegular {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT e.first_name || ' ' || e.last_name || ' (' || o.run_no || ')'
		FROM payroll.run_lines l
		JOIN payroll.employees e ON e.id = l.employee_id
		JOIN payroll.run_lines ol ON ol.employee_id = l.employee_id AND ol.run_id <> l.run_id AND ol.gross > 0
		JOIN payroll.runs o ON o.id = ol.run_id AND o.status = 'finalized' AND o.run_type = 'regular'
		WHERE l.company_id = $1 AND l.run_id = $2 AND l.gross > 0
		  AND o.period_start <= $4::date AND o.period_end >= $3::date
		ORDER BY 1`, string(tx.CompanyID()), r.ID, r.PeriodStart, r.PeriodEnd)
	if err != nil {
		return fmt.Errorf("payroll: pays of the period: %w", err)
	}
	defer rows.Close()
	var who []string
	for rows.Next() {
		var x string
		if err := rows.Scan(&x); err != nil {
			return err
		}
		who = append(who, x)
	}
	if err := rows.Err(); err != nil || len(who) == 0 {
		return err
	}
	return fail("run.paid_twice", "already paid for days of this period: %s", strings.Join(who, ", "))
}

const (
	runRegular  = "regular"
	runOffCycle = "off_cycle"
)

// addLine puts an employee in a run, with their usual pay and recurring
// deductions or with nothing yet.
func (s *Service) addLine(ctx context.Context, tx platform.Tx, runID string, e Employee, usual bool) error {
	var id string
	err := tx.QueryRowContext(ctx, `
		INSERT INTO payroll.run_lines (company_id, run_id, employee_id, province, payment_method)
		VALUES ($1, $2, $3, $4, $5) RETURNING id::text`,
		string(tx.CompanyID()), runID, e.ID, e.Province, e.PaymentMethod).Scan(&id)
	if isUnique(err) {
		return fail("run.duplicate_employee", "the employee is already in this pay run")
	}
	if err != nil {
		return fmt.Errorf("payroll: add line: %w", err)
	}
	if !usual {
		return nil
	}
	if err := s.replaceEarnings(ctx, tx, id, defaultEarnings(e)); err != nil {
		return err
	}
	rec, err := s.recurring(ctx, tx, e.ID, runID)
	if err != nil {
		return err
	}
	return s.replaceDeductions(ctx, tx, id, autoDeductions(rec))
}

func (s *Service) draft(ctx context.Context, tx platform.Tx, id string) (Run, error) {
	r, err := s.loadRun(ctx, tx, id, true)
	if err != nil {
		return Run{}, err
	}
	if r.Status == "void" {
		return Run{}, fail("run.void", "the pay run is void")
	}
	if r.Status != "draft" {
		return Run{}, fail("run.not_draft", "the pay run is finalized; reopen it to make changes")
	}
	return r, nil
}

// CheckVersion refuses to go on from an older version of a run than the
// stored one: somebody else changed it. 0 does not check. The run stays locked
// for the rest of the transaction.
func (s *Service) CheckVersion(ctx context.Context, tx platform.Tx, runID string, version int64) error {
	if version == 0 {
		return nil
	}
	r, err := s.loadRun(ctx, tx, runID, true)
	if err != nil {
		return err
	}
	if r.Version != version {
		return fail("run.version_conflict", "the pay run was changed by someone else; reload it")
	}
	return nil
}

// edited moves a run's version on, so that whoever still has the former one
// open is told.
func edited(ctx context.Context, tx platform.Tx, runID string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE payroll.runs SET version = version + 1
		WHERE company_id = $1 AND id = $2`, string(tx.CompanyID()), runID); err != nil {
		return fmt.Errorf("payroll: run version: %w", err)
	}
	return nil
}

// edit is draft for a call that changes the run.
func (s *Service) edit(ctx context.Context, tx platform.Tx, id string) (Run, error) {
	r, err := s.draft(ctx, tx, id)
	if err != nil {
		return Run{}, err
	}
	return r, edited(ctx, tx, id)
}

// AddEmployee adds an employee to a draft run: at their default pay in a
// regular run, with nothing yet in an off-cycle one.
func (s *Service) AddEmployee(ctx context.Context, tx platform.Tx, runID, employeeID string) (Run, error) {
	r, err := s.edit(ctx, tx, runID)
	if err != nil {
		return Run{}, err
	}
	e, err := s.GetEmployee(ctx, tx, employeeID)
	if err != nil {
		return Run{}, err
	}
	if e.PayFrequency != r.PayFrequency {
		return Run{}, fail("run.frequency_mismatch", "%s is paid %d times a year, this run %d",
			e.FirstName+" "+e.LastName, e.PayFrequency, r.PayFrequency)
	}
	if err := s.addLine(ctx, tx, runID, e, r.Type == runRegular); err != nil {
		return Run{}, err
	}
	if err := s.calculate(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, runID)
}

// RemoveLine takes an employee out of a draft run.
func (s *Service) RemoveLine(ctx context.Context, tx platform.Tx, runID, lineID string) (Run, error) {
	if _, err := s.edit(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	if !isUUID(lineID) {
		return Run{}, fail("line.not_found", "pay line not found")
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM payroll.run_lines
		WHERE company_id = $1 AND run_id = $2 AND id = $3`, string(tx.CompanyID()), runID, lineID)
	if err != nil {
		return Run{}, fmt.Errorf("payroll: remove line: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Run{}, fail("line.not_found", "pay line not found")
	}
	return s.GetRun(ctx, tx, runID)
}

// Recalculate recomputes every line of a draft run (e.g. after an employee's
// TD1 claim or an earlier run changed).
func (s *Service) Recalculate(ctx context.Context, tx platform.Tx, runID string) (Run, error) {
	if _, err := s.edit(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	if err := s.calculate(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, runID)
}

// DeleteRun discards a draft run. One that was finalized before has a number
// (and ledger entries that name it), so it stays on file as void.
func (s *Service) DeleteRun(ctx context.Context, tx platform.Tx, runID string) error {
	r, err := s.draft(ctx, tx, runID)
	if err != nil {
		return err
	}
	if r.RunNo != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE payroll.runs SET status = 'void', version = version + 1
			WHERE company_id = $1 AND id = $2`, string(tx.CompanyID()), runID); err != nil {
			return fmt.Errorf("payroll: void run: %w", err)
		}
		return s.audit.Record(ctx, tx, audit.Entry{Action: "payroll.run.void", Entity: "payroll.runs", EntityID: runID,
			After: map[string]any{"run_no": r.RunNo}})
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM payroll.runs WHERE company_id = $1 AND id = $2`,
		string(tx.CompanyID()), runID)
	return err
}

// ytd is what an employee has been paid in the pay date's calendar year
// before this run: finalized runs plus any opening amounts.
type ytd struct {
	pensionable, cpp, cpp2, ei, bonus, bonusF5, bonusPretax decimal.Decimal
}

func (s *Service) yearToDate(ctx context.Context, tx platform.Tx, employeeID, runID string, year int) (ytd, error) {
	var y ytd
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(pensionable), 0), COALESCE(SUM(cpp), 0),
		       COALESCE(SUM(cpp2), 0), COALESCE(SUM(ei), 0),
		       COALESCE(SUM(bonus), 0), COALESCE(SUM(bonus_f5), 0),
		       COALESCE(SUM(bonus_pretax), 0)
		FROM (
		  SELECT l.pensionable, l.cpp, l.cpp2, l.ei, l.bonus, l.bonus_f5, l.bonus_pretax
		  FROM payroll.run_lines l JOIN payroll.runs r ON r.id = l.run_id
		  WHERE l.company_id = $1 AND l.employee_id = $2 AND r.id <> $3
		    AND r.status = 'finalized' AND EXTRACT(YEAR FROM r.pay_date) = $4
		  UNION ALL
		  SELECT pensionable, cpp, cpp2, ei, 0, 0, 0 FROM payroll.ytd_openings
		  WHERE company_id = $1 AND employee_id = $2 AND tax_year = $4
		) t`, string(tx.CompanyID()), employeeID, runID, year).
		Scan(&y.pensionable, &y.cpp, &y.cpp2, &y.ei, &y.bonus, &y.bonusF5, &y.bonusPretax)
	if err != nil {
		return ytd{}, fmt.Errorf("payroll: year to date: %w", err)
	}
	return y, nil
}

// usualPay is an employee's regular taxable pay and the pre-tax deductions
// from it, used to tax a bonus that is paid on its own: the last finalized
// one, else the default pay.
func (s *Service) usualPay(ctx context.Context, tx platform.Tx, e Employee, r Run) (gross, pretax decimal.Decimal, err error) {
	err = tx.QueryRowContext(ctx, `
		SELECT l.gross - l.bonus, l.pretax FROM payroll.run_lines l JOIN payroll.runs o ON o.id = l.run_id
		WHERE l.company_id = $1 AND l.employee_id = $2 AND o.id <> $3 AND o.status = 'finalized'
		  AND o.pay_frequency = $4 AND o.pay_date <= $5::date AND l.gross > l.bonus
		ORDER BY o.pay_date DESC, o.finalized_at DESC LIMIT 1`,
		string(tx.CompanyID()), e.ID, r.ID, r.PayFrequency, r.PayDate).Scan(&gross, &pretax)
	if errors.Is(err, sql.ErrNoRows) {
		return sumEarnings(defaultEarnings(e), false).gross, decimal.Zero, nil
	}
	if err != nil {
		return gross, pretax, fmt.Errorf("payroll: usual pay: %w", err)
	}
	return gross, pretax, nil
}

// calculate recomputes every line of a run from the employees' current
// details and year-to-date amounts.
func (s *Service) calculate(ctx context.Context, tx platform.Tx, runID string) error {
	r, err := s.loadRun(ctx, tx, runID, false)
	if err != nil {
		return err
	}
	lines, err := s.lines(ctx, tx, runID)
	if err != nil {
		return err
	}
	es, err := s.earnings(ctx, tx, runID)
	if err != nil {
		return err
	}
	ds, err := s.deductions(ctx, tx, runID)
	if err != nil {
		return err
	}
	days, err := s.dayHours(ctx, tx, runID)
	if err != nil {
		return err
	}
	for _, l := range lines {
		if err := s.calculateLine(ctx, tx, r, l.ID, l.EmployeeID, es[l.ID], ds[l.ID], days[l.ID]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) calculateLine(ctx context.Context, tx platform.Tx, r Run, lineID, employeeID string,
	es []Earning, ds []Deduction, days []DayHours) error {
	pay := mustDate(r.PayDate)
	e, err := s.GetEmployee(ctx, tx, employeeID)
	if err != nil {
		return err
	}

	// Earnings that follow from others.
	if es, err = s.withDays(ctx, tx, r, e, es, days); err != nil {
		return err
	}
	es = withVacationPay(es, e, r)
	if err := s.replaceEarnings(ctx, tx, lineID, es); err != nil {
		return err
	}
	x := sumEarnings(es, r.Type == runOffCycle)
	vac, err := s.vacationOwed(ctx, tx, e, r, es)
	if err != nil {
		return err
	}
	rec, err := s.recurring(ctx, tx, e.ID, r.ID)
	if err != nil {
		return err
	}
	ds = refreshAuto(ds, rec, x)

	y, err := s.yearToDate(ctx, tx, e.ID, r.ID, pay.Year())
	if err != nil {
		return err
	}
	in := calc.Input{
		PayDate: pay, Province: e.Province, Periods: r.PayFrequency,
		Gross: x.gross.Sub(x.bonus), Bonus: x.bonus,
		PriorBonus: y.bonus, PriorBonusF5: y.bonusF5, PriorBonusDeductions: y.bonusPretax,
		YTDCPP: y.cpp, YTDCPP2: y.cpp2, YTDPensionable: y.pensionable, YTDEI: y.ei,
		FederalClaim: e.FederalClaim, ProvincialClaim: e.ProvincialClaim,
		OntarioDependants: e.OntarioDependants, CPPExempt: e.CPPExempt, EIExempt: e.EIExempt,
	}
	var usualPretax decimal.Decimal
	if in.Gross.IsZero() && in.Bonus.IsPositive() {
		if in.UsualGross, usualPretax, err = s.usualPay(ctx, tx, e, r); err != nil {
			return err
		}
	}
	if e.BirthDate != "" {
		applies, months := calc.CPPMonths(mustDate(e.BirthDate), pay)
		in.CPPExempt = in.CPPExempt || !applies
		in.CPPMonths = months
	}

	// Automatic deductions give way when the pay is too small for them. Cutting
	// a pre-tax one raises the tax, so go around until everything fits; the
	// raise is always less than the cut, so it settles.
	var res calc.Result
	var statutory, pretax decimal.Decimal
	for range 60 {
		var plans, dues decimal.Decimal
		plans, dues, in.BonusDeductions = splitPreTax(ds, x)
		pretax = plans.Add(dues)
		in.RPP, in.UnionDues = plans, dues
		if in.UsualGross.IsPositive() {
			in.RPP = usualPretax
		}
		if res, err = calc.Calculate(in); err != nil {
			return fail("run.calc_failed", "%s %s: %v", e.FirstName, e.LastName, err)
		}
		statutory = res.CPP.Add(res.CPP2).Add(res.EI).Add(res.FederalTax).Add(res.ProvincialTax)
		if !cutAuto(ds, sumDeductions(ds).Add(statutory).Add(x.tipsPaid).Sub(x.gross)) {
			break
		}
	}
	other := sumDeductions(ds)
	net := x.gross.Sub(x.tipsPaid).Add(x.nonTaxable).Sub(statutory).Sub(other)
	if net.IsNegative() {
		return fail("run.negative_net", "%s %s: deductions exceed the pay left to pay out", e.FirstName, e.LastName)
	}
	if err := s.replaceDeductions(ctx, tx, lineID, ds); err != nil {
		return err
	}

	pensionable, insurable := x.gross, x.gross
	if in.CPPExempt {
		pensionable = decimal.Zero
	}
	if in.EIExempt {
		insurable = decimal.Zero
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE payroll.run_lines SET cpp = $3, cpp2 = $4, ei = $5, federal_tax = $6,
		  provincial_tax = $7, net = $8, employer_cpp = $9, employer_cpp2 = $10,
		  employer_ei = $11, edition = $12, province = $13, hours = $14, gross = $15,
		  bonus = $16, bonus_f5 = $17, pensionable = $18, insurable = $19, tips = $20,
		  tips_paid = $21, non_taxable = $22, other_deductions = $23, pretax = $24,
		  bonus_pretax = $25, vacation_accrued = $26, vacation_used = $27, vacation_balance = $28
		WHERE company_id = $1 AND id = $2`,
		string(tx.CompanyID()), lineID, res.CPP.String(), res.CPP2.String(), res.EI.String(),
		res.FederalTax.String(), res.ProvincialTax.String(), net.String(),
		res.EmployerCPP.String(), res.EmployerCPP2.String(), res.EmployerEI.String(),
		res.Edition, e.Province, x.hours.String(), x.gross.String(), x.bonus.String(),
		res.BonusF5.String(), pensionable.String(), insurable.String(), x.tips.String(),
		x.tipsPaid.String(), x.nonTaxable.String(), other.String(), pretax.String(),
		in.BonusDeductions.String(), vac.accrued.String(), vac.used.String(), vac.balance.String()); err != nil {
		return fmt.Errorf("payroll: save line: %w", err)
	}
	return nil
}

// serialize takes the company's payroll lock for the rest of the transaction,
// so finalize / reopen never interleave (year-to-date depends on their order).
func serialize(ctx context.Context, tx platform.Tx) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('payroll:' || $1::text))`,
		string(tx.CompanyID()))
	return err
}

// FinalizeOptions is what the user has seen and accepted.
type FinalizeOptions struct {
	// Version is the one of the run the user reviewed; 0 does not check.
	Version int64
	// AllowOverlap finalizes although somebody in the run already has a regular
	// pay for days of the same period.
	AllowOverlap bool
}

// sameFigures: the line pays, withholds and posts the same amounts.
func sameFigures(a, b Line) bool {
	x, y := a.figures(), b.figures()
	return a.EmployeeID == b.EmployeeID && slices.EqualFunc(x, y, decimal.Decimal.Equal)
}

func (l Line) figures() []decimal.Decimal {
	return []decimal.Decimal{l.Hours, l.Gross, l.Bonus, l.Tips, l.TipsPaid, l.NonTaxable,
		l.CPP, l.CPP2, l.EI, l.FederalTax, l.ProvincialTax, l.Net,
		l.EmployerCPP, l.EmployerCPP2, l.EmployerEI, l.OtherDeductions, l.withheld,
		l.VacationAccrued, l.VacationUsed, l.VacationBalance}
}

// FinalizeRun recalculates a draft run and posts it to the GL:
//
//	Dr wages expense              gross less tips and vacation pay already accrued
//	Dr vacation pay payable       vacation pay paid out of the balance
//	Dr tips payable               tips paid out here
//	Dr reimbursements             non-taxable repayments
//	Dr employer contributions     employer CPP + CPP2 + EI
//	Dr vacation pay expense       vacation pay accrued by this pay
//	   Cr vacation pay payable    the same
//	   Cr remittances payable     CPP, EI and income tax + employer contributions
//	   Cr employee advances       advances repaid
//	   Cr deductions payable      each other kind of deduction
//	   Cr net pay payable         net pay
//
// Tips already handed over in cash only bring deductions: their payout cleared
// tips payable when it was made.
//
// Runs are finalized in pay-date order, so each one's year-to-date amounts
// (CPP / EI maximums) include every earlier pay.
//
// With a version, what is posted is exactly what the user reviewed: a run
// somebody changed since, or whose figures come out differently now (an
// employee's TD1, an earlier run), is refused with run.changed. Recalculate
// brings the new figures.
func (s *Service) FinalizeRun(ctx context.Context, tx platform.Tx, runID string, opt FinalizeOptions) (Run, error) {
	if err := serialize(ctx, tx); err != nil {
		return Run{}, err
	}
	r, err := s.draft(ctx, tx, runID)
	if err != nil {
		return Run{}, err
	}
	var later bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM payroll.runs
		WHERE company_id = $1 AND status = 'finalized' AND pay_date > $2::date)`,
		string(tx.CompanyID()), r.PayDate).Scan(&later); err != nil {
		return Run{}, err
	}
	if later {
		return Run{}, fail("run.out_of_order", "a pay run with a later pay date is already finalized; reopen it first")
	}
	seen, err := s.lines(ctx, tx, runID)
	if err != nil {
		return Run{}, err
	}
	if err := s.calculate(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	lines, err := s.lines(ctx, tx, runID)
	if err != nil {
		return Run{}, err
	}
	if opt.Version != 0 && (opt.Version != r.Version || !slices.EqualFunc(seen, lines, sameFigures)) {
		return Run{}, fail("run.changed", "the pay run has changed since it was reviewed")
	}
	if !opt.AllowOverlap {
		if err := paidTwice(ctx, tx, r); err != nil {
			return Run{}, err
		}
	}
	t := totals(lines)
	if len(lines) == 0 || !t.Gross.Add(t.NonTaxable).IsPositive() {
		return Run{}, fail("run.empty", "the pay run has no pay to finalize")
	}

	st, err := s.GetSettings(ctx, tx)
	if err != nil {
		return Run{}, err
	}
	if err := validateMapping(ctx, tx, st, uses{
		tips: t.Tips.IsPositive(), reimbursements: t.NonTaxable.IsPositive(),
		vacation:   !t.VacationAccrued.IsZero() || !t.VacationUsed.IsZero(),
		deductions: t.Withheld.IsPositive(), advances: t.OtherDeductions.GreaterThan(t.Withheld)}); err != nil {
		return Run{}, err
	}
	ds, err := s.deductions(ctx, tx, runID)
	if err != nil {
		return Run{}, err
	}
	var base string
	if err := tx.QueryRowContext(ctx, `SELECT base_currency FROM tenancy.companies WHERE id = $1`,
		string(tx.CompanyID())).Scan(&base); err != nil {
		return Run{}, fmt.Errorf("payroll: read company: %w", err)
	}
	if base != "CAD" {
		return Run{}, fail("run.currency", "payroll posts in CAD; the company's base currency is %s", base)
	}

	one := platform.NewMoneyFromInt(1)
	var gl []glapi.Line
	add := func(code string, debit bool, amt decimal.Decimal, memo string) {
		if amt.IsZero() {
			return
		}
		l := glapi.Line{AccountCode: code, Currency: "CAD", Rate: one, Memo: memo}
		if debit {
			l.Debit, l.BaseDebit = money(amt), money(amt)
		} else {
			l.Credit, l.BaseCredit = money(amt), money(amt)
		}
		gl = append(gl, l)
	}
	add(st.WagesExpenseAccount, true, t.Gross.Sub(t.Tips).Sub(t.TipsPaid).Sub(t.VacationUsed), "")
	add(st.VacationPayableAccount, true, t.VacationUsed, "Vacation pay paid")
	add(st.TipsPayableAccount, true, t.Tips, "")
	add(st.ReimbursementAccount, true, t.NonTaxable, "")
	add(st.EmployerExpenseAccount, true, t.EmployerCost, "")
	add(st.VacationExpenseAccount, true, t.VacationAccrued, "")
	add(st.VacationPayableAccount, false, t.VacationAccrued, "Vacation pay earned")
	add(st.RemittancePayableAccount, false, t.Remittance, "")
	for _, dt := range DeductionTypes {
		sum := decimal.Zero
		for _, line := range ds {
			for _, d := range line {
				if d.Type == dt.Code {
					sum = sum.Add(d.Amount)
				}
			}
		}
		code := st.DeductionsPayableAccount
		if dt.Advance {
			code = st.AdvancesAccount
		}
		add(code, false, sum, dt.name)
	}
	add(st.NetPayPayableAccount, false, t.Net, "")

	var seq int
	if err := tx.QueryRowContext(ctx, `SELECT post_seq + 1 FROM payroll.runs WHERE id = $1`, runID).Scan(&seq); err != nil {
		return Run{}, err
	}
	if r.RunNo == "" {
		if r.RunNo, err = Numbers.Consume(ctx, tx, "run", bizdoc.Use{Date: platform.Date(r.PayDate)}); err != nil {
			return Run{}, err
		}
	}
	posted, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: "payroll:run:" + runID + ":post:" + strconv.Itoa(seq),
		Source:         glapi.SourceRef{Module: ModuleName, ID: r.RunNo},
		EntryDate:      platform.Date(r.PayDate),
		EntryType:      glapi.EntryNormal,
		Memo:           fmt.Sprintf("Payroll %s – %s, paid %s", r.PeriodStart, r.PeriodEnd, r.PayDate),
		Lines:          gl,
	})
	if err != nil {
		return Run{}, fail("run.post_failed", "could not post the pay run to the ledger: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE payroll.runs SET status = 'finalized', gl_entry_id = $3::uuid, post_seq = $4,
		  finalized_at = now(), finalized_by = NULLIF($5,'')::uuid, run_no = $6, version = version + 1
		WHERE company_id = $1 AND id = $2`,
		string(tx.CompanyID()), runID, posted.EntryID, seq, string(tx.UserID()), r.RunNo); err != nil {
		return Run{}, fmt.Errorf("payroll: finalize run: %w", err)
	}
	r.Status, r.Lines = "finalized", lines
	if err := s.issueCheques(ctx, tx, r); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, runID)
}

// ReopenRun reverses a finalized run's GL entry (as the payroll module, on
// the pay date) and returns it to draft. Only the most recently finalized run
// can be reopened: later runs' year-to-date amounts depend on it.
func (s *Service) ReopenRun(ctx context.Context, tx platform.Tx, runID string) (Run, error) {
	if err := serialize(ctx, tx); err != nil {
		return Run{}, err
	}
	r, err := s.loadRun(ctx, tx, runID, true)
	if err != nil {
		return Run{}, err
	}
	if r.Status != "finalized" {
		return Run{}, fail("run.not_finalized", "the pay run is not finalized")
	}
	var later bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM payroll.runs o, payroll.runs me
		  WHERE me.id = $2 AND o.company_id = $1 AND o.id <> me.id AND o.status = 'finalized'
		    AND (o.pay_date > me.pay_date OR (o.pay_date = me.pay_date AND o.finalized_at > me.finalized_at)))`,
		string(tx.CompanyID()), runID).Scan(&later); err != nil {
		return Run{}, err
	}
	if later {
		return Run{}, fail("run.not_latest", "only the most recently finalized pay run can be reopened")
	}
	var seq int
	if err := tx.QueryRowContext(ctx, `SELECT post_seq FROM payroll.runs WHERE id = $1`, runID).Scan(&seq); err != nil {
		return Run{}, err
	}
	if r.GLEntryID != "" {
		if _, err := s.eng.GL().Poster().Reverse(ctx, tx, glapi.ReverseRequest{
			IdempotencyKey: "payroll:run:" + runID + ":reverse:" + strconv.Itoa(seq),
			EntryID:        r.GLEntryID,
			ReverseDate:    platform.Date(r.PayDate),
			Reason:         "Payroll run reopened",
			Source:         glapi.SourceRef{Module: ModuleName, ID: "void " + r.RunNo},
		}); err != nil {
			return Run{}, fail("run.reverse_failed", "could not reverse the ledger entry: %v", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE payroll.runs SET status = 'draft', gl_entry_id = NULL, finalized_at = NULL,
		  finalized_by = NULL, version = version + 1
		WHERE company_id = $1 AND id = $2`, string(tx.CompanyID()), runID); err != nil {
		return Run{}, fmt.Errorf("payroll: reopen run: %w", err)
	}
	// Finalizing again issues the same numbers again.
	if err := voidCheques(ctx, tx, r); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, runID)
}
