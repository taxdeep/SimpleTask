package ap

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
	"citus/modules/accounting/cheques"
	"citus/modules/accounting/settle"
)

// CreditSettle describes vendor credits to the shared allocation logic: a
// vendor credit is allocated to bills exactly like a payment.
var CreditSettle = settle.Spec{
	Module: "ap", Payments: "ap.credits", PayParty: "vendor_id",
	Docs: "ap.bills", DocParty: "vendor_id", DocNo: "bill_no", DocDate: "bill_date",
	Allocs: "ap.credit_allocations", DocFK: "bill_id",
	PayNo: "credit_no", PayAmount: "total", PayFK: "credit_id", PayDate: "issue_date", Kind: "vcredit",
}

// CreditInput is the wire input for a vendor credit (BL-01 §2.6).
type CreditInput struct {
	// CreditNo may be empty: the next number of the credit sequence is used.
	CreditNo string
	// ContinueNumbering makes the sequence go on from a hand-typed number.
	ContinueNumbering bool
	VendorID          string
	Currency          string
	IssueDate         platform.Date
	IdemKey           string
	Lines             []BillLineInput
	VendorRef         string
	Memo              string
	// Rate is the exchange rate of a foreign vendor credit; zero is the day's own.
	Rate platform.Money
	// SourceID is the bill the credit is issued against: the credit is
	// allocated to it at once, up to its open balance. Vendor and currency
	// default to the bill's and must match it.
	SourceID string
	// TaxOverrides set tax components to the vendor credit note's amounts.
	TaxOverrides []TaxOverride
}

// Credit is a posted vendor credit.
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

// PostCredit posts a vendor credit: debit AP control, credit expense
// (+ input tax) — the bill entry the other way round.
func (s *Service) PostCredit(ctx context.Context, tx platform.Tx, in CreditInput) (Credit, error) {
	if len(in.Lines) == 0 {
		return Credit{}, &bizdoc.InputError{Code: "no_lines", Msg: "vendor credit has no lines"}
	}
	if in.SourceID != "" {
		var contact, currency, status string
		err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(vendor_id::text, ''), currency, status FROM ap.bills
			WHERE id = $1::uuid AND company_id = $2::uuid`, in.SourceID, string(tx.CompanyID())).
			Scan(&contact, &currency, &status)
		if errors.Is(err, sql.ErrNoRows) || !settle.IsUUID(in.SourceID) {
			return Credit{}, &bizdoc.InputError{Code: "bad_source", Msg: "source bill not found"}
		}
		if err != nil {
			return Credit{}, err
		}
		if status == "void" {
			return Credit{}, &bizdoc.InputError{Code: "bad_source", Msg: "source bill is void"}
		}
		if in.VendorID == "" {
			in.VendorID = contact
		}
		if in.Currency == "" {
			in.Currency = currency
		}
		if in.VendorID != contact || in.Currency != currency {
			return Credit{}, &bizdoc.InputError{Code: "bad_source",
				Msg: "a vendor credit must have the vendor and currency of its source bill"}
		}
	}
	prev, err := bizdoc.Request{Table: "ap.credits", NumberCol: "credit_no", PartyCol: "vendor_id",
		Key: in.IdemKey, Number: in.CreditNo, Party: in.VendorID}.Recorded(ctx, tx)
	if err != nil {
		return Credit{}, err
	}
	if prev != nil {
		in.CreditNo = prev.Number
	} else if in.CreditNo, err = Numbers.Take(ctx, tx, "vcredit",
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
	sl, err := s.buildPurchase(ctx, tx, in.Currency, in.IssueDate, in.Lines, rate, true, in.TaxOverrides)
	if err != nil {
		return Credit{}, err
	}
	if sl.gross.Cmp(platform.ZeroMoney()) <= 0 {
		return Credit{}, &bizdoc.InputError{Code: "bad_amount", Msg: "vendor credit total must be greater than 0"}
	}
	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: in.IdemKey,
		Source:         glapi.SourceRef{Module: "ap", ID: in.CreditNo},
		EntryDate:      in.IssueDate,
		EntryType:      glapi.EntryNormal,
		Memo:           "AP vendor credit " + in.CreditNo,
		Lines:          sl.gl,
	})
	if err != nil {
		return Credit{}, fmt.Errorf("ap: post vendor credit to gl: %w", prev.Check(err))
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
		srcType = "bill"
	}
	var id string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO ap.credits
		  (company_id, credit_no, vendor_id, currency, issue_date, status, vendor_ref, memo,
		   source_type, source_id, subtotal, tax_total, total, gl_entry_id, idempotency_key, created_by)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, 'posted', $6, $7,
		        NULLIF($8,''), NULLIF($9,'')::uuid, $10, $11, $12, $13, NULLIF($14,''), NULLIF($15,'')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), in.CreditNo, in.VendorID, in.Currency, string(in.IssueDate),
		in.VendorRef, in.Memo, srcType, in.SourceID, sl.net.String(), sl.tax.String(), sl.gross.String(),
		post.EntryID, in.IdemKey, string(tx.UserID())).Scan(&id); err != nil {
		if bizdoc.IsUniqueViolation(err, "ux_ap_credits_no") {
			return Credit{}, &bizdoc.NumberTakenError{Number: in.CreditNo}
		}
		return Credit{}, fmt.Errorf("ap: insert vendor credit: %w", err)
	}
	if err := insertLines(ctx, tx, "ap.credit_lines", "ap.credit_taxes", "credit_id", id, in.Lines, sl); err != nil {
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

// CreditApplication applies part of a vendor credit to a bill, inside a
// payment request (BL-01 §2.9).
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

// applyCredits allocates vendor credits to bills for a payment of the given
// vendor and currency. Credits are locked in id order before their bills,
// the same order as any other credit allocation.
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
			err := tx.QueryRowContext(ctx, `SELECT COALESCE(vendor_id::text,''), currency FROM ap.credits
				WHERE id = $1::uuid AND company_id = $2::uuid`, id, string(tx.CompanyID())).Scan(&party, &cur)
			if err == nil && ((contact != "" && party != "" && party != contact) || cur != currency) {
				return platform.ZeroMoney(), &bizdoc.InputError{Code: "credit_mismatch",
					Msg: "vendor credit belongs to another vendor or currency than the payment"}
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
	billVoid = bizdoc.VoidSpec{Module: "ap", Table: "ap.bills", NumberCol: "bill_no", DateCol: "bill_date",
		AllocTables: []string{"ap.payment_allocations.bill_id", "ap.credit_allocations.bill_id"}}
	paymentVoid = bizdoc.VoidSpec{Module: "ap", Table: "ap.payments", NumberCol: "payment_no", DateCol: "payment_date",
		AllocTables: []string{"ap.payment_allocations.payment_id"}}
	creditVoid = bizdoc.VoidSpec{Module: "ap", Table: "ap.credits", NumberCol: "credit_no", DateCol: "issue_date",
		AllocTables: []string{"ap.credit_allocations.credit_id"}}
)

// VoidBill, VoidPayment and VoidCredit void a document by reversing its gl
// entry on its own date.
func (s *Service) VoidBill(ctx context.Context, tx platform.Tx, id, reason string) error {
	return bizdoc.Void(ctx, tx, s.eng.GL().Poster(), billVoid, id, reason)
}

// VoidPayment voids a payment with no allocations, and its cheque; the
// cheque number stays used.
func (s *Service) VoidPayment(ctx context.Context, tx platform.Tx, id, reason string) error {
	if err := bizdoc.Void(ctx, tx, s.eng.GL().Poster(), paymentVoid, id, reason); err != nil {
		return err
	}
	var method string
	if err := tx.QueryRowContext(ctx, `SELECT method FROM ap.payments WHERE id = $1::uuid`, id).Scan(&method); err != nil {
		return fmt.Errorf("ap: read payment method: %w", err)
	}
	if method != "cheque" {
		return nil
	}
	return cheques.Void(ctx, tx, cheques.Doc{Source: cheques.SourceAP, ID: id})
}

// VoidCredit voids a vendor credit with no allocations.
func (s *Service) VoidCredit(ctx context.Context, tx platform.Tx, id, reason string) error {
	return bizdoc.Void(ctx, tx, s.eng.GL().Poster(), creditVoid, id, reason)
}

// Settings are AP's settings (BL-01 §2.11).
var Settings = bizdoc.SettingsSpec{
	Module: "ap", Table: "ap.settings", Numbers: Numbers,
	Fields: []bizdoc.SettingField{
		{Name: "default_terms_days", Int: true, Min: 0, Max: 365, Default: 30},
		{Name: "default_account", MaxLen: 40, Default: "6000", Check: "account"},
		{Name: "default_tax_code", MaxLen: 80, Default: ""},
		{Name: "default_bank_account", MaxLen: 40, Default: DefaultCashAccount, Check: "cash_account"},
	},
}
