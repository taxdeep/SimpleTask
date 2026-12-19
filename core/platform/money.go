// Package platform provides transaction entry points, money handling, module
// registration and HTTP middleware shared by the engine and all functional
// modules.
package platform

import (
	"github.com/shopspring/decimal"
)

// Money is the canonical monetary value. It wraps decimal.Decimal so that no
// layer ever touches a float (ADR D2). Use NewMoneyFromInt / NewMoneyFromString
// constructors; do not construct by hand.
type Money struct {
	v decimal.Decimal
}

// ZeroMoney returns a Money of zero.
func ZeroMoney() Money { return Money{v: decimal.Zero} }

// NewMoneyFromInt builds a Money from an integer amount of major units.
func NewMoneyFromInt(v int64) Money { return Money{v: decimal.NewFromInt(v)} }

// NewMoneyFromString builds a Money from its canonical string form.
// Returns (zero, false) on parse failure instead of panicking, so callers
// surface a typed error rather than a malformed-value crash.
func NewMoneyFromString(s string) (Money, bool) {
	v, err := decimal.NewFromString(s)
	if err != nil {
		return ZeroMoney(), false
	}
	return Money{v: v}, true
}

// String returns the canonical decimal string representation used on the wire.
func (m Money) String() string { return m.v.String() }

// Decimal exposes the underlying decimal.Decimal for callers that must perform
// arithmetic outside this package (gl balances, currency conversion).
func (m Money) Decimal() decimal.Decimal { return m.v }

// IsZero reports whether the amount is exactly zero.
func (m Money) IsZero() bool { return m.v.IsZero() }

// Add returns m + other.
func (m Money) Add(other Money) Money { return Money{v: m.v.Add(other.v)} }

// Sub returns m - other.
func (m Money) Sub(other Money) Money { return Money{v: m.v.Sub(other.v)} }

// Equal reports whether the two amounts are numerically equal.
func (m Money) Equal(other Money) bool { return m.v.Equal(other.v) }

// Cmp returns -1, 0 or 1 comparing m to other.
func (m Money) Cmp(other Money) int { return m.v.Cmp(other.v) }

// MoneySum returns the sum of many amounts. Used by gl to verify a journal
// entry balances: MoneySum(debits).Equal(MoneySum(credits)).
func MoneySum(ms []Money) Money {
	t := ZeroMoney()
	for _, m := range ms {
		t = t.Add(m)
	}
	return t
}

// RoundToMinorUnits rounds a Money to the given number of decimal places using
// half-away-from-zero rounding. Minor places is typically 2 for CAD, 0 for JPY.
// This is the single rounding implementation in the codebase (ADR 2.3);
// currency-specific rules are expressed by calling this with the right places,
// never by implementing their own rounding.
func (m Money) RoundToMinorUnits(places int32) Money {
	return Money{v: m.v.Round(places)}
}

// MulNoRound multiplies by a rate without rounding. Intended only for internal
// MulNoRound multiplies without rounding; use only for intermediate steps; the
// caller must round via RoundToMinorUnits before persisting.
func (m Money) MulNoRound(rate decimal.Decimal) Money {
	return Money{v: m.v.Mul(rate)}
}

// MarshalJSON encodes the amount as a JSON string (e.g. "100.0000"), never as a
// float, so JavaScript clients receive an exact value (ADR D2).
func (m Money) MarshalJSON() ([]byte, error) {
	return []byte(`"` + m.v.String() + `"`), nil
}

// UnmarshalJSON decodes an amount from a JSON string (a JSON number is also
// accepted, for robustness).
func (m *Money) UnmarshalJSON(b []byte) error {
	s := string(b)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	v, err := decimal.NewFromString(s)
	if err != nil {
		return err
	}
	m.v = v
	return nil
}