package bank

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/cheques"
	"citus/modules/accounting/purchase"
)

// ChequeLine is what one part of a cheque pays for.
type ChequeLine struct {
	Account     string
	Description string
	// Amount is before tax, or with it when the cheque says so. A line may
	// be negative (a deduction); the cheque itself may not.
	Amount  platform.Money
	TaxCode string
}

// ChequeInput is a cheque to write.
type ChequeInput struct {
	AccountID string
	Date      platform.Date
	// PayeeID is a customer or vendor; without one, Payee is a name used once.
	PayeeID string
	Payee   string
	// Number is the one on the paper.
	Number      string
	Memo        string
	TaxIncluded bool
	Lines       []ChequeLine
	Overrides   []purchase.TaxOverride
	IdemKey     string
	// Rate is the exchange rate on a foreign account; zero is the day's own.
	Rate platform.Money
}

// WriteCheque pays for something straight from a bank account by cheque: the
// lines are taxed like a bill's (package purchase), and the bank account is
// credited instead of accounts payable.
func (s *Service) WriteCheque(ctx context.Context, tx platform.Tx, in ChequeInput) (ChequeDetail, error) {
	in.Payee, in.Memo, in.Number = strings.TrimSpace(in.Payee), strings.TrimSpace(in.Memo), strings.TrimSpace(in.Number)
	switch {
	case in.AccountID == "":
		return ChequeDetail{}, refuse("account_required", "choose a bank account")
	case in.Date == "":
		return ChequeDetail{}, refuse("date_required", "enter a date")
	case in.IdemKey == "":
		return ChequeDetail{}, refuse("idempotency_required", "idempotency_key required")
	case in.Number == "":
		return ChequeDetail{}, refuse("cheque_number_required", "enter the cheque number")
	}
	// Before its cheque number is looked at, which the first request took.
	prev, err := recorded(ctx, tx, "entry", in.IdemKey)
	if err != nil {
		return ChequeDetail{}, err
	}
	if in.PayeeID != "" {
		err := sql.ErrNoRows
		if isUUID(in.PayeeID) {
			err = tx.QueryRowContext(ctx, `SELECT name FROM parties.parties WHERE company_id = $1 AND id = $2::uuid`,
				string(tx.CompanyID()), in.PayeeID).Scan(&in.Payee)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return ChequeDetail{}, refuse("payee_unknown", "the payee is not a customer or vendor of this company")
		}
		if err != nil {
			return ChequeDetail{}, fmt.Errorf("bank: read payee: %w", err)
		}
	}
	if in.Payee == "" {
		return ChequeDetail{}, refuse("payee_required", "enter who the cheque is made out to")
	}
	acc, err := postingAccount(ctx, tx, in.AccountID)
	if err != nil {
		return ChequeDetail{}, err
	}
	doc := purchase.Document{Currency: acc.currency, Date: in.Date, Inclusive: in.TaxIncluded, Overrides: in.Overrides}
	for i, l := range in.Lines {
		l.Account = strings.TrimSpace(l.Account)
		l.Amount = l.Amount.RoundToMinorUnits(2)
		switch {
		case l.Account == "":
			return ChequeDetail{}, refuse("counter_required", "line %d: choose the counter account", i+1)
		case l.Account == acc.code:
			return ChequeDetail{}, refuse("counter_is_bank", "the counter account cannot be the bank account itself")
		case l.Amount.IsZero():
			return ChequeDetail{}, refuse("amount_required", "line %d: enter an amount", i+1)
		}
		doc.Lines = append(doc.Lines, purchase.Line{Account: l.Account, Amount: l.Amount, TaxCode: strings.TrimSpace(l.TaxCode)})
	}
	if prev == nil {
		if err := cheques.Check(ctx, tx, cheques.Doc{Source: cheques.SourceBank}, acc.code, []string{in.Number}); err != nil {
			return ChequeDetail{}, err
		}
	}
	if doc.Rate, err = s.rate(ctx, tx, acc.currency, in.Date, in.Rate); err != nil {
		return ChequeDetail{}, err
	}
	p, err := purchase.Build(ctx, tx, s.eng, doc)
	if err != nil {
		return ChequeDetail{}, fmt.Errorf("bank: %w", err)
	}
	if p.Gross.Cmp(platform.ZeroMoney()) <= 0 {
		return ChequeDetail{}, refuse("cheque_not_positive", "a cheque must be for more than zero")
	}
	lines := make([]glapi.Line, 0, len(p.GL)+1)
	for _, l := range p.GL {
		if !l.Debit.IsZero() || !l.Credit.IsZero() {
			lines = append(lines, positive(l))
		}
	}
	lines = append(lines, purchase.PaidFrom(acc.code, p.Gross, doc.Rate, false, acc.currency, lines))

	docNo, err := takeNumber(ctx, tx, "entry", in.Date, prev)
	if err != nil {
		return ChequeDetail{}, err
	}
	desc := in.Payee
	if in.Memo != "" {
		desc += " · " + in.Memo
	}
	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: in.IdemKey,
		Source:         glapi.SourceRef{Module: "bank", ID: docNo},
		EntryDate:      in.Date,
		EntryType:      glapi.EntryNormal,
		Memo:           "Cheque " + in.Number + " " + desc,
		Lines:          lines,
	})
	if err != nil {
		return ChequeDetail{}, fmt.Errorf("bank: post cheque: %w", prev.sameAs(err))
	}
	if prev != nil {
		c, err := s.Cheque(ctx, tx, prev.ID)
		if err != nil {
			return ChequeDetail{}, err
		}
		if c.Number != in.Number || c.Payee != in.Payee || c.PayeeID != strings.ToLower(in.PayeeID) {
			return ChequeDetail{}, errDuplicate
		}
		c.Replayed = true
		return c, nil
	}
	taxCode := ""
	if len(doc.Lines) == 1 {
		taxCode = doc.Lines[0].TaxCode
	}
	zero := platform.ZeroMoney()
	t, err := insertTx(ctx, tx, txRow{
		kind: "entry", docNo: docNo, accountID: in.AccountID, date: in.Date, desc: desc,
		amount: zero.Sub(p.Gross), entryID: post.EntryID, idemKey: in.IdemKey, taxCode: taxCode, reference: in.Number,
	})
	if err != nil {
		return ChequeDetail{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE bank.transactions SET payee_id = NULLIF($2, '')::uuid, payee = $3, memo = $4, tax_included = $5
		WHERE id = $1::uuid`, t.ID, in.PayeeID, in.Payee, in.Memo, in.TaxIncluded); err != nil {
		return ChequeDetail{}, fmt.Errorf("bank: record payee: %w", err)
	}
	for i, l := range doc.Lines {
		gross := l.Amount
		if !in.TaxIncluded {
			gross = gross.Add(p.LineTax[i])
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO bank.transaction_lines (company_id, transaction_id, line_no, account_code, amount, tax_code, memo, tax_amount)
			VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8)`,
			string(tx.CompanyID()), t.ID, i+1, l.Account, zero.Sub(gross).String(), l.TaxCode,
			strings.TrimSpace(in.Lines[i].Description), zero.Sub(p.LineTax[i]).String()); err != nil {
			return ChequeDetail{}, fmt.Errorf("bank: insert line: %w", err)
		}
	}
	for i, x := range p.Taxes.Parts() {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO bank.transaction_taxes (company_id, transaction_id, position, tax_code, tax_type, amount, recoverable)
			VALUES ($1, $2::uuid, $3, $4, $5, $6, $7)`,
			string(tx.CompanyID()), t.ID, i+1, x.Code, x.Type, x.Amount.String(), x.Recoverable.String()); err != nil {
			return ChequeDetail{}, fmt.Errorf("bank: insert tax: %w", err)
		}
	}
	if err := cheques.Set(ctx, tx, cheques.Doc{Source: cheques.SourceBank, ID: t.ID}, cheques.Issue{
		Account: acc.code, EntryID: post.EntryID, Date: string(in.Date), Currency: acc.currency, Memo: in.Memo,
	}, []cheques.Item{{Number: in.Number, Payee: in.Payee, Amount: p.Gross}}); err != nil {
		return ChequeDetail{}, err
	}
	return s.Cheque(ctx, tx, t.ID)
}

// positive moves a negative amount to the other side of the entry.
func positive(l glapi.Line) glapi.Line {
	zero := platform.ZeroMoney()
	switch {
	case l.Debit.Cmp(zero) < 0:
		l.Credit, l.BaseCredit = zero.Sub(l.Debit), zero.Sub(l.BaseDebit)
		l.Debit, l.BaseDebit = zero, zero
	case l.Credit.Cmp(zero) < 0:
		l.Debit, l.BaseDebit = zero.Sub(l.Credit), zero.Sub(l.BaseCredit)
		l.Credit, l.BaseCredit = zero, zero
	}
	return l
}

// ChequeDetail is a cheque written on the bank side, with positive amounts.
type ChequeDetail struct {
	ID          string `json:"id"`
	DocNo       string `json:"doc_no"`
	Number      string `json:"number"`
	Date        string `json:"date"`
	Status      string `json:"status"` // posted | void
	Cleared     bool   `json:"cleared"`
	AccountID   string `json:"account_id"`
	AccountCode string `json:"account_code"`
	AccountName string `json:"account_name"`
	Currency    string `json:"currency"`
	// ExchangeRate is the rate it was posted at (1 in the base currency).
	ExchangeRate string `json:"exchange_rate"`
	PayeeID      string `json:"payee_id"`
	Payee        string `json:"payee"`
	Memo         string `json:"memo"`
	// TaxIncluded says the line amounts include their tax.
	TaxIncluded bool `json:"tax_included"`
	// Subtotal is "" when the tax of the lines was not recorded: a cheque
	// entered on the bank page, not on the cheque form.
	Subtotal      string             `json:"subtotal"`
	Total         platform.Money     `json:"total"`
	Lines         []ChequeDetailLine `json:"lines"`
	Taxes         []bizdoc.TaxRow    `json:"taxes"`
	CreatedAt     string             `json:"created_at"`
	CreatedByName string             `json:"created_by_name"`
	VoidedAt      string             `json:"voided_at"`
	// Replayed: the request had already written it, and it is returned again.
	Replayed bool `json:"replayed,omitempty"`
}

func (c ChequeDetail) again() bool { return c.Replayed }

// ChequeDetailLine is one line as it was entered.
type ChequeDetailLine struct {
	Account     string         `json:"account_code"`
	AccountName string         `json:"account_name"`
	Description string         `json:"description"`
	TaxCode     string         `json:"tax_code"`
	Amount      platform.Money `json:"amount"`
}

// Cheque reads a bank entry that was paid by cheque.
func (s *Service) Cheque(ctx context.Context, tx platform.Tx, id string) (ChequeDetail, error) {
	notFound := refuse("cheque_not_found", "cheque not found")
	if !isUUID(id) {
		return ChequeDetail{}, notFound
	}
	d := ChequeDetail{Lines: []ChequeDetailLine{}, Taxes: []bizdoc.TaxRow{}}
	var amount, createdBy, entry string
	var created time.Time
	var voided sql.NullTime
	err := tx.QueryRowContext(ctx, `
		SELECT t.id::text, t.doc_no, COALESCE(q.number, t.reference), t.tx_date::text, t.status, t.account_id::text,
		       a.code, a.name, a.currency, COALESCE(t.payee_id::text, ''),
		       COALESCE(NULLIF(t.payee, ''), NULLIF(q.payee, ''), t.description), t.memo, t.tax_included,
		       COALESCE(t.gl_entry_id::text, ''), (-t.amount)::text, t.created_at, COALESCE(t.created_by::text, ''), t.voided_at,
		       EXISTS (SELECT 1 FROM bank.cleared_lines cl
		               JOIN bank.reconciliations r ON r.id = cl.reconciliation_id AND r.status = 'completed'
		               JOIN gl.journal_lines l ON l.id = cl.journal_line_id
		               WHERE l.entry_id = t.gl_entry_id AND l.account_id = a.id)
		FROM bank.transactions t
		JOIN bank.accounts b ON b.id = t.account_id
		JOIN gl.accounts a ON a.id = b.gl_account_id
		LEFT JOIN bank.cheques q ON q.company_id = t.company_id AND q.source = 'bank' AND q.doc_id = t.id
		WHERE t.company_id = $1 AND t.id = $2::uuid AND t.kind = 'entry' AND (q.id IS NOT NULL OR t.payee <> '')
		ORDER BY q.status, q.number_no DESC LIMIT 1`, string(tx.CompanyID()), id).
		Scan(&d.ID, &d.DocNo, &d.Number, &d.Date, &d.Status, &d.AccountID, &d.AccountCode, &d.AccountName, &d.Currency,
			&d.PayeeID, &d.Payee, &d.Memo, &d.TaxIncluded, &entry, &amount, &created, &createdBy, &voided, &d.Cleared)
	if errors.Is(err, sql.ErrNoRows) {
		return ChequeDetail{}, notFound
	}
	if err != nil {
		return ChequeDetail{}, fmt.Errorf("bank: read cheque: %w", err)
	}
	d.Total, _ = platform.NewMoneyFromString(amount)
	d.CreatedAt = created.UTC().Format(time.RFC3339)
	if voided.Valid {
		d.VoidedAt = voided.Time.UTC().Format(time.RFC3339)
	}
	if d.CreatedByName, err = bizdoc.UserName(ctx, tx, createdBy); err != nil {
		return ChequeDetail{}, err
	}
	if d.ExchangeRate, err = bizdoc.PostedRate(ctx, tx, entry, d.Currency); err != nil {
		return ChequeDetail{}, err
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT l.account_code, COALESCE(a.name, ''), l.memo, l.tax_code, (-l.amount)::text, (-l.tax_amount)::text
		FROM bank.transaction_lines l
		LEFT JOIN gl.accounts a ON a.company_id = l.company_id AND a.code = l.account_code
		WHERE l.transaction_id = $1::uuid ORDER BY l.line_no`, id)
	if err != nil {
		return ChequeDetail{}, fmt.Errorf("bank: read cheque lines: %w", err)
	}
	defer rows.Close()
	known, net := true, platform.ZeroMoney()
	for rows.Next() {
		var l ChequeDetailLine
		var gross string
		var tax sql.NullString
		if err := rows.Scan(&l.Account, &l.AccountName, &l.Description, &l.TaxCode, &gross, &tax); err != nil {
			return ChequeDetail{}, err
		}
		l.Amount, _ = platform.NewMoneyFromString(gross)
		known = known && tax.Valid
		t, _ := platform.NewMoneyFromString(tax.String)
		net = net.Add(l.Amount.Sub(t))
		if !d.TaxIncluded {
			l.Amount = l.Amount.Sub(t)
		}
		d.Lines = append(d.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return ChequeDetail{}, err
	}
	rows.Close()
	if known {
		d.Subtotal = net.String()
	}
	taxes, err := tx.QueryContext(ctx, `SELECT tax_code, tax_type, amount::text, recoverable::text
		FROM bank.transaction_taxes WHERE transaction_id = $1::uuid ORDER BY position`, id)
	if err != nil {
		return ChequeDetail{}, fmt.Errorf("bank: read cheque taxes: %w", err)
	}
	defer taxes.Close()
	for taxes.Next() {
		var x bizdoc.TaxRow
		if err := taxes.Scan(&x.Code, &x.Name, &x.Amount, &x.Recoverable); err != nil {
			return ChequeDetail{}, err
		}
		d.Taxes = append(d.Taxes, x)
	}
	return d, taxes.Err()
}

type accountRef struct{ code, currency string }

// postingAccount is the ledger account of a bank account that takes entries.
func postingAccount(ctx context.Context, tx platform.Tx, id string) (accountRef, error) {
	notFound := refuse("account_not_found", "bank account %s not found", id)
	if !isUUID(id) {
		return accountRef{}, notFound
	}
	var a accountRef
	var active bool
	err := tx.QueryRowContext(ctx, `
		SELECT acc.code, acc.currency, ba.is_active FROM gl.accounts acc
		JOIN bank.accounts ba ON ba.gl_account_id = acc.id
		WHERE ba.id = $1::uuid AND ba.company_id = $2`,
		id, string(tx.CompanyID())).Scan(&a.code, &a.currency, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return accountRef{}, notFound
	}
	if err != nil {
		return accountRef{}, fmt.Errorf("bank: resolve account: %w", err)
	}
	if !active {
		return accountRef{}, refuse("account_inactive", "this bank account is inactive; reactivate it first")
	}
	return a, nil
}
