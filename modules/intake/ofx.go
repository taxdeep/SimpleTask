package intake

import (
	"html"
	"regexp"
	"strings"
	"time"
)

func isOFX(text string) bool {
	head := strings.ToUpper(text[:min(len(text), 4096)])
	return strings.Contains(head, "OFXHEADER") || strings.Contains(head, "<OFX>")
}

// tag is the value of the first <NAME> in a piece of an OFX file, whether it
// is closed (XML) or runs to the next tag (SGML).
func tag(s, name string) string {
	i := strings.Index(s, "<"+name+">")
	if i < 0 {
		return ""
	}
	s = s[i+len(name)+2:]
	if j := strings.IndexAny(s, "<\r\n"); j >= 0 {
		s = s[:j]
	}
	return strings.TrimSpace(html.UnescapeString(s))
}

var upperTag = regexp.MustCompile(`</?[A-Za-z0-9.]+>`)

func ofxDate(s string) string {
	if len(s) < 8 {
		return ""
	}
	t, err := time.Parse("20060102", s[:8])
	if err != nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

// parseOFX reads an OFX or QFX file: amounts are signed from the ledger's
// side already, and every transaction has the bank's own id.
func parseOFX(b []byte) (statement, error) {
	text := upperTag.ReplaceAllStringFunc(decodeText(b), strings.ToUpper)
	st := statement{Source: "ofx", Bank: clean(tag(text, "ORG"), 80), Hint: lastDigits(tag(text, "ACCTID")), Currency: strings.ToUpper(tag(text, "CURDEF"))}
	if len(st.Currency) != 3 {
		st.Currency = ""
	}
	card := strings.Contains(text, "<CCSTMTRS>")
	st.Card = &card
	if strings.Count(text, "<ACCTID>") > 1 {
		return st, refuse("many_accounts", "the file holds more than one account; download one file per account")
	}
	parts := strings.Split(text, "<STMTTRN>")
	for _, p := range parts[1:] {
		p, _, _ = strings.Cut(p, "</STMTTRN>")
		date := ofxDate(tag(p, "DTPOSTED"))
		amt, ok := parseAmount(tag(p, "TRNAMT"))
		if date == "" || !ok {
			return st, refuse("unreadable", "a transaction of the file has no date or no amount")
		}
		if zero(amt) == 0 {
			continue
		}
		name, memo := tag(p, "NAME"), tag(p, "MEMO")
		if memo != "" && !strings.Contains(name, memo) {
			name += " " + memo
		}
		st.Lines = append(st.Lines, rawLine{Date: date, Amount: amt, Description: clean(name, 200),
			FITID: clean(tag(p, "FITID"), 255), ChequeNo: chequeNumber(tag(p, "CHECKNUM"))})
	}
	if len(st.Lines) == 0 {
		return st, refuse("no_lines", "the file has no transactions")
	}
	finish(&st, false)
	if i := strings.Index(text, "<LEDGERBAL>"); i >= 0 {
		if bal, ok := parseAmount(tag(text[i:], "BALAMT")); ok {
			// The balance of the day the file was made; only that of the last
			// line's day can be checked against the lines, and there is no
			// opening balance to check it with.
			st.Closing = &bal
		}
	}
	return st, nil
}
