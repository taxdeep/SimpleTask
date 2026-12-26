// Package ap is the Accounts Payable functional module. It owns the AP
// control account (gl.accounts with control_module='ap') and posts vendor
// bills and payments through the gl engine (ADR D10). It never writes gl rows.
package ap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"citus/core/engineapi"
	glapi "citus/core/gl/api"
	"citus/core/platform"
	apmig "citus/modules/accounting/ap/migrations"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/cheques"
	"citus/modules/accounting/settle"
)

// Settle describes AP's tables to the shared allocation (核销) logic.
var Settle = settle.Spec{
	Module: "ap", Payments: "ap.payments", PayParty: "vendor_id",
	Docs: "ap.bills", DocParty: "vendor_id", DocNo: "bill_no", DocDate: "bill_date",
	Allocs: "ap.payment_allocations", DocFK: "bill_id", Kind: "payment",
}

// Numbers are AP's document number sequences (BL-01 §2.4). Types not yet
// implemented (po) are added with their documents.
var Numbers = bizdoc.Sequences{
	Table: "ap.doc_sequences",
	Years: "ap.doc_sequence_years",
	Types: map[string]bizdoc.SeqType{
		"bill":    {Prefix: "BILL-", Docs: "ap.bills", NumberCol: "bill_no"},
		"payment": {Prefix: "PAY-", Docs: "ap.payments", NumberCol: "payment_no"},
		"vcredit": {Prefix: "VC-", Docs: "ap.credits", NumberCol: "credit_no"},
	},
	Order: []string{"bill", "payment", "vcredit"},
}

// Default account codes for the AP module.
const (
	DefaultAPControl   = "2100" // Accounts Payable (control, module ap)
	DefaultCashAccount = "1000" // Cash / bank
	// DefaultTaxInput receives recoverable input tax (ITC/ITR) on purchases.
	DefaultTaxInput = "1300"
)

var (
	errNoLines  = errors.New("ap: bill has no lines")
	errNoAmount = errors.New("ap: amount must be greater than 0")
)

// Module returns the AP functional module.
func Module() engineapi.Module { return apModule{} }

type apModule struct{}

func (apModule) Name() string { return "ap" }

func (apModule) Migrations() fs.FS { return apmig.FS }

func (apModule) Permissions() []platform.Permission {
	return []platform.Permission{
		{Key: "ap.bill.post", Description: "Post an AP bill"},
		{Key: "ap.bill.read", Description: "Read AP bills"},
		{Key: "ap.payment.post", Description: "Record an AP payment"},
	}
}

func (apModule) Register(reg engineapi.Registrar) error {
	_ = reg
	// The chart asks before deactivating or retyping an account AP uses.
	glapi.RegisterReferenceCheck("ap", func(ctx context.Context, tx platform.Tx, code string) ([]string, error) {
		// Without a settings row the default cash account is the role's.
		cash, err := glapi.RoleCode(ctx, tx, glapi.RoleDefaultCash)
		if err != nil {
			return nil, err
		}
		return glapi.SettingReferences(ctx, tx, "ap.settings", code, []glapi.SettingRef{
			{Column: "default_account", Default: "6000", Label: "AP settings: default expense account"},
			{Column: "default_bank_account", Default: cash, Label: "AP settings: default bank account"},
		})
	})
	return nil
}

// Service implements the AP business operations against the engine.
type Service struct {
	eng engineapi.Engine
}

// NewService constructs the AP service.
func NewService(eng engineapi.Engine) *Service { return &Service{eng: eng} }

// BillInput is the wire input for posting an AP bill.
type BillInput struct {
	// BillNo may be empty: the next number of the bill sequence is used.
	// Posting the sequence's current number advances the sequence.
	BillNo string
	// ContinueNumbering makes the sequence go on from a hand-typed number.
	ContinueNumbering bool
	VendorID          string
	Currency          string
	BillDate          platform.Date
	DueDate           platform.Date
	IdemKey           string
	Lines             []BillLineInput
	// VendorRef is the vendor's own invoice number; Memo is free text.
	VendorRef string
	Memo      string
	// Rate is the exchange rate of a foreign bill; zero is the day's own.
	Rate platform.Money
	// SourceType / SourceID link the bill to the document it was converted
	// from (po); stored only, no conversion logic yet.
	SourceType string
	SourceID   string
	// TaxOverrides set tax components to the vendor invoice's amounts.
	TaxOverrides []TaxOverride
}

// BillLineInput is one AP bill line.
type BillLineInput struct {
	AccountCode string
	Description string
	Qty         platform.Money
	UnitPrice   platform.Money
	TaxCodeID   string
	// SourceLineID is the converted-from document line, if any.
	SourceLineID string
}

// Bill is the posted AP bill.
type Bill struct {
	ID        string
	BillNo    string
	Total     platform.Money
	Status    string
	GLEntryID string
	// Replayed: the request had already made it, and it is returned again.
	Replayed bool `json:",omitempty"`
}

// PaymentInput is the wire input for an AP payment.
type PaymentInput struct {
	PaymentNo string
	// ContinueNumbering makes the sequence go on from a hand-typed number.
	ContinueNumbering bool
	VendorID          string
	Currency          string
	PaymentDate       platform.Date
	Amount            platform.Money
	// BillID applies the payment to one bill, up to its open balance.
	// Ignored when Allocations is set.
	BillID string
	// Allocations applies the payment to bills with explicit amounts.
	Allocations []settle.Item
	IdemKey     string
	// AccountCode is the bank / cash account credited; empty means
	// DefaultCashAccount (1000), as before.
	AccountCode string
	// Rate is the exchange rate of a foreign payment; zero is the day's own.
	Rate      platform.Money
	Reference string // cheque or transfer number
	Method    string // cash | cheque | transfer | card | other, or empty
	Memo      string
	// CreditApplications apply vendor credits to bills in the same
	// transaction. With Amount 0 the request only applies credits: no
	// payment is created.
	CreditApplications []CreditApplication
}

// Payment is the posted AP payment.
type Payment struct {
	ID        string
	PaymentNo string
	Amount    platform.Money
	// Allocated is how much of Amount was applied to bills.
	Allocated platform.Money
	// CreditApplied is how much vendor-credit value was applied with it.
	CreditApplied platform.Money
	Status        string
	GLEntryID     string
	// Replayed: the request had already made it, and it is returned again.
	Replayed bool `json:",omitempty"`
}

// PostBill posts an AP bill: debit expense, credit AP control.
func (s *Service) PostBill(ctx context.Context, tx platform.Tx, b BillInput) (Bill, error) {
	if len(b.Lines) == 0 {
		return Bill{}, errNoLines
	}
	cur, cerr := glapi.DocumentCurrency(ctx, tx, b.Currency)
	if cerr != nil {
		return Bill{}, cerr
	}
	b.Currency = cur

	prev, err := bizdoc.Request{Table: "ap.bills", NumberCol: "bill_no", PartyCol: "vendor_id",
		Key: b.IdemKey, Number: b.BillNo, Party: b.VendorID}.Recorded(ctx, tx)
	if err != nil {
		return Bill{}, err
	}
	if prev != nil {
		b.BillNo = prev.Number
	} else if b.BillNo, err = Numbers.Take(ctx, tx, "bill",
		bizdoc.Use{Number: b.BillNo, Date: b.BillDate, Continue: b.ContinueNumbering}); err != nil {
		return Bill{}, err
	}

	// One rate for the whole bill: the one given, or the previous day's close
	// (ADR 2.10: a bill dated D posts at the D-1 close).
	rate, err := s.resolveRate(ctx, tx, b.Currency, b.BillDate, b.Rate)
	if err != nil {
		return Bill{}, err
	}

	pu, err := s.buildPurchase(ctx, tx, b.Currency, b.BillDate, b.Lines, rate, false, b.TaxOverrides)
	if err != nil {
		return Bill{}, err
	}
	netTotal, taxTotal, gross, lines := pu.net, pu.tax, pu.gross, pu.gl

	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: b.IdemKey,
		Source:         glapi.SourceRef{Module: "ap", ID: b.BillNo},
		EntryDate:      b.BillDate,
		EntryType:      glapi.EntryNormal,
		Memo:           "AP bill " + b.BillNo,
		Lines:          lines,
	})
	if err != nil {
		return Bill{}, prev.Check(err)
	}
	if prev != nil {
		return Bill{ID: prev.ID, BillNo: prev.Number, Total: gross, Status: prev.Status,
			GLEntryID: post.EntryID, Replayed: true}, nil
	}

	// Persist the bill header and lines in the same transaction.
	var billID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO ap.bills
		  (company_id, bill_no, vendor_id, currency, bill_date, due_date,
		   status, subtotal, tax_total, total, gl_entry_id, idempotency_key, created_by,
		   vendor_ref, memo, source_type, source_id)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, NULLIF($6,'')::date,
		        'posted', $7, $8, $9, $10, NULLIF($11,''), NULLIF($12,'')::uuid,
		        $13, $14, NULLIF($15,''), NULLIF($16,'')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), b.BillNo, b.VendorID, b.Currency,
		string(b.BillDate), string(b.DueDate),
		netTotal.String(), taxTotal.String(), gross.String(),
		post.EntryID, b.IdemKey, string(tx.UserID()),
		b.VendorRef, b.Memo, b.SourceType, b.SourceID).Scan(&billID); err != nil {
		if bizdoc.IsUniqueViolation(err, "ux_ap_bills_no") {
			return Bill{}, &bizdoc.NumberTakenError{Number: b.BillNo}
		}
		return Bill{}, fmt.Errorf("ap: insert bill: %w", err)
	}
	if err := insertLines(ctx, tx, "ap.bill_lines", "ap.bill_taxes", "bill_id", billID, b.Lines, pu); err != nil {
		return Bill{}, err
	}

	return Bill{ID: billID, BillNo: b.BillNo, Total: gross, Status: "posted", GLEntryID: post.EntryID}, nil
}

// RecordPayment records an AP payment (debit AP control, credit cash) and
// applies it to bills: the explicit Allocations, or else up to the open
// balance of BillID. Whatever is not allocated stays on the payment as a
// vendor prepayment that can be allocated later.
func (s *Service) RecordPayment(ctx context.Context, tx platform.Tx, p PaymentInput) (Payment, error) {
	cur, cerr := glapi.DocumentCurrency(ctx, tx, p.Currency)
	if cerr != nil {
		return Payment{}, cerr
	}
	p.Currency = cur
	if p.Amount.IsZero() && len(p.CreditApplications) > 0 {
		// Only applying vendor credits (BL-01 §2.9): nothing is paid.
		applied, err := applyCredits(ctx, tx, s.eng.GL().Poster(), p.VendorID, p.Currency, p.CreditApplications)
		if err != nil {
			return Payment{}, err
		}
		return Payment{Amount: p.Amount, Allocated: platform.ZeroMoney(), CreditApplied: applied, Status: "credit_only"}, nil
	}
	if p.Amount.Cmp(platform.ZeroMoney()) <= 0 {
		return Payment{}, errNoAmount
	}
	if err := bizdoc.CheckMethod(p.Method); err != nil {
		return Payment{}, err
	}
	if p.AccountCode == "" {
		cash, err := glapi.RoleCode(ctx, tx, glapi.RoleDefaultCash)
		if err != nil {
			return Payment{}, err
		}
		acct, err := bizdoc.SettingText(ctx, tx, "ap.settings", "default_bank_account", cash)
		if err != nil {
			return Payment{}, err
		}
		p.AccountCode = acct
	}
	if err := bizdoc.CheckPayFromAccount(ctx, tx, p.AccountCode, p.Currency); err != nil {
		return Payment{}, err
	}
	prev, err := bizdoc.Request{Table: "ap.payments", NumberCol: "payment_no", PartyCol: "vendor_id",
		Key: p.IdemKey, Number: p.PaymentNo, Party: p.VendorID}.Recorded(ctx, tx)
	if err != nil {
		return Payment{}, err
	}
	if prev != nil {
		p.PaymentNo = prev.Number
	} else if p.PaymentNo, err = Numbers.Take(ctx, tx, "payment",
		bizdoc.Use{Number: p.PaymentNo, Date: p.PaymentDate, Continue: p.ContinueNumbering}); err != nil {
		return Payment{}, err
	}
	p.Reference = strings.TrimSpace(p.Reference)

	rate, err := s.resolveRate(ctx, tx, p.Currency, p.PaymentDate, p.Rate)
	if err != nil {
		return Payment{}, err
	}
	apControl, err := glapi.RoleCode(ctx, tx, glapi.RoleAPControl)
	if err != nil {
		return Payment{}, err
	}

	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: p.IdemKey,
		Source:         glapi.SourceRef{Module: "ap", ID: p.PaymentNo},
		EntryDate:      p.PaymentDate,
		EntryType:      glapi.EntryNormal,
		Memo:           "AP payment " + p.PaymentNo,
		Lines: []glapi.Line{
			{
				AccountCode: apControl,
				Debit:       p.Amount,
				BaseDebit:   p.Amount.MulNoRound(rate.Decimal()).RoundToMinorUnits(2),
				Currency:    p.Currency,
				Rate:        rate,
			},
			{
				AccountCode: p.AccountCode,
				Credit:      p.Amount,
				BaseCredit:  p.Amount.MulNoRound(rate.Decimal()).RoundToMinorUnits(2),
				Currency:    p.Currency,
				Rate:        rate,
			},
		},
	})
	if err != nil {
		return Payment{}, prev.Check(err)
	}
	if prev != nil {
		allocated, same, err := settle.Matches(ctx, tx, Settle, prev.ID, p.Allocations)
		if err != nil {
			return Payment{}, err
		}
		applied, done, err := creditsApplied(ctx, tx, p.CreditApplications)
		if err != nil {
			return Payment{}, err
		}
		if byBill := len(p.Allocations) == 0 && p.BillID != ""; !done || !same && !byBill {
			return Payment{}, prev.Differs()
		}
		return Payment{ID: prev.ID, PaymentNo: prev.Number, Amount: p.Amount, Allocated: allocated,
			CreditApplied: applied, Status: prev.Status, GLEntryID: post.EntryID, Replayed: true}, nil
	}

	// Persist the payment and (if a bill was referenced) its allocation.
	var payID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO ap.payments
		  (company_id, payment_no, vendor_id, currency, payment_date, amount,
		   status, gl_entry_id, idempotency_key, created_by,
		   account_code, reference, method, memo)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, $6, 'posted', $7, NULLIF($8,''), NULLIF($9,'')::uuid,
		        $10, $11, $12, $13)
		RETURNING id::text`,
		string(tx.CompanyID()), p.PaymentNo, p.VendorID, p.Currency,
		string(p.PaymentDate), p.Amount.String(), post.EntryID,
		p.IdemKey, string(tx.UserID()),
		p.AccountCode, p.Reference, p.Method, p.Memo).Scan(&payID); err != nil {
		if bizdoc.IsUniqueViolation(err, "ux_ap_payments_no") {
			return Payment{}, &bizdoc.NumberTakenError{Number: p.PaymentNo}
		}
		return Payment{}, fmt.Errorf("ap: insert payment: %w", err)
	}
	if p.Method == "cheque" && p.Reference != "" {
		if err := registerCheque(ctx, tx, p, payID, post.EntryID); err != nil {
			return Payment{}, err
		}
	}
	// Credits first (locked credit, then bills), so that the bill balance
	// left for the payment's own allocations is already reduced.
	applied := platform.ZeroMoney()
	if len(p.CreditApplications) > 0 {
		if applied, err = applyCredits(ctx, tx, s.eng.GL().Poster(), p.VendorID, p.Currency, p.CreditApplications); err != nil {
			return Payment{}, err
		}
	}
	allocated := platform.ZeroMoney()
	switch {
	case len(p.Allocations) > 0:
		if err := settle.Allocate(ctx, tx, s.eng.GL().Poster(), Settle, payID, p.Allocations); err != nil {
			return Payment{}, err
		}
		for _, a := range p.Allocations {
			allocated = allocated.Add(a.Amount)
		}
	case p.BillID != "":
		amt, err := settle.AllocateUpTo(ctx, tx, s.eng.GL().Poster(), Settle, payID, p.BillID, p.Amount)
		if err != nil {
			return Payment{}, err
		}
		allocated = amt
	}

	return Payment{ID: payID, PaymentNo: p.PaymentNo, Amount: p.Amount, Allocated: allocated,
		CreditApplied: applied, Status: "posted", GLEntryID: post.EntryID}, nil
}

// registerCheque takes the payment's cheque number on the account it is drawn
// on; a number used before is refused.
func registerCheque(ctx context.Context, tx platform.Tx, p PaymentInput, payID, entryID string) error {
	var payee string
	if p.VendorID != "" {
		err := tx.QueryRowContext(ctx, `SELECT name FROM parties.parties WHERE id = $1::uuid`, p.VendorID).Scan(&payee)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("ap: read payee: %w", err)
		}
	}
	return cheques.Set(ctx, tx, cheques.Doc{Source: cheques.SourceAP, ID: payID}, cheques.Issue{
		Account: p.AccountCode, EntryID: entryID, Date: string(p.PaymentDate), Currency: p.Currency, Memo: p.Memo,
	}, []cheques.Item{{Number: p.Reference, Payee: payee, Amount: p.Amount}})
}

// resolveRate is the rate a document posts at: the one given, or the day's
// own (bizdoc.DocRate). Callers multiply line amounts by it.
func (s *Service) resolveRate(ctx context.Context, tx platform.Tx, currency string, on platform.Date, given platform.Money) (platform.Money, error) {
	return bizdoc.DocRate(ctx, tx, s.eng.Currency().Rates(), currency, on, given)
}
