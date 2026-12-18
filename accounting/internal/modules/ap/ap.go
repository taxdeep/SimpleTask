// Package ap is the Accounts Payable functional module. It owns the AP
// control account (gl.accounts with control_module='ap') and posts vendor
// bills and payments through the gl engine (ADR D10). It never writes gl rows.
package ap

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"simpletask/accounting/internal/engine/contracts"
	"simpletask/accounting/internal/engine/engineapi"
	glapi "simpletask/accounting/internal/engine/gl/api"
	"simpletask/accounting/internal/engine/platform"
	apmig "simpletask/accounting/internal/modules/ap/migrations"
	"simpletask/accounting/internal/modules/settle"
)

// Settle describes AP's tables to the shared allocation (核销) logic.
var Settle = settle.Spec{
	Module: "ap", Payments: "ap.payments", PayParty: "vendor_id",
	Docs: "ap.bills", DocParty: "vendor_id", DocNo: "bill_no", DocDate: "bill_date",
	Allocs: "ap.payment_allocations", DocFK: "bill_id",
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
	errNoNumber = errors.New("ap: bill_no/payment_no required")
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
	BillNo   string
	VendorID string
	Currency string
	BillDate platform.Date
	DueDate  platform.Date
	IdemKey  string
	Lines    []BillLineInput
}

// BillLineInput is one AP bill line.
type BillLineInput struct {
	AccountCode string
	Description string
	Qty         platform.Money
	UnitPrice   platform.Money
	TaxCodeID   string
}

// Bill is the posted AP bill.
type Bill struct {
	ID        string
	BillNo    string
	Total     platform.Money
	Status    string
	GLEntryID string
}

// PaymentInput is the wire input for an AP payment.
type PaymentInput struct {
	PaymentNo   string
	VendorID    string
	Currency    string
	PaymentDate platform.Date
	Amount      platform.Money
	// BillID applies the payment to one bill, up to its open balance.
	// Ignored when Allocations is set.
	BillID string
	// Allocations applies the payment to bills with explicit amounts.
	Allocations []settle.Item
	IdemKey     string
}

// Payment is the posted AP payment.
type Payment struct {
	ID        string
	PaymentNo string
	Amount    platform.Money
	// Allocated is how much of Amount was applied to bills.
	Allocated platform.Money
	Status    string
	GLEntryID string
}

// PostBill posts an AP bill: debit expense, credit AP control.
func (s *Service) PostBill(ctx context.Context, tx platform.Tx, b BillInput) (Bill, error) {
	if len(b.Lines) == 0 {
		return Bill{}, errNoLines
	}
	if b.BillNo == "" {
		return Bill{}, errNoNumber
	}

	// Build gl lines. Each bill line debits its expense account for the net
	// amount, then the tax on that line is split:
	//   - recoverable part (GST/HST/QST) -> debit input-tax receivable (ITC/ITR)
	//   - non-recoverable part (PST/RST) -> debit the SAME expense account
	//     (it becomes part of cost, not claimable)
	// AP is credited for the gross (net + all tax).
	lines := make([]glapi.Line, 0, len(b.Lines)*2+1)
	var netTotal, taxTotal platform.Money

	calc, taxErr := s.eng.Tax()

	for _, l := range b.Lines {
		amt := l.UnitPrice.MulNoRound(l.Qty.Decimal()).RoundToMinorUnits(2)
		lines = append(lines, glapi.Line{
			AccountCode: l.AccountCode,
			Debit:       amt,
			BaseDebit:   amt,
			Currency:    b.Currency,
			Rate:        platform.NewMoneyFromInt(1),
			TaxCodeID:   l.TaxCodeID,
		})
		netTotal = netTotal.Add(amt)

		if l.TaxCodeID == "" || taxErr != nil {
			continue
		}
		res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{
			Amount:    amt,
			TaxCodeID: l.TaxCodeID,
			Date:      b.BillDate,
		})
		if err != nil {
			return Bill{}, fmt.Errorf("ap: compute tax for line %s: %w", l.AccountCode, err)
		}
		for _, tl := range res.Lines {
			if tl.Amount.IsZero() {
				continue
			}
			// Recoverable portion: claimable input tax (asset).
			if !tl.RecoverableAmount.IsZero() {
				lines = append(lines, glapi.Line{
					AccountCode: DefaultTaxInput,
					Debit:       tl.RecoverableAmount,
					BaseDebit:   tl.RecoverableAmount,
					Currency:    b.Currency,
					Rate:        platform.NewMoneyFromInt(1),
					TaxCodeID:   tl.Code,
				})
			}
			// Non-recoverable portion: part of the cost of the same account.
			if !tl.NonRecoverableAmount.IsZero() {
				lines = append(lines, glapi.Line{
					AccountCode: l.AccountCode,
					Debit:       tl.NonRecoverableAmount,
					BaseDebit:   tl.NonRecoverableAmount,
					Currency:    b.Currency,
					Rate:        platform.NewMoneyFromInt(1),
					TaxCodeID:   tl.Code,
				})
			}
			taxTotal = taxTotal.Add(tl.Amount)
		}
	}

	gross := netTotal.Add(taxTotal)
	lines = append(lines, glapi.Line{
		AccountCode: DefaultAPControl,
		Credit:      gross,
		BaseCredit:  gross,
		Currency:    b.Currency,
		Rate:        platform.NewMoneyFromInt(1),
	})

	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: b.IdemKey,
		Source:         glapi.SourceRef{Module: "ap", ID: b.BillNo},
		EntryDate:      b.BillDate,
		EntryType:      glapi.EntryNormal,
		Memo:           "AP bill " + b.BillNo,
		Lines:          lines,
	})
	if err != nil {
		return Bill{}, err
	}

	// Persist the bill header and lines in the same transaction.
	var billID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO ap.bills
		  (company_id, bill_no, vendor_id, currency, bill_date, due_date,
		   status, subtotal, tax_total, total, gl_entry_id, idempotency_key, created_by)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, NULLIF($6,'')::date,
		        'posted', $7, $8, $9, $10, NULLIF($11,''), NULLIF($12,'')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), b.BillNo, b.VendorID, b.Currency,
		string(b.BillDate), string(b.DueDate),
		netTotal.String(), taxTotal.String(), gross.String(),
		post.EntryID, b.IdemKey, string(tx.UserID())).Scan(&billID); err != nil {
		return Bill{}, fmt.Errorf("ap: insert bill: %w", err)
	}
	for _, l := range b.Lines {
		amt := l.UnitPrice.MulNoRound(l.Qty.Decimal()).RoundToMinorUnits(2)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ap.bill_lines
			  (bill_id, company_id, account_code, description, qty, unit_price, amount, tax_code_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			billID, string(tx.CompanyID()), l.AccountCode, l.Description,
			l.Qty.String(), l.UnitPrice.String(), amt.String(), l.TaxCodeID); err != nil {
			return Bill{}, fmt.Errorf("ap: insert bill line: %w", err)
		}
	}

	return Bill{ID: billID, BillNo: b.BillNo, Total: gross, Status: "posted", GLEntryID: post.EntryID}, nil
}

// RecordPayment records an AP payment (debit AP control, credit cash) and
// applies it to bills: the explicit Allocations, or else up to the open
// balance of BillID. Whatever is not allocated stays on the payment as a
// vendor prepayment that can be allocated later.
func (s *Service) RecordPayment(ctx context.Context, tx platform.Tx, p PaymentInput) (Payment, error) {
	if p.PaymentNo == "" {
		return Payment{}, errNoNumber
	}
	if p.Amount.Cmp(platform.ZeroMoney()) <= 0 {
		return Payment{}, errNoAmount
	}

	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: p.IdemKey,
		Source:         glapi.SourceRef{Module: "ap", ID: p.PaymentNo},
		EntryDate:      p.PaymentDate,
		EntryType:      glapi.EntryNormal,
		Memo:           "AP payment " + p.PaymentNo,
		Lines: []glapi.Line{
			{
				AccountCode: DefaultAPControl,
				Debit:       p.Amount,
				BaseDebit:   p.Amount,
				Currency:    p.Currency,
				Rate:        platform.NewMoneyFromInt(1),
			},
			{
				AccountCode: DefaultCashAccount,
				Credit:      p.Amount,
				BaseCredit:  p.Amount,
				Currency:    p.Currency,
				Rate:        platform.NewMoneyFromInt(1),
			},
		},
	})
	if err != nil {
		return Payment{}, err
	}

	// Persist the payment and (if a bill was referenced) its allocation.
	var payID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO ap.payments
		  (company_id, payment_no, vendor_id, currency, payment_date, amount,
		   status, gl_entry_id, idempotency_key, created_by)
		VALUES ($1, $2, NULLIF($3,'')::uuid, $4, $5, $6, 'posted', $7, NULLIF($8,''), NULLIF($9,'')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), p.PaymentNo, p.VendorID, p.Currency,
		string(p.PaymentDate), p.Amount.String(), post.EntryID,
		p.IdemKey, string(tx.UserID())).Scan(&payID); err != nil {
		return Payment{}, fmt.Errorf("ap: insert payment: %w", err)
	}
	allocated := platform.ZeroMoney()
	switch {
	case len(p.Allocations) > 0:
		if err := settle.Allocate(ctx, tx, Settle, payID, p.Allocations); err != nil {
			return Payment{}, err
		}
		for _, a := range p.Allocations {
			allocated = allocated.Add(a.Amount)
		}
	case p.BillID != "":
		amt, err := settle.AllocateUpTo(ctx, tx, Settle, payID, p.BillID, p.Amount)
		if err != nil {
			return Payment{}, err
		}
		allocated = amt
	}

	return Payment{ID: payID, PaymentNo: p.PaymentNo, Amount: p.Amount, Allocated: allocated, Status: "posted", GLEntryID: post.EntryID}, nil
}