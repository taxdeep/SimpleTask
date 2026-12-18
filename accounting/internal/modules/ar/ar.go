// Package ar is the Accounts Receivable functional module. It owns the AR
// control account (gl.accounts with control_module='ar') and posts invoices
// and receipts through the gl engine (ADR D10). It never writes gl rows itself.
package ar

import (
	"context"
	"io/fs"

	"simpletask/accounting/internal/engine/engineapi"
	"simpletask/accounting/internal/engine/platform"
	armig "simpletask/accounting/internal/modules/ar/migrations"
	"simpletask/accounting/internal/modules/settle"
)

// Settle describes AR's tables to the shared allocation (核销) logic.
var Settle = settle.Spec{
	Module: "ar", Payments: "ar.payments", PayParty: "contact_id",
	Docs: "ar.invoices", DocParty: "contact_id", DocNo: "invoice_no", DocDate: "issue_date",
	Allocs: "ar.payment_allocations", DocFK: "invoice_id",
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
	return s.postInvoice(ctx, tx, inv)
}

// RecordReceipt records a receipt (debit cash, credit AR) and applies it to
// invoices: the explicit Allocations, or else up to the open balance of
// InvoiceID. Whatever is not allocated stays on the receipt as unapplied
// cash (a customer credit) that can be allocated later.
func (s *Service) RecordReceipt(ctx context.Context, tx platform.Tx, pay PaymentInput) (Payment, error) {
	return s.recordReceipt(ctx, tx, pay)
}

// InvoiceInput is the wire input for posting an AR invoice.
type InvoiceInput struct {
	InvoiceNo string
	ContactID string
	Currency  string
	IssueDate platform.Date
	DueDate   platform.Date
	IdemKey   string
	Lines     []InvoiceLineInput
}

// InvoiceLineInput is one invoice line.
type InvoiceLineInput struct {
	AccountCode string
	Description string
	Qty         platform.Money
	UnitPrice   platform.Money
	TaxCodeID   string
}

// Invoice is the posted AR invoice.
type Invoice struct {
	ID        string
	InvoiceNo string
	Total     platform.Money
	Status    string
	GLEntryID string
}

// PaymentInput is the wire input for an AR receipt.
type PaymentInput struct {
	PaymentNo   string
	ContactID   string
	Currency    string
	PaymentDate platform.Date
	Amount      platform.Money
	// InvoiceID applies the receipt to one invoice, up to its open balance.
	// Ignored when Allocations is set.
	InvoiceID string
	// Allocations applies the receipt to invoices with explicit amounts.
	Allocations []settle.Item
	IdemKey     string
}

// Payment is the posted AR receipt.
type Payment struct {
	ID        string
	PaymentNo string
	Amount    platform.Money
	// Allocated is how much of Amount was applied to invoices.
	Allocated platform.Money
	Status    string
	GLEntryID string
}