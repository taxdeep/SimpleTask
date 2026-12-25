package http

import (
	"net/http"
	"testing"
)

func TestRequiredRank(t *testing.T) {
	cases := []struct {
		method, sub string
		want        int
	}{
		{http.MethodGet, "ar/invoices", rankViewer},
		{http.MethodGet, "gl/periods", rankViewer},
		{http.MethodHead, "reporting/trial-balance", rankViewer},
		{http.MethodPatch, "language", rankViewer},

		{http.MethodPost, "ar/invoices", rankAccountant},
		{http.MethodPost, "ap/payments", rankAccountant},
		{http.MethodPost, "bank/transactions", rankAccountant},
		{http.MethodPost, "gl/journal-entries", rankAccountant},
		{http.MethodPost, "gl/journal-entries/x/reverse", rankAccountant},
		{http.MethodDelete, "parties/x", rankAccountant},
		{http.MethodPost, "some-future-module/thing", rankAccountant}, // unknown writes never fall to viewer

		{http.MethodPatch, "fiscal-year-start", rankAdmin},
		{http.MethodPatch, "profile", rankAdmin},
		{http.MethodGet, "numbering", rankViewer},
		{http.MethodPut, "numbering", rankAdmin},
		{http.MethodGet, "cheques", rankViewer},
		{http.MethodGet, "cheques/books", rankViewer},
		{http.MethodPut, "cheques/books/1010", rankAdmin},
		{http.MethodPost, "cheques/spoiled", rankAccountant},
		{http.MethodDelete, "cheques/0b9e5a0c-0000-4000-8000-000000000001", rankAdmin},
		{http.MethodGet, "ai", rankViewer},
		{http.MethodGet, "ai/actions", rankViewer},
		{http.MethodPut, "ai", rankAdmin},
		{http.MethodGet, "intake/merchants", rankViewer},
		{http.MethodPut, "intake/merchants", rankAccountant},
		{http.MethodDelete, "intake/merchants/names", rankAccountant},
		{http.MethodPost, "intake/merchants/booked", rankAccountant},
		{http.MethodPut, "ar/settings", rankAdmin},
		{http.MethodPut, "ap/settings", rankAdmin},
		{http.MethodPost, "members", rankAdmin},
		{http.MethodDelete, "members/u", rankAdmin},
		{http.MethodPut, "gl/periods/p/status", rankAdmin},
		{http.MethodPost, "gl/periods/year-end-close", rankAdmin},
		{http.MethodPost, "gl/periods/fiscal-years", rankAdmin},
		{http.MethodPost, "gl/accounts", rankAdmin},
		{http.MethodPut, "gl/accounts/4000", rankAdmin},
		{http.MethodPost, "tax/codes", rankAdmin},
		{http.MethodPost, "tax/returns", rankAdmin},
		{http.MethodPost, "tax/calculate", rankViewer},
		{http.MethodPost, "taxonomy", rankAccountant}, // segment boundary, not a "tax" prefix

		// Payroll is confidential: even reads need admin.
		{http.MethodGet, "payroll/employees", rankAdmin},
		{http.MethodGet, "payroll/runs/x", rankAdmin},
		{http.MethodPost, "payroll/runs/x/finalize", rankAdmin},
		{http.MethodGet, "payrolls", rankViewer}, // segment boundary
	}
	for _, c := range cases {
		if got := requiredRank(c.method, c.sub); got != c.want {
			t.Errorf("requiredRank(%s, %q) = %d, want %d", c.method, c.sub, got, c.want)
		}
	}
}

func TestIsUUID(t *testing.T) {
	good := []string{"00000000-0000-0000-0000-000000000001", "A8CE8817-b43e-4b4a-ae02-f44a0bc1f70a"}
	bad := []string{"", "not-a-uuid", "00000000-0000-0000-0000-00000000000", "00000000000000000000000000000000000x",
		"00000000-0000-0000-0000-00000000000g", "00000000-0000-0000-0000-000000000001/"}
	for _, s := range good {
		if !isUUID(s) {
			t.Errorf("isUUID(%q) = false", s)
		}
	}
	for _, s := range bad {
		if isUUID(s) {
			t.Errorf("isUUID(%q) = true", s)
		}
	}
}
