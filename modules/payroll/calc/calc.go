package calc

import (
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// ErrQuebec is returned for Quebec employment (Revenu Québec formulas).
var ErrQuebec = errors.New("payroll: Quebec payroll is not supported")

// ErrProvince is returned for an unknown province code.
var ErrProvince = errors.New("payroll: unknown province of employment")

// Provinces lists the supported province / territory codes.
var Provinces = []string{"AB", "BC", "MB", "NB", "NL", "NS", "NT", "NU", "ON", "PE", "SK", "YT"}

// Input is one pay for one employee: periodic (regular) remuneration, a
// non-periodic payment taxed with the bonus method, or both.
type Input struct {
	PayDate  time.Time
	Province string // province of employment, e.g. "ON"
	Periods  int    // pay periods per year (P): 52, 26, 24, 12…

	Gross decimal.Decimal // taxable periodic remuneration (I)
	// Bonus is the taxable non-periodic remuneration of this pay (B): bonus,
	// retroactive pay, irregular commission, vacation pay without time off.
	Bonus decimal.Decimal
	// UsualGross stands in for I when only a bonus is paid ("if I = 0, use the
	// most recent I"). It sets the tax rate of the bonus and is not paid.
	UsualGross decimal.Decimal
	// PriorBonus (B1) and PriorBonusF5 (F5BYTD) are the non-periodic payments
	// earlier this year and the additional CPP deducted on them.
	PriorBonus, PriorBonusF5 decimal.Decimal

	// RPP (F) and UnionDues (U1) are the pension plan or RRSP contributions and
	// the union dues taken from the periodic pay; with UsualGross, the usual ones.
	RPP, UnionDues decimal.Decimal
	// BonusDeductions (F3) are the same deductions taken from the bonus, and
	// PriorBonusDeductions (F4) those taken from the year's earlier bonuses.
	BonusDeductions, PriorBonusDeductions decimal.Decimal

	// Year-to-date amounts before this pay (D, D2, PIYTD, D1).
	YTDCPP, YTDCPP2, YTDPensionable, YTDEI decimal.Decimal

	// TD1 claim amounts; nil means not filed (the default basic amount).
	FederalClaim, ProvincialClaim *decimal.Decimal
	// OntarioDependants is the number of dependants for Ontario factor Y.
	OntarioDependants int

	CPPExempt, EIExempt bool
	// CPPMonths is PM, the months of the year CPP applies to (see CPPMonths);
	// zero means 12. It prorates the CPP maximums.
	CPPMonths int
}

// CPPMonths returns, for an employee born on birth, whether CPP is deducted
// from a pay on payDate and the number of contributory months of that year
// (PM). Contributions start with the first pay dated in the month after the
// 18th birthday and end with the last pay dated in the month of the 70th.
func CPPMonths(birth, payDate time.Time) (applies bool, months int) {
	y, m := payDate.Year(), int(payDate.Month())
	first, last := 1, 12
	switch bm := int(birth.Month()); {
	case y < birth.Year()+18, y > birth.Year()+70:
		return false, 0
	case y == birth.Year()+18:
		first = bm + 1
	case y == birth.Year()+70:
		last = bm
	}
	return m >= first && m <= last, last - first + 1
}

// Result is the deductions for the pay, all rounded to cents.
type Result struct {
	Edition string `json:"edition"`

	CPP           decimal.Decimal `json:"cpp"`
	CPP2          decimal.Decimal `json:"cpp2"`
	EI            decimal.Decimal `json:"ei"`
	FederalTax    decimal.Decimal `json:"federal_tax"`
	ProvincialTax decimal.Decimal `json:"provincial_tax"`

	EmployerCPP  decimal.Decimal `json:"employer_cpp"`
	EmployerCPP2 decimal.Decimal `json:"employer_cpp2"`
	EmployerEI   decimal.Decimal `json:"employer_ei"`

	// BonusTax is the part of FederalTax + ProvincialTax due on the bonus (TB).
	BonusTax decimal.Decimal `json:"bonus_tax"`
	// BonusF5 is the additional CPP attributable to the bonus (F5B); its
	// year-to-date sum is the next pay's PriorBonusF5.
	BonusF5 decimal.Decimal `json:"bonus_f5"`

	// Parts belong to the periodic pay.
	Parts Parts `json:"parts"`
}

// Parts are the annual intermediate factors, kept for audit and testing.
type Parts struct {
	A, NI, TC, TCP   decimal.Decimal
	R, K, K1, K2, K4 decimal.Decimal
	T3, T1           decimal.Decimal
	V, KP, K1P, K2P  decimal.Decimal
	K4P, K5P, T4     decimal.Decimal
	V1, V2, S, T2    decimal.Decimal
}

var zero = decimal.Zero

func round2(x decimal.Decimal) decimal.Decimal { return x.Round(2) }

func floor0(x decimal.Decimal) decimal.Decimal {
	if x.IsNegative() {
		return zero
	}
	return x
}

// Calculate computes the deductions for one pay (T4127 Option 1).
func Calculate(in Input) (Result, error) {
	switch {
	case in.Province == "QC":
		return Result{}, ErrQuebec
	case in.Periods <= 0:
		return Result{}, errors.New("payroll: pay periods per year must be positive")
	case in.Gross.IsNegative() || in.Bonus.IsNegative() || in.UsualGross.IsNegative():
		return Result{}, errors.New("payroll: gross pay cannot be negative")
	}
	book, err := BookFor(in.PayDate)
	if err != nil {
		return Result{}, err
	}
	prov, ok := book.Provinces[in.Province]
	if !ok {
		return Result{}, fmt.Errorf("%w: %q", ErrProvince, in.Province)
	}
	if in.CPPMonths > 0 && in.CPPMonths < 12 {
		book.CPP = book.CPP.prorated(in.CPPMonths)
	}

	P := decimal.NewFromInt(int64(in.Periods))
	pi := in.Gross.Add(in.Bonus)

	var c, c2, ei decimal.Decimal
	if !in.CPPExempt {
		// The basic exemption belongs to periodic pay: a bonus paid on its own
		// gets none.
		c, c2 = cpp(book.CPP, P, pi, in.YTDCPP, in.YTDCPP2, in.YTDPensionable, in.Gross.IsPositive())
	}
	if !in.EIExempt {
		ei = round2(decimal.Min(floor0(book.EI.MaxPremium.Sub(in.YTDEI)), pi.Mul(book.EI.Rate)))
	}

	r := Result{
		Edition:      book.Edition,
		CPP:          c,
		CPP2:         c2,
		EI:           ei,
		EmployerCPP:  c,
		EmployerCPP2: c2,
		EmployerEI:   round2(ei.Mul(book.EI.EmployerFactor)),
	}

	// F5: the additional (enhanced) CPP is deductible from income, split
	// between the periodic pay (F5A) and the bonus (F5B).
	f5 := c.Mul(book.CPP.FirstAdditional).Div(book.CPP.TotalRate).Add(c2)
	f5a, f5b := f5, zero
	if in.Bonus.IsPositive() {
		f5b = f5.Mul(in.Bonus).Div(pi)
		f5a = f5.Sub(f5b)
	}

	// CPP and EI of the periodic pay alone, which the credits annualise. With
	// no bonus these are the deductions themselves.
	regular := in.Gross
	regC, regEI := c, ei
	if in.Bonus.IsPositive() {
		if regular.IsZero() {
			regular = in.UsualGross
		}
		regC, regEI = zero, zero
		if !in.CPPExempt {
			regC, _ = cpp(book.CPP, P, regular, in.YTDCPP, zero, zero, true)
		}
		if !in.EIExempt {
			regEI = round2(decimal.Min(floor0(book.EI.MaxPremium.Sub(in.YTDEI)), regular.Mul(book.EI.Rate)))
		}
		if in.Gross.IsZero() {
			f5a = regC.Mul(book.CPP.FirstAdditional).Div(book.CPP.TotalRate)
		}
	}

	t := taxer{in: in, book: book, prov: prov, P: P}
	annual := floor0(P.Mul(regular.Sub(in.RPP).Sub(f5a).Sub(in.UnionDues)))

	// Periodic pay.
	if in.Gross.IsPositive() {
		cppCredit, eiCredit := t.credits(regC, regEI, in.YTDCPP.Add(c), in.YTDEI.Add(ei), zero)
		r.Parts = t.annual(annual, cppCredit, eiCredit)
		r.FederalTax = round2(r.Parts.T1.Div(P))
		r.ProvincialTax = round2(r.Parts.T2.Div(P))
	}

	// Bonus method: the annual tax with this bonus (step 1) less the annual tax
	// without it (step 2), both on top of the year's earlier bonuses.
	if in.Bonus.IsPositive() {
		r.BonusF5 = round2(f5b)
		prior := floor0(in.PriorBonus.Sub(in.PriorBonusF5).Sub(in.PriorBonusDeductions))
		a1 := annual.Add(floor0(in.Bonus.Sub(f5b).Sub(in.BonusDeductions))).Add(prior)
		var fed, provTax decimal.Decimal
		if a1.LessThanOrEqual(lowIncomeLimit) {
			fed = round2(floor0(in.Bonus.Sub(in.BonusDeductions)).Mul(lowIncomeRate))
		} else {
			c1, e1 := t.credits(regC, regEI, in.YTDCPP.Add(c), in.YTDEI.Add(ei), in.PriorBonus.Add(in.Bonus))
			c0, e0 := t.credits(regC, regEI, in.YTDCPP.Add(c), in.YTDEI.Add(ei), in.PriorBonus)
			s1, s2 := t.annual(a1, c1, e1), t.annual(annual.Add(prior), c0, e0)
			fed = round2(floor0(s1.T1.Sub(s2.T1)))
			provTax = round2(floor0(s1.T2.Sub(s2.T2)))
		}
		r.BonusTax = fed.Add(provTax)
		r.FederalTax = r.FederalTax.Add(fed)
		r.ProvincialTax = r.ProvincialTax.Add(provTax)
	}
	return r, nil
}

// A bonus is taxed at a flat 15% while the year's total remuneration, bonus
// included, is $5,000 or less.
var (
	lowIncomeLimit = d("5000")
	lowIncomeRate  = d("0.15")
)

// taxer computes annual income tax for one employee under one edition.
type taxer struct {
	in   Input
	book Book
	prov Province
	P    decimal.Decimal
}

// credits returns the year's base CPP and EI that earn a tax credit (factors
// K2 / K2P): the periodic amounts annualised plus those on bonuses. Once the
// employee has reached a maximum it is the maximum for the rest of the year,
// and it is never less than what was already deducted.
func (t taxer) credits(c, ei, ytdCPP, ytdEI, bonuses decimal.Decimal) (cppCredit, eiCredit decimal.Decimal) {
	p, e := t.book.CPP, t.book.EI
	if !t.in.CPPExempt {
		if ytdCPP.GreaterThanOrEqual(p.MaxTotal) {
			cppCredit = p.MaxBase
		} else {
			year := decimal.Max(t.P.Mul(c).Add(bonuses.Mul(p.TotalRate)), t.in.YTDCPP)
			cppCredit = decimal.Min(year.Mul(p.BaseRate).Div(p.TotalRate), p.MaxBase)
		}
	}
	if !t.in.EIExempt {
		if ytdEI.GreaterThanOrEqual(e.MaxPremium) {
			eiCredit = e.MaxPremium
		} else {
			year := decimal.Max(t.P.Mul(ei).Add(bonuses.Mul(e.Rate)), t.in.YTDEI)
			eiCredit = decimal.Min(year, e.MaxPremium)
		}
	}
	return cppCredit, eiCredit
}

// annual returns the federal (T1) and provincial (T2) tax on annual taxable
// income A, with every intermediate factor.
func (t taxer) annual(A, cppCredit, eiCredit decimal.Decimal) Parts {
	in, book, prov := t.in, t.book, t.prov
	NI := A

	var pt Parts
	pt.A, pt.NI = A, NI
	pt.TC = book.BPAF.Amount(NI)
	if in.FederalClaim != nil {
		pt.TC = *in.FederalClaim
	}
	switch {
	case in.ProvincialClaim != nil:
		pt.TCP = *in.ProvincialClaim
	case in.Province == "MB":
		pt.TCP = book.BPAMB.Amount(NI)
	case in.Province == "YT":
		pt.TCP = book.BPAF.Amount(NI)
	default:
		pt.TCP = prov.Basic
	}

	// Federal.
	low := book.Federal.Lowest()
	pt.R, pt.K = book.Federal.For(A)
	pt.K1 = low.Mul(pt.TC)
	pt.K2 = low.Mul(cppCredit).Add(low.Mul(eiCredit))
	pt.K4 = decimal.Min(low.Mul(A), low.Mul(book.CEA))
	pt.T3 = floor0(pt.R.Mul(A).Sub(pt.K).Sub(pt.K1).Sub(pt.K2).Sub(pt.K4))
	pt.T1 = pt.T3

	// Provincial.
	plow := prov.Brackets.Lowest()
	pt.V, pt.KP = prov.Brackets.For(A)
	pt.K1P = plow.Mul(pt.TCP)
	pt.K2P = plow.Mul(cppCredit).Add(plow.Mul(eiCredit))
	if in.Province == "YT" {
		pt.K4P = decimal.Min(plow.Mul(A), plow.Mul(book.CEA))
	}
	if in.Province == "AB" {
		pt.K5P = floor0(pt.K1P.Add(pt.K2P).Sub(book.AlbertaK5PThreshold).Mul(decimal.RequireFromString("0.25")))
	}
	pt.T4 = floor0(pt.V.Mul(A).Sub(pt.KP).Sub(pt.K1P).Sub(pt.K2P).Sub(pt.K4P).Sub(pt.K5P))
	switch in.Province {
	case "ON":
		pt.V1 = ontarioSurtax(book.Ontario, pt.T4)
		pt.V2 = ontarioHealthPremium(A)
		y := book.Ontario.ReductionPerDependant.Mul(decimal.NewFromInt(int64(in.OntarioDependants)))
		x := pt.T4.Add(pt.V1)
		pt.S = floor0(decimal.Min(x, book.Ontario.ReductionBasic.Add(y).Mul(decimal.NewFromInt(2)).Sub(x)))
	case "BC":
		pt.S = bcReduction(book.BC, A, pt.T4)
	}
	pt.T2 = floor0(pt.T4.Add(pt.V1).Add(pt.V2).Sub(pt.S))

	return pt
}

// prorated returns the CPP parameters for a year with months contributory
// months (the PM / 12 factor).
func (p CPP) prorated(months int) CPP {
	pm := func(x decimal.Decimal) decimal.Decimal {
		return x.Mul(decimal.NewFromInt(int64(months))).Div(decimal.NewFromInt(12))
	}
	p.MaxTotal, p.MaxBase, p.MaxSecond = round2(pm(p.MaxTotal)), round2(pm(p.MaxBase)), round2(pm(p.MaxSecond))
	p.YMPE, p.YAMPE = pm(p.YMPE), pm(p.YAMPE)
	return p
}

// cpp returns the employee CPP (C) and CPP2 (C2) for the pay (T4127 ch. 6).
// periodic is false for a bonus paid on its own, which has no basic exemption.
func cpp(p CPP, P, pi, ytdC, ytdC2, ytdPI decimal.Decimal, periodic bool) (c, c2 decimal.Decimal) {
	exempt := zero
	if periodic {
		// The per-pay basic exemption drops its third decimal.
		exempt = p.BasicExemption.Div(P).Truncate(2)
	}
	raw := floor0(p.TotalRate.Mul(pi.Sub(exempt)))
	c = round2(decimal.Min(floor0(p.MaxTotal.Sub(ytdC)), raw))

	w := decimal.Max(ytdPI, p.YMPE)
	raw2 := p.SecondRate.Mul(floor0(ytdPI.Add(pi).Sub(w)))
	c2 = round2(decimal.Min(floor0(p.MaxSecond.Sub(ytdC2)), raw2))
	return c, c2
}

func ontarioSurtax(o OntarioRules, t4 decimal.Decimal) decimal.Decimal {
	v := zero
	if t4.GreaterThan(o.SurtaxLower) {
		v = v.Add(t4.Sub(o.SurtaxLower).Mul(decimal.RequireFromString("0.20")))
	}
	if t4.GreaterThan(o.SurtaxUpper) {
		v = v.Add(t4.Sub(o.SurtaxUpper).Mul(decimal.RequireFromString("0.36")))
	}
	return v
}

// ontarioHealthPremium is factor V2 (unchanged since its introduction).
func ontarioHealthPremium(a decimal.Decimal) decimal.Decimal {
	type band struct{ upTo, cap, base, from, rate string }
	bands := []band{
		{"20000", "0", "0", "0", "0"},
		{"36000", "300", "0", "20000", "0.06"},
		{"48000", "450", "300", "36000", "0.06"},
		{"72000", "600", "450", "48000", "0.25"},
		{"200000", "750", "600", "72000", "0.25"},
		{"", "900", "750", "200000", "0.25"},
	}
	for _, b := range bands {
		if b.upTo != "" && a.GreaterThan(d(b.upTo)) {
			continue
		}
		return decimal.Min(d(b.cap), d(b.base).Add(a.Sub(d(b.from)).Mul(d(b.rate))))
	}
	return zero
}

func bcReduction(b BCRules, a, t4 decimal.Decimal) decimal.Decimal {
	switch {
	case a.LessThanOrEqual(b.Threshold):
		return decimal.Min(t4, b.Max)
	case a.LessThanOrEqual(b.Cutoff):
		return floor0(decimal.Min(t4, b.Max.Sub(a.Sub(b.Threshold).Mul(b.Rate))))
	default:
		return zero
	}
}
