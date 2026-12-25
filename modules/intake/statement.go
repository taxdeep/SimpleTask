// Package intake takes documents in from outside: a bank or credit card
// statement is uploaded, read (CSV and OFX by code, PDF and pictures by a
// model behind an OpenAI-compatible API), compared with what is already
// booked and shown to a person. Only what that person approves is posted, by
// the accounting modules' ordinary ways (core/contracts.Books).
//
// The model reads and proposes; every check is made by code. The module is
// off until an administrator turns it on for a company.
package intake

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"time"
	"unicode"

	"citus/core/platform"
)

// statement is what a file says, before anything is compared with the books.
// Amounts are signed from the ledger's side: + into the account.
type statement struct {
	Source   string
	Bank     string
	Hint     string // last digits of the account
	Currency string
	Card     *bool // nil: the file does not say
	Pages    int
	From, To string
	Opening  *platform.Money
	Closing  *platform.Money
	Lines    []rawLine
}

type rawLine struct {
	Page        int
	Date        string // YYYY-MM-DD
	Description string
	Amount      platform.Money
	Balance     *platform.Money
	FITID       string
	ChequeNo    string
	Confidence  *float64
	Unseen      bool // the amount is not in the document's text
}

// Refusal is an error with a code the screens know.
type Refusal struct{ Code, Msg string }

func (e *Refusal) Error() string { return e.Msg }

func refuse(code, msg string) error { return &Refusal{Code: "intake." + code, Msg: msg} }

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

func zero(m platform.Money) int { return m.Cmp(platform.ZeroMoney()) }

func neg(m platform.Money) platform.Money { return platform.ZeroMoney().Sub(m) }

func abs(m platform.Money) platform.Money {
	if zero(m) < 0 {
		return neg(m)
	}
	return m
}

var maxAmount = platform.NewMoneyFromInt(1_000_000_000)

// parseAmount reads an amount as banks write it: 1,234.56, (12.00), 12.00-,
// -$5, 12.00 CR and the French 1 234,56.
func parseAmount(s string) (platform.Money, bool) {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		switch r {
		case '$', '\u00a0', '\u202f', '\'', '"', '€', '£':
			return ' '
		case '−', '–':
			return '-'
		}
		return r
	}, s))
	minus := false
	up := strings.ToUpper(s)
	for _, suffix := range []string{"CR", "DR", "CAD", "USD"} {
		up = strings.TrimSpace(strings.TrimSuffix(up, suffix))
	}
	s = up
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		minus, s = true, s[1:len(s)-1]
	}
	s = strings.ReplaceAll(s, " ", "")
	if strings.HasPrefix(s, "-") {
		minus, s = !minus, s[1:]
	} else if strings.HasSuffix(s, "-") {
		minus, s = !minus, s[:len(s)-1]
	}
	s = strings.TrimPrefix(s, "+")
	if i := strings.LastIndexByte(s, ','); i >= 0 && !strings.Contains(s[i:], ".") && len(s)-i == 3 {
		s = strings.ReplaceAll(strings.ReplaceAll(s[:i], ".", ""), ",", "") + "." + s[i+1:]
	}
	s = strings.ReplaceAll(s, ",", "")
	if s == "" || strings.Trim(s, "0123456789.") != "" {
		return platform.ZeroMoney(), false
	}
	m, ok := platform.NewMoneyFromString(s)
	if !ok || m.Cmp(maxAmount) >= 0 {
		return platform.ZeroMoney(), false
	}
	if minus {
		m = neg(m)
	}
	return m, true
}

func validDate(s string) bool {
	t, err := time.Parse(time.DateOnly, s)
	return err == nil && t.Year() >= 1990 && t.Year() <= 2100
}

// days is b - a in days.
func days(a, b string) int {
	x, _ := time.Parse(time.DateOnly, a)
	y, _ := time.Parse(time.DateOnly, b)
	return int(y.Sub(x).Hours() / 24)
}

func addDays(d string, n int) string {
	t, _ := time.Parse(time.DateOnly, d)
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}

// clean makes a description one line of printable text.
func clean(s string, limit int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }), " ")
	if r := []rune(s); len(r) > limit {
		s = strings.TrimSpace(string(r[:limit]))
	}
	return s
}

// fingerprint is the same for the same line of another copy of a statement.
func fingerprint(date, description string, amount platform.Money) string {
	key := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
		return -1
	}, description)
	sum := sha256.Sum256([]byte(date + "|" + amount.RoundToMinorUnits(2).Decimal().StringFixed(2) + "|" + key))
	return hex.EncodeToString(sum[:16])
}

// Words banks put before the name of the merchant.
var bankWords = regexp.MustCompile(`(?i)^(?:` + strings.Join([]string{
	`pos(?: purchase| w/d)?`, `point of sale`, `interac(?: purchase| retail purchase)?`, `retail purchase`, `contactless`,
	`visa debit(?: purchase| retail purchase)?`, `debit card purchase`, `purchase`, `idp purchase`, `opos`, `fpos`,
	`pre-?authorized (?:debit|payment|credit)`, `preauth(?:orized)?(?: debit| payment)?`, `pad`, `eft (?:debit|credit)`,
	`bill payment`, `online bill payment`, `internet bill payment`, `electronic funds transfer`,
	`misc(?:ellaneous)? payments?`, `direct deposit`, `sq`, `tst`, `paypal`, `sp`, `achat`, `paiement`,
}, "|") + `)\b[\s*:/-]*`)

// Descriptions that say how money moved and not with whom.
var nobody = regexp.MustCompile(`(?i)^(?:interac|e-?transfer|etransfer|transfer|tfr|deposit|dépôt|depot|cheque|check|chq|withdrawal|retrait|atm|abm|cash|payment|branch|mobile|send|autodeposit|virement|debit|credit|memo)\b`)

// merchant is the name behind a description, the key of a rule; "" when the
// description names nobody.
func merchant(description string) string {
	s := strings.TrimSpace(description)
	for {
		t := bankWords.ReplaceAllString(s, "")
		if t == s || strings.TrimSpace(t) == "" {
			break
		}
		s = strings.TrimSpace(t)
	}
	if nobody.MatchString(s) {
		return ""
	}
	var words []string
	letters := 0
	for _, w := range strings.FieldsFunc(strings.ToUpper(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '&' && r != '\'' && r != '.'
	}) {
		w = strings.Trim(w, ".'")
		if strings.ContainsFunc(w, unicode.IsDigit) {
			// Store and reference numbers follow the name.
			if letters >= 3 {
				break
			}
			if len(w) > 3 {
				continue
			}
		}
		if w == "" {
			continue
		}
		words = append(words, w)
		letters += len(w)
		if len(words) == 4 {
			break
		}
	}
	if letters < 3 {
		return ""
	}
	return strings.Join(words, " ")
}
