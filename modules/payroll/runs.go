package payroll

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/shopspring/decimal"

	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/payroll/calc"
)

// Run is one pay run with its lines and totals.
type Run struct {
	ID           string `json:"id"`
	PayFrequency int    `json:"pay_frequency"`
	PeriodStart  string `json:"period_start"`
	PeriodEnd    string `json:"period_end"`
	PayDate      string `json:"pay_date"`
	Memo         string `json:"memo"`
	Status       string `json:"status"` // draft | finalized
	GLEntryID    string `json:"gl_entry_id"`
	FinalizedAt  string `json:"finalized_at"`
	Version      int64  `json:"version"`
	Totals       Totals `json:"totals"`
	Lines        []Line `json:"lines,omitempty"`
}

// Line is one employee's pay in a run.
type Line struct {
	ID            string          `json:"id"`
	EmployeeID    string          `json:"employee_id"`
	EmployeeNo    string          `json:"employee_no"`
	EmployeeName  string          `json:"employee_name"`
	Province      string          `json:"province"`
	PayType       string          `json:"pay_type"`
	Hours         decimal.Decimal `json:"hours"`
	Gross         decimal.Decimal `json:"gross"`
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
}

// Totals sums a run's lines.
type Totals struct {
	Employees          int             `json:"employees"`
	Gross              decimal.Decimal `json:"gross"`
	EmployeeDeductions decimal.Decimal `json:"employee_deductions"` // CPP + CPP2 + EI + income tax
	Net                decimal.Decimal `json:"net"`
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
		t.Gross = t.Gross.Add(l.Gross)
		t.EmployeeDeductions = t.EmployeeDeductions.Add(l.deductions())
		t.Net = t.Net.Add(l.Net)
		t.EmployerCost = t.EmployerCost.Add(l.employerCost())
	}
	t.Remittance = t.EmployeeDeductions.Add(t.EmployerCost)
	return t
}

// RunInput is what creating a run needs.
type RunInput struct {
	PayFrequency int    `json:"pay_frequency"`
	PeriodStart  string `json:"period_start"`
	PeriodEnd    string `json:"period_end"`
	PayDate      string `json:"pay_date"`
	Memo         string `json:"memo"`
}

// LineInput changes one line: hours (hourly employees; gross follows) or
// gross (salaried employees).
type LineInput struct {
	Hours *decimal.Decimal `json:"hours"`
	Gross *decimal.Decimal `json:"gross"`
}

const runCols = `id::text, pay_frequency, period_start::text, period_end::text, pay_date::text,
	memo, status, COALESCE(gl_entry_id::text, ''), COALESCE(finalized_at::text, ''), version`

func scanRun(r scanner) (Run, error) {
	var x Run
	err := r.Scan(&x.ID, &x.PayFrequency, &x.PeriodStart, &x.PeriodEnd, &x.PayDate,
		&x.Memo, &x.Status, &x.GLEntryID, &x.FinalizedAt, &x.Version)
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
	return r, nil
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
		       e.province, e.pay_type, l.hours, l.gross, l.cpp, l.cpp2, l.ei, l.federal_tax,
		       l.provincial_tax, l.net, l.employer_cpp, l.employer_cpp2, l.employer_ei, l.edition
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
			&l.PayType, &l.Hours, &l.Gross, &l.CPP, &l.CPP2, &l.EI, &l.FederalTax,
			&l.ProvincialTax, &l.Net, &l.EmployerCPP, &l.EmployerCPP2, &l.EmployerEI,
			&l.Edition); err != nil {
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

// CreateRun starts a draft pay run for every employee on the given frequency
// who is employed during the period, with their default pay, and calculates it.
func (s *Service) CreateRun(ctx context.Context, tx platform.Tx, in RunInput) (Run, error) {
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

	var id string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO payroll.runs (company_id, pay_frequency, period_start, period_end, pay_date, memo, created_by)
		VALUES ($1, $2, $3::date, $4::date, $5::date, $6, NULLIF($7,'')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), in.PayFrequency, in.PeriodStart, in.PeriodEnd, in.PayDate,
		in.Memo, string(tx.UserID())).Scan(&id); err != nil {
		return Run{}, fmt.Errorf("payroll: create run: %w", err)
	}
	// Seed a line per employee: salaried at salary / periods, hourly at their
	// default hours.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO payroll.run_lines (company_id, run_id, employee_id, hours, gross)
		SELECT company_id, $2, id,
		       CASE WHEN pay_type = 'hourly' THEN default_hours ELSE 0 END,
		       CASE WHEN pay_type = 'hourly' THEN ROUND(default_hours * hourly_rate, 2)
		            ELSE ROUND(annual_salary / pay_frequency, 2) END
		FROM payroll.employees
		WHERE company_id = $1 AND pay_frequency = $3 AND hire_date <= $4::date
		  AND (termination_date IS NULL OR termination_date >= $5::date)`,
		string(tx.CompanyID()), id, in.PayFrequency, in.PeriodEnd, in.PeriodStart); err != nil {
		return Run{}, fmt.Errorf("payroll: seed lines: %w", err)
	}
	if err := s.calculate(ctx, tx, id); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, id)
}

func (s *Service) draft(ctx context.Context, tx platform.Tx, id string) (Run, error) {
	r, err := s.loadRun(ctx, tx, id, true)
	if err != nil {
		return Run{}, err
	}
	if r.Status != "draft" {
		return Run{}, fail("run.not_draft", "the pay run is finalized; reopen it to make changes")
	}
	return r, nil
}

// AddEmployee adds an employee to a draft run at their default pay.
func (s *Service) AddEmployee(ctx context.Context, tx platform.Tx, runID, employeeID string) (Run, error) {
	r, err := s.draft(ctx, tx, runID)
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
	hours, gross := decimal.Zero, round2(e.AnnualSalary.Div(decimal.NewFromInt(int64(e.PayFrequency))))
	if e.PayType == "hourly" {
		hours, gross = e.DefaultHours, round2(e.DefaultHours.Mul(e.HourlyRate))
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO payroll.run_lines (company_id, run_id, employee_id, hours, gross)
		VALUES ($1, $2, $3, $4, $5)`,
		string(tx.CompanyID()), runID, employeeID, hours.String(), gross.String())
	if isUnique(err) {
		return Run{}, fail("run.duplicate_employee", "the employee is already in this pay run")
	}
	if err != nil {
		return Run{}, fmt.Errorf("payroll: add line: %w", err)
	}
	if err := s.calculate(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, runID)
}

// RemoveLine takes an employee out of a draft run.
func (s *Service) RemoveLine(ctx context.Context, tx platform.Tx, runID, lineID string) (Run, error) {
	if _, err := s.draft(ctx, tx, runID); err != nil {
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

// UpdateLine changes hours or gross on a draft line and recalculates it.
func (s *Service) UpdateLine(ctx context.Context, tx platform.Tx, runID, lineID string, in LineInput) (Run, error) {
	if _, err := s.draft(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	if !isUUID(lineID) {
		return Run{}, fail("line.not_found", "pay line not found")
	}
	var payType string
	var rate decimal.Decimal
	err := tx.QueryRowContext(ctx, `
		SELECT e.pay_type, e.hourly_rate FROM payroll.run_lines l
		JOIN payroll.employees e ON e.id = l.employee_id
		WHERE l.company_id = $1 AND l.run_id = $2 AND l.id = $3`,
		string(tx.CompanyID()), runID, lineID).Scan(&payType, &rate)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, fail("line.not_found", "pay line not found")
	}
	if err != nil {
		return Run{}, fmt.Errorf("payroll: read line: %w", err)
	}

	var hours, gross decimal.Decimal
	switch {
	case payType == "hourly" && in.Hours != nil:
		hours = *in.Hours
		if hours.IsNegative() || !hours.Equal(round2(hours)) {
			return Run{}, fail("line.bad_hours", "hours must be non-negative with at most two decimals")
		}
		gross = round2(hours.Mul(rate))
	case in.Gross != nil:
		gross = *in.Gross
		if in.Hours != nil {
			hours = *in.Hours
		}
		if gross.IsNegative() || !gross.Equal(round2(gross)) || hours.IsNegative() {
			return Run{}, fail("line.bad_gross", "gross pay must be non-negative with at most two decimals")
		}
	default:
		return Run{}, fail("line.bad_input", "give hours (hourly employees) or gross pay")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE payroll.run_lines SET hours = $3, gross = $4
		WHERE company_id = $1 AND id = $2`,
		string(tx.CompanyID()), lineID, hours.String(), gross.String()); err != nil {
		return Run{}, fmt.Errorf("payroll: update line: %w", err)
	}
	if err := s.calculate(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, runID)
}

// Recalculate recomputes every line of a draft run (e.g. after an employee's
// TD1 claim or an earlier run changed).
func (s *Service) Recalculate(ctx context.Context, tx platform.Tx, runID string) (Run, error) {
	if _, err := s.draft(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	if err := s.calculate(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, runID)
}

// DeleteRun discards a draft run.
func (s *Service) DeleteRun(ctx context.Context, tx platform.Tx, runID string) error {
	if _, err := s.draft(ctx, tx, runID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM payroll.runs WHERE company_id = $1 AND id = $2`,
		string(tx.CompanyID()), runID)
	return err
}

// ytd is what an employee has been paid in the pay date's calendar year
// before this run: finalized runs plus any opening amounts.
type ytd struct {
	pensionable, cpp, cpp2, ei decimal.Decimal
}

func (s *Service) yearToDate(ctx context.Context, tx platform.Tx, employeeID, runID string, year int) (ytd, error) {
	var y ytd
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(pensionable), 0), COALESCE(SUM(cpp), 0),
		       COALESCE(SUM(cpp2), 0), COALESCE(SUM(ei), 0)
		FROM (
		  SELECT l.gross AS pensionable, l.cpp, l.cpp2, l.ei
		  FROM payroll.run_lines l JOIN payroll.runs r ON r.id = l.run_id
		  WHERE l.company_id = $1 AND l.employee_id = $2 AND r.id <> $3
		    AND r.status = 'finalized' AND EXTRACT(YEAR FROM r.pay_date) = $4
		  UNION ALL
		  SELECT pensionable, cpp, cpp2, ei FROM payroll.ytd_openings
		  WHERE company_id = $1 AND employee_id = $2 AND tax_year = $4
		) t`, string(tx.CompanyID()), employeeID, runID, year).
		Scan(&y.pensionable, &y.cpp, &y.cpp2, &y.ei)
	if err != nil {
		return ytd{}, fmt.Errorf("payroll: year to date: %w", err)
	}
	return y, nil
}

// calculate recomputes every line of a run from the employees' current
// details and year-to-date amounts.
func (s *Service) calculate(ctx context.Context, tx platform.Tx, runID string) error {
	r, err := s.loadRun(ctx, tx, runID, false)
	if err != nil {
		return err
	}
	pay, _ := time.Parse("2006-01-02", r.PayDate)
	lines, err := s.lines(ctx, tx, runID)
	if err != nil {
		return err
	}
	for _, l := range lines {
		e, err := s.GetEmployee(ctx, tx, l.EmployeeID)
		if err != nil {
			return err
		}
		y, err := s.yearToDate(ctx, tx, e.ID, runID, pay.Year())
		if err != nil {
			return err
		}
		res, err := calc.Calculate(calc.Input{
			PayDate: pay, Province: e.Province, Periods: r.PayFrequency, Gross: l.Gross,
			YTDCPP: y.cpp, YTDCPP2: y.cpp2, YTDPensionable: y.pensionable, YTDEI: y.ei,
			FederalClaim: e.FederalClaim, ProvincialClaim: e.ProvincialClaim,
			OntarioDependants: e.OntarioDependants, CPPExempt: e.CPPExempt, EIExempt: e.EIExempt,
		})
		if err != nil {
			return fail("run.calc_failed", "%s %s: %v", e.FirstName, e.LastName, err)
		}
		ded := res.CPP.Add(res.CPP2).Add(res.EI).Add(res.FederalTax).Add(res.ProvincialTax)
		net := l.Gross.Sub(ded)
		if net.IsNegative() {
			return fail("run.negative_net", "%s %s: deductions exceed gross pay", e.FirstName, e.LastName)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE payroll.run_lines SET cpp = $3, cpp2 = $4, ei = $5, federal_tax = $6,
			  provincial_tax = $7, net = $8, employer_cpp = $9, employer_cpp2 = $10,
			  employer_ei = $11, edition = $12
			WHERE company_id = $1 AND id = $2`,
			string(tx.CompanyID()), l.ID, res.CPP.String(), res.CPP2.String(), res.EI.String(),
			res.FederalTax.String(), res.ProvincialTax.String(), net.String(),
			res.EmployerCPP.String(), res.EmployerCPP2.String(), res.EmployerEI.String(),
			res.Edition); err != nil {
			return fmt.Errorf("payroll: save line: %w", err)
		}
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

// FinalizeRun recalculates a draft run and posts it to the GL:
//
//	Dr wages expense              gross
//	Dr employer contributions     employer CPP + CPP2 + EI
//	   Cr remittances payable     employee deductions + employer contributions
//	   Cr net pay payable         net pay
//
// Runs are finalized in pay-date order, so each one's year-to-date amounts
// (CPP / EI maximums) include every earlier pay.
func (s *Service) FinalizeRun(ctx context.Context, tx platform.Tx, runID string) (Run, error) {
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
	if err := s.calculate(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	lines, err := s.lines(ctx, tx, runID)
	if err != nil {
		return Run{}, err
	}
	t := totals(lines)
	if len(lines) == 0 || !t.Gross.IsPositive() {
		return Run{}, fail("run.empty", "the pay run has no pay to finalize")
	}

	st, err := s.GetSettings(ctx, tx)
	if err != nil {
		return Run{}, err
	}
	if err := validateMapping(ctx, tx, st); err != nil {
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
	add := func(code string, debit bool, amt decimal.Decimal) {
		if amt.IsZero() {
			return
		}
		l := glapi.Line{AccountCode: code, Currency: "CAD", Rate: one}
		if debit {
			l.Debit, l.BaseDebit = money(amt), money(amt)
		} else {
			l.Credit, l.BaseCredit = money(amt), money(amt)
		}
		gl = append(gl, l)
	}
	add(st.WagesExpenseAccount, true, t.Gross)
	add(st.EmployerExpenseAccount, true, t.EmployerCost)
	add(st.RemittancePayableAccount, false, t.Remittance)
	add(st.NetPayPayableAccount, false, t.Net)

	var seq int
	if err := tx.QueryRowContext(ctx, `SELECT post_seq + 1 FROM payroll.runs WHERE id = $1`, runID).Scan(&seq); err != nil {
		return Run{}, err
	}
	posted, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: "payroll:run:" + runID + ":post:" + strconv.Itoa(seq),
		Source:         glapi.SourceRef{Module: ModuleName, ID: runID},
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
		  finalized_at = now(), finalized_by = NULLIF($5,'')::uuid, version = version + 1
		WHERE company_id = $1 AND id = $2`,
		string(tx.CompanyID()), runID, posted.EntryID, seq, string(tx.UserID())); err != nil {
		return Run{}, fmt.Errorf("payroll: finalize run: %w", err)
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
			Source:         glapi.SourceRef{Module: ModuleName, ID: runID},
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
	return s.GetRun(ctx, tx, runID)
}
