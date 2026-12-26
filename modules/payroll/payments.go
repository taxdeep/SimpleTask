package payroll

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"

	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
	"citus/modules/accounting/cheques"
)

// Payment records how one employee of a run is paid. It is information for
// the pay stub and the cheque run; the money itself leaves the books when the
// bank module pays out net pay payable.
type Payment struct {
	LineID string `json:"line_id"`
	Method string `json:"method"` // cheque | transfer | cash
	Ref    string `json:"ref"`    // cheque number or transfer reference
}

// SetPayments records how the lines of a run are paid, and the account its
// cheques are written on (nil leaves it). It changes no amount, so it is
// allowed on a finalized run too (a cheque gets reprinted).
func (s *Service) SetPayments(ctx context.Context, tx platform.Tx, runID string, chequeAccount *string, in []Payment) (Run, error) {
	r, err := s.loadRun(ctx, tx, runID, true)
	if err != nil {
		return Run{}, err
	}
	if err := edited(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	before := r
	if chequeAccount != nil && strings.TrimSpace(*chequeAccount) != r.ChequeAccount {
		r.ChequeAccount = strings.TrimSpace(*chequeAccount)
		if _, err := tx.ExecContext(ctx, `UPDATE payroll.runs SET cheque_account = $3
			WHERE company_id = $1 AND id = $2`, string(tx.CompanyID()), runID, r.ChequeAccount); err != nil {
			return Run{}, fmt.Errorf("payroll: save cheque account: %w", err)
		}
	}
	for _, p := range in {
		p.Ref = strings.TrimSpace(p.Ref)
		if !slices.Contains(PaymentMethods, p.Method) {
			return Run{}, fail("payment.bad_method", "payment method must be cheque, transfer or cash")
		}
		if len(p.Ref) > 40 {
			return Run{}, fail("payment.bad_ref", "the payment reference is too long")
		}
		if !isUUID(p.LineID) {
			return Run{}, fail("line.not_found", "pay line not found")
		}
		res, err := tx.ExecContext(ctx, `UPDATE payroll.run_lines SET payment_method = $4, payment_ref = $5
			WHERE company_id = $1 AND run_id = $2 AND id = $3`,
			string(tx.CompanyID()), runID, p.LineID, p.Method, p.Ref)
		if err != nil {
			return Run{}, fmt.Errorf("payroll: save payment: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return Run{}, fail("line.not_found", "pay line not found")
		}
	}
	var dup string
	err = tx.QueryRowContext(ctx, `SELECT payment_ref FROM payroll.run_lines
		WHERE company_id = $1 AND run_id = $2 AND payment_method = 'cheque' AND payment_ref <> ''
		GROUP BY payment_ref HAVING COUNT(*) > 1 LIMIT 1`, string(tx.CompanyID()), runID).Scan(&dup)
	if err == nil {
		return Run{}, fail("payment.duplicate_cheque", "cheque number %s is used twice in this pay run", dup)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Run{}, fmt.Errorf("payroll: check cheques: %w", err)
	}
	if r.Lines, err = s.lines(ctx, tx, runID); err != nil {
		return Run{}, err
	}
	if r.ChequeAccount == "" {
		// The numbers are only kept on the pay lines, as before there was a
		// register.
		err = voidCheques(ctx, tx, before)
	} else {
		err = s.issueCheques(ctx, tx, r)
	}
	if err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, tx, runID)
}

func chequeDoc(r Run) cheques.Doc { return cheques.Doc{Source: cheques.SourcePayroll, ID: r.ID} }

// issueCheques registers the numbered cheques of a finalized run on its
// account; a number used by anything else is refused, on a draft already.
// The register is open to everyone, so it does not say who is paid.
func (s *Service) issueCheques(ctx context.Context, tx platform.Tx, r Run) error {
	if r.ChequeAccount == "" {
		return nil
	}
	var items []cheques.Item
	var numbers []string
	for _, l := range r.Lines {
		if l.PaymentMethod == "cheque" && l.PaymentRef != "" {
			items = append(items, cheques.Item{Number: l.PaymentRef, Amount: money(l.Net)})
			numbers = append(numbers, l.PaymentRef)
		}
	}
	if len(items) == 0 && r.Status != "finalized" {
		return nil
	}
	if r.Status != "finalized" {
		return chequeError(cheques.Check(ctx, tx, chequeDoc(r), r.ChequeAccount, numbers))
	}
	return chequeError(cheques.Set(ctx, tx, chequeDoc(r),
		cheques.Issue{Account: r.ChequeAccount, Date: r.PayDate, Currency: "CAD"}, items))
}

func voidCheques(ctx context.Context, tx platform.Tx, r Run) error {
	if r.ChequeAccount == "" {
		return nil
	}
	return chequeError(cheques.Void(ctx, tx, chequeDoc(r)))
}

// chequeError turns a refusal of the register into a payroll error with the
// register's own code.
func chequeError(err error) error {
	var ie *gl_domain.InputError
	if errors.As(err, &ie) {
		return &Error{Code: ie.Code, Message: ie.Msg}
	}
	return err
}

// nextChequeNo returns the number after the highest one used in other runs,
// with its leading zeros kept; "" when no cheque was numbered yet.
func (s *Service) nextChequeNo(ctx context.Context, tx platform.Tx, runID string) (string, error) {
	var last string
	err := tx.QueryRowContext(ctx, `SELECT payment_ref FROM payroll.run_lines
		WHERE company_id = $1 AND run_id <> $2 AND payment_method = 'cheque'
		  AND payment_ref ~ '^[0-9]{1,15}$'
		ORDER BY payment_ref::bigint DESC LIMIT 1`, string(tx.CompanyID()), runID).Scan(&last)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("payroll: last cheque: %w", err)
	}
	n, err := strconv.ParseInt(last, 10, 64)
	if err != nil {
		return "", nil
	}
	return fmt.Sprintf("%0*d", len(last), n+1), nil
}

// YTD is an employee's year-to-date totals on a pay stub, this pay included.
type YTD struct {
	Gross         decimal.Decimal `json:"gross"`
	CPP           decimal.Decimal `json:"cpp"`
	CPP2          decimal.Decimal `json:"cpp2"`
	EI            decimal.Decimal `json:"ei"`
	FederalTax    decimal.Decimal `json:"federal_tax"`
	ProvincialTax decimal.Decimal `json:"provincial_tax"`
	// Earnings is by earning type. Amounts paid before payroll ran here are
	// only in the totals above, not broken down.
	Earnings map[string]decimal.Decimal `json:"earnings"`
	// Deductions is by deduction type, likewise.
	Deductions map[string]decimal.Decimal `json:"deductions"`
}

// PayStub is one employee's statement for a run.
type PayStub struct {
	Line     Line   `json:"line"`
	JobTitle string `json:"job_title"`
	Address  string `json:"address"` // lines separated by \n
	YTD      YTD    `json:"ytd"`
}

// PayStubs is every stub of a finalized run, with the employer's details.
type PayStubs struct {
	CompanyName    string    `json:"company_name"`
	CompanyAddress string    `json:"company_address"`
	Run            Run       `json:"run"`
	Stubs          []PayStub `json:"stubs"`
}

// PayStubs returns the pay stubs of a finalized run. Year-to-date amounts are
// as of that run: later pays do not change an old stub.
func (s *Service) PayStubs(ctx context.Context, tx platform.Tx, runID string) (PayStubs, error) {
	r, err := s.GetRun(ctx, tx, runID)
	if err != nil {
		return PayStubs{}, err
	}
	if r.Status != "finalized" {
		return PayStubs{}, fail("run.not_finalized", "pay stubs are available once the pay run is finalized")
	}
	out := PayStubs{Run: r, Stubs: []PayStub{}}
	cid := string(tx.CompanyID())
	if err := tx.QueryRowContext(ctx, `SELECT name, address FROM tenancy.companies WHERE id = $1`, cid).
		Scan(&out.CompanyName, &out.CompanyAddress); err != nil {
		return PayStubs{}, fmt.Errorf("payroll: read company: %w", err)
	}

	// The finalized runs of the year up to and including this one.
	const upTo = `
		JOIN payroll.runs o ON o.id = l.run_id
		JOIN payroll.runs me ON me.id = $2
		WHERE l.company_id = $1 AND o.status = 'finalized'
		  AND EXTRACT(YEAR FROM o.pay_date) = EXTRACT(YEAR FROM me.pay_date)
		  AND (o.pay_date < me.pay_date OR (o.pay_date = me.pay_date AND o.finalized_at <= me.finalized_at))`
	ytds := map[string]*YTD{}
	rows, err := tx.QueryContext(ctx, `
		SELECT employee_id::text, SUM(gross), SUM(cpp), SUM(cpp2), SUM(ei), SUM(federal_tax), SUM(provincial_tax)
		FROM (
		  SELECT l.employee_id, l.gross, l.cpp, l.cpp2, l.ei, l.federal_tax, l.provincial_tax
		  FROM payroll.run_lines l`+upTo+`
		  UNION ALL
		  SELECT y.employee_id, y.gross, y.cpp, y.cpp2, y.ei, y.federal_tax, y.provincial_tax
		  FROM payroll.ytd_openings y JOIN payroll.runs me ON me.id = $2
		  WHERE y.company_id = $1 AND y.tax_year = EXTRACT(YEAR FROM me.pay_date)
		) t GROUP BY employee_id`, cid, runID)
	if err != nil {
		return PayStubs{}, fmt.Errorf("payroll: stub totals: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		y := YTD{Earnings: map[string]decimal.Decimal{}, Deductions: map[string]decimal.Decimal{}}
		if err := rows.Scan(&id, &y.Gross, &y.CPP, &y.CPP2, &y.EI, &y.FederalTax, &y.ProvincialTax); err != nil {
			return PayStubs{}, err
		}
		ytds[id] = &y
	}
	if err := rows.Err(); err != nil {
		return PayStubs{}, err
	}
	for _, q := range []struct {
		table string
		into  func(*YTD) map[string]decimal.Decimal
	}{
		{"payroll.run_earnings", func(y *YTD) map[string]decimal.Decimal { return y.Earnings }},
		{"payroll.run_deductions", func(y *YTD) map[string]decimal.Decimal { return y.Deductions }},
	} {
		byType, err := tx.QueryContext(ctx, `
			SELECT l.employee_id::text, x.type, SUM(x.amount)
			FROM `+q.table+` x JOIN payroll.run_lines l ON l.id = x.line_id`+upTo+`
			GROUP BY l.employee_id, x.type`, cid, runID)
		if err != nil {
			return PayStubs{}, fmt.Errorf("payroll: stub details: %w", err)
		}
		defer byType.Close()
		for byType.Next() {
			var id, typ string
			var amt decimal.Decimal
			if err := byType.Scan(&id, &typ, &amt); err != nil {
				return PayStubs{}, err
			}
			if y := ytds[id]; y != nil {
				q.into(y)[typ] = amt
			}
		}
		if err := byType.Err(); err != nil {
			return PayStubs{}, err
		}
	}

	for _, l := range r.Lines {
		e, err := s.GetEmployee(ctx, tx, l.EmployeeID)
		if err != nil {
			return PayStubs{}, err
		}
		city := strings.TrimSpace(strings.Join(strings.Fields(e.City+" "+e.AddressRegion+" "+e.PostalCode), " "))
		st := PayStub{Line: l, JobTitle: e.JobTitle, Address: strings.Trim(e.AddressLine+"\n"+city, "\n")}
		if y := ytds[l.EmployeeID]; y != nil {
			st.YTD = *y
		}
		out.Stubs = append(out.Stubs, st)
	}
	return out, nil
}
