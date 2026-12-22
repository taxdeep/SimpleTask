package calc

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func date(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func eq(t *testing.T, name string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(d(want)) {
		t.Errorf("%s = %s, want %s", name, got, want)
	}
}

func TestBookFor(t *testing.T) {
	cases := map[string]string{
		"2026-01-01": "T4127-JAN-2026 (122nd)",
		"2026-06-30": "T4127-JAN-2026 (122nd)",
		"2026-07-01": "T4127-JUL-2026 (123rd)",
		"2026-12-31": "T4127-JUL-2026 (123rd)",
		"2027-01-01": "T4127-JAN-2027 (124th)",
		"2027-12-31": "T4127-JAN-2027 (124th)",
	}
	for day, want := range cases {
		b, err := BookFor(date(day))
		if err != nil || b.Edition != want {
			t.Errorf("BookFor(%s) = %q, %v; want %q", day, b.Edition, err, want)
		}
	}
	// No edition for these years: refuse rather than reuse another year's tables.
	for _, day := range []string{"2025-12-31", "2028-01-01"} {
		if _, err := BookFor(date(day)); !errors.Is(err, ErrNoRateBook) {
			t.Errorf("BookFor(%s) err = %v, want ErrNoRateBook", day, err)
		}
	}
}

// TestBookConsistency cross-checks the transcribed tables against each
// other, which catches most transcription typos: Table 8.1 constants make tax
// continuous at each threshold, and the CPP/EI maximums follow from the
// earnings limits and rates.
func TestBookConsistency(t *testing.T) {
	one := d("1")
	check := func(ed, name string, b Brackets) {
		n := len(b.Thresholds)
		if n == 0 || len(b.Rates) != n || len(b.Constants) != n {
			t.Errorf("%s %s: ragged schedule", ed, name)
			return
		}
		if !b.Thresholds[0].IsZero() || !b.Constants[0].IsZero() {
			t.Errorf("%s %s: first band must start at 0 with constant 0", ed, name)
		}
		for i := 1; i < n; i++ {
			// K_i = K_{i-1} + (R_i - R_{i-1}) × threshold_i, rounded to the dollar.
			want := b.Constants[i-1].Add(b.Rates[i].Sub(b.Rates[i-1]).Mul(b.Thresholds[i]))
			if b.Constants[i].Sub(want).Abs().GreaterThan(one) {
				t.Errorf("%s %s band %d: constant %s, expected ≈ %s", ed, name, i, b.Constants[i], want.StringFixed(2))
			}
			if !b.Thresholds[i].GreaterThan(b.Thresholds[i-1]) {
				t.Errorf("%s %s: thresholds not increasing at %d", ed, name, i)
			}
		}
	}
	for _, bk := range books {
		check(bk.Edition, "federal", bk.Federal)
		for _, p := range Provinces {
			pr, ok := bk.Provinces[p]
			if !ok {
				t.Errorf("%s: missing %s", bk.Edition, p)
				continue
			}
			check(bk.Edition, p, pr.Brackets)
		}
		c := bk.CPP
		span := c.YMPE.Sub(c.BasicExemption)
		eq(t, bk.Edition+" CPP max total", c.MaxTotal, span.Mul(c.TotalRate).StringFixed(2))
		eq(t, bk.Edition+" CPP max base", c.MaxBase, span.Mul(c.BaseRate).StringFixed(2))
		eq(t, bk.Edition+" CPP2 max", c.MaxSecond, c.YAMPE.Sub(c.YMPE).Mul(c.SecondRate).StringFixed(2))
		eq(t, bk.Edition+" CPP rates", c.TotalRate, c.BaseRate.Add(c.FirstAdditional).String())
		eq(t, bk.Edition+" EI max", bk.EI.MaxPremium, bk.EI.MaxInsurable.Mul(bk.EI.Rate).StringFixed(2))
	}
}

// TestOntarioBiweekly2026 is worked by hand from the T4127-JAN-2026 formulas:
//
//	CPP  exemption 3500/26 = 134.61; 0.0595 × (2000 − 134.61) = 110.99
//	EI   2000 × 0.0163 = 32.60
//	F5   110.99 × 0.01/0.0595 = 18.6538;  A = 26 × (2000 − 18.6538) = 51,514.90
//	Fed  K1 = 0.14 × 16,452 = 2,303.28
//	     K2 = 0.14 × (26 × 110.99 × 0.0495/0.0595) + 0.14 × (26 × 32.60) = 454.77
//	     K4 = 0.14 × 1,501 = 210.14
//	     T3 = 0.14 × A − 2,303.28 − 454.77 − 210.14 = 4,243.90 → /26 = 163.23
//	ON   K1P = 0.0505 × 12,989; K2P = 0.0505 × (2,400.75 + 847.60)
//	     T4 = 0.0505 × A − 655.94 − 164.04 = 1,781.52; V1 = 0; S = 0
//	     V2 (health premium, A in 48k–72k) = min(600, 450 + 0.25 × 3,514.90) = 600
//	     T2 = 2,381.52 → /26 = 91.60
func TestOntarioBiweekly2026(t *testing.T) {
	r, err := Calculate(Input{PayDate: date("2026-03-13"), Province: "ON", Periods: 26, Gross: d("2000")})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "CPP", r.CPP, "110.99")
	eq(t, "CPP2", r.CPP2, "0")
	eq(t, "EI", r.EI, "32.60")
	eq(t, "federal", r.FederalTax, "163.23")
	eq(t, "provincial", r.ProvincialTax, "91.60")
	eq(t, "V2", r.Parts.V2, "600")
	eq(t, "employer CPP", r.EmployerCPP, "110.99")
	eq(t, "employer EI", r.EmployerEI, "45.64")
}

// TestBCMonthly2027 is worked by hand from T4127-JAN-2027. The BC tax
// reduction (S = min(T4, 690) while A ≤ 25,570) wipes out provincial tax.
//
//	CPP  exemption 3500/12 = 291.66; 0.0575 × 1,708.34 = 98.23
//	EI   2000 × 0.0164 = 32.80
//	A    12 × (2000 − 98.23 × 0.01/0.0575) = 23,795.00
//	Fed  0.14 × A − 0.14 × 16,879 − K2 191.43 − 0.14 × 1,540 = 561.21 → /12 = 46.77
//	BC   T4 = 0.056 × A − 0.056 × 13,216 − 76.57 = 515.85 ≤ 690 → T2 = 0
func TestBCMonthly2027(t *testing.T) {
	r, err := Calculate(Input{PayDate: date("2027-02-15"), Province: "BC", Periods: 12, Gross: d("2000")})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "CPP", r.CPP, "98.23")
	eq(t, "EI", r.EI, "32.80")
	eq(t, "federal", r.FederalTax, "46.77")
	eq(t, "provincial", r.ProvincialTax, "0")
	eq(t, "S", r.Parts.S, r.Parts.T4.String())
	eq(t, "employer EI", r.EmployerEI, "45.92")
}

func TestYearToDateMaximums(t *testing.T) {
	r, err := Calculate(Input{
		PayDate: date("2026-11-20"), Province: "ON", Periods: 26, Gross: d("5000"),
		YTDCPP: d("4200"), YTDPensionable: d("70000"), YTDEI: d("1120"),
	})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "CPP capped at remaining max", r.CPP, "30.45")
	// CPP2 on pensionable earnings above the YMPE: (70,000 + 5,000 − 74,600) × 4%.
	eq(t, "CPP2", r.CPP2, "16.00")
	eq(t, "EI capped at remaining max", r.EI, "3.07")

	r, _ = Calculate(Input{
		PayDate: date("2026-12-18"), Province: "ON", Periods: 26, Gross: d("5000"),
		YTDCPP: d("4230.45"), YTDCPP2: d("416"), YTDPensionable: d("90000"), YTDEI: d("1123.07"),
	})
	eq(t, "CPP at max", r.CPP, "0")
	eq(t, "CPP2 at max", r.CPP2, "0")
	eq(t, "EI at max", r.EI, "0")
}

func TestClaimsAndExemptions(t *testing.T) {
	base := Input{PayDate: date("2026-03-13"), Province: "ON", Periods: 26, Gross: d("2000")}
	def, _ := Calculate(base)

	zero := d("0")
	in := base
	in.FederalClaim, in.ProvincialClaim = &zero, &zero
	r, _ := Calculate(in)
	if !r.FederalTax.GreaterThan(def.FederalTax) || !r.ProvincialTax.GreaterThan(def.ProvincialTax) {
		t.Errorf("claim code 0 should raise tax: fed %s vs %s, prov %s vs %s",
			r.FederalTax, def.FederalTax, r.ProvincialTax, def.ProvincialTax)
	}
	eq(t, "TC", r.Parts.TC, "0")

	in = base
	in.CPPExempt, in.EIExempt = true, true
	r, _ = Calculate(in)
	eq(t, "exempt CPP", r.CPP, "0")
	eq(t, "exempt EI", r.EI, "0")
	eq(t, "exempt employer EI", r.EmployerEI, "0")
}

func TestProvinceSpecificDefaults(t *testing.T) {
	for _, p := range Provinces {
		r, err := Calculate(Input{PayDate: date("2026-08-14"), Province: p, Periods: 26, Gross: d("2500")})
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if !r.FederalTax.IsPositive() || r.ProvincialTax.IsNegative() {
			t.Errorf("%s: fed %s prov %s", p, r.FederalTax, r.ProvincialTax)
		}
	}
	// Manitoba and Yukon have formula-based basic amounts.
	r, _ := Calculate(Input{PayDate: date("2026-08-14"), Province: "MB", Periods: 26, Gross: d("2500")})
	eq(t, "MB TCP", r.Parts.TCP, "15780")
	r, _ = Calculate(Input{PayDate: date("2026-08-14"), Province: "YT", Periods: 26, Gross: d("2500")})
	eq(t, "YT TCP", r.Parts.TCP, "16452")
	// NL's basic amount changed in the July 2026 edition.
	r, _ = Calculate(Input{PayDate: date("2026-08-14"), Province: "NL", Periods: 26, Gross: d("2500")})
	eq(t, "NL TCP (July 2026)", r.Parts.TCP, "15000")
	r, _ = Calculate(Input{PayDate: date("2026-03-13"), Province: "NL", Periods: 26, Gross: d("2500")})
	eq(t, "NL TCP (Jan 2026)", r.Parts.TCP, "11188")
}

func TestBPAFPhaseOut(t *testing.T) {
	b := jan2026.BPAF
	eq(t, "below", b.Amount(d("100000")), "16452")
	eq(t, "above", b.Amount(d("300000")), "14829")
	// Midpoint: 16,452 − (219,961 − 181,440) × 1,623/77,042 = 15,640.50
	eq(t, "mid", b.Amount(d("219961")), "15640.5")
}

func TestRejected(t *testing.T) {
	if _, err := Calculate(Input{PayDate: date("2026-03-13"), Province: "QC", Periods: 26, Gross: d("1000")}); !errors.Is(err, ErrQuebec) {
		t.Errorf("QC: %v", err)
	}
	if _, err := Calculate(Input{PayDate: date("2026-03-13"), Province: "XX", Periods: 26, Gross: d("1000")}); !errors.Is(err, ErrProvince) {
		t.Errorf("XX: %v", err)
	}
	if _, err := Calculate(Input{PayDate: date("2025-03-13"), Province: "ON", Periods: 26, Gross: d("1000")}); !errors.Is(err, ErrNoRateBook) {
		t.Errorf("2025: %v", err)
	}
	if _, err := Calculate(Input{PayDate: date("2026-03-13"), Province: "ON", Periods: 0, Gross: d("1000")}); err == nil {
		t.Error("P = 0 accepted")
	}
}

// TestPayevoNov2026 reproduces two real monthly BC pays computed by another
// payroll provider, to the cent.
func TestPayevoNov2026(t *testing.T) {
	for _, c := range []struct{ gross, deductions, employerCPP, employerEI string }{
		{"947.50", "54.46", "39.02", "21.62"},
		{"2013.63", "188.80", "102.46", "45.95"},
	} {
		r, err := Calculate(Input{PayDate: date("2026-11-30"), Province: "BC", Periods: 12, Gross: d(c.gross)})
		if err != nil {
			t.Fatal(err)
		}
		eq(t, c.gross+" deductions", r.CPP.Add(r.CPP2).Add(r.EI).Add(r.FederalTax).Add(r.ProvincialTax), c.deductions)
		eq(t, c.gross+" employer CPP", r.EmployerCPP, c.employerCPP)
		eq(t, c.gross+" employer EI", r.EmployerEI, c.employerEI)
	}
}

// TestBonusCRAExample is the "Regular bonus calculation" example of the 124th
// edition: $1,000 weekly, a $2,500 bonus, $1,500 of bonuses earlier in the
// year with $14.60 of additional CPP. CRA prints a federal bonus tax of 324.21;
// it rounds the credits before subtracting, so allow two cents.
func TestBonusCRAExample(t *testing.T) {
	claim := d("16879")
	in := Input{PayDate: date("2027-07-23"), Province: "AB", Periods: 52, Gross: d("1000"), Bonus: d("2500"),
		PriorBonus: d("1500"), PriorBonusF5: d("14.60"), FederalClaim: &claim}
	r, err := Calculate(in)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "CPP on 3,500 with one exemption", r.CPP, "197.38")
	eq(t, "F5B", r.BonusF5, "24.52")
	fed := r.FederalTax.Sub(round2(r.Parts.T1.Div(d("52"))))
	if fed.Sub(d("324.21")).Abs().GreaterThan(d("0.02")) {
		t.Errorf("federal tax on the bonus = %s, CRA example 324.21", fed)
	}
}

func TestBonusAlone(t *testing.T) {
	// CRA's 2026 example: $450 paid separately, 450 × 5.95% = 26.78, no exemption.
	r, err := Calculate(Input{PayDate: date("2026-06-29"), Province: "BC", Periods: 24, Bonus: d("450"), UsualGross: d("2000")})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "CPP", r.CPP, "26.78")
	eq(t, "EI", r.EI, "7.34")
	if !r.BonusTax.IsPositive() || !r.BonusTax.Equal(r.FederalTax.Add(r.ProvincialTax)) {
		t.Errorf("bonus tax %s, total %s", r.BonusTax, r.FederalTax.Add(r.ProvincialTax))
	}
	// A year's total of $5,000 or less: a flat 15%.
	r, _ = Calculate(Input{PayDate: date("2026-06-29"), Province: "BC", Periods: 24, Bonus: d("1000")})
	eq(t, "low income tax", r.FederalTax, "150")
	eq(t, "low income provincial", r.ProvincialTax, "0")
}

// Once CPP and EI are paid up, the credits stay at the year's maximum, so the
// tax of a later pay does not go up.
func TestCreditsAfterMaximum(t *testing.T) {
	base := Input{PayDate: date("2026-12-18"), Province: "ON", Periods: 26, Gross: d("5000")}
	before, _ := Calculate(base)
	base.YTDCPP, base.YTDCPP2, base.YTDPensionable, base.YTDEI = d("4230.45"), d("416"), d("90000"), d("1123.07")
	after, _ := Calculate(base)
	// Only the additional-CPP deduction from income is gone: 48.65 × 26%.
	if diff := after.FederalTax.Sub(before.FederalTax); diff.IsNegative() || diff.GreaterThan(d("12.65")) {
		t.Errorf("federal tax %s after the maximum, %s before", after.FederalTax, before.FederalTax)
	}
	// K2 = 0.14 × (3,519.45 + 1,123.07)
	eq(t, "K2 at maximum", after.Parts.K2.Round(2), "649.95")
}

func TestCPPMonths(t *testing.T) {
	for _, c := range []struct {
		birth, pay string
		applies    bool
		months     int
	}{
		{"1990-05-01", "2026-03-31", true, 12},
		{"2008-06-15", "2026-06-30", false, 6}, // turned 18 this month
		{"2008-06-15", "2026-07-15", true, 6},
		{"2008-12-01", "2026-12-31", false, 0},
		{"2009-01-01", "2026-12-31", false, 0},
		{"1956-02-24", "2026-02-28", true, 2}, // CRA's example
		{"1956-02-24", "2026-03-15", false, 2},
		{"1955-02-24", "2026-01-15", false, 0},
	} {
		ok, m := CPPMonths(date(c.birth), date(c.pay))
		if ok != c.applies || m != c.months {
			t.Errorf("CPPMonths(%s, %s) = %v, %d; want %v, %d", c.birth, c.pay, ok, m, c.applies, c.months)
		}
	}
	r, _ := Calculate(Input{PayDate: date("2026-02-15"), Province: "ON", Periods: 12, Gross: d("20000"), CPPMonths: 2})
	eq(t, "prorated maximum", r.CPP, "705.08")
}
