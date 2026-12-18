package platform

import "testing"

func TestMoneyParse(t *testing.T) {
	m, ok := NewMoneyFromString("123.45")
	if !ok || m.String() != "123.45" {
		t.Fatalf("expected 123.45 ok, got %s %v", m.String(), ok)
	}
	if _, ok := NewMoneyFromString("not-a-number"); ok {
		t.Fatalf("expected parse failure for garbage")
	}
}

func TestMoneyArithmetic(t *testing.T) {
	a, _ := NewMoneyFromString("100.00")
	b, _ := NewMoneyFromString("25.50")
	// decimal normalizes trailing zeros: 74.50 -> 74.5
	if got := a.Sub(b).String(); got != "74.5" {
		t.Fatalf("expected 74.5, got %s", got)
	}
	if !a.Add(b).Equal(mustMoney("125.50")) {
		t.Fatalf("add mismatch")
	}
}

func TestMoneyRound(t *testing.T) {
	v, _ := NewMoneyFromString("12.3456")
	if got := v.RoundToMinorUnits(2).String(); got != "12.35" {
		t.Fatalf("expected 12.35, got %s", got)
	}
}

func mustMoney(s string) Money {
	m, ok := NewMoneyFromString(s)
	if !ok {
		panic(s)
	}
	return m
}