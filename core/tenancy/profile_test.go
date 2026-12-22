package tenancy

import (
	"errors"
	"reflect"
	"testing"
)

func TestNormaliseProfile(t *testing.T) {
	t.Run("valid: trims, upper-cases, sorts, excludes base currency", func(t *testing.T) {
		in := UpdateProfileInput{
			Name:              "  Acme Ltd  ",
			Address:           " 12 Main St ",
			TaxID:             "  BN123  ",
			BaseCurrency:      " cad ",
			FiscalYearStart:   "2026-04-01",
			AllowedCurrencies: []string{"usd", "CAD", "cny", "usd", ""},
		}
		got, err := normaliseProfile(in)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Name != "Acme Ltd" || got.Address != "12 Main St" || got.TaxID != "BN123" {
			t.Errorf("trim failed: %+v", got)
		}
		if got.BaseCurrency != "CAD" {
			t.Errorf("base currency = %q, want CAD", got.BaseCurrency)
		}
		want := []string{"CNY", "USD"} // base CAD excluded; usd de-duplicated
		if !reflect.DeepEqual(got.AllowedCurrencies, want) {
			t.Errorf("allowed = %v, want %v", got.AllowedCurrencies, want)
		}
	})

	t.Run("blank name rejected", func(t *testing.T) {
		_, err := normaliseProfile(UpdateProfileInput{Name: "   ", BaseCurrency: "CAD"})
		if !errors.Is(err, ErrInvalidProfile) {
			t.Errorf("err = %v, want ErrInvalidProfile", err)
		}
	})

	t.Run("invalid base currency rejected", func(t *testing.T) {
		_, err := normaliseProfile(UpdateProfileInput{Name: "Acme", BaseCurrency: "C4D"})
		if !errors.Is(err, ErrInvalidCurrency) {
			t.Errorf("err = %v, want ErrInvalidCurrency", err)
		}
	})

	t.Run("invalid allowed currency rejected", func(t *testing.T) {
		_, err := normaliseProfile(UpdateProfileInput{Name: "Acme", BaseCurrency: "CAD", AllowedCurrencies: []string{"EURO"}})
		if !errors.Is(err, ErrInvalidCurrency) {
			t.Errorf("err = %v, want ErrInvalidCurrency", err)
		}
	})

	t.Run("bad fiscal year start rejected", func(t *testing.T) {
		_, err := normaliseProfile(UpdateProfileInput{Name: "Acme", BaseCurrency: "CAD", FiscalYearStart: "2026-13-40"})
		if !errors.Is(err, ErrInvalidFiscalYearStart) {
			t.Errorf("err = %v, want ErrInvalidFiscalYearStart", err)
		}
	})

	t.Run("incorporation date: a real day or blank", func(t *testing.T) {
		got, err := normaliseProfile(UpdateProfileInput{Name: "Acme", IncorporationDate: " 2019-02-28 "})
		if err != nil || got.IncorporationDate != "2019-02-28" {
			t.Errorf("got %q, %v", got.IncorporationDate, err)
		}
		if _, err := normaliseProfile(UpdateProfileInput{Name: "Acme", IncorporationDate: "2019-02-29"}); !errors.Is(err, ErrInvalidIncorporationDate) {
			t.Errorf("err = %v, want ErrInvalidIncorporationDate", err)
		}
	})

	t.Run("default base currency when blank", func(t *testing.T) {
		got, err := normaliseProfile(UpdateProfileInput{Name: "Acme"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.BaseCurrency != "CAD" || !reflect.DeepEqual(got.AllowedCurrencies, []string(nil)) {
			t.Errorf("got base=%q allowed=%v", got.BaseCurrency, got.AllowedCurrencies)
		}
	})
}

func TestIsValidCurrencyCode(t *testing.T) {
	cases := map[string]bool{
		"CAD": true, "usd": true, "C": false, "CAR1": false, "C4D": false, "": false, "CA D": false,
	}
	for code, want := range cases {
		if got := IsValidCurrencyCode(code); got != want {
			t.Errorf("IsValidCurrencyCode(%q) = %v, want %v", code, got, want)
		}
	}
}
