package platform

import (
	"regexp"
	"strings"
)

var amountRe = regexp.MustCompile(`^[$€£¥]?\s*(\d{1,15}|\d{1,3}(?:,\d{3}){1,4})(\.\d{0,4})?$`)

// SearchAmount reads a search text as an amount the way people write one:
// "100.52", "1,234.50", "$80". It returns the plain decimal, or "" when the
// text is not an amount.
func SearchAmount(q string) string {
	m := amountRe.FindStringSubmatch(strings.TrimSpace(q))
	if m == nil {
		return ""
	}
	return strings.TrimSuffix(strings.ReplaceAll(m[1], ",", "")+m[2], ".")
}
