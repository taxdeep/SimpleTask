package payroll_test

import (
	"bytes"
	"context"
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"citus/core/platform"
	"citus/modules/payroll"
)

// call runs fn in a company transaction and returns its result and error.
func call[T any](f *fixture, fn func(ctx context.Context, tx platform.Tx) (T, error)) (T, error) {
	var out T
	err := f.tx(func(ctx context.Context, tx platform.Tx) error {
		var err error
		out, err = fn(ctx, tx)
		return err
	})
	return out, err
}

func ok[T any](f *fixture) func(T, error) T {
	return func(v T, err error) T {
		f.t.Helper()
		f.must(err)
		return v
	}
}

func (f *fixture) t4() payroll.T4Return {
	f.t.Helper()
	return ok[payroll.T4Return](f)(call(f, func(ctx context.Context, tx platform.Tx) (payroll.T4Return, error) {
		return f.svc.GetT4(ctx, tx, 2026)
	}))
}

func (f *fixture) prepare(kind, note string) (payroll.T4Return, error) {
	return call(f, func(ctx context.Context, tx platform.Tx) (payroll.T4Return, error) {
		return f.svc.PrepareT4(ctx, tx, 2026, kind, note)
	})
}

func (f *fixture) markFiled(id, on string) (payroll.T4Return, error) {
	return call(f, func(ctx context.Context, tx platform.Tx) (payroll.T4Return, error) {
		return f.svc.MarkT4Filed(ctx, tx, id, on, "C-1")
	})
}

func (f *fixture) adjust(id string, as ...payroll.T4Adjustment) payroll.T4Return {
	f.t.Helper()
	return ok[payroll.T4Return](f)(call(f, func(ctx context.Context, tx platform.Tx) (payroll.T4Return, error) {
		return f.svc.SetT4Adjustments(ctx, tx, 2026, id, as)
	}))
}

func (f *fixture) xml(id string) string {
	f.t.Helper()
	d := ok[payroll.Download](f)(call(f, func(ctx context.Context, tx platform.Tx) (payroll.Download, error) {
		return f.svc.T4XML(ctx, tx, id)
	}))
	f.save(d)
	return string(d.Body)
}

// save checks the file is XML and, with CITUS_XML_OUT set, keeps it to be
// validated against the CRA's and Service Canada's schemas.
func (f *fixture) save(d payroll.Download) {
	f.t.Helper()
	f.must(xml.NewDecoder(bytes.NewReader(d.Body)).Decode(new(struct {
		XMLName xml.Name
	})))
	if dir := os.Getenv("CITUS_XML_OUT"); dir != "" {
		f.must(os.WriteFile(filepath.Join(dir, f.t.Name()+"_"+d.Name), d.Body, 0o600))
	}
}

func (f *fixture) filingDetails() payroll.FilingDetails {
	f.t.Helper()
	return ok[payroll.FilingDetails](f)(call(f, func(ctx context.Context, tx platform.Tx) (payroll.FilingDetails, error) {
		d, err := f.svc.GetFilingDetails(ctx, tx)
		if err != nil {
			return d, err
		}
		d.LegalName, d.PayrollAccount = "Payroll Books & Sons Restaurant Holdings Ltd.", "123456789 rp 0001"
		d.AddressLine, d.City, d.Region, d.PostalCode = "100 Main Street", "Vancouver", "bc", "v6b 1a1"
		d.ContactFirst, d.ContactLast, d.ContactPhone = "Ann", "Lee", "(604) 555-0100"
		d.ContactEmail, d.RPPNumber = "ann@example.com", "1234567"
		return f.svc.SaveFilingDetails(ctx, tx, d)
	}))
}

// onFile gives an employee what a T4 and an ROE need.
func onFile(e payroll.Employee, sin string) payroll.Employee {
	code := 1
	e.SIN, e.DentalCode = sin, &code
	e.AddressLine, e.City, e.AddressRegion, e.PostalCode = "1234 West Georgia Street, Unit 1501", "Vancouver", "BC", "V6E 4M3"
	return e
}

func slipOf(r payroll.T4Return, no, province string) *payroll.T4Slip {
	for i, x := range r.Slips {
		if x.EmployeeNo == no && (province == "" || x.Province == province) {
			return &r.Slips[i]
		}
	}
	return nil
}

func codes(is []payroll.Issue) []string {
	var out []string
	for _, i := range is {
		out = append(out, i.Code)
	}
	return out
}

func (f *fixture) paid(start, end, pay string, set map[string][]payroll.Earning) payroll.Run {
	f.t.Helper()
	r := f.newRun(payroll.RunInput{PeriodStart: start, PeriodEnd: end, PayDate: pay})
	for no, es := range set {
		var err error
		r, err = f.setEarnings(r, no, es...)
		f.must(err)
	}
	r, err := f.finalize(r.ID)
	f.must(err)
	return r
}

func TestT4Return(t *testing.T) {
	f := newFixture(t)
	f.filingDetails()

	// High earner on opening amounts, moves from BC to Alberta.
	mv := onFile(salaried("MV", "BC", "130000"), "546454281")
	mv.Deductions = []payroll.RecurringDeduction{{Type: "rpp", Amount: dec("100")}, {Type: "union_dues", Amount: dec("20")},
		{Type: "rrsp", Amount: dec("50")}}
	mv = f.employee(mv)
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		_, err := f.svc.SetYTDOpening(ctx, tx, mv.ID, payroll.YTDOpening{TaxYear: 2026, Gross: dec("80000"),
			Pensionable: dec("80000"), Insurable: dec("68900"), CPP: dec("4230.45"), CPP2: dec("216"),
			EI: dec("1123.07"), FederalTax: dec("9000"), ProvincialTax: dec("4000")})
		return err
	}))
	// Tips and commission; no SIN.
	wt := onFile(hourly("WT", "20", "0"), "")
	wt.SIN = ""
	f.employee(wt)
	// Under $500 with nothing deducted.
	sm := onFile(hourly("SM", "20", "0"), "")
	sm.SIN = ""
	f.employee(sm)

	f.paid("2026-10-05", "2026-10-18", "2026-10-23", map[string][]payroll.Earning{
		"WT": {{Type: "regular", Hours: dec("60"), Rate: dec("20")}, {Type: "tips", Amount: dec("300")},
			{Type: "tips_paid", Amount: dec("100")}, {Type: "commission", Amount: dec("250")},
			{Type: "reimbursement", Amount: dec("40")}},
		"SM": {{Type: "regular", Hours: dec("5"), Rate: dec("20")}},
	})
	mv = f.update(func() payroll.Employee { e := f.get(mv.ID); e.Province = "AB"; return e }())
	f.paid("2026-10-19", "2026-11-01", "2026-11-06", map[string][]payroll.Earning{"WT": nil, "SM": nil})

	r := f.t4()
	bc, ab := slipOf(r, "MV", "BC"), slipOf(r, "MV", "AB")
	if bc == nil || ab == nil {
		t.Fatalf("want a slip per province, got %+v", r.Slips)
	}
	eqd(t, "BC 14", bc.Income, "85000")
	eqd(t, "AB 14", ab.Income, "5000")
	eqd(t, "BC 24 capped", bc.Insurable, "68900")
	eqd(t, "AB 24 nothing left", ab.Insurable, "0")
	eqd(t, "BC 26 capped", bc.Pensionable, "85000")
	eqd(t, "AB 26 nothing left", ab.Pensionable, "0")
	eqd(t, "BC 16", bc.CPP, "4230.45")
	eqd(t, "BC 16A", bc.CPP2, "416") // 216 opening + 4% of the 5,000 left below 85,000
	eqd(t, "AB 16A", ab.CPP2, "0")
	eqd(t, "BC 18", bc.EI, "1123.07")
	eqd(t, "employer EI from the opening", bc.EmployerEI, "1572.30")
	eqd(t, "20 without RRSP", bc.RPP, "100")
	eqd(t, "44", bc.UnionDues, "20")
	if bc.RPPNumber != "1234567" || bc.CPPExempt || bc.EIExempt {
		t.Errorf("BC slip: rpp %q exempt %v %v", bc.RPPNumber, bc.CPPExempt, bc.EIExempt)
	}
	if ab.CPPExempt || ab.EIExempt { // at the maximum is not exempt
		t.Errorf("AB slip marked exempt: %v %v", ab.CPPExempt, ab.EIExempt)
	}
	w := slipOf(r, "WT", "")
	eqd(t, "WT 14 with every tip", w.Income, "1850")
	eqd(t, "WT 24", w.Insurable, "1850")
	if len(w.Other) != 1 || w.Other[0].Code != "42" || !w.Other[0].Amount.Equal(dec("250")) {
		t.Errorf("commissions: %+v", w.Other)
	}
	if !slices.Contains(codes(w.Issues), "no_sin") {
		t.Errorf("WT issues %v", codes(w.Issues))
	}
	if len(r.NotNeeded) != 0 {
		// EI is deducted from the first dollar, so SM does get a slip.
		t.Errorf("no slip for %v", r.NotNeeded)
	}

	// The summary ties to the general ledger: opening amounts aside, line 80 is
	// what was credited to remittances payable.
	opening := dec("4230.45").Mul(dec("2")).Add(dec("432")).Add(dec("1123.07")).Add(dec("1572.30")).Add(dec("13000"))
	eqd(t, "line 80", r.Totals.Total.Sub(opening), f.balance("2300").Neg().String())
	if r.Totals.Slips != 4 || r.Due != "2027-03-01" {
		t.Errorf("slips %d due %s", r.Totals.Slips, r.Due)
	}

	// Adjustments go on the slip with the most income.
	r = f.adjust(mv.ID, payroll.T4Adjustment{Box: "40", Amount: dec("600")}, payroll.T4Adjustment{Box: "14", Amount: dec("600")},
		payroll.T4Adjustment{Box: "52", Amount: dec("1200")}, payroll.T4Adjustment{Box: "46", Amount: dec("0")})
	bc = slipOf(r, "MV", "BC")
	eqd(t, "BC 14 adjusted", bc.Income, "85600")
	eqd(t, "BC 52", bc.PensionAdj, "1200")
	if len(bc.Other) != 1 || bc.Other[0].Code != "40" || len(bc.Adjustments) != 3 {
		t.Errorf("BC slip %+v %+v", bc.Other, bc.Adjustments)
	}
	// A file with every kind of box in it.
	full, err := f.prepare("original", "")
	f.must(err)
	doc := f.xml(full.Filings[0].ID)
	for _, want := range []string{"<oth_tx_ben_amt>600.00</oth_tx_ben_amt>", "<padj_amt>1200.00</padj_amt>",
		"<rpp_dpsp_rgst_nbr>1234567</rpp_dpsp_rgst_nbr>", "<empt_cmsn_amt>250.00</empt_cmsn_amt>",
		"<ei_insu_ern_amt>0.00</ei_insu_ern_amt>", "<empt_prov_cd>AB</empt_prov_cd>"} {
		if !strings.Contains(doc, want) {
			t.Errorf("file lacks %s", want)
		}
	}
	for _, c := range []struct {
		a    []payroll.T4Adjustment
		want string
	}{
		{[]payroll.T4Adjustment{{Box: "16", Amount: dec("1")}}, "payroll.t4.bad_box"},
		{[]payroll.T4Adjustment{{Box: "40", Amount: dec("1")}, {Box: "40", Amount: dec("2")}}, "payroll.t4.duplicate_box"},
		{[]payroll.T4Adjustment{{Box: "40", Amount: dec("1.005")}}, "payroll.t4.bad_amount"},
	} {
		_, err := call(f, func(ctx context.Context, tx platform.Tx) (payroll.T4Return, error) {
			return f.svc.SetT4Adjustments(ctx, tx, 2026, mv.ID, c.a)
		})
		f.wantCode(err, c.want)
	}
	_, err = call(f, func(ctx context.Context, tx platform.Tx) (payroll.T4Return, error) { return f.svc.GetT4(ctx, tx, 2035) })
	f.wantCode(err, "payroll.t4.no_rates")
}

func (f *fixture) get(id string) payroll.Employee {
	f.t.Helper()
	return ok[payroll.Employee](f)(call(f, func(ctx context.Context, tx platform.Tx) (payroll.Employee, error) {
		return f.svc.GetEmployee(ctx, tx, id)
	}))
}

func TestT4Filing(t *testing.T) {
	f := newFixture(t)
	a := f.employee(onFile(salaried("A1", "BC", "52000"), "546454281"))
	b := onFile(salaried("B2", "BC", "60000"), "130692544")
	b.DentalCode = nil
	b = f.employee(b)
	run := f.paid("2026-01-01", "2026-01-14", "2026-01-16", nil)

	// Nothing about the employer, and a missing dental code: no file.
	_, err := f.prepare("original", "")
	f.wantCode(err, "payroll.t4.has_errors")
	f.filingDetails()
	_, err = f.prepare("original", "")
	f.wantCode(err, "payroll.t4.has_errors")
	b = f.get(b.ID)
	two := 2
	b.DentalCode = &two
	b = f.update(b)
	_, err = f.prepare("amended", "x")
	f.wantCode(err, "payroll.t4.nothing_to_file")

	r, err := f.prepare("original", "")
	f.must(err)
	_, err = f.prepare("original", "")
	f.wantCode(err, "payroll.t4.already_prepared")
	first := r.Filings[0].ID
	doc := f.xml(first)
	for _, want := range []string{"<sin>546454281</sin>", "<sin>130692544</sin>", "<bn>123456789RP0001</bn>",
		"<rpt_tcd>O</rpt_tcd>", "<slp_cnt>2</slp_cnt>", "<tx_yr>2026</tx_yr>", "<empt_incamt>2000.00</empt_incamt>",
		"<addr_l1_txt>1234 West Georgia Street, Unit</addr_l1_txt>", "<addr_l2_txt>1501</addr_l2_txt>",
		"<l1_nm>Payroll Books &amp; Sons Restauran</l1_nm>", "<cntc_phn_nbr>555-0100</cntc_phn_nbr>"} {
		if !strings.Contains(doc, want) {
			t.Errorf("file lacks %s", want)
		}
	}
	// The SIN is nowhere in the stored slip.
	var leaked int
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM payroll.t4_filed_slips
			WHERE company_id = $1 AND (data::text LIKE '%546454281%' OR sin_enc IS NULL)`, string(f.cid)).Scan(&leaked)
	}))
	if leaked != 0 {
		t.Errorf("%d slips stored with a readable or missing SIN", leaked)
	}
	if s := slipOf(f.t4(), "A1", ""); s.Status != "new" {
		t.Errorf("prepared but not sent: %s", s.Status)
	}
	r, err = f.markFiled(first, "2027-01-20")
	f.must(err)
	for _, s := range r.Slips {
		if s.Status != "filed" {
			t.Errorf("%s: %s after filing", s.EmployeeNo, s.Status)
		}
	}
	_, err = call(f, func(ctx context.Context, tx platform.Tx) (payroll.T4Return, error) {
		return f.svc.DiscardT4(ctx, tx, first)
	})
	f.wantCode(err, "payroll.t4.already_filed")

	// A move alone needs no amendment; a corrected SIN does.
	a = f.get(a.ID)
	a.City = "Burnaby"
	a = f.update(a)
	if s := slipOf(f.t4(), "A1", ""); s.Status != "filed" {
		t.Errorf("after a move: %s", s.Status)
	}
	a.SIN = "193456787"
	a = f.update(a)
	if s := slipOf(f.t4(), "A1", ""); s.Status != "changed" {
		t.Errorf("after a new SIN: %s", s.Status)
	}

	// A new hire is a new original return, the change an amended one.
	c := f.employee(onFile(salaried("C3", "BC", "39000"), ""))
	extra := f.newRun(payroll.RunInput{Type: "off_cycle", PeriodStart: "2026-02-01", PeriodEnd: "2026-02-28", PayDate: "2026-02-27"})
	extra = ok[payroll.Run](f)(call(f, func(ctx context.Context, tx platform.Tx) (payroll.Run, error) {
		return f.svc.AddEmployee(ctx, tx, extra.ID, c.ID)
	}))
	extra, err = f.setEarnings(extra, "C3", payroll.Earning{Type: "bonus", Amount: dec("1500")})
	f.must(err)
	_, err = f.finalize(extra.ID)
	f.must(err)
	r, err = f.prepare("original", "")
	f.must(err)
	doc = f.xml(r.Filings[0].ID)
	if strings.Count(doc, "<T4Slip>") != 1 || !strings.Contains(doc, "<sin>000000000</sin>") {
		t.Errorf("an additional return has only the new slip:\n%s", doc)
	}
	_, err = f.markFiled(first, "")
	f.wantCode(err, "payroll.t4.not_latest")
	r, err = f.markFiled(r.Filings[0].ID, "2027-02-01")
	f.must(err)
	_, err = f.prepare("amended", "")
	f.wantCode(err, "payroll.t4.note_required")

	// The January run is undone: both of its slips are cancelled, one of them
	// with the SIN it was filed with.
	_, err = f.reopen(extra.ID)
	f.must(err)
	_, err = f.reopen(run.ID)
	f.must(err)
	r = f.t4()
	for _, s := range r.Slips {
		if s.Status != "removed" {
			t.Errorf("%s: %s, want removed", s.EmployeeNo, s.Status)
		}
	}
	r, err = f.prepare("amended", "Pay was entered in error")
	f.must(err)
	if r.Filings[0].Cancelled != 3 {
		t.Errorf("cancelled %d", r.Filings[0].Cancelled)
	}
	doc = f.xml(r.Filings[0].ID)
	if !strings.Contains(doc, "<sin>546454281</sin>") || strings.Contains(doc, "193456787") ||
		strings.Count(doc, "<rpt_tcd>C</rpt_tcd>") != 3 || strings.Count(doc, "<rpt_tcd>A</rpt_tcd>") != 1 ||
		!strings.Contains(doc, "<fileramendmentnote>Pay was entered in error</fileramendmentnote>") {
		t.Errorf("cancellation:\n%s", doc)
	}
	r, err = f.markFiled(r.Filings[0].ID, "2027-02-10")
	f.must(err)
	if len(r.Slips) != 0 {
		t.Errorf("%d slips left", len(r.Slips))
	}
	r, err = f.markFiled(r.Filings[0].ID, "")
	f.must(err)
	r = ok[payroll.T4Return](f)(call(f, func(ctx context.Context, tx platform.Tx) (payroll.T4Return, error) {
		return f.svc.DiscardT4(ctx, tx, r.Filings[0].ID)
	}))
	if len(r.Filings) != 2 {
		t.Errorf("%d filings after discarding", len(r.Filings))
	}

	// The printed copies hold full SINs, and each printing is on record.
	f.finalizeAgain(run.ID)
	p := ok[payroll.T4Print](f)(call(f, func(ctx context.Context, tx platform.Tx) (payroll.T4Print, error) {
		return f.svc.PrintT4(ctx, tx, 2026, []string{a.ID})
	}))
	if len(p.Slips) != 1 || p.Slips[0].SIN != "193456787" {
		t.Errorf("print: %+v", p.Slips)
	}
	var prints, downloads int
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT COUNT(*) FILTER (WHERE action = 'payroll.t4.print'),
			COUNT(*) FILTER (WHERE action = 'payroll.t4.download') FROM platform.audit_log`).Scan(&prints, &downloads)
	}))
	if prints != 1 || downloads != 3 {
		t.Errorf("audit: %d prints, %d downloads", prints, downloads)
	}
}

func (f *fixture) finalizeAgain(id string) {
	f.t.Helper()
	_, err := f.finalize(id)
	f.must(err)
}

func TestRemittances(t *testing.T) {
	f := newFixture(t)
	f.employee(salaried("A1", "BC", "52000"))
	f.employee(salaried("B2", "BC", "60000"))
	one := f.paid("2026-01-01", "2026-01-14", "2026-01-16", nil)
	two := f.paid("2026-01-15", "2026-01-28", "2026-01-30", nil)
	three := f.paid("2026-01-29", "2026-02-11", "2026-02-13", nil)

	list := func(err error, r payroll.Remittances) payroll.Remittances { f.t.Helper(); f.must(err); return r }
	get := func() payroll.Remittances {
		r, err := call(f, func(ctx context.Context, tx platform.Tx) (payroll.Remittances, error) {
			return f.svc.ListRemittances(ctx, tx, 2026)
		})
		return list(err, r)
	}
	r := get()
	jan := r.Periods[0]
	eqd(t, "January", jan.Total, one.Totals.Remittance.Add(two.Totals.Remittance).String())
	eqd(t, "January gross", jan.Gross, one.Totals.Gross.Add(two.Totals.Gross).String())
	eqd(t, "February", r.Periods[1].Total, three.Totals.Remittance.String())
	if jan.Employees != 2 || jan.Due != "2026-02-16" {
		t.Errorf("January: %d employees, due %s", jan.Employees, jan.Due)
	}
	eqd(t, "ledger balance", r.Balance, jan.Total.Add(r.Periods[1].Total).String())

	add := func(in payroll.Remittance) (payroll.Remittances, error) {
		return call(f, func(ctx context.Context, tx platform.Tx) (payroll.Remittances, error) {
			return f.svc.AddRemittance(ctx, tx, in)
		})
	}
	r, err := add(payroll.Remittance{PeriodEnd: "2026-01-31", PaidOn: "2026-02-10", Amount: jan.Total, Reference: "web"})
	f.must(err)
	eqd(t, "January paid", r.Periods[0].Paid, jan.Total.String())
	eqd(t, "T4 line 82", f.t4().Totals.Remitted, jan.Total.String())
	// The same form sent again is the same payment; another reference is another.
	_, err = add(payroll.Remittance{PeriodEnd: "2026-01-31", PaidOn: "2026-02-10", Amount: jan.Total, Reference: " web "})
	f.wantCode(err, "payroll.remittance.duplicate")
	r, err = add(payroll.Remittance{PeriodEnd: "2026-01-31", PaidOn: "2026-02-10", Amount: jan.Total, Reference: "second"})
	f.must(err)
	for _, p := range r.Periods[0].Payments {
		if p.Reference == "second" {
			r, err = call(f, func(ctx context.Context, tx platform.Tx) (payroll.Remittances, error) {
				return f.svc.DeleteRemittance(ctx, tx, p.ID)
			})
			f.must(err)
		}
	}
	eqd(t, "January paid once", r.Periods[0].Paid, jan.Total.String())
	_, err = add(payroll.Remittance{PeriodEnd: "2026-01-31", PaidOn: "2026-02-10", Amount: decimal.Zero})
	f.wantCode(err, "payroll.remittance.bad_amount")

	// A change of remitter type moves nothing out of sight.
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		_, err := f.svc.SaveFilingDetails(ctx, tx, payroll.FilingDetails{LegalName: "X", RemitterType: "quarterly"})
		return err
	}))
	r = get()
	eqd(t, "first quarter", r.Periods[0].Total, jan.Total.Add(three.Totals.Remittance).String())
	eqd(t, "first quarter paid", r.Periods[0].Paid, jan.Total.String())

	del := func(id string) error {
		_, err := call(f, func(ctx context.Context, tx platform.Tx) (payroll.Remittances, error) {
			return f.svc.DeleteRemittance(ctx, tx, id)
		})
		return err
	}
	f.must(del(r.Periods[0].Payments[0].ID))
	f.wantCode(del(r.Periods[0].Payments[0].ID), "payroll.remittance.not_found")
	for bad, want := range map[string]payroll.FilingDetails{
		"payroll.filing.bad_account":      {LegalName: "X", RemitterType: "regular", PayrollAccount: "12345", Version: 1},
		"payroll.filing.bad_postal_code":  {LegalName: "X", RemitterType: "regular", PostalCode: "99999", Version: 1},
		"payroll.filing.version_conflict": {LegalName: "X", RemitterType: "regular"},
	} {
		f.wantCode(f.tx(func(ctx context.Context, tx platform.Tx) error {
			_, err := f.svc.SaveFilingDetails(ctx, tx, want)
			return err
		}), bad)
	}
}

func TestROE(t *testing.T) {
	f := newFixture(t)
	f.filingDetails()
	e := onFile(hourly("H1", "25", "80"), "546454281")
	e.HireDate, e.JobTitle = "2025-11-24", "Line cook"
	e.VacationMethod, e.VacationRate = "accrue", dec("4")
	e = f.employee(e)
	reg := func(h string) payroll.Earning {
		return payroll.Earning{Type: "regular", Hours: dec(h), Rate: dec("25")}
	}
	f.paid("2026-01-05", "2026-01-18", "2026-01-23", map[string][]payroll.Earning{"H1": {reg("80")}})
	f.paid("2026-01-19", "2026-02-01", "2026-02-06", map[string][]payroll.Earning{"H1": {reg("70"),
		{Type: "overtime", Hours: dec("4.5"), Rate: dec("37.5")}, {Type: "tips", Amount: dec("200")},
		{Type: "reimbursement", Amount: dec("60")}}})
	// A bonus paid in the last pay period.
	bonus := f.newRun(payroll.RunInput{Type: "off_cycle", PeriodStart: "2026-02-01", PeriodEnd: "2026-02-28", PayDate: "2026-02-10"})
	bonus = ok[payroll.Run](f)(call(f, func(ctx context.Context, tx platform.Tx) (payroll.Run, error) {
		return f.svc.AddEmployee(ctx, tx, bonus.ID, e.ID)
	}))
	bonus, err := f.setEarnings(bonus, "H1", payroll.Earning{Type: "bonus", Amount: dec("500")})
	f.must(err)
	f.finalizeAgain(bonus.ID)
	e = f.get(e.ID)
	e.TerminationDate = "2026-02-11"
	e = f.update(e)
	f.paid("2026-02-02", "2026-02-15", "2026-02-20", map[string][]payroll.Earning{"H1": {reg("60.25"), {Type: "vacation_pay", Amount: dec("240")}}})

	create := func(in payroll.ROEInput) (payroll.ROE, error) {
		return call(f, func(ctx context.Context, tx platform.Tx) (payroll.ROE, error) { return f.svc.CreateROE(ctx, tx, in) })
	}
	x, err := create(payroll.ROEInput{EmployeeID: e.ID})
	f.must(err)
	if x.PeriodType != "B" || x.FirstDay != "2025-11-24" || x.LastDay != "2026-02-11" || x.PeriodEnd != "2026-02-15" ||
		x.Occupation != "Line cook" || x.VacationCode != "2" || !x.VacationAmount.Equal(dec("240")) {
		t.Errorf("roe %+v", x.ROEData)
	}
	// Back to the first day: Feb 15, Feb 1, Jan 18, then three before payroll.
	var ends []string
	for _, p := range x.Periods {
		ends = append(ends, p.End)
	}
	if want := []string{"2026-02-15", "2026-02-01", "2026-01-18", "2026-01-04", "2025-12-21", "2025-12-07"}; !slices.Equal(ends, want) {
		t.Fatalf("periods %v, want %v", ends, want)
	}
	eqd(t, "PP1: wages, bonus, vacation pay", x.Periods[0].Amount, "2246.25")
	eqd(t, "PP2: wages, overtime, tips", x.Periods[1].Amount, "2118.75")
	eqd(t, "PP3", x.Periods[2].Amount, "2000")
	if x.TotalHours != 215 { // 60.25 + 74.5 + 80 = 214.75, rounded up
		t.Errorf("hours %d", x.TotalHours)
	}
	eqd(t, "15B", x.Block15B, "6365")
	if got := codes(x.Issues); !slices.Contains(got, "roe_no_reason") || !slices.Contains(got, "roe_missing_periods") {
		t.Errorf("issues %v", got)
	}

	file := func(id string) (payroll.Download, error) {
		return call(f, func(ctx context.Context, tx platform.Tx) (payroll.Download, error) { return f.svc.ROEFile(ctx, tx, id) })
	}
	update := func(x payroll.ROE) (payroll.ROE, error) {
		return call(f, func(ctx context.Context, tx platform.Tx) (payroll.ROE, error) {
			return f.svc.UpdateROE(ctx, tx, x.ID, x)
		})
	}
	_, err = file(x.ID)
	f.wantCode(err, "payroll.roe.has_errors")
	x.Reason, x.Comments = "K00", ""
	for i := 3; i < 6; i++ {
		x.Periods[i].Amount, x.Periods[i].Hours = dec("1000"), dec("40")
	}
	x.Holidays = []payroll.ROEAmount{{Start: "2026-02-16", Amount: dec("150")}}
	x.Other = []payroll.ROEAmount{{Code: "E00", Start: "2026-02-16", Amount: dec("900")}, {Code: "Y00", Amount: dec("100")}}
	x, err = update(x)
	f.must(err)
	if x.Other[0].Start != "" {
		t.Error("severance pay takes no date")
	}
	if got := codes(x.Issues); !slices.Equal(got, []string{"roe_comment_required"}) {
		t.Errorf("issues %v", got)
	}
	x.Comments = "Seasonal closure"
	x, err = update(x)
	f.must(err)
	if x.Issues == nil || len(x.Issues) > 0 { // the screen reads the list
		t.Errorf("want an empty list of issues, got %#v", x.Issues)
	}
	d, err := file(x.ID)
	f.must(err)
	f.save(d)
	if d.Name != "ROE_H1_20260211.BLK" {
		t.Errorf("file name %s", d.Name)
	}
	for _, want := range []string{`FileVersion="W-2.0"`, `Issue="D"`, "<B8>546454281</B8>", "<B15A>335</B15A>",
		"<TEL>5550100</TEL>", "<PC>V6E4M3</PC>", "<A3>BC CANADA</A3>", "<B12>2026-02-15</B12>"} {
		if !strings.Contains(string(d.Body), want) {
			t.Errorf("file lacks %s\n%s", want, d.Body)
		}
	}

	// Issued: fixed from then on, corrected by a new one.
	x.Status = "issued"
	_, err = update(x)
	f.wantCode(err, "payroll.roe.bad_serial")
	x.SerialNo = "a12345678"
	x, err = update(x)
	f.must(err)
	stale := x
	stale.Version--
	_, err = update(stale)
	f.wantCode(err, "payroll.roe.version_conflict")
	f.wantCode(f.tx(func(ctx context.Context, tx platform.Tx) error { return f.svc.DeleteROE(ctx, tx, x.ID) }), "payroll.roe.already_issued")
	y, err := call(f, func(ctx context.Context, tx platform.Tx) (payroll.ROE, error) { return f.svc.AmendROE(ctx, tx, x.ID) })
	f.must(err)
	if y.Amends != "A12345678" || y.Status != "draft" || y.SerialNo != "" {
		t.Errorf("amending roe: %+v", y)
	}
	d, err = file(y.ID)
	f.must(err)
	d.Name = "amended.BLK"
	f.save(d)
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error { return f.svc.DeleteROE(ctx, tx, y.ID) }))

	// Someone still employed has no last day of their own.
	fresh := f.employee(onFile(salaried("S9", "BC", "52000"), "130692544"))
	_, err = create(payroll.ROEInput{EmployeeID: fresh.ID})
	f.wantCode(err, "payroll.roe.last_day_required")
	z, err := create(payroll.ROEInput{EmployeeID: fresh.ID, LastDay: "2026-02-20"})
	f.must(err)
	if len(z.Periods) != 27 || z.Periods[0].Known {
		t.Errorf("%d periods for a year of employment", len(z.Periods))
	}
}

func TestT4Comparison(t *testing.T) {
	f := newFixture(t)
	e := f.employee(onFile(hourly("CP", "20", "0"), "546454281"))
	get := func(year int) payroll.T4Comparison {
		t.Helper()
		return ok[payroll.T4Comparison](f)(call(f, func(ctx context.Context, tx platform.Tx) (payroll.T4Comparison, error) {
			return f.svc.GetT4Comparison(ctx, tx, year)
		}))
	}
	save := func(x payroll.T4Comparison) (payroll.T4Comparison, error) {
		return call(f, func(ctx context.Context, tx platform.Tx) (payroll.T4Comparison, error) {
			return f.svc.SaveT4Comparison(ctx, tx, 2026, x)
		})
	}
	x := get(2026)
	if x.Version != 0 || x.Source != "PAYEVO" || x.Summary == nil || x.Slips == nil {
		t.Fatalf("before any: %+v", x)
	}
	slip := payroll.T4ComparisonSlip{EmployeeID: e.ID, Province: "BC", Name: " Cee Pee ",
		Boxes: payroll.T4Boxes{"14": dec("1200.50"), "16A": dec("0"), "40": dec("-5")}}
	x.Source, x.Summary = "  Other   System ", payroll.T4Boxes{"88": dec("1"), "80": dec("300.10")}
	x.Slips = []payroll.T4ComparisonSlip{slip, {EmployeeID: e.ID, Province: "AB"}} // nothing typed for Alberta
	x, err := save(x)
	f.must(err)
	if x.Version != 1 || x.Source != "Other System" || len(x.Slips) != 1 || x.Slips[0].Name != "Cee Pee" || len(x.Slips[0].Boxes) != 3 {
		t.Fatalf("saved: %+v", x)
	}
	eqd(t, "14", x.Slips[0].Boxes["14"], "1200.5")
	eqd(t, "80", x.Summary["80"], "300.1")
	if _, typed := x.Slips[0].Boxes["16A"]; !typed { // a zero is an answer
		t.Error("the zero in 16A was lost")
	}
	if y := get(2025); y.Version != 0 || len(y.Slips) != 0 {
		t.Errorf("another year: %+v", y)
	}
	stale := x
	stale.Version = 0
	_, err = save(stale)
	f.wantCode(err, "payroll.t4.version_conflict")
	bad := func(code string, change func(*payroll.T4Comparison)) {
		t.Helper()
		y := get(2026)
		change(&y)
		_, err := save(y)
		f.wantCode(err, code)
	}
	bad("payroll.t4.bad_box", func(y *payroll.T4Comparison) { y.Summary["99"] = dec("1") })
	bad("payroll.t4.bad_box", func(y *payroll.T4Comparison) { y.Slips[0].Boxes["88"] = dec("1") })
	bad("payroll.t4.bad_amount", func(y *payroll.T4Comparison) { y.Summary["14"] = dec("1.005") })
	bad("payroll.t4.bad_amount", func(y *payroll.T4Comparison) { y.Summary["88"] = dec("1.5") })
	bad("payroll.t4.duplicate_slip", func(y *payroll.T4Comparison) { y.Slips = append(y.Slips, y.Slips[0]) })
	bad("payroll.employee.not_found", func(y *payroll.T4Comparison) { y.Slips[0].EmployeeID = "11111111-1111-4111-8111-111111111111" })
	if y := get(2026); y.Version != 1 {
		t.Errorf("a refused change was kept: %+v", y)
	}
}
