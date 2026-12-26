package ar

import (
	"context"
	"fmt"

	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/settle"
)

// Default account codes for the AR module. These must exist in gl.accounts
// with control_module='ar' for the AR control account. A fuller build makes
// these configurable per company; for the skeleton they are fixed.
const (
	// The defaults of the system account roles this module posts to; the
	// company's own accounts come from glapi.RoleCode.
	DefaultARControl   = "1200" // Accounts Receivable (control, module ar)
	DefaultCashAccount = "1000" // Cash / bank
	// DefaultTaxOutput receives sales tax collected from customers (a
	// liability owed to CRA / Revenu Québec).
	DefaultTaxOutput = "2200"
)

// postInvoice posts an AR invoice: debit AR control, credit income (+ tax).
// Returns the persisted invoice and the posted gl entry id.
func (s *Service) postInvoice(ctx context.Context, tx platform.Tx, inv InvoiceInput) (Invoice, error) {
	if len(inv.Lines) == 0 {
		return Invoice{}, fmt.Errorf("ar: invoice has no lines")
	}
	prev, err := bizdoc.Request{Table: "ar.invoices", NumberCol: "invoice_no", PartyCol: "contact_id",
		Key: inv.IdemKey, Number: inv.InvoiceNo, Party: inv.ContactID}.Recorded(ctx, tx)
	if err != nil {
		return Invoice{}, err
	}
	if prev != nil {
		inv.InvoiceNo = prev.Number
	} else if inv.InvoiceNo, err = Numbers.Take(ctx, tx, "invoice",
		bizdoc.Use{Number: inv.InvoiceNo, Date: inv.IssueDate, Continue: inv.ContinueNumbering}); err != nil {
		return Invoice{}, err
	}

	rate, err := s.resolveRate(ctx, tx, inv.Currency, inv.IssueDate, inv.Rate)
	if err != nil {
		return Invoice{}, err
	}

	sl, err := s.buildSale(ctx, tx, inv.Currency, inv.IssueDate, inv.ContactID, inv.Lines, rate, false)
	if err != nil {
		return Invoice{}, err
	}
	total, taxTotal, gross, lines := sl.net, sl.tax, sl.gross, sl.gl

	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: inv.IdemKey,
		Source:         glapi.SourceRef{Module: "ar", ID: inv.InvoiceNo},
		EntryDate:      inv.IssueDate,
		EntryType:      glapi.EntryNormal,
		Memo:           "AR invoice " + inv.InvoiceNo,
		Lines:          lines,
	})
	if err != nil {
		return Invoice{}, fmt.Errorf("ar: post invoice to gl: %w", prev.Check(err))
	}
	if prev != nil {
		return Invoice{ID: prev.ID, InvoiceNo: prev.Number, Total: gross, Status: prev.Status,
			GLEntryID: post.EntryID, Replayed: true}, nil
	}

	// Persist the invoice header and its lines in the same transaction, so the
	// business document and its gl entry commit atomically.
	var invID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO ar.invoices
		  (company_id, invoice_no, contact_id, currency, issue_date, due_date,
		   status, subtotal, tax_total, total, gl_entry_id, idempotency_key, created_by,
		   reference, memo, source_type, source_id)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, NULLIF($6,'')::date,
		        'posted', $7, $8, $9, $10, NULLIF($11,''), NULLIF($12,'')::uuid,
		        $13, $14, NULLIF($15,''), NULLIF($16,'')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), inv.InvoiceNo, inv.ContactID, inv.Currency,
		string(inv.IssueDate), string(inv.DueDate),
		total.String(), taxTotal.String(), gross.String(),
		post.EntryID, inv.IdemKey, string(tx.UserID()),
		inv.Reference, inv.Memo, inv.SourceType, inv.SourceID).Scan(&invID); err != nil {
		if bizdoc.IsUniqueViolation(err, "ux_ar_invoices_no") {
			return Invoice{}, &bizdoc.NumberTakenError{Number: inv.InvoiceNo}
		}
		return Invoice{}, fmt.Errorf("ar: insert invoice: %w", err)
	}
	if err := insertLines(ctx, tx, "ar.invoice_lines", "ar.invoice_taxes", "invoice_id", invID, inv.Lines, sl); err != nil {
		return Invoice{}, err
	}

	return Invoice{
		ID:        invID,
		InvoiceNo: inv.InvoiceNo,
		Total:     gross,
		Status:    "posted",
		GLEntryID: post.EntryID,
	}, nil
}

// recordReceipt records an AR receipt: debit cash, credit AR control.
func (s *Service) recordReceipt(ctx context.Context, tx platform.Tx, pay PaymentInput) (Payment, error) {
	if pay.Amount.IsZero() && len(pay.CreditApplications) > 0 {
		// Only applying credit notes (BL-01 §2.9): nothing is received.
		applied, err := applyCredits(ctx, tx, s.eng.GL().Poster(), pay.ContactID, pay.Currency, pay.CreditApplications)
		if err != nil {
			return Payment{}, err
		}
		return Payment{Amount: pay.Amount, Allocated: platform.ZeroMoney(), CreditApplied: applied, Status: "credit_only"}, nil
	}
	if pay.Amount.Cmp(platform.ZeroMoney()) <= 0 {
		return Payment{}, fmt.Errorf("ar: amount must be greater than 0")
	}
	if err := bizdoc.CheckMethod(pay.Method); err != nil {
		return Payment{}, err
	}
	if pay.AccountCode == "" {
		cash, err := glapi.RoleCode(ctx, tx, glapi.RoleUndepositedFunds)
		if err != nil {
			return Payment{}, err
		}
		acct, err := bizdoc.SettingText(ctx, tx, "ar.settings", "default_bank_account", cash)
		if err != nil {
			return Payment{}, err
		}
		pay.AccountCode = acct
	}
	if err := bizdoc.CheckCashAccount(ctx, tx, pay.AccountCode, pay.Currency); err != nil {
		return Payment{}, err
	}
	prev, err := bizdoc.Request{Table: "ar.payments", NumberCol: "payment_no", PartyCol: "contact_id",
		Key: pay.IdemKey, Number: pay.PaymentNo, Party: pay.ContactID}.Recorded(ctx, tx)
	if err != nil {
		return Payment{}, err
	}
	if prev != nil {
		pay.PaymentNo = prev.Number
	} else if pay.PaymentNo, err = Numbers.Take(ctx, tx, "receipt",
		bizdoc.Use{Number: pay.PaymentNo, Date: pay.PaymentDate, Continue: pay.ContinueNumbering}); err != nil {
		return Payment{}, err
	}

	rate, err := s.resolveRate(ctx, tx, pay.Currency, pay.PaymentDate, pay.Rate)
	if err != nil {
		return Payment{}, err
	}
	arControl, err := glapi.RoleCode(ctx, tx, glapi.RoleARControl)
	if err != nil {
		return Payment{}, err
	}

	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: pay.IdemKey,
		Source:         glapi.SourceRef{Module: "ar", ID: pay.PaymentNo},
		EntryDate:      pay.PaymentDate,
		EntryType:      glapi.EntryNormal,
		Memo:           "AR receipt " + pay.PaymentNo,
		Lines: []glapi.Line{
			{
				AccountCode: pay.AccountCode,
				Debit:       pay.Amount,
				BaseDebit:   pay.Amount.MulNoRound(rate.Decimal()).RoundToMinorUnits(2),
				Currency:    pay.Currency,
				Rate:        rate,
				ContactID:   pay.ContactID,
			},
			{
				AccountCode: arControl,
				Credit:      pay.Amount,
				BaseCredit:  pay.Amount.MulNoRound(rate.Decimal()).RoundToMinorUnits(2),
				Currency:    pay.Currency,
				Rate:        rate,
				ContactID:   pay.ContactID,
			},
		},
	})
	if err != nil {
		return Payment{}, fmt.Errorf("ar: post receipt to gl: %w", prev.Check(err))
	}
	if prev != nil {
		allocated, same, err := settle.Matches(ctx, tx, Settle, prev.ID, pay.Allocations)
		if err != nil {
			return Payment{}, err
		}
		applied, done, err := creditsApplied(ctx, tx, pay.CreditApplications)
		if err != nil {
			return Payment{}, err
		}
		if byInvoice := len(pay.Allocations) == 0 && pay.InvoiceID != ""; !done || !same && !byInvoice {
			return Payment{}, prev.Differs()
		}
		return Payment{ID: prev.ID, PaymentNo: prev.Number, Amount: pay.Amount, Allocated: allocated,
			CreditApplied: applied, Status: prev.Status, GLEntryID: post.EntryID, Replayed: true}, nil
	}

	// Persist the receipt and (if an invoice was referenced) its allocation.
	var payID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO ar.payments
		  (company_id, payment_no, contact_id, currency, payment_date, amount,
		   status, gl_entry_id, idempotency_key, created_by,
		   account_code, reference, method, memo)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, $6, 'posted', $7, NULLIF($8,''), NULLIF($9,'')::uuid,
		        $10, $11, $12, $13)
		RETURNING id::text`,
		string(tx.CompanyID()), pay.PaymentNo, pay.ContactID, pay.Currency,
		string(pay.PaymentDate), pay.Amount.String(), post.EntryID,
		pay.IdemKey, string(tx.UserID()),
		pay.AccountCode, pay.Reference, pay.Method, pay.Memo).Scan(&payID); err != nil {
		if bizdoc.IsUniqueViolation(err, "ux_ar_payments_no") {
			return Payment{}, &bizdoc.NumberTakenError{Number: pay.PaymentNo}
		}
		return Payment{}, fmt.Errorf("ar: insert payment: %w", err)
	}
	// Credits first (locked credit, then invoices), so that the invoice
	// balance left for the receipt's own allocations is already reduced.
	applied := platform.ZeroMoney()
	if len(pay.CreditApplications) > 0 {
		if applied, err = applyCredits(ctx, tx, s.eng.GL().Poster(), pay.ContactID, pay.Currency, pay.CreditApplications); err != nil {
			return Payment{}, err
		}
	}
	allocated := platform.ZeroMoney()
	switch {
	case len(pay.Allocations) > 0:
		if err := settle.Allocate(ctx, tx, s.eng.GL().Poster(), Settle, payID, pay.Allocations); err != nil {
			return Payment{}, err
		}
		for _, a := range pay.Allocations {
			allocated = allocated.Add(a.Amount)
		}
	case pay.InvoiceID != "":
		amt, err := settle.AllocateUpTo(ctx, tx, s.eng.GL().Poster(), Settle, payID, pay.InvoiceID, pay.Amount)
		if err != nil {
			return Payment{}, err
		}
		allocated = amt
	}

	return Payment{
		ID:        payID,
		PaymentNo: pay.PaymentNo,
		Amount:    pay.Amount,
		Allocated: allocated,

		CreditApplied: applied,
		Status:        "posted",
		GLEntryID:     post.EntryID,
	}, nil
}

// resolveRate is the rate a document posts at: the one given, or the day's
// own (bizdoc.DocRate).
func (s *Service) resolveRate(ctx context.Context, tx platform.Tx, currency string, on platform.Date, given platform.Money) (platform.Money, error) {
	return bizdoc.DocRate(ctx, tx, s.eng.Currency().Rates(), currency, on, given)
}
