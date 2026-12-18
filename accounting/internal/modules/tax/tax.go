// Package tax implements Canadian consumption tax: GST/HST/PST/RST/QST tax
// codes and their recoverability. It provides the contracts.TaxCalculator
// extension point used by ar/ap when posting documents.
//
// The central idea (docs/tax-gst-design.md): one document line can carry both
// a recoverable tax (GST/HST/QST -> ITC/ITR) and a non-recoverable tax
// (PST/RST -> part of cost). The calculator therefore returns each component
// split into RecoverableAmount and NonRecoverableAmount.
package tax

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"simpletask/accounting/internal/engine/contracts"
	"simpletask/accounting/internal/engine/engineapi"
	"simpletask/accounting/internal/engine/platform"
	taxmig "simpletask/accounting/internal/modules/tax/migrations"
)

// Module returns the tax functional module.
func Module() engineapi.Module { return taxModule{} }

type taxModule struct{}

func (taxModule) Name() string { return "tax" }

func (taxModule) Migrations() fs.FS { return taxmig.FS }

func (taxModule) Permissions() []platform.Permission {
	return []platform.Permission{
		{Key: "tax.code.read", Description: "Read tax codes"},
		{Key: "tax.code.write", Description: "Manage tax codes"},
	}
}

func (m taxModule) Register(reg engineapi.Registrar) error {
	// The calculator is injected at assembly time (engine.WithTax) because the
	// PostgreSQL store lives in a sub-package that imports this one. Keeping
	// Register minimal avoids an import cycle.
	_ = reg
	return nil
}

// ErrTaxCodeNotFound is returned when the requested tax code does not exist.
var ErrTaxCodeNotFound = errors.New("tax: tax code not found")

// TaxCode is a persisted consumption-tax code.
type TaxCode struct {
	ID                 string
	Code               string
	Name               string
	TaxType            string // GST|HST|PST|RST|QST
	Jurisdiction       string // CRA|BC|SK|MB|QC
	Rate               platform.Money // 0.05 for 5%
	RecoverablePct     platform.Money // 0..1
	CreditableMechanism string        // ITC|ITR|NONE|SELF_ASSESS|REBATE
	ReportingForm      string        // GST34|QST|PST
	IsActive           bool
}

// Store is the persistence boundary for tax codes.
type Store interface {
	Code(ctx context.Context, tx platform.Tx, code string) (TaxCode, error)
}

// Calculator implements contracts.TaxCalculator.
type Calculator struct {
	store Store
}

// NewCalculator constructs the tax calculator.
func NewCalculator(s Store) *Calculator { return &Calculator{store: s} }

// Calculate computes the tax components for a taxable amount.
//
// The amount passed in TaxRequest.Amount is the pre-tax base (net). Each code
// is applied independently to that base (never tax-on-tax), which matches the
// Canadian rule that GST, PST and QST are each calculated on the pre-tax price.
func (c *Calculator) Calculate(ctx context.Context, tx platform.Tx, req contracts.TaxRequest) (contracts.TaxResult, error) {
	code, err := c.store.Code(ctx, tx, req.TaxCodeID)
	if err != nil {
		return contracts.TaxResult{}, err
	}
	if !code.IsActive {
		return contracts.TaxResult{}, fmt.Errorf("tax: code %s is inactive", code.Code)
	}

	// tax = base × rate, rounded to the company's minor units (2 dp for CAD).
	taxAmt := req.Amount.MulNoRound(code.Rate.Decimal()).RoundToMinorUnits(2)

	recoverable := taxAmt.MulNoRound(code.RecoverablePct.Decimal()).RoundToMinorUnits(2)
	nonRecoverable := taxAmt.Sub(recoverable)

	return contracts.TaxResult{Lines: []contracts.TaxLine{{
		Code:               code.Code,
		Amount:             taxAmt,
		TaxType:            code.TaxType,
		Jurisdiction:       code.Jurisdiction,
		Mechanism:          code.CreditableMechanism,
		RecoverablePct:     code.RecoverablePct,
		RecoverableAmount:  recoverable,
		NonRecoverableAmount: nonRecoverable,
	}}}, nil
}

var _ contracts.TaxCalculator = (*Calculator)(nil)