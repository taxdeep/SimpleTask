package fx

import (
	"context"
	"fmt"
	"sort"

	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// What a revaluation line stands for.
const (
	scopeAccount = "account" // the balance of a foreign-currency account
	scopeAR      = "ar"      // the open receivable documents in one currency
	scopeAP      = "ap"      // the open payable documents in one currency
)

// RevalLine is one foreign balance on the revaluation date. Amounts are
// debit positive, so Gain is the effect on profit for assets and debts alike.
type RevalLine struct {
	// Key names the line when the user leaves it out: account code and currency.
	Key         string         `json:"key"`
	Scope       string         `json:"scope"`
	AccountCode string         `json:"account_code"`
	AccountName string         `json:"account_name"`
	Currency    string         `json:"currency"`
	Foreign     platform.Money `json:"foreign"`
	Book        platform.Money `json:"book"`
	// Rate is empty while none is known. RateDate is the day it was
	// published for, "" for a rate typed in.
	Rate     string         `json:"rate"`
	RateDate string         `json:"rate_date"`
	Value    platform.Money `json:"value"`
	Gain     platform.Money `json:"gain"`
	// Residual: the foreign balance is zero and only a base amount is left.
	Residual bool       `json:"residual"`
	Included bool       `json:"included"`
	Docs     []RevalDoc `json:"documents"`

	accountID string
}

// RevalDoc is one open document behind a receivable or payable line.
type RevalDoc struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"` // invoice, credit, receipt, bill, vcredit, payment
	Number string         `json:"number"`
	Date   string         `json:"date"`
	Party  string         `json:"party"`
	Open   platform.Money `json:"open"`
	Book   platform.Money `json:"book"`
	Value  platform.Money `json:"value"`
	Gain   platform.Money `json:"gain"`
}

// openDocs describes one document table and what is allocated to it. All
// values are fixed identifiers, never user input.
type openDocs struct {
	scope, typ                        string
	table, number, party, date, total string
	allocs                            []allocs
}

// allocs is one allocation table seen from a document: self is the column
// pointing at it, other the column pointing at the counterpart.
type allocs struct{ table, self, other, otherTable, otherDate string }

var docTables = []openDocs{
	{scopeAR, "invoice", "ar.invoices", "invoice_no", "contact_id", "issue_date", "total", []allocs{
		{"ar.payment_allocations", "invoice_id", "payment_id", "ar.payments", "payment_date"},
		{"ar.credit_allocations", "invoice_id", "credit_id", "ar.credits", "issue_date"}}},
	{scopeAR, "credit", "ar.credits", "credit_no", "contact_id", "issue_date", "total", []allocs{
		{"ar.credit_allocations", "credit_id", "invoice_id", "ar.invoices", "issue_date"}}},
	{scopeAR, "receipt", "ar.payments", "payment_no", "contact_id", "payment_date", "amount", []allocs{
		{"ar.payment_allocations", "payment_id", "invoice_id", "ar.invoices", "issue_date"}}},
	{scopeAP, "bill", "ap.bills", "bill_no", "vendor_id", "bill_date", "total", []allocs{
		{"ap.payment_allocations", "bill_id", "payment_id", "ap.payments", "payment_date"},
		{"ap.credit_allocations", "bill_id", "credit_id", "ap.credits", "issue_date"}}},
	{scopeAP, "vcredit", "ap.credits", "credit_no", "vendor_id", "issue_date", "total", []allocs{
		{"ap.credit_allocations", "credit_id", "bill_id", "ap.bills", "bill_date"}}},
	{scopeAP, "payment", "ap.payments", "payment_no", "vendor_id", "payment_date", "amount", []allocs{
		{"ap.payment_allocations", "payment_id", "bill_id", "ap.bills", "bill_date"}}},
}

// openDocuments lists the documents of one table still open on a day, with
// their part of the control account's base balance. An allocation counts from
// the later of the two documents' dates, the day its realized exchange
// difference is posted (package settle), and takes the same rounded share of
// the base amount: so the lines add up to the control account.
func openDocuments(ctx context.Context, tx platform.Tx, s openDocs, base, on string, add func(accountID, code, name, currency string, d RevalDoc)) error {
	taken, share := "0", "0"
	for _, a := range s.allocs {
		from := fmt.Sprintf(`FROM %s x JOIN %s o ON o.id = x.%s WHERE x.%s = d.id AND o.%s <= $3::date`,
			a.table, a.otherTable, a.other, a.self, a.otherDate)
		taken += ` + COALESCE((SELECT sum(x.amount) ` + from + `), 0)`
		share += ` + COALESCE((SELECT sum(round(x.amount * g.base / g.amount, 2)) ` + from + `), 0)`
	}
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT g.id::text, g.code, g.name, d.currency, d.id::text, d.%[2]s, d.%[4]s::text, COALESCE(p.name, ''),
		       (sign(g.base) * (d.%[5]s - (%[6]s)))::text, (g.base - (%[7]s))::text
		FROM %[1]s d
		CROSS JOIN LATERAL (
		    SELECT a.id, a.code, a.name, abs(sum(l.debit - l.credit)) AS amount, sum(l.base_debit - l.base_credit) AS base
		    FROM gl.journal_lines l JOIN gl.accounts a ON a.id = l.account_id
		    WHERE l.entry_id = d.gl_entry_id AND a.control_module = $4 AND l.currency = d.currency
		    GROUP BY a.id ORDER BY a.code LIMIT 1) g
		LEFT JOIN parties.parties p ON p.id = d.%[3]s
		WHERE d.company_id = $1 AND d.status <> 'void' AND d.currency <> $2 AND d.%[4]s <= $3::date
		  AND g.amount <> 0 AND d.%[5]s <> (%[6]s)
		ORDER BY d.%[4]s, d.%[2]s`,
		s.table, s.number, s.party, s.date, s.total, taken, share), string(tx.CompanyID()), base, on, s.scope)
	if err != nil {
		return fmt.Errorf("fx: open %s documents: %w", s.typ, err)
	}
	defer rows.Close()
	for rows.Next() {
		d := RevalDoc{Type: s.typ}
		var accID, code, name, cur, open, book string
		if err := rows.Scan(&accID, &code, &name, &cur, &d.ID, &d.Number, &d.Date, &d.Party, &open, &book); err != nil {
			return err
		}
		d.Open, d.Book = amount(open), amount(book)
		add(accID, code, name, cur, d)
	}
	return rows.Err()
}

// balances lists every foreign balance on a day: accounts kept in a foreign
// currency, and the open documents per control account and currency. The
// entries in skip (a run's own) are left out. Rates are not looked up here.
func balances(ctx context.Context, tx platform.Tx, on string, skip []string) ([]RevalLine, error) {
	base, err := glapi.BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	if skip == nil {
		skip = []string{}
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT a.id::text, a.code, a.name, a.currency, a.report_group,
		       sum(l.debit - l.credit)::text, sum(l.base_debit - l.base_credit)::text
		FROM gl.accounts a
		JOIN gl.journal_lines l ON l.account_id = a.id
		JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted' AND e.entry_date <= $3::date
		WHERE a.company_id = $1 AND a.currency <> $2 AND a.type IN ('asset', 'liability')
		  AND a.control_module NOT IN ('ar', 'ap') AND e.id <> ALL ($4::uuid[])
		GROUP BY a.id
		HAVING sum(l.debit - l.credit) <> 0 OR sum(l.base_debit - l.base_credit) <> 0
		ORDER BY a.code`, string(tx.CompanyID()), base, on, skip)
	if err != nil {
		return nil, fmt.Errorf("fx: account balances: %w", err)
	}
	defer rows.Close()
	out := []RevalLine{}
	for rows.Next() {
		l := RevalLine{Scope: scopeAccount, Docs: []RevalDoc{}}
		var group, foreign, book string
		if err := rows.Scan(&l.accountID, &l.AccountCode, &l.AccountName, &l.Currency, &group, &foreign, &book); err != nil {
			return nil, err
		}
		l.Foreign, l.Book = amount(foreign), amount(book)
		l.Residual = l.Foreign.IsZero()
		l.Included = monetary[glapi.ReportGroup(group)]
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	docs := map[string]*RevalLine{}
	var keys []string
	for _, s := range docTables {
		err := openDocuments(ctx, tx, s, base, on, func(accID, code, name, cur string, d RevalDoc) {
			k := s.scope + code + cur
			l := docs[k]
			if l == nil {
				l = &RevalLine{Scope: s.scope, AccountCode: code, AccountName: name, Currency: cur, Included: true, accountID: accID}
				docs[k] = l
				keys = append(keys, k)
			}
			l.Docs = append(l.Docs, d)
			l.Foreign, l.Book = l.Foreign.Add(d.Open), l.Book.Add(d.Book)
		})
		if err != nil {
			return nil, err
		}
	}
	for _, k := range keys {
		out = append(out, *docs[k])
	}
	for i := range out {
		out[i].Key = out[i].AccountCode + ":" + out[i].Currency
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// monetary are the report groups revalued unless the user says otherwise:
// money and debts. Property and prepaid costs keep the rate they were bought
// at; a current asset may be either, so it is offered, not chosen.
var monetary = map[glapi.ReportGroup]bool{
	glapi.GroupCash: true, glapi.GroupReceivable: true, glapi.GroupPayable: true, glapi.GroupCreditCard: true,
	glapi.GroupCurrentLiability: true, glapi.GroupLongTermLiability: true,
}

// Undeposited is foreign money still in undeposited funds, an account in the
// base currency that a revaluation does not reach.
type Undeposited struct {
	Currency string         `json:"currency"`
	Amount   platform.Money `json:"amount"`
}

func undeposited(ctx context.Context, tx platform.Tx, on string) ([]Undeposited, error) {
	out := []Undeposited{}
	base, err := glapi.BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	code, err := glapi.RoleCode(ctx, tx, glapi.RoleUndepositedFunds)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT l.currency, sum(l.debit - l.credit)::text
		FROM gl.accounts a
		JOIN gl.journal_lines l ON l.account_id = a.id
		JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted' AND e.entry_date <= $4::date
		WHERE a.company_id = $1 AND a.code = $2 AND a.currency = $3 AND l.currency <> $3
		GROUP BY l.currency HAVING sum(l.debit - l.credit) <> 0 ORDER BY l.currency`,
		string(tx.CompanyID()), code, base, on)
	if err != nil {
		return nil, fmt.Errorf("fx: undeposited funds: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var u Undeposited
		var amt string
		if err := rows.Scan(&u.Currency, &amt); err != nil {
			return nil, err
		}
		u.Amount = amount(amt)
		out = append(out, u)
	}
	return out, rows.Err()
}

// price values a line at a rate. Documents are valued one by one, so the line
// is their sum to the cent.
func (l *RevalLine) price(rate platform.Money) {
	at := func(m platform.Money) platform.Money { return m.MulNoRound(rate.Decimal()).RoundToMinorUnits(2) }
	l.Value = at(l.Foreign)
	if len(l.Docs) > 0 {
		l.Value = platform.ZeroMoney()
		for i := range l.Docs {
			d := &l.Docs[i]
			d.Value = at(d.Open)
			d.Gain = d.Value.Sub(d.Book)
			l.Value = l.Value.Add(d.Value)
		}
	}
	l.Gain = l.Value.Sub(l.Book)
}

// amount reads a numeric the database printed.
func amount(s string) platform.Money {
	m, _ := platform.NewMoneyFromString(s)
	return m
}
