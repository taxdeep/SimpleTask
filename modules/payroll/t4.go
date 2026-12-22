package payroll

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"citus/core/audit"
	"citus/core/platform"
	"citus/modules/payroll/calc"
)

// T4Data is one T4 slip: an employee's year in one province of employment.
// Field comments give the box.
type T4Data struct {
	EmployeeNo  string `json:"employee_no"`
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name"`
	AddressLine string `json:"address_line"`
	City        string `json:"city"`
	Region      string `json:"region"`
	PostalCode  string `json:"postal_code"`

	Province    string          `json:"province"`     // 10
	CPPExempt   bool            `json:"cpp_exempt"`   // 28
	EIExempt    bool            `json:"ei_exempt"`    // 28
	DentalCode  int             `json:"dental_code"`  // 45
	Income      decimal.Decimal `json:"income"`       // 14
	CPP         decimal.Decimal `json:"cpp"`          // 16
	CPP2        decimal.Decimal `json:"cpp2"`         // 16A
	EI          decimal.Decimal `json:"ei"`           // 18
	RPP         decimal.Decimal `json:"rpp"`          // 20
	Tax         decimal.Decimal `json:"tax"`          // 22
	Insurable   decimal.Decimal `json:"insurable"`    // 24
	Pensionable decimal.Decimal `json:"pensionable"`  // 26
	UnionDues   decimal.Decimal `json:"union_dues"`   // 44
	Donations   decimal.Decimal `json:"donations"`    // 46
	RPPNumber   string          `json:"rpp_number"`   // 50
	PensionAdj  decimal.Decimal `json:"pension_adj"`  // 52
	Other       []T4Other       `json:"other"`        // the "Other information" area
	EmployerCPP decimal.Decimal `json:"employer_cpp"` // for the summary only
	EmployerC2  decimal.Decimal `json:"employer_cpp2"`
	EmployerEI  decimal.Decimal `json:"employer_ei"`
}

// T4Other is a code and amount of the slip's "Other information" area.
type T4Other struct {
	Code   string          `json:"code"`
	Amount decimal.Decimal `json:"amount"`
}

// T4Slip is a slip on screen: its data and how it stands with the CRA.
type T4Slip struct {
	EmployeeID string `json:"employee_id"`
	SINLast3   string `json:"sin_last3"`
	SIN        string `json:"sin,omitempty"` // only on slips asked for to print
	T4Data
	// Status is new (never filed), filed, changed (since it was filed) or
	// removed (filed, but nothing to report any more).
	Status      string         `json:"status"`
	Issues      []Issue        `json:"issues"`
	Adjustments []T4Adjustment `json:"adjustments"`
}

const (
	slipNew     = "new"
	slipFiled   = "filed"
	slipChanged = "changed"
	slipRemoved = "removed"
)

// T4Adjustment adds an amount to a box, or reports a code of the "Other
// information" area.
type T4Adjustment struct {
	Box    string          `json:"box"`
	Amount decimal.Decimal `json:"amount"`
}

// T4Totals is the T4 Summary.
type T4Totals struct {
	Slips       int             `json:"slips"`         // 88
	Income      decimal.Decimal `json:"income"`        // 14
	CPP         decimal.Decimal `json:"cpp"`           // 16
	CPP2        decimal.Decimal `json:"cpp2"`          // 16A
	EI          decimal.Decimal `json:"ei"`            // 18
	RPP         decimal.Decimal `json:"rpp"`           // 20
	Tax         decimal.Decimal `json:"tax"`           // 22
	PensionAdj  decimal.Decimal `json:"pension_adj"`   // 52
	EmployerCPP decimal.Decimal `json:"employer_cpp"`  // 27
	EmployerC2  decimal.Decimal `json:"employer_cpp2"` // 27A
	EmployerEI  decimal.Decimal `json:"employer_ei"`   // 19
	Total       decimal.Decimal `json:"total"`         // 80
	Remitted    decimal.Decimal `json:"remitted"`      // 82, recorded remittances
}

func t4Totals(slips []T4Data) T4Totals {
	t := T4Totals{Slips: len(slips)}
	for _, s := range slips {
		t.Income, t.CPP, t.CPP2 = t.Income.Add(s.Income), t.CPP.Add(s.CPP), t.CPP2.Add(s.CPP2)
		t.EI, t.RPP, t.Tax = t.EI.Add(s.EI), t.RPP.Add(s.RPP), t.Tax.Add(s.Tax)
		t.PensionAdj = t.PensionAdj.Add(s.PensionAdj)
		t.EmployerCPP, t.EmployerC2 = t.EmployerCPP.Add(s.EmployerCPP), t.EmployerC2.Add(s.EmployerC2)
		t.EmployerEI = t.EmployerEI.Add(s.EmployerEI)
	}
	t.Total = t.CPP.Add(t.CPP2).Add(t.EI).Add(t.Tax).Add(t.EmployerCPP).Add(t.EmployerC2).Add(t.EmployerEI)
	return t
}

// T4Return is a tax year's slips, summary and filing history.
type T4Return struct {
	Year      int        `json:"year"`
	Due       string     `json:"due"`
	Slips     []T4Slip   `json:"slips"`
	Totals    T4Totals   `json:"totals"`
	Issues    []Issue    `json:"issues"`
	Filings   []T4Filing `json:"filings"`
	Boxes     []string   `json:"boxes"`     // what an adjustment can be for
	NotNeeded []string   `json:"no_slip"`   // employees paid too little to need one
	Employer  string     `json:"employer"`  // legal name
	ByMandate bool       `json:"mandatory"` // more than five slips: must be filed electronically
}

// t4Codes are the "Other information" codes offered, with their element in
// the CRA's XML schema.
var t4Codes = []struct{ code, element string }{
	{"30", "hm_brd_lodg_amt"}, {"31", "spcl_wrk_site_amt"}, {"32", "prscb_zn_trvl_amt"},
	{"33", "med_trvl_amt"}, {"34", "prsnl_vhcl_amt"}, {"36", "low_int_loan_amt"},
	{"40", "oth_tx_ben_amt"}, {"42", "empt_cmsn_amt"}, {"66", "elg_rtir_amt"},
	{"67", "nelg_rtir_amt"}, {"77", "cmpn_rpay_empr_amt"}, {"85", "epaid_hlth_pln_amt"},
	{"87", "vlntr_emergencyworker_xmpt_amt"}, {"96", "elg_prsnl_spprt_wrkr_inc_amt"},
}

// t4Boxes are the boxes an adjustment can change.
var t4Boxes = []string{"14", "20", "44", "46", "52"}

func adjustable() []string {
	out := slices.Clone(t4Boxes)
	for _, c := range t4Codes {
		out = append(out, c.code)
	}
	return out
}

const (
	maxOtherCodes = 6   // the "Other information" area
	minT4Income   = 500 // no slip needed up to here if nothing was deducted
)

// t4Due is the last day of February after the year, moved off a day off.
func t4Due(year int) string { return iso(nextBusinessDay(day(year+1, time.March, 0))) }

// GetT4 works out a tax year's T4 return from the finalized pay runs paid in
// it, the opening amounts and the adjustments.
func (s *Service) GetT4(ctx context.Context, tx platform.Tx, year int) (T4Return, error) {
	if err := checkYear(year); err != nil {
		return T4Return{}, err
	}
	book, err := calc.BookFor(day(year, time.December, 31))
	if err != nil || book.Effective.Year() != year {
		return T4Return{}, fail("t4.no_rates", "no CRA payroll tables for %d", year)
	}
	employer, err := s.GetFilingDetails(ctx, tx)
	if err != nil {
		return T4Return{}, err
	}
	out := T4Return{Year: year, Due: t4Due(year), Employer: employer.LegalName, Boxes: adjustable(),
		Issues: employer.issues(), NotNeeded: []string{}}
	if employer.ContactEmail == "" {
		out.Issues = append(out.Issues, Issue{Level: levelError, Code: "no_contact_email"})
	}

	slips, err := s.t4Amounts(ctx, tx, year, book, employer.RPPNumber)
	if err != nil {
		return T4Return{}, err
	}
	filed, err := s.filedSlips(ctx, tx, year)
	if err != nil {
		return T4Return{}, err
	}
	out.Slips = []T4Slip{}
	for _, x := range slips {
		k := slipKey{x.EmployeeID, x.Province}
		f, wasFiled := filed[k]
		if !x.needed() {
			if !wasFiled {
				out.NotNeeded = append(out.NotNeeded, x.FirstName+" "+x.LastName)
			}
			continue
		}
		delete(filed, k)
		if x.Status = slipNew; wasFiled {
			x.Status = slipFiled
			same, err := s.sameSlip(ctx, tx, x, f)
			if err != nil {
				return T4Return{}, err
			}
			if !same {
				x.Status = slipChanged
			}
		}
		out.Slips = append(out.Slips, x)
	}
	for k, f := range filed {
		out.Slips = append(out.Slips, T4Slip{EmployeeID: k.employee, T4Data: f.data, Status: slipRemoved, Issues: []Issue{}})
	}
	slices.SortStableFunc(out.Slips, func(a, b T4Slip) int {
		return strings.Compare(a.LastName+"\x00"+a.FirstName+"\x00"+a.EmployeeNo+a.Province,
			b.LastName+"\x00"+b.FirstName+"\x00"+b.EmployeeNo+b.Province)
	})

	var live []T4Data
	for _, x := range out.Slips {
		if x.Status != slipRemoved {
			live = append(live, x.T4Data)
		}
	}
	out.Totals, out.ByMandate = t4Totals(live), len(live) > 5
	paid, err := s.payments(ctx, tx, year)
	if err != nil {
		return T4Return{}, err
	}
	for _, p := range paid {
		out.Totals.Remitted = out.Totals.Remitted.Add(p.Amount)
	}

	var drafts int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM payroll.runs
		WHERE company_id = $1 AND status = 'draft' AND EXTRACT(YEAR FROM pay_date) = $2`,
		string(tx.CompanyID()), year).Scan(&drafts); err != nil {
		return T4Return{}, fmt.Errorf("payroll: count draft runs: %w", err)
	}
	if drafts > 0 {
		out.Issues = append(out.Issues, Issue{Level: levelWarning, Code: "draft_runs", Detail: fmt.Sprint(drafts)})
	}
	if time.Now().Before(day(year+1, time.January, 1)) {
		out.Issues = append(out.Issues, Issue{Level: levelWarning, Code: "year_open"})
	}
	out.Filings, err = s.t4Filings(ctx, tx, year)
	return out, err
}

// needed: a slip is due when anything was deducted, or for more than $500.
func (x T4Slip) needed() bool {
	d := x.T4Data
	for _, v := range []decimal.Decimal{d.CPP, d.CPP2, d.EI, d.Tax, d.RPP, d.PensionAdj} {
		if v.IsPositive() {
			return true
		}
	}
	total := d.Income
	for _, o := range d.Other {
		if o.Code == "66" || o.Code == "67" { // retiring allowances are not in box 14
			total = total.Add(o.Amount)
		}
	}
	return total.GreaterThan(decimal.NewFromInt(minT4Income))
}

// t4Amounts adds up every employee's year, one slip per province of
// employment.
func (s *Service) t4Amounts(ctx context.Context, tx platform.Tx, year int, book calc.Book, rppNumber string) ([]T4Slip, error) {
	cid := string(tx.CompanyID())
	emps := map[string]Employee{}
	all, err := s.ListEmployees(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, e := range all {
		emps[e.ID] = e
	}

	var order []string // employees, in the order found
	byEmp := map[string][]*T4Slip{}
	slip := func(id, province string) *T4Slip {
		if province == "" {
			province = emps[id].Province
		}
		for _, x := range byEmp[id] {
			if x.Province == province {
				return x
			}
		}
		if len(byEmp[id]) == 0 {
			order = append(order, id)
		}
		e := emps[id]
		x := &T4Slip{EmployeeID: id, SINLast3: e.SINLast3, Issues: []Issue{}, Adjustments: []T4Adjustment{},
			T4Data: T4Data{EmployeeNo: e.EmployeeNo, FirstName: e.FirstName, LastName: e.LastName,
				AddressLine: e.AddressLine, City: e.City, Region: e.AddressRegion, PostalCode: e.PostalCode,
				Province: province, Other: []T4Other{}}}
		if e.DentalCode != nil {
			x.DentalCode = *e.DentalCode
		}
		byEmp[id] = append(byEmp[id], x)
		return x
	}

	const paid = `payroll.run_lines l JOIN payroll.runs r ON r.id = l.run_id
		WHERE l.company_id = $1 AND r.status = 'finalized' AND EXTRACT(YEAR FROM r.pay_date) = $2`
	err = each(ctx, tx, `
		SELECT l.employee_id::text, l.province, SUM(l.gross), SUM(l.cpp), SUM(l.cpp2), SUM(l.ei),
		       SUM(l.federal_tax + l.provincial_tax), SUM(l.insurable), SUM(l.pensionable),
		       SUM(l.employer_cpp), SUM(l.employer_cpp2), SUM(l.employer_ei)
		FROM `+paid+` GROUP BY l.employee_id, l.province ORDER BY MIN(r.pay_date), l.province`,
		[]any{cid, year}, func(r scanner) error {
			var id, province string
			var d T4Data
			if err := r.Scan(&id, &province, &d.Income, &d.CPP, &d.CPP2, &d.EI, &d.Tax, &d.Insurable,
				&d.Pensionable, &d.EmployerCPP, &d.EmployerC2, &d.EmployerEI); err != nil {
				return err
			}
			slip(id, province).add(d)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("payroll: t4 pay: %w", err)
	}
	// Paid before payroll ran here: the opening amounts have no province, so
	// they go with the first one. The employer's share follows from the
	// employee's.
	err = each(ctx, tx, `
		SELECT employee_id::text, gross, cpp, cpp2, ei, federal_tax + provincial_tax, insurable, pensionable
		FROM payroll.ytd_openings WHERE company_id = $1 AND tax_year = $2`,
		[]any{cid, year}, func(r scanner) error {
			var id string
			var d T4Data
			if err := r.Scan(&id, &d.Income, &d.CPP, &d.CPP2, &d.EI, &d.Tax, &d.Insurable, &d.Pensionable); err != nil {
				return err
			}
			d.EmployerCPP, d.EmployerC2 = d.CPP, d.CPP2
			d.EmployerEI = round2(d.EI.Mul(book.EI.EmployerFactor))
			province := ""
			if len(byEmp[id]) > 0 {
				province = byEmp[id][0].Province
			}
			slip(id, province).add(d)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("payroll: t4 openings: %w", err)
	}
	err = each(ctx, tx, `
		SELECT l.employee_id::text, l.province, x.type, SUM(x.amount)
		FROM payroll.run_deductions x JOIN `+strings.Replace(paid, "WHERE", "ON l.id = x.line_id WHERE", 1)+`
		  AND x.type IN ('rpp', 'union_dues') GROUP BY 1, 2, 3`,
		[]any{cid, year}, func(r scanner) error {
			var id, province, typ string
			var amt decimal.Decimal
			if err := r.Scan(&id, &province, &typ, &amt); err != nil {
				return err
			}
			if typ == "rpp" {
				slip(id, province).add(T4Data{RPP: amt})
			} else {
				slip(id, province).add(T4Data{UnionDues: amt})
			}
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("payroll: t4 deductions: %w", err)
	}
	err = each(ctx, tx, `
		SELECT l.employee_id::text, l.province, SUM(x.amount)
		FROM payroll.run_earnings x JOIN `+strings.Replace(paid, "WHERE", "ON l.id = x.line_id WHERE", 1)+`
		  AND x.type IN ('commission', 'commission_irregular') GROUP BY 1, 2`,
		[]any{cid, year}, func(r scanner) error {
			var id, province string
			var amt decimal.Decimal
			if err := r.Scan(&id, &province, &amt); err != nil {
				return err
			}
			slip(id, province).addOther("42", amt)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("payroll: t4 commissions: %w", err)
	}

	adj := map[string][]T4Adjustment{}
	err = each(ctx, tx, `SELECT employee_id::text, box, amount FROM payroll.t4_adjustments
		WHERE company_id = $1 AND tax_year = $2 ORDER BY box`,
		[]any{cid, year}, func(r scanner) error {
			var id string
			var a T4Adjustment
			if err := r.Scan(&id, &a.Box, &a.Amount); err != nil {
				return err
			}
			slip(id, "") // an adjustment alone can call for a slip
			adj[id] = append(adj[id], a)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("payroll: t4 adjustments: %w", err)
	}

	var out []T4Slip
	for _, id := range order {
		slips := byEmp[id]
		if len(adj[id]) > 0 {
			// On the slip with the most income.
			main := slips[0]
			for _, x := range slips[1:] {
				if x.Income.GreaterThan(main.Income) {
					main = x
				}
			}
			main.Adjustments = adj[id]
			for _, a := range adj[id] {
				main.adjust(a)
			}
		}
		// The yearly maximums are the employee's, not the slip's.
		insurable, pensionable := book.EI.MaxInsurable, book.CPP.YAMPE
		var ei, eiBase decimal.Decimal
		for _, x := range slips {
			// Exempt means nothing at all was subject to it, not that the maximum
			// was reached, so look before capping.
			x.CPPExempt = x.Income.IsPositive() && x.Pensionable.IsZero() && x.CPP.IsZero() && x.CPP2.IsZero()
			x.EIExempt = x.Income.IsPositive() && x.Insurable.IsZero() && x.EI.IsZero()
			x.Insurable = decimal.Min(x.Insurable, insurable)
			x.Pensionable = decimal.Min(x.Pensionable, pensionable)
			insurable, pensionable = insurable.Sub(x.Insurable), pensionable.Sub(x.Pensionable)
			ei, eiBase = ei.Add(x.EI), eiBase.Add(x.Insurable)
			if x.RPP.IsPositive() || x.PensionAdj.IsPositive() {
				x.RPPNumber = rppNumber
			}
			x.finish(emps[id])
		}
		want := decimal.Min(round2(eiBase.Mul(book.EI.Rate)), book.EI.MaxPremium)
		if ei.Sub(want).Abs().GreaterThan(decimal.NewFromInt(1)) {
			slips[0].Issues = append(slips[0].Issues, Issue{Level: levelWarning, Code: "ei_mismatch",
				Detail: ei.StringFixed(2) + " / " + want.StringFixed(2)})
		}
		for _, x := range slips {
			out = append(out, *x)
		}
	}
	return out, nil
}

// each runs a query and calls fn for every row.
func each(ctx context.Context, tx platform.Tx, q string, args []any, fn func(scanner) error) error {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (x *T4Slip) add(d T4Data) {
	for _, p := range []struct {
		to  *decimal.Decimal
		amt decimal.Decimal
	}{
		{&x.Income, d.Income}, {&x.CPP, d.CPP}, {&x.CPP2, d.CPP2}, {&x.EI, d.EI}, {&x.RPP, d.RPP},
		{&x.Tax, d.Tax}, {&x.Insurable, d.Insurable}, {&x.Pensionable, d.Pensionable},
		{&x.UnionDues, d.UnionDues}, {&x.EmployerCPP, d.EmployerCPP}, {&x.EmployerC2, d.EmployerC2},
		{&x.EmployerEI, d.EmployerEI},
	} {
		*p.to = p.to.Add(p.amt)
	}
}

func (x *T4Slip) addOther(code string, amt decimal.Decimal) {
	for i := range x.Other {
		if x.Other[i].Code == code {
			x.Other[i].Amount = x.Other[i].Amount.Add(amt)
			return
		}
	}
	x.Other = append(x.Other, T4Other{Code: code, Amount: amt})
}

func (x *T4Slip) adjust(a T4Adjustment) {
	switch a.Box {
	case "14":
		x.Income = x.Income.Add(a.Amount)
	case "20":
		x.RPP = x.RPP.Add(a.Amount)
	case "44":
		x.UnionDues = x.UnionDues.Add(a.Amount)
	case "46":
		x.Donations = x.Donations.Add(a.Amount)
	case "52":
		x.PensionAdj = x.PensionAdj.Add(a.Amount)
	default:
		x.addOther(a.Box, a.Amount)
	}
}

// finish drops empty codes and checks the slip.
func (x *T4Slip) finish(e Employee) {
	x.Other = slices.DeleteFunc(x.Other, func(o T4Other) bool { return o.Amount.IsZero() })
	slices.SortFunc(x.Other, func(a, b T4Other) int { return strings.Compare(a.Code, b.Code) })

	add := func(level, code, detail string) {
		x.Issues = append(x.Issues, Issue{Level: level, Code: code, Detail: detail})
	}
	for _, v := range []string{x.FirstName, x.LastName, x.AddressLine, x.City} {
		if !latin(v) {
			add(levelError, "not_latin", v)
		}
	}
	if x.DentalCode == 0 {
		add(levelError, "no_dental_code", "")
	}
	if len(x.Other) > maxOtherCodes {
		add(levelError, "too_many_codes", "")
	}
	amounts := []decimal.Decimal{x.Income, x.RPP, x.UnionDues, x.Donations, x.PensionAdj}
	for _, o := range x.Other {
		amounts = append(amounts, o.Amount)
	}
	if slices.ContainsFunc(amounts, decimal.Decimal.IsNegative) {
		add(levelError, "negative_box", "")
	}
	if e.SINLast3 == "" {
		add(levelWarning, "no_sin", "")
	}
	if x.AddressLine == "" || x.City == "" || x.Region == "" || x.PostalCode == "" {
		add(levelWarning, "no_address", "")
	}
	if x.RPP.IsPositive() && x.RPPNumber == "" {
		add(levelWarning, "no_rpp_number", "")
	}
}

// SetT4Adjustments replaces an employee's adjustments for a tax year.
func (s *Service) SetT4Adjustments(ctx context.Context, tx platform.Tx, year int, employeeID string, in []T4Adjustment) (T4Return, error) {
	if err := checkYear(year); err != nil {
		return T4Return{}, err
	}
	if _, err := s.GetEmployee(ctx, tx, employeeID); err != nil {
		return T4Return{}, err
	}
	cid := string(tx.CompanyID())
	if _, err := tx.ExecContext(ctx, `DELETE FROM payroll.t4_adjustments
		WHERE company_id = $1 AND employee_id = $2 AND tax_year = $3`, cid, employeeID, year); err != nil {
		return T4Return{}, fmt.Errorf("payroll: clear t4 adjustments: %w", err)
	}
	seen := map[string]bool{}
	for _, a := range in {
		if a.Amount.IsZero() {
			continue
		}
		switch {
		case !slices.Contains(adjustable(), a.Box):
			return T4Return{}, fail("t4.bad_box", "box %s cannot be adjusted", a.Box)
		case seen[a.Box]:
			return T4Return{}, fail("t4.duplicate_box", "box %s is listed twice", a.Box)
		case !validMoney(a.Amount.Abs()):
			return T4Return{}, fail("t4.bad_amount", "amounts take at most two decimals")
		}
		seen[a.Box] = true
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO payroll.t4_adjustments (company_id, employee_id, tax_year, box, amount)
			VALUES ($1, $2, $3, $4, $5)`, cid, employeeID, year, a.Box, a.Amount.String()); err != nil {
			return T4Return{}, fmt.Errorf("payroll: save t4 adjustment: %w", err)
		}
	}
	return s.GetT4(ctx, tx, year)
}

// T4Print is what printing slips needs.
type T4Print struct {
	Year     int      `json:"year"`
	Employer string   `json:"employer"` // name and address, lines separated by \n
	Slips    []T4Slip `json:"slips"`
}

// PrintT4 returns the slips of a year with full SINs, for the employees'
// copies: of the given employees, or of everyone. It is audited.
func (s *Service) PrintT4(ctx context.Context, tx platform.Tx, year int, employeeIDs []string) (T4Print, error) {
	ret, err := s.GetT4(ctx, tx, year)
	if err != nil {
		return T4Print{}, err
	}
	d, err := s.GetFilingDetails(ctx, tx)
	if err != nil {
		return T4Print{}, err
	}
	postal := d.PostalCode
	if len(postal) == 6 { // stored without the space
		postal = postal[:3] + " " + postal[3:]
	}
	out := T4Print{Year: year, Slips: []T4Slip{}, Employer: strings.Trim(d.LegalName+"\n"+d.AddressLine+"\n"+
		strings.TrimSpace(strings.Join(strings.Fields(d.City+" "+d.Region+" "+postal), " ")), "\n")}
	var ids []string
	for _, x := range ret.Slips {
		if x.Status == slipRemoved || (len(employeeIDs) > 0 && !slices.Contains(employeeIDs, x.EmployeeID)) {
			continue
		}
		if x.SIN, err = s.sin(ctx, tx, x.EmployeeID); err != nil {
			return T4Print{}, err
		}
		ids = append(ids, x.EmployeeID)
		out.Slips = append(out.Slips, x)
	}
	return out, s.audit.Record(ctx, tx, audit.Entry{Action: "payroll.t4.print", Entity: "payroll.t4",
		EntityID: fmt.Sprint(year), After: map[string]any{"employees": ids}})
}

// ── Filings ─────────────────────────────────────────────────────────────────

// T4Filing is a T4 file: prepared, then filed with the CRA.
type T4Filing struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`   // original | amended
	Status       string   `json:"status"` // prepared | filed
	Note         string   `json:"note"`
	FiledOn      string   `json:"filed_on"`
	Confirmation string   `json:"confirmation"`
	CreatedAt    string   `json:"created_at"`
	Totals       T4Totals `json:"totals"`
	Cancelled    int      `json:"cancelled"` // slips it cancels

	year, seq int
	employer  FilingDetails
	slips     []filedSlip
}

const (
	kindOriginal = "original"
	kindAmended  = "amended"

	filingPrepared = "prepared"
	filingFiled    = "filed"
)

type slipKey struct{ employee, province string }

// filedSlip is a slip as it is in a T4 file.
type filedSlip struct {
	slipKey
	action string // O original, A amended, C cancelled
	data   T4Data
	sealed []byte
	filing string
}

func t4SINContext(tx platform.Tx, filingID string, k slipKey) string {
	return "payroll.t4_filed_slips.sin:" + string(tx.CompanyID()) + ":" + filingID + ":" + k.employee + ":" + k.province
}

// t4Filings returns a year's files, newest first, with their slips.
func (s *Service) t4Filings(ctx context.Context, tx platform.Tx, year int) ([]T4Filing, error) {
	return s.readFilings(ctx, tx, `tax_year = $2`, year)
}

func (s *Service) readFilings(ctx context.Context, tx platform.Tx, where string, arg any) ([]T4Filing, error) {
	out := []T4Filing{}
	err := each(ctx, tx, `
		SELECT id::text, tax_year, kind, status, note, employer, COALESCE(filed_on::text, ''), confirmation,
		       seq, created_at::text
		FROM payroll.t4_filings WHERE company_id = $1 AND `+where+` ORDER BY tax_year, seq DESC`,
		[]any{string(tx.CompanyID()), arg}, func(r scanner) error {
			var f T4Filing
			var employer []byte
			if err := r.Scan(&f.ID, &f.year, &f.Kind, &f.Status, &f.Note, &employer, &f.FiledOn,
				&f.Confirmation, &f.seq, &f.CreatedAt); err != nil {
				return err
			}
			out = append(out, f)
			return json.Unmarshal(employer, &out[len(out)-1].employer)
		})
	if err != nil {
		return nil, fmt.Errorf("payroll: read t4 filings: %w", err)
	}
	for i := range out {
		f := &out[i]
		var data []T4Data
		err := each(ctx, tx, `
			SELECT employee_id::text, province, action, data, sin_enc FROM payroll.t4_filed_slips
			WHERE company_id = $1 AND filing_id = $2 ORDER BY data->>'last_name', data->>'first_name', province`,
			[]any{string(tx.CompanyID()), f.ID}, func(r scanner) error {
				x := filedSlip{filing: f.ID}
				var raw []byte
				if err := r.Scan(&x.employee, &x.province, &x.action, &raw, &x.sealed); err != nil {
					return err
				}
				if err := json.Unmarshal(raw, &x.data); err != nil {
					return err
				}
				if x.action == "C" {
					f.Cancelled++
				}
				f.slips, data = append(f.slips, x), append(data, x.data)
				return nil
			})
		if err != nil {
			return nil, fmt.Errorf("payroll: read filed slips: %w", err)
		}
		f.Totals = t4Totals(data)
	}
	return out, nil
}

// filedSlips returns what the CRA has now: each slip as last filed, without
// the cancelled ones.
func (s *Service) filedSlips(ctx context.Context, tx platform.Tx, year int) (map[slipKey]filedSlip, error) {
	fs, err := s.t4Filings(ctx, tx, year)
	if err != nil {
		return nil, err
	}
	out := map[slipKey]filedSlip{}
	for _, f := range slices.Backward(fs) { // oldest first
		if f.Status != filingFiled {
			continue
		}
		for _, x := range f.slips {
			if out[x.slipKey] = x; x.action == "C" {
				delete(out, x.slipKey)
			}
		}
	}
	return out, nil
}

// sameSlip compares a slip with what was filed. The CRA wants no amendment
// for a change of address alone, and has no use for our employee number.
func (s *Service) sameSlip(ctx context.Context, tx platform.Tx, x T4Slip, f filedSlip) (bool, error) {
	a, b := x.T4Data, f.data
	for _, d := range []*T4Data{&a, &b} {
		d.EmployeeNo, d.AddressLine, d.City, d.Region, d.PostalCode = "", "", "", "", ""
	}
	ja, err := json.Marshal(a)
	if err != nil {
		return false, err
	}
	jb, err := json.Marshal(b)
	if err != nil {
		return false, err
	}
	if string(ja) != string(jb) {
		return false, nil
	}
	now, err := s.sin(ctx, tx, x.EmployeeID)
	if err != nil {
		return false, err
	}
	then, err := s.openSIN(f.sealed, t4SINContext(tx, f.filing, f.slipKey))
	return now == then, err
}

// PrepareT4 freezes the slips to send in one file: those never filed
// (original), or those changed or gone since (amended). The CRA takes the two
// kinds in separate files, and in an amended one only the slips that change.
func (s *Service) PrepareT4(ctx context.Context, tx platform.Tx, year int, kind, note string) (T4Return, error) {
	if kind != kindOriginal && kind != kindAmended {
		return T4Return{}, fail("t4.bad_kind", "a T4 return is original or amended")
	}
	note = strings.TrimSpace(note)
	if len(note) > 2000 || !latin(note) {
		return T4Return{}, fail("t4.bad_note", "the note takes at most 2000 letters of the Latin alphabet")
	}
	if kind == kindAmended && note == "" {
		return T4Return{}, fail("t4.note_required", "say why the return is amended")
	}
	if err := serialize(ctx, tx); err != nil {
		return T4Return{}, err
	}
	ret, err := s.GetT4(ctx, tx, year)
	if err != nil {
		return T4Return{}, err
	}
	seq := 1
	for _, f := range ret.Filings {
		if f.Status == filingPrepared {
			return T4Return{}, fail("t4.already_prepared", "a T4 file is already prepared; mark it as filed or discard it first")
		}
		seq = max(seq, f.seq+1)
	}
	blocked := hasErrors(ret.Issues)
	actions := map[string]string{slipNew: "O"}
	if kind == kindAmended {
		actions = map[string]string{slipChanged: "A", slipRemoved: "C"}
	}
	var pick []T4Slip
	for _, x := range ret.Slips {
		if actions[x.Status] != "" {
			pick = append(pick, x)
			blocked = blocked || hasErrors(x.Issues)
		}
	}
	if len(pick) == 0 {
		return T4Return{}, fail("t4.nothing_to_file", "there are no slips to file")
	}
	if blocked {
		return T4Return{}, fail("t4.has_errors", "fix the errors listed on the T4 return first")
	}

	employer, err := s.GetFilingDetails(ctx, tx)
	if err != nil {
		return T4Return{}, err
	}
	raw, err := json.Marshal(employer)
	if err != nil {
		return T4Return{}, err
	}
	filed, err := s.filedSlips(ctx, tx, year)
	if err != nil {
		return T4Return{}, err
	}
	cid := string(tx.CompanyID())
	var id string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO payroll.t4_filings (company_id, tax_year, kind, note, employer, seq, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7,'')::uuid) RETURNING id::text`,
		cid, year, kind, note, string(raw), seq, string(tx.UserID())).Scan(&id); err != nil {
		return T4Return{}, fmt.Errorf("payroll: save t4 filing: %w", err)
	}
	for _, x := range pick {
		k := slipKey{x.EmployeeID, x.Province}
		var sin string
		if x.Status == slipRemoved { // cancelled exactly as it was filed
			sin, err = s.openSIN(filed[k].sealed, t4SINContext(tx, filed[k].filing, k))
		} else {
			sin, err = s.sin(ctx, tx, x.EmployeeID)
		}
		if err != nil {
			return T4Return{}, err
		}
		var sealed []byte
		if sin != "" {
			if sealed, err = s.cipher.Seal(sin, t4SINContext(tx, id, k)); err != nil {
				return T4Return{}, fmt.Errorf("payroll: encrypt sin: %w", err)
			}
		}
		data, err := json.Marshal(x.T4Data)
		if err != nil {
			return T4Return{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO payroll.t4_filed_slips (company_id, filing_id, employee_id, province, action, data, sin_enc)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			cid, id, k.employee, k.province, actions[x.Status], string(data), sealed); err != nil {
			return T4Return{}, fmt.Errorf("payroll: save filed slip: %w", err)
		}
	}
	return s.GetT4(ctx, tx, year)
}

func (s *Service) t4Filing(ctx context.Context, tx platform.Tx, id string) (T4Filing, error) {
	if isUUID(id) {
		fs, err := s.readFilings(ctx, tx, `id = $2`, id)
		if err != nil {
			return T4Filing{}, err
		}
		if len(fs) == 1 {
			return fs[0], nil
		}
	}
	return T4Filing{}, fail("t4.filing_not_found", "T4 file not found")
}

// MarkT4Filed records that a prepared file was sent, on which day and with
// which confirmation number. An empty day takes that back.
func (s *Service) MarkT4Filed(ctx context.Context, tx platform.Tx, id, filedOn, confirmation string) (T4Return, error) {
	if err := serialize(ctx, tx); err != nil {
		return T4Return{}, err
	}
	f, err := s.latestFiling(ctx, tx, id)
	if err != nil {
		return T4Return{}, err
	}
	confirmation = strings.TrimSpace(confirmation)
	if len(confirmation) > 100 {
		return T4Return{}, fail("t4.bad_confirmation", "the confirmation number is too long")
	}
	status := filingFiled
	if filedOn == "" {
		status, confirmation = filingPrepared, ""
	} else if _, err := parseDate(filedOn, "filing date"); err != nil {
		return T4Return{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE payroll.t4_filings SET status = $3, filed_on = NULLIF($4,'')::date, confirmation = $5
		WHERE company_id = $1 AND id = $2`, string(tx.CompanyID()), id, status, filedOn, confirmation); err != nil {
		return T4Return{}, fmt.Errorf("payroll: mark t4 filed: %w", err)
	}
	return s.GetT4(ctx, tx, f.year)
}

// latestFiling returns a file if no later one of its year depends on it.
func (s *Service) latestFiling(ctx context.Context, tx platform.Tx, id string) (T4Filing, error) {
	f, err := s.t4Filing(ctx, tx, id)
	if err != nil {
		return f, err
	}
	all, err := s.t4Filings(ctx, tx, f.year)
	if err != nil {
		return f, err
	}
	if all[0].ID != f.ID {
		return f, fail("t4.not_latest", "a later T4 file of that year was prepared after this one")
	}
	return f, nil
}

// DiscardT4 deletes a prepared file that was not sent.
func (s *Service) DiscardT4(ctx context.Context, tx platform.Tx, id string) (T4Return, error) {
	f, err := s.t4Filing(ctx, tx, id)
	if err != nil {
		return T4Return{}, err
	}
	if f.Status != filingPrepared {
		return T4Return{}, fail("t4.already_filed", "the file is marked as filed and cannot be discarded")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM payroll.t4_filings WHERE company_id = $1 AND id = $2`,
		string(tx.CompanyID()), id); err != nil {
		return T4Return{}, fmt.Errorf("payroll: discard t4: %w", err)
	}
	return s.GetT4(ctx, tx, f.year)
}

// T4XML writes the file to upload to the CRA. It holds full SINs, so each
// download is audited.
func (s *Service) T4XML(ctx context.Context, tx platform.Tx, id string) (Download, error) {
	f, err := s.t4Filing(ctx, tx, id)
	if err != nil {
		return Download{}, err
	}
	sins := make([]string, len(f.slips))
	for i, x := range f.slips {
		if sins[i], err = s.openSIN(x.sealed, t4SINContext(tx, f.ID, x.slipKey)); err != nil {
			return Download{}, err
		}
	}
	body, err := t4XML(f, sins)
	if err != nil {
		return Download{}, err
	}
	return Download{Name: fmt.Sprintf("T4_%d_%s_%d.xml", f.year, f.Kind, f.seq), Type: "application/xml", Body: body},
		s.audit.Record(ctx, tx, audit.Entry{Action: "payroll.t4.download", Entity: "payroll.t4_filings", EntityID: id})
}

// Download is a file for the browser to save.
type Download struct {
	Name, Type string
	Body       []byte
}
