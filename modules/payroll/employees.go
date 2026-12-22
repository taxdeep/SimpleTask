package payroll

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"

	"citus/core/audit"
	"citus/core/fieldcrypt"
	"citus/core/platform"
	"citus/modules/payroll/calc"
)

// Frequencies are the supported pay frequencies (pay periods per year).
var Frequencies = []int{52, 26, 24, 12}

// PaymentMethods are the ways an employee can be paid.
var PaymentMethods = []string{"cheque", "transfer", "cash"}

// Employee is one employee as the UI sees it. The SIN is write-only here: it
// is stored encrypted and read back only through RevealSIN, which is audited.
type Employee struct {
	ID                string           `json:"id"`
	EmployeeNo        string           `json:"employee_no"`
	FirstName         string           `json:"first_name"`
	LastName          string           `json:"last_name"`
	Email             string           `json:"email"`
	Province          string           `json:"province"`
	PayFrequency      int              `json:"pay_frequency"`
	PayType           string           `json:"pay_type"` // salary | hourly
	AnnualSalary      decimal.Decimal  `json:"annual_salary"`
	HourlyRate        decimal.Decimal  `json:"hourly_rate"`
	DefaultHours      decimal.Decimal  `json:"default_hours"`
	FederalClaim      *decimal.Decimal `json:"federal_claim"`    // nil = TD1 not filed
	ProvincialClaim   *decimal.Decimal `json:"provincial_claim"` // nil = TD1 not filed
	OntarioDependants int              `json:"ontario_dependants"`
	CPPExempt         bool             `json:"cpp_exempt"`
	EIExempt          bool             `json:"ei_exempt"`
	HireDate          string           `json:"hire_date"`
	TerminationDate   string           `json:"termination_date"` // "" = employed
	Status            string           `json:"status"`           // active | terminated
	BirthDate         string           `json:"birth_date"`       // drives CPP at 18 and 70
	JobTitle          string           `json:"job_title"`
	AddressLine       string           `json:"address_line"`
	City              string           `json:"city"`
	AddressRegion     string           `json:"address_region"`
	PostalCode        string           `json:"postal_code"`
	DentalCode        *int             `json:"dental_code"`      // T4 box 45, 1–5
	PaymentMethod     string           `json:"payment_method"`   // cheque | transfer | cash
	SIN               string           `json:"sin,omitempty"`    // input only; "" keeps the stored one
	SINLast3          string           `json:"sin_last3"`        // "" = no SIN on file
	SINExpiry         string           `json:"sin_expiry"`       // for a SIN starting with 9
	VacationMethod    string           `json:"vacation_method"`  // none | each_pay | accrue
	VacationRate      decimal.Decimal  `json:"vacation_rate"`    // percent of vacationable earnings
	VacationOpening   decimal.Decimal  `json:"vacation_opening"` // owed when payroll started here
	AutoOvertime      bool             `json:"auto_overtime"`    // split daily hours by the BC rules
	// Recurring deductions; nil in an update leaves them alone.
	Deductions  []RecurringDeduction `json:"deductions"`
	Version     int64                `json:"version"`
	YTDOpenings []YTDOpening         `json:"ytd_openings,omitempty"`
}

// YTDOpening is what an employee was paid in a year before payroll ran here.
type YTDOpening struct {
	TaxYear       int             `json:"tax_year"`
	Gross         decimal.Decimal `json:"gross"`
	Pensionable   decimal.Decimal `json:"pensionable"`
	Insurable     decimal.Decimal `json:"insurable"`
	CPP           decimal.Decimal `json:"cpp"`
	CPP2          decimal.Decimal `json:"cpp2"`
	EI            decimal.Decimal `json:"ei"`
	FederalTax    decimal.Decimal `json:"federal_tax"`
	ProvincialTax decimal.Decimal `json:"provincial_tax"`
}

const employeeCols = `id::text, employee_no, first_name, last_name, email, province,
	pay_frequency, pay_type, annual_salary, hourly_rate, default_hours,
	federal_claim, provincial_claim, ontario_dependants, cpp_exempt, ei_exempt,
	hire_date::text, COALESCE(termination_date::text, ''), status, version,
	COALESCE(birth_date::text, ''), job_title, address_line, city, address_region, postal_code,
	dental_code, payment_method, sin_last3, COALESCE(sin_expiry::text, ''),
	vacation_method, vacation_rate, vacation_opening, auto_overtime`

type scanner interface{ Scan(dest ...any) error }

func scanEmployee(r scanner) (Employee, error) {
	var e Employee
	var fc, pc decimal.NullDecimal
	err := r.Scan(&e.ID, &e.EmployeeNo, &e.FirstName, &e.LastName, &e.Email, &e.Province,
		&e.PayFrequency, &e.PayType, &e.AnnualSalary, &e.HourlyRate, &e.DefaultHours,
		&fc, &pc, &e.OntarioDependants, &e.CPPExempt, &e.EIExempt,
		&e.HireDate, &e.TerminationDate, &e.Status, &e.Version,
		&e.BirthDate, &e.JobTitle, &e.AddressLine, &e.City, &e.AddressRegion, &e.PostalCode,
		&e.DentalCode, &e.PaymentMethod, &e.SINLast3, &e.SINExpiry,
		&e.VacationMethod, &e.VacationRate, &e.VacationOpening, &e.AutoOvertime)
	if fc.Valid {
		e.FederalClaim = &fc.Decimal
	}
	if pc.Valid {
		e.ProvincialClaim = &pc.Decimal
	}
	return e, err
}

// ListEmployees returns every employee, active first.
func (s *Service) ListEmployees(ctx context.Context, tx platform.Tx) ([]Employee, error) {
	rows, err := tx.QueryContext(ctx, `SELECT `+employeeCols+` FROM payroll.employees
		WHERE company_id = $1 ORDER BY status, last_name, first_name, employee_no`,
		string(tx.CompanyID()))
	if err != nil {
		return nil, fmt.Errorf("payroll: list employees: %w", err)
	}
	defer rows.Close()
	out := []Employee{}
	for rows.Next() {
		e, err := scanEmployee(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetEmployee returns one employee with their YTD openings.
func (s *Service) GetEmployee(ctx context.Context, tx platform.Tx, id string) (Employee, error) {
	if !isUUID(id) {
		return Employee{}, fail("employee.not_found", "employee not found")
	}
	e, err := scanEmployee(tx.QueryRowContext(ctx, `SELECT `+employeeCols+` FROM payroll.employees
		WHERE company_id = $1 AND id = $2`, string(tx.CompanyID()), id))
	if errors.Is(err, sql.ErrNoRows) {
		return Employee{}, fail("employee.not_found", "employee not found")
	}
	if err != nil {
		return Employee{}, fmt.Errorf("payroll: read employee: %w", err)
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT tax_year, gross, pensionable, insurable, cpp, cpp2, ei, federal_tax, provincial_tax
		FROM payroll.ytd_openings WHERE company_id = $1 AND employee_id = $2
		ORDER BY tax_year DESC`, string(tx.CompanyID()), id)
	if err != nil {
		return Employee{}, fmt.Errorf("payroll: read ytd openings: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var y YTDOpening
		if err := rows.Scan(&y.TaxYear, &y.Gross, &y.Pensionable, &y.Insurable, &y.CPP, &y.CPP2,
			&y.EI, &y.FederalTax, &y.ProvincialTax); err != nil {
			return Employee{}, err
		}
		e.YTDOpenings = append(e.YTDOpenings, y)
	}
	if err := rows.Err(); err != nil {
		return Employee{}, err
	}
	e.Deductions, err = s.recurring(ctx, tx, id, "")
	return e, err
}

// normalize trims and validates an employee; it returns a payroll.employee.*
// error for bad input.
func normalize(e *Employee) error {
	e.EmployeeNo = strings.TrimSpace(e.EmployeeNo)
	e.FirstName = strings.TrimSpace(e.FirstName)
	e.LastName = strings.TrimSpace(e.LastName)
	e.Email = strings.TrimSpace(e.Email)
	e.Province = strings.ToUpper(strings.TrimSpace(e.Province))
	e.PayType = strings.TrimSpace(e.PayType)
	e.TerminationDate = strings.TrimSpace(e.TerminationDate)
	for _, f := range []*string{&e.BirthDate, &e.JobTitle, &e.AddressLine, &e.City, &e.SINExpiry} {
		*f = strings.TrimSpace(*f)
	}
	e.AddressRegion = strings.ToUpper(strings.TrimSpace(e.AddressRegion))
	e.PostalCode = strings.ToUpper(strings.TrimSpace(e.PostalCode))
	if e.PaymentMethod == "" {
		e.PaymentMethod = PaymentMethods[0]
	}
	if e.VacationMethod == "" {
		e.VacationMethod = vacationNone
	}
	if e.SIN != "" {
		sin, ok := normalizeSIN(e.SIN)
		if !ok {
			return fail("employee.bad_sin", "the SIN is not valid; check the digits")
		}
		e.SIN = sin
	}

	switch {
	case e.EmployeeNo == "":
		return fail("employee.number_required", "employee number is required")
	case e.FirstName == "" || e.LastName == "":
		return fail("employee.name_required", "first and last name are required")
	case e.Email != "" && !validEmail(e.Email):
		return fail("employee.bad_email", "invalid email address")
	case e.Province == "QC":
		return fail("employee.quebec_unsupported", "Quebec payroll (QPP, QPIP, Quebec tax) is not supported")
	case !slices.Contains(calc.Provinces, e.Province):
		return fail("employee.bad_province", "province of employment %q is not supported", e.Province)
	case !slices.Contains(Frequencies, e.PayFrequency):
		return fail("employee.bad_frequency", "pay frequency must be 52, 26, 24 or 12 periods a year")
	case e.PayType != "salary" && e.PayType != "hourly":
		return fail("employee.bad_pay_type", "pay type must be salary or hourly")
	case e.PayType == "salary" && !e.AnnualSalary.IsPositive():
		return fail("employee.bad_salary", "a salaried employee needs a positive annual salary")
	case e.PayType == "hourly" && !e.HourlyRate.IsPositive():
		return fail("employee.bad_rate", "an hourly employee needs a positive hourly rate")
	case e.AnnualSalary.IsNegative() || e.HourlyRate.IsNegative() || e.DefaultHours.IsNegative():
		return fail("employee.bad_amount", "amounts must not be negative")
	case e.FederalClaim != nil && e.FederalClaim.IsNegative(),
		e.ProvincialClaim != nil && e.ProvincialClaim.IsNegative():
		return fail("employee.bad_claim", "TD1 claim amounts must not be negative")
	case e.OntarioDependants < 0:
		return fail("employee.bad_dependants", "dependants must not be negative")
	case e.DentalCode != nil && (*e.DentalCode < 1 || *e.DentalCode > 5):
		return fail("employee.bad_dental_code", "the dental benefits code is 1 to 5")
	case !slices.Contains(PaymentMethods, e.PaymentMethod):
		return fail("employee.bad_payment_method", "payment method must be cheque, transfer or cash")
	case !slices.Contains(VacationMethods, e.VacationMethod):
		return fail("employee.bad_vacation_method", "vacation pay must be none, each_pay or accrue")
	case e.VacationRate.IsNegative() || e.VacationRate.GreaterThan(hundred) || !e.VacationRate.Equal(round2(e.VacationRate)),
		e.VacationMethod != vacationNone && !e.VacationRate.IsPositive():
		return fail("employee.bad_vacation_rate", "the vacation pay rate must be a percentage with at most two decimals")
	case !validMoney(e.VacationOpening.Abs()):
		return fail("employee.bad_amount", "amounts must have at most two decimals")
	}
	if err := normalizeRecurring(e.Deductions); err != nil {
		return err
	}
	hire, err := time.Parse("2006-01-02", e.HireDate)
	if err != nil {
		return fail("employee.bad_hire_date", "hire date must be YYYY-MM-DD")
	}
	if e.TerminationDate != "" {
		term, err := time.Parse("2006-01-02", e.TerminationDate)
		if err != nil || term.Before(hire) {
			return fail("employee.bad_termination_date", "termination date must be YYYY-MM-DD and not before the hire date")
		}
	}
	if e.BirthDate != "" {
		birth, err := time.Parse("2006-01-02", e.BirthDate)
		if err != nil || !birth.Before(hire) || birth.Year() < 1900 {
			return fail("employee.bad_birth_date", "birth date must be YYYY-MM-DD and before the hire date")
		}
	}
	if e.SINExpiry != "" {
		if _, err := time.Parse("2006-01-02", e.SINExpiry); err != nil {
			return fail("employee.bad_sin_expiry", "SIN expiry must be YYYY-MM-DD")
		}
	}
	// Keep only the field that matters for the pay type, so a stale value
	// never feeds a pay run.
	if e.PayType == "salary" {
		e.HourlyRate, e.DefaultHours = decimal.Zero, decimal.Zero
	} else {
		e.AnnualSalary = decimal.Zero
	}
	e.Status = "active"
	if e.TerminationDate != "" && !time.Now().Before(mustDate(e.TerminationDate)) {
		e.Status = "terminated"
	}
	return nil
}

func validEmail(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s
}

func mustDate(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

func nullDec(d *decimal.Decimal) any {
	if d == nil {
		return nil
	}
	return d.String()
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// normalizeSIN strips spaces and dashes and checks the length, the first
// digit (0 and 8 are never issued to people) and the Luhn check digit.
func normalizeSIN(s string) (string, bool) {
	s = strings.NewReplacer(" ", "", "-", "").Replace(s)
	if len(s) != 9 || s[0] == '0' || s[0] == '8' {
		return "", false
	}
	sum := 0
	for i, c := range s {
		if c < '0' || c > '9' {
			return "", false
		}
		n := int(c - '0')
		if i%2 == 1 {
			if n *= 2; n > 9 {
				n -= 9
			}
		}
		sum += n
	}
	return s, sum%10 == 0
}

func sinContext(tx platform.Tx, employeeID string) string {
	return "payroll.employees.sin:" + string(tx.CompanyID()) + ":" + employeeID
}

// saveSIN encrypts and stores a normalized SIN.
func (s *Service) saveSIN(ctx context.Context, tx platform.Tx, e *Employee, sin string) error {
	if s.cipher == nil {
		return fail("employee.sin_unavailable", "the server has no encryption key, so SINs cannot be saved")
	}
	sealed, err := s.cipher.Seal(sin, sinContext(tx, e.ID))
	if err != nil {
		return fmt.Errorf("payroll: encrypt sin: %w", err)
	}
	e.SINLast3 = sin[6:]
	if _, err := tx.ExecContext(ctx, `UPDATE payroll.employees SET sin_enc = $3, sin_last3 = $4
		WHERE company_id = $1 AND id = $2`, string(tx.CompanyID()), e.ID, sealed, e.SINLast3); err != nil {
		return fmt.Errorf("payroll: save sin: %w", err)
	}
	return s.audit.Record(ctx, tx, audit.Entry{Action: "payroll.sin.save", Entity: "payroll.employees", EntityID: e.ID})
}

// RevealSIN returns an employee's full SIN and records who asked.
func (s *Service) RevealSIN(ctx context.Context, tx platform.Tx, id string) (string, error) {
	if _, err := s.GetEmployee(ctx, tx, id); err != nil {
		return "", err
	}
	sin, err := s.sin(ctx, tx, id)
	if err != nil {
		return "", err
	}
	if sin == "" {
		return "", fail("employee.no_sin", "no SIN on file")
	}
	return sin, s.audit.Record(ctx, tx, audit.Entry{Action: "payroll.sin.reveal", Entity: "payroll.employees", EntityID: id})
}

// sin decrypts an employee's SIN, "" if there is none. Callers that hand it
// out record that in the audit log.
func (s *Service) sin(ctx context.Context, tx platform.Tx, id string) (string, error) {
	var sealed []byte
	if err := tx.QueryRowContext(ctx, `SELECT sin_enc FROM payroll.employees
		WHERE company_id = $1 AND id = $2`, string(tx.CompanyID()), id).Scan(&sealed); err != nil {
		return "", fmt.Errorf("payroll: read sin: %w", err)
	}
	return s.openSIN(sealed, sinContext(tx, id))
}

func (s *Service) openSIN(sealed []byte, context string) (string, error) {
	if len(sealed) == 0 {
		return "", nil
	}
	if s.cipher == nil {
		return "", fail("employee.sin_unavailable", "the server has no encryption key, so the SIN cannot be read")
	}
	sin, err := s.cipher.Open(sealed, context)
	if errors.Is(err, fieldcrypt.ErrWrongKey) {
		return "", fail("employee.sin_wrong_key", "the SIN was saved with a different encryption key")
	}
	if err != nil {
		return "", fmt.Errorf("payroll: decrypt sin: %w", err)
	}
	return sin, nil
}

// CreateEmployee adds an employee.
func (s *Service) CreateEmployee(ctx context.Context, tx platform.Tx, in Employee) (Employee, error) {
	if err := normalize(&in); err != nil {
		return Employee{}, err
	}
	e, err := scanEmployee(tx.QueryRowContext(ctx, `
		INSERT INTO payroll.employees (company_id, employee_no, first_name, last_name, email,
			province, pay_frequency, pay_type, annual_salary, hourly_rate, default_hours,
			federal_claim, provincial_claim, ontario_dependants, cpp_exempt, ei_exempt,
			hire_date, termination_date, status, created_by, birth_date, job_title, address_line,
			city, address_region, postal_code, dental_code, payment_method, sin_expiry,
			vacation_method, vacation_rate, vacation_opening, auto_overtime)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17::date,
			NULLIF($18,'')::date,$19,NULLIF($20,'')::uuid,NULLIF($21,'')::date,$22,$23,$24,$25,
			$26,$27,$28,NULLIF($29,'')::date,$30,$31,$32,$33)
		RETURNING `+employeeCols,
		string(tx.CompanyID()), in.EmployeeNo, in.FirstName, in.LastName, in.Email,
		in.Province, in.PayFrequency, in.PayType, in.AnnualSalary.String(), in.HourlyRate.String(),
		in.DefaultHours.String(), nullDec(in.FederalClaim), nullDec(in.ProvincialClaim),
		in.OntarioDependants, in.CPPExempt, in.EIExempt, in.HireDate, in.TerminationDate,
		in.Status, string(tx.UserID()), in.BirthDate, in.JobTitle, in.AddressLine, in.City,
		in.AddressRegion, in.PostalCode, in.DentalCode, in.PaymentMethod, in.SINExpiry,
		in.VacationMethod, in.VacationRate.String(), in.VacationOpening.String(), in.AutoOvertime))
	if isUnique(err) {
		return Employee{}, fail("employee.duplicate_number", "employee number %s is already used", in.EmployeeNo)
	}
	if err != nil {
		return Employee{}, fmt.Errorf("payroll: create employee: %w", err)
	}
	if in.SIN != "" {
		if err := s.saveSIN(ctx, tx, &e, in.SIN); err != nil {
			return Employee{}, err
		}
	}
	if in.Deductions != nil {
		if err := s.saveRecurring(ctx, tx, e.ID, in.Deductions); err != nil {
			return Employee{}, err
		}
	}
	return s.GetEmployee(ctx, tx, e.ID)
}

// UpdateEmployee replaces an employee's details (optimistic lock on Version).
// Finalized pay runs keep the amounts they were paid with.
func (s *Service) UpdateEmployee(ctx context.Context, tx platform.Tx, id string, in Employee) (Employee, error) {
	if !isUUID(id) {
		return Employee{}, fail("employee.not_found", "employee not found")
	}
	if err := normalize(&in); err != nil {
		return Employee{}, err
	}
	e, err := scanEmployee(tx.QueryRowContext(ctx, `
		UPDATE payroll.employees SET employee_no = $3, first_name = $4, last_name = $5,
			email = $6, province = $7, pay_frequency = $8, pay_type = $9, annual_salary = $10,
			hourly_rate = $11, default_hours = $12, federal_claim = $13, provincial_claim = $14,
			ontario_dependants = $15, cpp_exempt = $16, ei_exempt = $17, hire_date = $18::date,
			termination_date = NULLIF($19,'')::date, status = $20,
			birth_date = NULLIF($22,'')::date, job_title = $23, address_line = $24, city = $25,
			address_region = $26, postal_code = $27, dental_code = $28, payment_method = $29,
			sin_expiry = NULLIF($30,'')::date, vacation_method = $31, vacation_rate = $32,
			vacation_opening = $33, auto_overtime = $34, version = version + 1
		WHERE company_id = $1 AND id = $2 AND version = $21
		RETURNING `+employeeCols,
		string(tx.CompanyID()), id, in.EmployeeNo, in.FirstName, in.LastName, in.Email,
		in.Province, in.PayFrequency, in.PayType, in.AnnualSalary.String(), in.HourlyRate.String(),
		in.DefaultHours.String(), nullDec(in.FederalClaim), nullDec(in.ProvincialClaim),
		in.OntarioDependants, in.CPPExempt, in.EIExempt, in.HireDate, in.TerminationDate,
		in.Status, in.Version, in.BirthDate, in.JobTitle, in.AddressLine, in.City,
		in.AddressRegion, in.PostalCode, in.DentalCode, in.PaymentMethod, in.SINExpiry,
		in.VacationMethod, in.VacationRate.String(), in.VacationOpening.String(), in.AutoOvertime))
	if isUnique(err) {
		return Employee{}, fail("employee.duplicate_number", "employee number %s is already used", in.EmployeeNo)
	}
	if errors.Is(err, sql.ErrNoRows) {
		var exists bool
		_ = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM payroll.employees
			WHERE company_id = $1 AND id = $2)`, string(tx.CompanyID()), id).Scan(&exists)
		if !exists {
			return Employee{}, fail("employee.not_found", "employee not found")
		}
		return Employee{}, fail("employee.version_conflict", "the employee was changed by someone else; reload and try again")
	}
	if err != nil {
		return Employee{}, fmt.Errorf("payroll: update employee: %w", err)
	}
	if in.SIN != "" {
		if err := s.saveSIN(ctx, tx, &e, in.SIN); err != nil {
			return Employee{}, err
		}
	}
	if in.Deductions != nil {
		if err := s.saveRecurring(ctx, tx, e.ID, in.Deductions); err != nil {
			return Employee{}, err
		}
	}
	return s.GetEmployee(ctx, tx, e.ID)
}

// SetYTDOpening records what an employee was paid in a year before payroll
// ran here. It is refused once a pay run of that year has been finalized for
// the employee, because those deductions were already computed from it.
func (s *Service) SetYTDOpening(ctx context.Context, tx platform.Tx, employeeID string, y YTDOpening) (Employee, error) {
	if _, err := s.GetEmployee(ctx, tx, employeeID); err != nil {
		return Employee{}, err
	}
	if y.TaxYear < 2000 || y.TaxYear > 2100 {
		return Employee{}, fail("ytd.bad_year", "invalid tax year")
	}
	for _, v := range []decimal.Decimal{y.Gross, y.Pensionable, y.Insurable, y.CPP, y.CPP2, y.EI, y.FederalTax, y.ProvincialTax} {
		if v.IsNegative() || !v.Equal(round2(v)) {
			return Employee{}, fail("ytd.bad_amount", "amounts must be non-negative with at most two decimals")
		}
	}
	var used bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM payroll.run_lines l JOIN payroll.runs r ON r.id = l.run_id
		  WHERE l.company_id = $1 AND l.employee_id = $2 AND r.status = 'finalized'
		    AND EXTRACT(YEAR FROM r.pay_date) = $3)`,
		string(tx.CompanyID()), employeeID, y.TaxYear).Scan(&used); err != nil {
		return Employee{}, fmt.Errorf("payroll: check ytd use: %w", err)
	}
	if used {
		return Employee{}, fail("ytd.locked", "a pay run of %d is already finalized for this employee", y.TaxYear)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO payroll.ytd_openings (company_id, employee_id, tax_year, gross, pensionable,
			insurable, cpp, cpp2, ei, federal_tax, provincial_tax)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (employee_id, tax_year) DO UPDATE SET gross = EXCLUDED.gross,
			pensionable = EXCLUDED.pensionable, insurable = EXCLUDED.insurable, cpp = EXCLUDED.cpp,
			cpp2 = EXCLUDED.cpp2, ei = EXCLUDED.ei, federal_tax = EXCLUDED.federal_tax,
			provincial_tax = EXCLUDED.provincial_tax`,
		string(tx.CompanyID()), employeeID, y.TaxYear, y.Gross.String(), y.Pensionable.String(),
		y.Insurable.String(), y.CPP.String(), y.CPP2.String(), y.EI.String(),
		y.FederalTax.String(), y.ProvincialTax.String()); err != nil {
		return Employee{}, fmt.Errorf("payroll: save ytd opening: %w", err)
	}
	return s.GetEmployee(ctx, tx, employeeID)
}
