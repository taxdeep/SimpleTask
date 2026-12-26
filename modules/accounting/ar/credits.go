package ar

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/settle"
)

// CreditSettle describes credit notes to the shared allocation logic: a
// credit note is allocated to invoices exactly like a receipt.
var CreditSettle = settle.Spec{
	Module: "ar", Payments: "ar.credits", PayParty: "contact_id",
	Docs: "ar.invoices", DocParty: "contact_id", DocNo: "invoice_no", DocDate: "issue_date",
	Allocs: "ar.credit_allocations", DocFK: "invoice_id",
	PayNo: "credit_no", PayAmount: "total", PayFK: "credit_id", PayDate: "issue_date", Kind: "credit",
}

// CreditInput is the wire input for a credit note (BL-01 §2.6).
type CreditInput struct {
	// CreditNo may be empty: the next number of the credit sequence is used.
	CreditNo string
	// ContinueNumbering makes the sequence go on from a hand-typed number.
	ContinueNumbering bool
	ContactID         string
	Currency          string
	IssueDate         platform.Date
	IdemKey           string
	Lines             []InvoiceLineInput
	Reference         string
	Memo              string
	// Rate is the exchange rate of a foreign credit note; zero is the day's own.
	Rate platform.Money
	// SourceID is the invoice the credit is issued against: the credit is
	// allocated to it at once, up to its open balance. Customer and currency
	// default to the invoice's and must match it.
	SourceID string
}

// Credit is a posted credit note.
type Credit struct {
	ID        string         `json:"id"`
	CreditNo  string         `json:"credit_no"`
	Total     platform.Money `json:"total"`
	Allocated platform.Money `json:"allocated"`
	Status    string         `json:"status"`
	GLEntryID string         `json:"gl_entry_id"`
	// Replayed: the request had already made it, and it is returned again.
	Replayed bool `json:"replayed,omitempty"`
}

// PostCredit posts a credit note: debit income (+ output tax), credit AR
// control — the invoice entry the other way round.
func (s *Service) PostCredit(ctx context.Context, tx platform.Tx, in CreditInput) (Credit, error) {
	if len(in.Lines) == 0 {
		return Credit{}, &bizdoc.InputError{Code: "no_lines", Msg: "credit note has no lines"}
	}
	if in.SourceID != "" {
		var contact, currency, status string
		err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(contact_id::text, ''), currency, status FROM ar.invoices
			WHERE id = $1::uuid AND company_id = $2::uuid`, in.SourceID, string(tx.CompanyID())).
			Scan(&contact, &currency, &status)
		if errors.Is(err, sql.ErrNoRows) || !settle.IsUUID(in.SourceID) {
			return Credit{}, &bizdoc.InputError{Code: "bad_source", Msg: "source invoice not found"}
		}
		if err != nil {
			return Credit{}, err
		}
		if status == "void" {
			return Credit{}, &bizdoc.InputError{Code: "bad_source", Msg: "source invoice is void"}
		}
		if in.ContactID == "" {
			in.ContactID = contact
		}
		if in.Currency == "" {
			in.Currency = currency
		}
		if in.ContactID != contact || in.Currency != currency {
			return Credit{}, &bizdoc.InputError{Code: "bad_source",
				Msg: "a credit note must have the customer and currency of its source invoice"}
		}
	}
	prev, err := bizdoc.Request{Table: "ar.credits", NumberCol: "credit_no", PartyCol: "contact_id",
		Key: in.IdemKey, Number: in.CreditNo, Party: in.ContactID}.Recorded(ctx, tx)
	if err != nil {
		return Credit{}, err
	}
	if prev != nil {
		in.CreditNo = prev.Number
	} else if in.CreditNo, err = Numbers.Take(ctx, tx, "credit",
		bizdoc.Use{Number: in.CreditNo, Date: in.IssueDate, Continue: in.ContinueNumbering}); err != nil {
		return Credit{}, err
	}
	cur, cerr := glapi.DocumentCurrency(ctx, tx, in.Currency)
	if cerr != nil {
		return Credit{}, cerr
	}
	in.Currency = cur
	rate, err := s.resolveRate(ctx, tx, in.Currency, in.IssueDate, in.Rate)
	if err != nil {
		return Credit{}, err
	}
	sl, err := s.buildSale(ctx, tx, in.Currency, in.IssueDate, in.ContactID, in.Lines, rate, true)
	if err != nil {
		return Credit{}, err
	}
	if sl.gross.Cmp(platform.ZeroMoney()) <= 0 {
		return Credit{}, &bizdoc.InputError{Code: "bad_amount", Msg: "credit note total must be greater than 0"}
	}
	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: in.IdemKey,
		Source:         glapi.SourceRef{Module: "ar", ID: in.CreditNo},
		EntryDate:      in.IssueDate,
		EntryType:      glapi.EntryNormal,
		Memo:           "AR credit note " + in.CreditNo,
		Lines:          sl.gl,
	})
	if err != nil {
		return Credit{}, fmt.Errorf("ar: post credit note to gl: %w", prev.Check(err))
	}
	if prev != nil {
		allocated, _, err := settle.Matches(ctx, tx, CreditSettle, prev.ID, nil)
		if err != nil {
			return Credit{}, err
		}
		return Credit{ID: prev.ID, CreditNo: prev.Number, Total: sl.gross, Allocated: allocated,
			Status: prev.Status, GLEntryID: post.EntryID, Replayed: true}, nil
	}
	srcType := ""
	if in.SourceID != "" {
		srcType = "invoice"
	}
	var id string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO ar.credits
		  (company_id, credit_no, contact_id, currency, issue_date, status, reference, memo,
		   source_type, source_id, subtotal, tax_total, total, gl_entry_id, idempotency_key, created_by)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, 'posted', $6, $7,
		        NULLIF($8,''), NULLIF($9,'')::uuid, $10, $11, $12, $13, NULLIF($14,''), NULLIF($15,'')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), in.CreditNo, in.ContactID, in.Currency, string(in.IssueDate),
		in.Reference, in.Memo, srcType, in.SourceID, sl.net.String(), sl.tax.String(), sl.gross.String(),
		post.EntryID, in.IdemKey, string(tx.UserID())).Scan(&id); err != nil {
		if bizdoc.IsUniqueViolation(err, "ux_ar_credits_no") {
			return Credit{}, &bizdoc.NumberTakenError{Number: in.CreditNo}
		}
		return Credit{}, fmt.Errorf("ar: insert credit note: %w", err)
	}
	if err := insertLines(ctx, tx, "ar.credit_lines", "ar.credit_taxes", "credit_id", id, in.Lines, sl); err != nil {
		return Credit{}, err
	}
	allocated := platform.ZeroMoney()
	if in.SourceID != "" {
		if allocated, err = settle.AllocateUpTo(ctx, tx, s.eng.GL().Poster(), CreditSettle, id, in.SourceID, sl.gross); err != nil {
			return Credit{}, err
		}
	}
	return Credit{ID: id, CreditNo: in.CreditNo, Total: sl.gross, Allocated: allocated,
		Status: "posted", GLEntryID: post.EntryID}, nil
}

// CreditApplication applies part of a credit note to an invoice, inside a
// receipt request (BL-01 §2.9).
type CreditApplication struct {
	CreditID string
	DocID    string
	Amount   platform.Money
	// Expected is what the credit had left when the user chose the amount;
	// nil is not checked (settle.AllocateExpecting).
	Expected *platform.Money
}

// creditsApplied reports whether a resent request's credits are applied, at
// least as far as it asks, and their total.
func creditsApplied(ctx context.Context, tx platform.Tx, apps []CreditApplication) (platform.Money, bool, error) {
	total := platform.ZeroMoney()
	want := map[[2]string]platform.Money{}
	for _, a := range apps {
		k := [2]string{a.CreditID, strings.ToLower(a.DocID)}
		want[k] = want[k].Add(a.Amount)
		total = total.Add(a.Amount)
	}
	for k, amount := range want {
		have, err := settle.List(ctx, tx, CreditSettle, k[0], "")
		if err != nil {
			return total, false, err
		}
		found := false
		for _, h := range have {
			m, _ := platform.NewMoneyFromString(h.Amount)
			found = found || h.DocID == k[1] && m.Cmp(amount) >= 0
		}
		if !found {
			return total, false, nil
		}
	}
	return total, true, nil
}

// applyCredits allocates credit notes to invoices for a receipt of the given
// customer and currency. Credits are locked in id order before their
// invoices, the same order as any other credit allocation.
func applyCredits(ctx context.Context, tx platform.Tx, gl glapi.Poster, contact, currency string, apps []CreditApplication) (platform.Money, error) {
	total := platform.ZeroMoney()
	by := map[string][]settle.Item{}
	expected := map[string]*platform.Money{}
	for _, a := range apps {
		if a.Expected != nil {
			expected[a.CreditID] = a.Expected
		}
		by[a.CreditID] = append(by[a.CreditID], settle.Item{DocID: a.DocID, Amount: a.Amount})
		total = total.Add(a.Amount)
	}
	ids := make([]string, 0, len(by))
	for id := range by {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if settle.IsUUID(id) {
			var party, cur string
			err := tx.QueryRowContext(ctx, `SELECT COALESCE(contact_id::text,''), currency FROM ar.credits
				WHERE id = $1::uuid AND company_id = $2::uuid`, id, string(tx.CompanyID())).Scan(&party, &cur)
			if err == nil && ((contact != "" && party != "" && party != contact) || cur != currency) {
				return platform.ZeroMoney(), &bizdoc.InputError{Code: "credit_mismatch",
					Msg: "credit note belongs to another customer or currency than the receipt"}
			}
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return platform.ZeroMoney(), err
			}
		}
		if err := settle.AllocateExpecting(ctx, tx, gl, CreditSettle, id, by[id], expected[id]); err != nil {
			return platform.ZeroMoney(), err
		}
	}
	return total, nil
}

// Void specs (BL-01 §2.5): a document with any allocation cannot be voided.
var (
	invoiceVoid = bizdoc.VoidSpec{Module: "ar", Table: "ar.invoices", NumberCol: "invoice_no", DateCol: "issue_date",
		AllocTables: []string{"ar.payment_allocations.invoice_id", "ar.credit_allocations.invoice_id"}}
	receiptVoid = bizdoc.VoidSpec{Module: "ar", Table: "ar.payments", NumberCol: "payment_no", DateCol: "payment_date",
		AllocTables: []string{"ar.payment_allocations.payment_id"}}
	creditVoid = bizdoc.VoidSpec{Module: "ar", Table: "ar.credits", NumberCol: "credit_no", DateCol: "issue_date",
		AllocTables: []string{"ar.credit_allocations.credit_id"}}
)

// VoidInvoice, VoidReceipt and VoidCredit void a document by reversing its
// gl entry on its own date.
func (s *Service) VoidInvoice(ctx context.Context, tx platform.Tx, id, reason string) error {
	return bizdoc.Void(ctx, tx, s.eng.GL().Poster(), invoiceVoid, id, reason)
}

// VoidReceipt voids a receipt with no allocations.
func (s *Service) VoidReceipt(ctx context.Context, tx platform.Tx, id, reason string) error {
	return bizdoc.Void(ctx, tx, s.eng.GL().Poster(), receiptVoid, id, reason)
}

// VoidCredit voids a credit note with no allocations.
func (s *Service) VoidCredit(ctx context.Context, tx platform.Tx, id, reason string) error {
	return bizdoc.Void(ctx, tx, s.eng.GL().Poster(), creditVoid, id, reason)
}

// Settings are AR's settings (BL-01 §2.11).
var Settings = bizdoc.SettingsSpec{
	Module: "ar", Table: "ar.settings", Numbers: Numbers,
	Fields: []bizdoc.SettingField{
		{Name: "default_terms_days", Int: true, Min: 0, Max: 365, Default: 30},
		{Name: "default_account", MaxLen: 40, Default: "4000", Check: "account"},
		{Name: "default_tax_code", MaxLen: 80, Default: ""},
		{Name: "default_bank_account", MaxLen: 40, Default: "", Check: "cash_account"}, // "" = undeposited funds
		{Name: "quote_valid_days", Int: true, Min: 1, Max: 365, Default: 30},
		{Name: "statement_note", MaxLen: 500, Default: ""},
	},
}
