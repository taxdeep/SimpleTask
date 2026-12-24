package intake

import (
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Account, card and phone numbers: digits in one piece, joined by hyphens, or
// in a card's groups of four.
var numbers = regexp.MustCompile(`\d{4} \d{4} \d{4} \d{1,7}|\d{4} \d{6} \d{5}|\d[\d-]{5,}\d`)

// mask hides long numbers but for their last four digits, before anything is
// sent to the model. Amounts and dates are left alone.
func mask(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range numbers.FindAllStringIndex(s, -1) {
		tok := s[m[0]:m[1]]
		if m[1] < len(s)-1 && (s[m[1]] == '.' || s[m[1]] == ',') && isDigit(s[m[1]+1]) {
			continue // the whole part of an amount
		}
		if m[0] > 1 && (s[m[0]-1] == '.' || s[m[0]-1] == ',') && isDigit(s[m[0]-2]) {
			continue
		}
		digits := strings.Map(func(r rune) rune {
			if unicode.IsDigit(r) {
				return r
			}
			return -1
		}, tok)
		if len(digits) < 7 || isDate(tok) {
			continue
		}
		b.WriteString(s[last:m[0]])
		b.WriteString("****" + digits[len(digits)-4:])
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isDate(s string) bool {
	for _, f := range []string{"20060102", "2006-01-02", "01-02-2006", "02-01-2006"} {
		if t, err := time.Parse(f, s); err == nil && t.Year() >= 1990 && t.Year() <= 2100 {
			return true
		}
	}
	return false
}

// lastDigits are the last four digits of an account number, "" without four.
func lastDigits(s string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	if len(digits) < 4 {
		return ""
	}
	return digits[len(digits)-4:]
}
