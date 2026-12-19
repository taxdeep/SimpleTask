// Package calc computes Canadian statutory payroll deductions (CPP, CPP2, EI,
// federal and provincial income tax) for one regular pay, following the CRA
// "Payroll Deductions Formulas" (T4127), Option 1.
//
// The package is pure: no database, no clock, no floats. Every amount is a
// decimal. Table values live in rate books, one per T4127 edition, selected by
// the pay date (CRA publishes a January edition each year and sometimes a July
// one for mid-year changes).
//
// Quebec is not supported: QPP, QPIP and Quebec income tax follow Revenu
// Québec's formulas, not T4127. Employees outside Canada are not supported
// either. Validate figures against CRA's PDOC before relying on them; this is
// not tax advice.
package calc

import (
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// ErrNoRateBook is returned when no rate book covers the pay date.
var ErrNoRateBook = errors.New("payroll: no CRA rate book for this pay date")

// Brackets is one T4127 Table 8.1 schedule: Thresholds[i] is the lower bound
// of band i, Rates[i] the rate (R or V) and Constants[i] the constant (K or KP).
type Brackets struct {
	Thresholds []decimal.Decimal
	Rates      []decimal.Decimal
	Constants  []decimal.Decimal
}

// For returns the rate and constant for annual taxable income a.
func (b Brackets) For(a decimal.Decimal) (rate, constant decimal.Decimal) {
	i := 0
	for j := range b.Thresholds {
		if a.GreaterThanOrEqual(b.Thresholds[j]) {
			i = j
		}
	}
	return b.Rates[i], b.Constants[i]
}

// Lowest is the lowest rate of the schedule (used for K1/K2 credits).
func (b Brackets) Lowest() decimal.Decimal { return b.Rates[0] }

// PhaseOut is a personal amount that is Full up to net income Lower, falls
// linearly to Reduced at Upper, and stays at Reduced above it (federal BPAF,
// Manitoba BPAMB).
type PhaseOut struct {
	Full, Reduced decimal.Decimal
	Lower, Upper  decimal.Decimal
}

// Amount returns the personal amount for net income ni.
func (p PhaseOut) Amount(ni decimal.Decimal) decimal.Decimal {
	switch {
	case ni.LessThanOrEqual(p.Lower):
		return p.Full
	case ni.GreaterThanOrEqual(p.Upper):
		return p.Reduced
	}
	drop := p.Full.Sub(p.Reduced).Mul(ni.Sub(p.Lower)).Div(p.Upper.Sub(p.Lower))
	return round2(p.Full.Sub(drop))
}

// CPP holds Tables 8.3–8.6 (Canada except Quebec).
type CPP struct {
	YMPE, YAMPE       decimal.Decimal
	BasicExemption    decimal.Decimal
	TotalRate         decimal.Decimal // base + first additional
	BaseRate          decimal.Decimal
	FirstAdditional   decimal.Decimal
	SecondRate        decimal.Decimal // CPP2
	MaxTotal, MaxBase decimal.Decimal // employee maximums
	MaxSecond         decimal.Decimal // CPP2 employee maximum
}

// EI holds Table 8.7 (Canada except Quebec).
type EI struct {
	MaxInsurable decimal.Decimal
	Rate         decimal.Decimal
	MaxPremium   decimal.Decimal
	// EmployerFactor multiplies the employee premium (1.4).
	EmployerFactor decimal.Decimal
}

// Province is one jurisdiction's tax schedule and default personal amount.
type Province struct {
	Brackets Brackets
	// Basic is the Table 8.2 basic personal amount used when no provincial
	// TD1 is filed. Manitoba and Yukon use formulas instead (see Book).
	Basic decimal.Decimal
}

// OntarioRules are the Ontario surtax (V1), health premium (V2) and tax
// reduction (S) parameters.
type OntarioRules struct {
	SurtaxLower, SurtaxUpper decimal.Decimal // V1: 20% over Lower, +36% over Upper
	ReductionBasic           decimal.Decimal // S: 2 × (Basic + Y) − (T4 + V1)
	ReductionPerDependant    decimal.Decimal // Y per dependant
}

// BCRules is the BC tax reduction (factor S).
type BCRules struct {
	Max       decimal.Decimal // full reduction while A ≤ Threshold
	Threshold decimal.Decimal
	Rate      decimal.Decimal // reduction of Max per dollar above Threshold
	Cutoff    decimal.Decimal // S = 0 above this income
}

// Book is every table-driven amount of one T4127 edition.
type Book struct {
	Edition   string
	Effective time.Time // first pay date the edition applies to

	Federal Brackets
	CEA     decimal.Decimal // Canada employment amount
	BPAF    PhaseOut        // federal basic personal amount
	BPAMB   PhaseOut        // Manitoba basic personal amount

	Provinces map[string]Province

	CPP CPP
	EI  EI

	AlbertaK5PThreshold decimal.Decimal
	Ontario             OntarioRules
	BC                  BCRules
}

// books is every edition shipped, oldest first.
var books = []Book{jan2026, jul2026, jan2027}

// BookFor returns the edition that applies to a pay date: the latest one in
// effect on that date, within the same calendar year (a pay in a year with no
// edition shipped is refused rather than taxed on last year's tables).
func BookFor(payDate time.Time) (Book, error) {
	var found *Book
	for i := range books {
		b := &books[i]
		if b.Effective.Year() == payDate.Year() && !payDate.Before(b.Effective) {
			found = b
		}
	}
	if found == nil {
		return Book{}, fmt.Errorf("%w: %s", ErrNoRateBook, payDate.Format("2006-01-02"))
	}
	return *found, nil
}

// Editions lists the shipped editions, oldest first.
func Editions() []string {
	out := make([]string, len(books))
	for i, b := range books {
		out[i] = b.Edition
	}
	return out
}
