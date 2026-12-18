package ar

import (
	"context"
	"fmt"

	"simpletask/accounting/internal/engine/contracts"
	glapi "simpletask/accounting/internal/engine/gl/api"
	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/modules/settle"
)

// Default account codes for the AR module. These must exist in gl.accounts
// with control_module='ar' for the AR control account. A fuller build makes
// these configurable per company; for the skeleton they are fixed.
const (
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
	if inv.InvoiceNo == "" {
		return Invoice{}, fmt.Errorf("ar: invoice_no required")
	}

	// Compute totals and build gl lines. The AR control is debited for the
	// gross total; each line credits its income account, and any tax on the
	// line is credited to the output-tax liability account (GST/HST collected).
	lines := make([]glapi.Line, 0, len(inv.Lines)+2)
	var total, taxTotal platform.Money

	calc, taxErr := s.eng.Tax()

	for _, l := range inv.Lines {
		amt := l.UnitPrice.MulNoRound(l.Qty.Decimal()).RoundToMinorUnits(2)
		lines = append(lines, glapi.Line{
			AccountCode: l.AccountCode,
			Credit:      amt,
			BaseCredit:  amt,
			Currency:    inv.Currency,
			Rate:        platform.NewMoneyFromInt(1),
			ContactID:   inv.ContactID,
			TaxCodeID:   l.TaxCodeID,
		})
		total = total.Add(amt)

		// On a sale, the whole tax is output tax payable to the authority
		// (the recoverable/non-recoverable split only matters on purchases).
		if l.TaxCodeID != "" && taxErr == nil {
			res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{
				Amount:    amt,
				TaxCodeID: l.TaxCodeID,
				Date:      inv.IssueDate,
			})
			if err != nil {
				return Invoice{}, fmt.Errorf("ar: compute tax for line %s: %w", l.AccountCode, err)
			}
			for _, tl := range res.Lines {
				if tl.Amount.IsZero() {
					continue
				}
				lines = append(lines, glapi.Line{
					AccountCode: DefaultTaxOutput,
					Credit:      tl.Amount,
					BaseCredit:  tl.Amount,
					Currency:    inv.Currency,
					Rate:        platform.NewMoneyFromInt(1),
					ContactID:   inv.ContactID,
					TaxCodeID:   tl.Code,
				})
				taxTotal = taxTotal.Add(tl.Amount)
			}
		}
	}

	// Debit AR control for the gross total (net + tax).
	gross := total.Add(taxTotal)
	lines = append(lines, glapi.Line{
		AccountCode: DefaultARControl,
		Debit:       gross,
		BaseDebit:   gross,
		Currency:    inv.Currency,
		Rate:        platform.NewMoneyFromInt(1),
		ContactID:   inv.ContactID,
	})

	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: inv.IdemKey,
		Source:         glapi.SourceRef{Module: "ar", ID: inv.InvoiceNo},
		EntryDate:      inv.IssueDate,
		EntryType:      glapi.EntryNormal,
		Memo:           "AR invoice " + inv.InvoiceNo,
		Lines:          lines,
	})
	if err != nil {
		return Invoice{}, fmt.Errorf("ar: post invoice to gl: %w", err)
	}

	// Persist the invoice header and its lines in the same transaction, so the
	// business document and its gl entry commit atomically.
	var invID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO ar.invoices
		  (company_id, invoice_no, contact_id, currency, issue_date, due_date,
		   status, subtotal, tax_total, total, gl_entry_id, idempotency_key, created_by)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, NULLIF($6,'')::date,
		        'posted', $7, $8, $9, $10, NULLIF($11,''), NULLIF($12,'')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), inv.InvoiceNo, inv.ContactID, inv.Currency,
		string(inv.IssueDate), string(inv.DueDate),
		total.String(), taxTotal.String(), gross.String(),
		post.EntryID, inv.IdemKey, string(tx.UserID())).Scan(&invID); err != nil {
		return Invoice{}, fmt.Errorf("ar: insert invoice: %w", err)
	}
	for _, l := range inv.Lines {
		amt := l.UnitPrice.MulNoRound(l.Qty.Decimal()).RoundToMinorUnits(2)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ar.invoice_lines
			  (invoice_id, company_id, account_code, description, qty, unit_price, amount, tax_code_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			invID, string(tx.CompanyID()), l.AccountCode, l.Description,
			l.Qty.String(), l.UnitPrice.String(), amt.String(), l.TaxCodeID); err != nil {
			return Invoice{}, fmt.Errorf("ar: insert invoice line: %w", err)
		}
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
	if pay.PaymentNo == "" {
		return Payment{}, fmt.Errorf("ar: payment_no required")
	}
	if pay.Amount.Cmp(platform.ZeroMoney()) <= 0 {
		return Payment{}, fmt.Errorf("ar: amount must be greater than 0")
	}

	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: pay.IdemKey,
		Source:         glapi.SourceRef{Module: "ar", ID: pay.PaymentNo},
		EntryDate:      pay.PaymentDate,
		EntryType:      glapi.EntryNormal,
		Memo:           "AR receipt " + pay.PaymentNo,
		Lines: []glapi.Line{
			{
				AccountCode: DefaultCashAccount,
				Debit:       pay.Amount,
				BaseDebit:   pay.Amount,
				Currency:    pay.Currency,
				Rate:        platform.NewMoneyFromInt(1),
				ContactID:   pay.ContactID,
			},
			{
				AccountCode: DefaultARControl,
				Credit:      pay.Amount,
				BaseCredit:  pay.Amount,
				Currency:    pay.Currency,
				Rate:        platform.NewMoneyFromInt(1),
				ContactID:   pay.ContactID,
			},
		},
	})
	if err != nil {
		return Payment{}, fmt.Errorf("ar: post receipt to gl: %w", err)
	}

	// Persist the receipt and (if an invoice was referenced) its allocation.
	var payID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO ar.payments
		  (company_id, payment_no, contact_id, currency, payment_date, amount,
		   status, gl_entry_id, idempotency_key, created_by)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, $6, 'posted', $7, NULLIF($8,''), NULLIF($9,'')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), pay.PaymentNo, pay.ContactID, pay.Currency,
		string(pay.PaymentDate), pay.Amount.String(), post.EntryID,
		pay.IdemKey, string(tx.UserID())).Scan(&payID); err != nil {
		return Payment{}, fmt.Errorf("ar: insert payment: %w", err)
	}
	allocated := platform.ZeroMoney()
	switch {
	case len(pay.Allocations) > 0:
		if err := settle.Allocate(ctx, tx, Settle, payID, pay.Allocations); err != nil {
			return Payment{}, err
		}
		for _, a := range pay.Allocations {
			allocated = allocated.Add(a.Amount)
		}
	case pay.InvoiceID != "":
		amt, err := settle.AllocateUpTo(ctx, tx, Settle, payID, pay.InvoiceID, pay.Amount)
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
		Status:    "posted",
		GLEntryID: post.EntryID,
	}, nil
}