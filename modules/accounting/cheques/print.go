package cheques

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"

	"citus/core/platform"
)

// Printout is what goes on a voucher cheque: the cheque, and what it pays for
// on the two stubs below it.
type Printout struct {
	Number   string `json:"number"`
	Date     string `json:"date"`
	Status   string `json:"status"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
	Memo     string `json:"memo"`
	Payee    string `json:"payee"`
	// PayeeAddress is "" for a name used once and a payee without one.
	PayeeAddress   string `json:"payee_address"`
	Account        string `json:"account"`
	AccountName    string `json:"account_name"`
	Company        string `json:"company"`
	CompanyAddress string `json:"company_address"`
	// Source is ap (Items are the bills paid) or bank (its lines).
	Source string      `json:"source"`
	Items  []PrintItem `json:"items"`
}

// PrintItem is one row of the stub.
type PrintItem struct {
	Date        string `json:"date"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	// Original is the bill's total; "" on a line that is not a bill.
	Original string `json:"original"`
	Amount   string `json:"amount"`
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// Print reads the cheque a vendor payment or a bank entry was made with. Pay
// cheques are not printed here: they come with a pay stub.
func (s *Service) Print(ctx context.Context, tx platform.Tx, d Doc) (Printout, error) {
	notFound := refuse("not_found", "cheque not found")
	if !uuidRe.MatchString(d.ID) || (d.Source != SourceAP && d.Source != SourceBank) {
		return Printout{}, notFound
	}
	cid := string(tx.CompanyID())
	payee := `SELECT p.address FROM ap.payments x JOIN parties.parties p ON p.id = x.vendor_id WHERE x.id = c.doc_id`
	items := `
		SELECT b.bill_date::text, COALESCE(NULLIF(b.vendor_ref, ''), b.bill_no), b.memo, b.total::text, a.amount::text
		FROM ap.payment_allocations a JOIN ap.bills b ON b.id = a.bill_id
		WHERE a.company_id = $1 AND a.payment_id = $2::uuid
		ORDER BY b.bill_date, b.bill_no`
	if d.Source == SourceBank {
		payee = `SELECT p.address FROM bank.transactions x JOIN parties.parties p ON p.id = x.payee_id WHERE x.id = c.doc_id`
		// The lines as they were entered, then the tax on top of them.
		items = `
		SELECT '', l.account_code, COALESCE(NULLIF(l.memo, ''), a.name, ''), '',
		       (CASE WHEN t.tax_included THEN -l.amount ELSE l.tax_amount - l.amount END)::text
		FROM bank.transaction_lines l
		JOIN bank.transactions t ON t.id = l.transaction_id
		LEFT JOIN gl.accounts a ON a.company_id = l.company_id AND a.code = l.account_code
		WHERE l.company_id = $1 AND l.transaction_id = $2::uuid
		ORDER BY l.line_no`
	}
	p := Printout{Source: d.Source, Items: []PrintItem{}}
	err := tx.QueryRowContext(ctx, `
		SELECT c.number, c.cheque_date::text, c.status, COALESCE(c.amount::text, '0'), c.currency, c.memo, c.payee,
		       COALESCE((`+payee+`), ''), a.code, a.name, COALESCE(t.name, ''), COALESCE(t.address, '')
		FROM bank.cheques c
		JOIN gl.accounts a ON a.id = c.gl_account_id
		LEFT JOIN tenancy.companies t ON t.id = c.company_id
		WHERE c.company_id = $1 AND c.source = $2 AND c.doc_id = $3::uuid
		ORDER BY c.status, c.number_no DESC LIMIT 1`, cid, d.Source, d.ID).
		Scan(&p.Number, &p.Date, &p.Status, &p.Amount, &p.Currency, &p.Memo, &p.Payee, &p.PayeeAddress,
			&p.Account, &p.AccountName, &p.Company, &p.CompanyAddress)
	if errors.Is(err, sql.ErrNoRows) {
		return Printout{}, notFound
	}
	if err != nil {
		return Printout{}, fmt.Errorf("cheques: read printout: %w", err)
	}
	if err := p.add(ctx, tx, items, cid, d.ID); err != nil {
		return Printout{}, err
	}
	if d.Source == SourceBank {
		err = p.add(ctx, tx, `
			SELECT '', x.tax_code, '', '', x.amount::text FROM bank.transaction_taxes x
			JOIN bank.transactions t ON t.id = x.transaction_id AND NOT t.tax_included
			WHERE x.company_id = $1 AND x.transaction_id = $2::uuid ORDER BY x.position`, cid, d.ID)
	}
	return p, err
}

func (p *Printout) add(ctx context.Context, tx platform.Tx, query string, args ...any) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("cheques: read stub: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var x PrintItem
		if err := rows.Scan(&x.Date, &x.Reference, &x.Description, &x.Original, &x.Amount); err != nil {
			return err
		}
		p.Items = append(p.Items, x)
	}
	return rows.Err()
}
