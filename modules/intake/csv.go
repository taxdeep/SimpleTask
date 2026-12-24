package intake

import (
	"encoding/csv"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"citus/core/platform"
)

// Layout says which column of a CSV file is what; -1 is "none". It is found
// by code and may be corrected by a person.
type Layout struct {
	Delimiter  string `json:"delimiter"`
	FirstRow   int    `json:"first_row"` // the first row with a transaction, from 0
	Date       int    `json:"date"`
	DateFormat string `json:"date_format"`
	Text       []int  `json:"text"`
	Amount     int    `json:"amount"` // signed; or
	Out        int    `json:"out"`
	In         int    `json:"in"`
	Balance    int    `json:"balance"`
	Cheque     int    `json:"cheque"`
	// Flip: the file writes money out as positive.
	Flip bool `json:"flip"`
	// Set: a person said so.
	Set bool `json:"set"`
}

// DateFormats are the ones read, in the order they are tried.
var DateFormats = []struct{ Name, layout string }{
	{"YYYY-MM-DD", "2006-1-2"}, {"YYYY/MM/DD", "2006/1/2"}, {"YYYYMMDD", "20060102"},
	{"MM/DD/YYYY", "1/2/2006"}, {"DD/MM/YYYY", "2/1/2006"}, {"MM-DD-YYYY", "1-2-2006"}, {"DD-MM-YYYY", "2-1-2006"}, {"DD.MM.YYYY", "2.1.2006"},
	{"MM/DD/YY", "1/2/06"}, {"DD/MM/YY", "2/1/06"},
	{"DD Mon YYYY", "2 Jan 2006"}, {"Mon DD, YYYY", "Jan 2, 2006"}, {"DD-Mon-YYYY", "2-Jan-2006"}, {"DD-Mon-YY", "2-Jan-06"},
}

func readDate(s, format string) (string, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ". ", " ")
	for _, f := range DateFormats {
		if f.Name != format {
			continue
		}
		t, err := time.Parse(f.layout, s)
		if err != nil { // a time of day after the date
			if head, _, ok := strings.Cut(s, " "); ok && !strings.Contains(f.layout, " ") {
				t, err = time.Parse(f.layout, head)
			}
		}
		if err == nil && t.Year() >= 1990 && t.Year() <= 2100 {
			return t.Format(time.DateOnly), true
		}
	}
	return "", false
}

// decodeText returns a text file as UTF-8.
func decodeText(b []byte) string {
	b = []byte(strings.TrimPrefix(string(b), "\ufeff"))
	if utf8.Valid(b) {
		return string(b)
	}
	r := make([]rune, len(b)) // Windows-1252 but for a few signs
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

const maxRows = 5000

// readRows splits a CSV file into rows; the delimiter is the one that gives
// the most columns.
func readRows(b []byte, delimiter string) (rows [][]string, used string, err error) {
	text := decodeText(b)
	try := []string{",", ";", "\t", "|"}
	if delimiter != "" {
		try = []string{delimiter}
	}
	best := 0
	for _, d := range try {
		r := csv.NewReader(strings.NewReader(text))
		r.Comma = rune(d[0])
		r.FieldsPerRecord, r.LazyQuotes, r.TrimLeadingSpace = -1, true, true
		var got [][]string
		cells := 0
		for {
			rec, err := r.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, "", refuse("unreadable", "the file is not a readable CSV: "+err.Error())
			}
			if len(got) == maxRows {
				return nil, "", refuse("too_long", "the file has more than 5000 rows")
			}
			for i := range rec {
				rec[i] = strings.TrimSpace(rec[i])
			}
			if len(rec) >= 3 {
				cells += len(rec)
			}
			got = append(got, rec)
		}
		if cells > best || rows == nil {
			best, rows, used = cells, got, d
		}
	}
	return rows, used, nil
}

func cell(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return row[i]
}

// Column names, in the order they are preferred.
var (
	dateNames    = []string{"transaction date", "date posted", "posted date", "posting date", "date de transaction", "date de l'opération", "date"}
	amountNames  = []string{"cad$", "transaction amount", "amount", "montant"}
	outNames     = []string{"withdrawals", "withdrawal", "debit", "money out", "funds out", "paid out", "charges", "débit", "retraits", "retrait"}
	inNames      = []string{"deposits", "deposit", "credit", "money in", "funds in", "paid in", "payments", "crédit", "dépôts", "dépôt"}
	balanceNames = []string{"running balance", "balance", "solde"}
	chequeNames  = []string{"cheque number", "check number", "cheque no", "cheque", "chèque"}
	textNames    = []string{"description", "sub-description", "payee", "merchant", "memo", "details", "name", "libellé", "transaction details"}
)

// named finds a column by its name: exact first, then the names contained in
// a longer one.
func named(header []string, names []string, taken map[int]bool) int {
	for _, exact := range []bool{true, false} {
		for _, n := range names {
			for i, h := range header {
				h = strings.ToLower(strings.TrimSpace(h))
				if !taken[i] && (h == n || !exact && strings.Contains(h, n) && !strings.Contains(h, "/")) {
					return i
				}
			}
		}
	}
	return -1
}

func headerLayout(rows [][]string) (Layout, bool) {
	for i, row := range rows[:min(len(rows), 15)] {
		if i+1 >= len(rows) || len(row) < 3 {
			continue
		}
		taken := map[int]bool{}
		pick := func(names []string) int {
			c := named(row, names, taken)
			if c >= 0 {
				taken[c] = true
			}
			return c
		}
		l := Layout{FirstRow: i + 1, Text: []int{}}
		if l.Date = pick(dateNames); l.Date < 0 {
			continue
		}
		l.Cheque, l.Balance = pick(chequeNames), pick(balanceNames)
		l.Out, l.In = pick(outNames), pick(inNames)
		l.Amount = pick(amountNames)
		if l.Out >= 0 && l.In >= 0 {
			l.Amount = -1
		} else {
			for _, c := range []int{l.Out, l.In} {
				delete(taken, c)
			}
			l.Out, l.In = -1, -1
		}
		if l.Amount < 0 && l.Out < 0 {
			continue
		}
		for c, h := range row {
			h = strings.ToLower(h)
			if !taken[c] && slices.ContainsFunc(textNames, func(n string) bool { return strings.HasPrefix(h, n) }) {
				l.Text = append(l.Text, c)
			}
		}
		// RBC has a column per currency; use the one with something in it.
		if usd := named(row, []string{"usd$"}, nil); usd >= 0 && !filled(rows[i+1:], l.Amount) {
			l.Amount = usd
		}
		return l, true
	}
	return Layout{}, false
}

func filled(rows [][]string, c int) bool {
	return slices.ContainsFunc(rows, func(r []string) bool { return cell(r, c) != "" })
}

var longNumber = regexp.MustCompile(`^[\d*Xx -]{8,}$`)

// bareLayout reads a file without a header (TD, CIBC): what a column is
// shows from what is in it.
func bareLayout(rows [][]string) (Layout, bool) {
	l := Layout{Date: -1, Amount: -1, Out: -1, In: -1, Balance: -1, Cheque: -1, Text: []int{}}
	width := 0
	for _, r := range rows {
		width = max(width, len(r))
	}
	var full, part []int // columns of amounts: in every row, in some
	bestText := 0
	text := -1
	for c := range width {
		n, dates, amounts, letters := 0, 0, 0, 0
		for _, r := range rows {
			v := cell(r, c)
			if v == "" {
				continue
			}
			n++
			if slices.ContainsFunc(DateFormats, func(f struct{ Name, layout string }) bool { _, ok := readDate(v, f.Name); return ok }) {
				dates++
			} else if _, ok := parseAmount(v); ok && !longNumber.MatchString(v) {
				amounts++
			} else if strings.ContainsFunc(v, func(r rune) bool { return r >= 'A' }) {
				letters += len(v)
			}
		}
		switch {
		case n == 0:
		case dates == n && n == len(rows):
			if l.Date < 0 {
				l.Date = c
			}
		case amounts == n && n == len(rows):
			full = append(full, c)
		case amounts == n:
			part = append(part, c)
		case letters > bestText:
			bestText, text = letters, c
		}
	}
	if text >= 0 {
		l.Text = []int{text}
	}
	switch {
	case len(part) >= 2:
		l.Out, l.In = part[0], part[1]
		if len(full) > 0 {
			l.Balance = full[len(full)-1]
		}
	case len(full) >= 1:
		l.Amount = full[0]
		if len(full) > 1 {
			l.Balance = full[1]
		}
	}
	return l, l.Date >= 0 && (l.Amount >= 0 || l.Out >= 0)
}

// dateFormat is the format every date of the column has. Where day and month
// could be either, the shorter period is the likelier one.
func dateFormat(rows [][]string, c int) string {
	best, span := "", 0
	for _, f := range DateFormats {
		lo, hi, n := "", "", 0
		ok := true
		for _, r := range rows {
			v := cell(r, c)
			if v == "" {
				continue
			}
			d, good := readDate(v, f.Name)
			if !good {
				ok = false
				break
			}
			n++
			if lo == "" || d < lo {
				lo = d
			}
			hi = max(hi, d)
		}
		if ok && n > 0 {
			if s := days(lo, hi); best == "" || s < span {
				best, span = f.Name, s
			}
		}
	}
	return best
}

// signature tells the files of one kind from others: the header, or the
// columns of a file without one.
func signature(rows [][]string, l Layout) string {
	if l.FirstRow > 0 {
		return strings.ToLower(strings.Join(rows[l.FirstRow-1], "|"))
	}
	return "bare:" + strconv.Itoa(len(rows[0]))
}

// detectLayout finds the columns; ok is false when a person must say.
func detectLayout(b []byte) (l Layout, sig string, ok bool, err error) {
	rows, delim, err := readRows(b, "")
	if err != nil {
		return l, "", false, err
	}
	rows = trimEnd(rows)
	if len(rows) == 0 {
		return l, "", false, refuse("no_lines", "the file has no transactions")
	}
	if l, ok = headerLayout(rows); !ok {
		l, ok = bareLayout(rows)
	}
	l.Delimiter = delim
	if ok {
		body := trimFooter(rows[l.FirstRow:], l.Date)
		l.DateFormat = dateFormat(body, l.Date)
		ok = l.DateFormat != "" && len(l.Text) > 0
	}
	return l, signature(rows, l), ok, nil
}

func trimEnd(rows [][]string) [][]string {
	return slices.DeleteFunc(rows, func(r []string) bool {
		return !slices.ContainsFunc(r, func(v string) bool { return v != "" })
	})
}

// trimFooter drops the rows after the transactions (totals, notes): those
// without anything that could be a date.
func trimFooter(rows [][]string, date int) [][]string {
	return slices.DeleteFunc(slices.Clone(rows), func(r []string) bool {
		return !strings.ContainsFunc(cell(r, date), func(c rune) bool { return c >= '0' && c <= '9' })
	})
}

// parseCSV reads the transactions of a file. card tells how a single amount
// column is likely signed when the running balance does not.
func parseCSV(b []byte, l Layout, card bool, detected bool) (statement, Layout, error) {
	st := statement{Source: "csv"}
	rows, _, err := readRows(b, l.Delimiter)
	if err != nil {
		return st, l, err
	}
	rows = trimEnd(rows)
	if l.FirstRow < 0 || l.FirstRow >= len(rows) {
		return st, l, refuse("no_lines", "the file has no transactions")
	}
	positive := 0
	for _, r := range trimFooter(rows[l.FirstRow:], l.Date) {
		d, ok := readDate(cell(r, l.Date), l.DateFormat)
		if !ok {
			return st, l, refuse("bad_layout", "not a date: "+cell(r, l.Date))
		}
		var amt platform.Money
		if l.Amount >= 0 {
			amt, ok = parseAmount(cell(r, l.Amount))
		} else {
			out, isOut := parseAmount(cell(r, l.Out))
			in, isIn := parseAmount(cell(r, l.In))
			ok = isOut || isIn
			amt = abs(in).Sub(abs(out))
		}
		if !ok {
			if cell(r, l.Amount)+cell(r, l.Out)+cell(r, l.In) == "" {
				continue // a line without money, such as "opening balance"
			}
			return st, l, refuse("bad_layout", "not an amount in the row of "+cell(r, l.Date))
		}
		if zero(amt) == 0 {
			continue
		}
		if zero(amt) > 0 {
			positive++
		}
		for c := range r {
			// The account the file is of, where it has a column for it.
			if v := strings.Trim(r[c], "'"); st.Hint == "" && c != l.Date && c != l.Cheque && c != l.Amount && longNumber.MatchString(v) && !isDate(v) {
				st.Hint = lastDigits(v[max(0, len(v)-4):])
			}
		}
		var parts []string
		for _, c := range l.Text {
			if v := clean(cell(r, c), 200); v != "" && !slices.Contains(parts, v) {
				parts = append(parts, v)
			}
		}
		line := rawLine{Date: d, Amount: amt, Description: clean(strings.Join(parts, " "), 200), ChequeNo: chequeNumber(cell(r, l.Cheque))}
		if bal, ok := parseAmount(cell(r, l.Balance)); ok && l.Balance >= 0 {
			line.Balance = &bal
		}
		st.Lines = append(st.Lines, line)
	}
	if len(st.Lines) == 0 {
		return st, l, refuse("no_lines", "the file has no transactions")
	}
	if detected && l.Amount >= 0 {
		// The balance knows which way money went; without one, most lines of
		// a card are purchases.
		switch same, turned := balanceFits(st.Lines, false), balanceFits(st.Lines, true); {
		case same != turned:
			l.Flip = turned > same
		case card:
			l.Flip = positive*2 > len(st.Lines)
		}
	}
	if l.Flip {
		for i := range st.Lines {
			st.Lines[i].Amount = neg(st.Lines[i].Amount)
		}
	}
	finish(&st, card)
	return st, l, nil
}

var allDigits = regexp.MustCompile(`^\d{1,12}$`)

func chequeNumber(s string) string {
	s = strings.TrimSpace(s)
	if !allDigits.MatchString(s) || strings.Trim(s, "0") == "" {
		return ""
	}
	return s
}

// balanceFits counts the neighbours whose balances differ by the amount, in
// either order of the file and either sign of a card's balance.
func balanceFits(lines []rawLine, flip bool) int {
	best := 0
	for _, up := range []bool{true, false} {
		n := 0
		for i := 1; i < len(lines); i++ {
			a, b, amt := lines[i-1].Balance, lines[i].Balance, lines[i].Amount
			if !up {
				a, b, amt = lines[i].Balance, lines[i-1].Balance, lines[i-1].Amount
			}
			if a == nil || b == nil {
				continue
			}
			if flip {
				amt = neg(amt)
			}
			if a.Add(amt).Equal(*b) {
				n++
			}
		}
		best = max(best, n)
	}
	return best
}

// finish puts the lines in order of date and works out the period and, from
// the running balance, the opening and closing balance.
func finish(st *statement, card bool) {
	l := st.Lines
	if len(l) == 0 {
		return
	}
	if l[0].Date > l[len(l)-1].Date || l[0].Date == l[len(l)-1].Date && descending(l) {
		slices.Reverse(l)
	}
	if card {
		// What a card owes is printed positive.
		for i := range l {
			if l[i].Balance != nil {
				b := neg(*l[i].Balance)
				l[i].Balance = &b
			}
		}
		if !chained(l) { // unless the file writes it negative
			for i := range l {
				if l[i].Balance != nil {
					b := neg(*l[i].Balance)
					l[i].Balance = &b
				}
			}
		}
	}
	first, last := l[0], l[len(l)-1]
	if st.Opening == nil && st.Closing == nil && first.Balance != nil && last.Balance != nil {
		open := first.Balance.Sub(first.Amount)
		st.Opening, st.Closing = &open, last.Balance
	}
	slices.SortStableFunc(l, func(a, b rawLine) int { return strings.Compare(a.Date, b.Date) })
	if st.From == "" {
		st.From = l[0].Date
	}
	if st.To == "" {
		st.To = l[len(l)-1].Date
	}
}

func descending(l []rawLine) bool {
	r := slices.Clone(l)
	slices.Reverse(r)
	return !chained(l) && chained(r)
}

// chained reports whether every balance follows from the one before.
func chained(l []rawLine) bool {
	n := 0
	for i := 1; i < len(l); i++ {
		if l[i-1].Balance == nil || l[i].Balance == nil {
			continue
		}
		if !l[i-1].Balance.Add(l[i].Amount).Equal(*l[i].Balance) {
			return false
		}
		n++
	}
	return n > 0
}
