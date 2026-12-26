// Package ar is the Accounts Receivable functional module. It owns the AR
// control account (gl.accounts with control_module='ar') and posts invoices
// and receipts through the gl engine (ADR D10). It never writes gl rows itself.
package ar

import (
	"context"
	"io/fs"

	"citus/core/engineapi"
	glapi "citus/core/gl/api"
	"citus/core/platform"
	armig "citus/modules/accounting/ar/migrations"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/settle"
)

// Settle describes AR's tables to the shared allocation (核销) logic.
var Settle = settle.Spec{
	Module: "ar", Payments: "ar.payments", PayParty: "contact_id",
	Docs: "ar.invoices", DocParty: "contact_id", DocNo: "invoice_no", DocDate: "issue_date",
	Allocs: "ar.payment_allocations", DocFK: "invoice_id", Kind: "receipt",
}

// Numbers are AR's document number sequences (BL-01 §2.4). Types not yet
// implemented (quote, so) are added with their documents.
var Numbers = bizdoc.Sequences{
	Table: "ar.doc_sequences",
	Years: "ar.doc_sequence_years",
	Types: map[string]bizdoc.SeqType{
		"invoice": {Prefix: "INV-", Docs: "ar.invoices", NumberCol: "invoice_no"},
		"receipt": {Prefix: "RCPT-", Docs: "ar.payments", NumberCol: "payment_no"},
		"credit":  {Prefix: "CN-", Docs: "ar.credits", NumberCol: "credit_no"},
	},
	Order: []string{"invoice", "receipt", "credit"},
}

// Module returns the AR functional module.
func Module() engineapi.Module { return arModule{} }

type arModule struct{}

func (arModule) Name() string { return "ar" }

func (arModule) Migrations() fs.FS { return armig.FS }

func (arModule) Permissions() []platform.Permission {
	return []platform.Permission{
		{Key: "ar.invoice.post", Description: "Post an AR invoice"},
		{Key: "ar.invoice.read", Description: "Read AR invoices"},
		{Key: "ar.payment.post", Description: "Record an AR receipt"},
	}
}

func (arModule) Register(reg engineapi.Registrar) error {
	_ = reg
	// The chart asks before deactivating or retyping an account AR uses.
	glapi.RegisterReferenceCheck("ar", func(ctx context.Context, tx platform.Tx, code string) ([]string, error) {
		// Without a setting, receipts go to the undeposited funds account.
		cash, err := glapi.RoleCode(ctx, tx, glapi.RoleUndepositedFunds)
		if err != nil {
			return nil, err
		}
		return glapi.SettingReferences(ctx, tx, "ar.settings", code, []glapi.SettingRef{
			{Column: "default_account", Default: "4000", Label: "AR settings: default income account"},
			{Column: "default_bank_account", Default: cash, Label: "AR settings: default bank account"},
		})
	})
	return nil
}

// Service implements the AR business operations against the engine.
type Service struct {
	eng engineapi.Engine
}

// NewService constructs the AR service.
func NewService(eng engineapi.Engine) *Service { return &Service{eng: eng} }

// PostInvoice posts an AR invoice: debit AR control, credit income (+ tax).
func (s *Service) PostInvoice(ctx context.Context, tx platform.Tx, inv InvoiceInput) (Invoice, error) {
	cur, cerr := glapi.DocumentCurrency(ctx, tx, inv.Currency)
	if cerr != nil {
		return Invoice{}, cerr
	}
	inv.Currency = cur
	return s.postInvoice(ctx, tx, inv)
}

// RecordReceipt records a receipt (debit cash, credit AR) and applies it to
// invoices: the explicit Allocations, or else up to the open balance of
// InvoiceID. Whatever is not allocated stays on the receipt as unapplied
// cash (a customer credit) that can be allocated later.
func (s *Service) RecordReceipt(ctx context.Context, tx platform.Tx, pay PaymentInput) (Payment, error) {
	cur, cerr := glapi.DocumentCurrency(ctx, tx, pay.Currency)
	if cerr != nil {
		return Payment{}, cerr
	}
	pay.Currency = cur
	return s.recordReceipt(ctx, tx, pay)
}

// InvoiceInput is the wire input for posting an AR invoice.
type InvoiceInput struct {
	// InvoiceNo may be empty: the next number of the invoice sequence is
	// used. Posting the sequence's current number advances the sequence.
	InvoiceNo string
	// ContinueNumbering makes the sequence go on from a hand-typed number.
	ContinueNumbering bool
	ContactID         string
	Currency          string
	IssueDate         platform.Date
	DueDate           platform.Date
	IdemKey           string
	Lines             []InvoiceLineInput
	// Reference is the customer's PO or other reference; Memo is free text.
	Reference string
	Memo      string
	// Rate is the exchange rate of a foreign invoice; zero is the day's own.
	Rate platform.Money
	// SourceType / SourceID link the invoice to the document it was
	// converted from (quote, so); stored only, no conversion logic yet.
	SourceType string
	SourceID   string
}

// InvoiceLineInput is one invoice line.
type InvoiceLineInput struct {
	AccountCode string
	Description string
	Qty         platform.Money
	UnitPrice   platform.Money
	TaxCodeID   string
	// SourceLineID is the converted-from document line, if any.
	SourceLineID string
}

// Invoice is the posted AR invoice.
type Invoice struct {
	ID        string
	InvoiceNo string
	Total     platform.Money
	Status    string
	GLEntryID string
	// Replayed: the request had already made it, and it is returned again.
	Replayed bool `json:",omitempty"`
}

// PaymentInput is the wire input for an AR receipt.
type PaymentInput struct {
	PaymentNo string
	// ContinueNumbering makes the sequence go on from a hand-typed number.
	ContinueNumbering bool
	ContactID         string
	Currency          string
	PaymentDate       platform.Date
	Amount            platform.Money
	// InvoiceID applies the receipt to one invoice, up to its open balance.
	// Ignored when Allocations is set.
	InvoiceID string
	// Allocations applies the receipt to invoices with explicit amounts.
	Allocations []settle.Item
	IdemKey     string
	// AccountCode is the bank / cash account debited; empty means the AR
	// setting default_bank_account, else the undeposited funds account
	// (deposited to a bank later in a bank deposit).
	AccountCode string
	// Rate is the exchange rate of a foreign receipt; zero is the day's own.
	Rate      platform.Money
	Reference string // cheque or transfer number
	Method    string // cash | cheque | transfer | card | other, or empty
	Memo      string
	// CreditApplications apply credit notes to invoices in the same
	// transaction. With Amount 0 the request only applies credits: no
	// receipt is created.
	CreditApplications []CreditApplication
}

// Payment is the posted AR receipt.
type Payment struct {
	ID        string
	PaymentNo string
	Amount    platform.Money
	// Allocated is how much of Amount was applied to invoices.
	Allocated platform.Money
	// CreditApplied is how much credit-note value was applied with it.
	CreditApplied platform.Money
	Status        string
	GLEntryID     string
	// Replayed: the request had already made it, and it is returned again.
	Replayed bool `json:",omitempty"`
}
