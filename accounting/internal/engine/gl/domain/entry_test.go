package gl_domain

import (
	"testing"

	"simpletask/accounting/internal/engine/platform"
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
	if err := ValidateLineSides(lines); err == nil {
		t.Fatalf("expected both-zero error, got nil")
	}
}

func TestValidateLineSides_BothNonZero(t *testing.T) {
	lines := []Line{
		{AccountCode: "1000", Debit: m("10"), Credit: m("10"), BaseDebit: m("10"), BaseCredit: m("10")},
	}
	if err := ValidateLineSides(lines); err == nil {
		t.Fatalf("expected both-nonzero error, got nil")
	}
}

func TestMoneySum(t *testing.T) {
	sum := platform.MoneySum([]platform.Money{m("1.01"), m("2.02"), m("3.03")})
	if sum.String() != "6.06" {
		t.Fatalf("expected 6.06, got %s", sum.String())
	}
}