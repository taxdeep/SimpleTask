package platform

import "testing"

func TestSearchAmount(t *testing.T) {
	for q, want := range map[string]string{
		"100.52": "100.52", " 1,234.50 ": "1234.50", "$80": "80", "$ 1,000,000": "1000000", "100.": "100", "0012": "0012",
		"": "", "INV-100": "", "1,23": "", "1.2.3": "", "2026-01-05": "", "-5": "", "100.52 CAD": "", "1234567890123456": "", ".5": "",
	} {
		if got := SearchAmount(q); got != want {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
}
