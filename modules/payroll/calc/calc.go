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

// Input is one regular (non-bonus) pay for one employee.
type Input struct {
	PayDate  time.Time
	Province string // province of employment, e.g. "ON"
	Periods  int    // pay periods per year (P): 52, 26, 24, 12…

	Gross       decimal.Decimal // taxable periodic remuneration (I)
	Pensionable decimal.Decimal // pensionable earnings (PI); zero means Gross
	Insurable   decimal.Decimal // insurable earnings (IE); zero means Gross

	RPP       decimal.Decimal // F: registered pension plan contribution per pay
	UnionDues decimal.Decimal // U1 per pay

	// Year-to-date amounts before this pay (D, D2, PIYTD, D1).
	YTDCPP, YTDCPP2, YTDPensionable, YTDEI decimal.Decimal

	// TD1 claim amounts; nil means not filed (the default basic amount).
	FederalClaim, ProvincialClaim *decimal.Decimal
	// OntarioDependants is the number of dependants for Ontario factor Y.
	OntarioDependants int

	CPPExempt, EIExempt bool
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

func orDefault(x, def decimal.Decimal) decimal.Decimal {
	if x.IsZero() {
		return def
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
	case in.Gross.IsNegative():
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

	P := decimal.NewFromInt(int64(in.Periods))
	pi := orDefault(in.Pensionable, in.Gross)
	ie := orDefault(in.Insurable, in.Gross)

	var c, c2, ei decimal.Decimal
	if !in.CPPExempt {
		c, c2 = cpp(book.CPP, P, pi, in.YTDCPP, in.YTDCPP2, in.YTDPensionable)
	}
	if !in.EIExempt {
		ei = round2(decimal.Min(floor0(book.EI.MaxPremium.Sub(in.YTDEI)), ie.Mul(book.EI.Rate)))
	}

	// F5A: the additional (enhanced) CPP is deductible from income.
	f5 := c.Mul(book.CPP.FirstAdditional).Div(book.CPP.TotalRate).Add(c2)
	A := floor0(P.Mul(in.Gross.Sub(in.RPP).Sub(f5).Sub(in.UnionDues)))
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

	// CPP base-part and EI credits, annualised and capped (K2 / K2P).
	cppCredit := decimal.Min(P.Mul(c).Mul(book.CPP.BaseRate).Div(book.CPP.TotalRate), book.CPP.MaxBase)
	eiCredit := decimal.Min(P.Mul(ei), book.EI.MaxPremium)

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

	r := Result{
		Edition:       book.Edition,
		CPP:           c,
		CPP2:          c2,
		EI:            ei,
		FederalTax:    round2(pt.T1.Div(P)),
		ProvincialTax: round2(pt.T2.Div(P)),
		EmployerCPP:   c,
		EmployerCPP2:  c2,
		EmployerEI:    round2(ei.Mul(book.EI.EmployerFactor)),
		Parts:         pt,
	}
	return r, nil
}

// cpp returns the employee CPP (C) and CPP2 (C2) for the pay (T4127 ch. 6,
// salary and wages, 12 contributory months).
func cpp(p CPP, P, pi, ytdC, ytdC2, ytdPI decimal.Decimal) (c, c2 decimal.Decimal) {
	// The per-pay basic exemption drops its third decimal.
	exempt := p.BasicExemption.Div(P).Truncate(2)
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
