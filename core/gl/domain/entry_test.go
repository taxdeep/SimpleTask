package gl_domain

import (
	"testing"

	"citus/core/platform"
)

func m(s string) platform.Money {
	v, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic("bad money: " + s)
	}
	return v
}

func TestValidateBalanced_Ok(t *testing.T) {
	lines := []Line{
		{AccountCode: "1000", Debit: m("100.00"), BaseDebit: m("100.00")},
		{AccountCode: "4000", Credit: m("100.00"), BaseCredit: m("100.00")},
	}
	if err := ValidateBalanced(lines); err != nil {
		t.Fatalf("expected balanced, got %v", err)
	}
}

func TestValidateBalanced_Unbalanced(t *testing.T) {
	lines := []Line{
		{AccountCode: "1000", Debit: m("100.00"), BaseDebit: m("100.00")},
		{AccountCode: "4000", Credit: m("90.00"), BaseCredit: m("90.00")},
	}
	if err := ValidateBalanced(lines); err == nil {
		t.Fatalf("expected unbalanced error, got nil")
	}
}

func TestValidateBalanced_SingleLine(t *testing.T) {
	lines := []Line{
		{AccountCode: "1000", Debit: m("100.00"), BaseDebit: m("100.00")},
	}
	if err := ValidateBalanced(lines); err == nil {
		t.Fatalf("expected single-line error, got nil")
	}
}

func TestValidateLineSides_BothZero(t *testing.T) {
	lines := []Line{{AccountCode: "1000"}}
	if err := ValidateLineSides(lines, false); err == nil {
		t.Fatalf("expected both-zero error, got nil")
	}
}

func TestValidateLineSides_BothNonZero(t *testing.T) {
	lines := []Line{
		{AccountCode: "1000", Debit: m("10"), Credit: m("10"), BaseDebit: m("10"), BaseCredit: m("10")},
	}
	if err := ValidateLineSides(lines, false); err == nil {
		t.Fatalf("expected both-nonzero error, got nil")
	}
}

func TestMoneySum(t *testing.T) {
	sum := platform.MoneySum([]platform.Money{m("1.01"), m("2.02"), m("3.03")})
	if sum.String() != "6.06" {
		t.Fatalf("expected 6.06, got %s", sum.String())
	}
}
func TestManualEntryType(t *testing.T) {
	for _, ok := range []EntryType{"", EntryNormal, EntryAdjusting, EntryOpening} {
		if _, err := ManualEntryType(ok); err != nil {
			t.Fatalf("%q should be allowed: %v", ok, err)
		}
	}
	if got, _ := ManualEntryType(""); got != EntryNormal {
		t.Fatalf("empty type should default to normal, got %q", got)
	}
	for _, bad := range []EntryType{EntryClosing, EntryReversal, "bogus"} {
		if _, err := ManualEntryType(bad); err == nil {
			t.Fatalf("%q must be refused", bad)
		}
	}
}

func TestPriceManualLines(t *testing.T) {
	lines := []Line{
		// Foreign line: base = amount × rate rounded to cents; client base ignored.
		{AccountCode: "1100", Debit: m("1000.00"), BaseDebit: m("1000.00"), Currency: "usd", Rate: m("1.3567")},
		// Base line with a stray rate: the rate is forced to 1.
		{AccountCode: "4000", Credit: m("1356.70"), Currency: "CAD", Rate: m("2")},
		// No currency: base currency.
		{AccountCode: "6000", Debit: m("5.00")},
	}
	if err := PriceManualLines(lines, "CAD"); err != nil {
		t.Fatalf("price: %v", err)
	}
	if lines[0].Currency != "USD" || !lines[0].BaseDebit.Equal(m("1356.70")) || !lines[0].BaseCredit.IsZero() {
		t.Fatalf("foreign line: %+v", lines[0])
	}
	if !lines[1].Rate.Equal(m("1")) || !lines[1].BaseCredit.Equal(m("1356.70")) {
		t.Fatalf("base line: %+v", lines[1])
	}
	if lines[2].Currency != "CAD" || !lines[2].BaseDebit.Equal(m("5.00")) {
		t.Fatalf("default currency line: %+v", lines[2])
	}

	if err := PriceManualLines([]Line{{Debit: m("1"), Currency: "USD"}}, "CAD"); err == nil {
		t.Fatal("a foreign line without rate must be refused")
	}
	if err := PriceManualLines([]Line{{Debit: m("1"), Currency: "DOLLAR"}}, "CAD"); err == nil {
		t.Fatal("a non-ISO currency must be refused")
	}
}

// A line with a base amount only is for an exchange revaluation; it still
// needs exactly one base side.
func TestValidateLineSides_BaseOnly(t *testing.T) {
	ok := []Line{{AccountCode: "1015", Currency: "USD", BaseDebit: m("50")}}
	if err := ValidateLineSides(ok, false); err == nil {
		t.Fatal("a base-only line must be refused outside a revaluation")
	}
	if err := ValidateLineSides(ok, true); err != nil {
		t.Fatalf("revaluation line: %v", err)
	}
	if err := ValidateLineSides([]Line{{AccountCode: "1015", Currency: "USD"}}, true); err == nil {
		t.Fatal("a line without any amount must be refused")
	}
}
