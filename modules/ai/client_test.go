package ai

import (
	"bytes"
	"image/png"
	"testing"

	"citus/core/contracts"
)

func TestMask(t *testing.T) {
	for in, out := range map[string]string{
		"Account 01234-1234567 Nov 2026":             "Account ****4567 Nov 2026",
		"4500 1234 5678 9012 due 2026-11-30":         "****9012 due 2026-11-30",
		"20261130 1234567.89 2,345,678.90":           "20261130 1234567.89 2,345,678.90",
		"Nov 03 TIM HORTONS #1234   4.50   1,995.50": "Nov 03 TIM HORTONS #1234   4.50   1,995.50",
		"call 604-555-1234, ref 998877665":           "call ****1234, ref ****7665",
		"2026-11-30 1,234.56 2026-12-01 99.00":       "2026-11-30 1,234.56 2026-12-01 99.00",
	} {
		if got := mask(in); got != out {
			t.Errorf("%q\n got %q\nwant %q", in, got, out)
		}
	}
}

func TestFailure(t *testing.T) {
	for _, c := range []struct {
		status  int
		msg     string
		picture bool
		code    string
		again   bool
	}{
		{401, "bad key", false, "ai.auth", false},
		{429, "You exceeded your current quota", false, "ai.quota", false},
		{429, "slow down", false, "ai.busy", true},
		{503, "overloaded", true, "ai.busy", true},
		{404, "no such model", true, "ai.model", false},
		{400, "image_url is not supported", true, "ai.no_vision", false},
		{400, "too long", false, "ai.failed", false},
	} {
		err, again := failure(c.status, c.msg, c.picture)
		if e := err.(*contracts.AIError); e.Code != c.code || again != c.again {
			t.Errorf("%d %q: %s, again %v", c.status, c.msg, e.Code, again)
		}
	}
}

func TestTidyURL(t *testing.T) {
	for in, out := range map[string]string{
		" https://api.example.com/v1/ ":                "https://api.example.com/v1",
		"https://api.example.com/v1/chat/completions/": "https://api.example.com/v1",
	} {
		if got := tidyURL(in); got != out {
			t.Errorf("%q: %q", in, got)
		}
	}
	if !sameServer("https://A.example.com/v1", "https://a.example.com/v2") || sameServer("https://a.example.com", "http://a.example.com") ||
		sameServer("https://a.example.com", "https://a.example.com:444") {
		t.Error("sameServer")
	}
}

func TestDigits(t *testing.T) {
	b, err := digits("0189")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(b)); err != nil {
		t.Fatal(err)
	}
}
