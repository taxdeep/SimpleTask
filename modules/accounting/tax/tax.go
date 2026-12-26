// Package tax implements Canadian consumption tax: GST/HST/PST/RST/QST tax
// codes and their recoverability. It provides the contracts.TaxCalculator
// extension point used by ar/ap/bank when posting documents.
//
// The central idea (docs/tax-gst-design.md): one document line can carry both
// a recoverable tax (GST/HST/QST -> ITC/ITR) and a non-recoverable tax
// (PST/RST -> part of cost). A line therefore names one code, which may be a
// group of components (GST + PST in BC, GST + QST in Quebec, as QuickBooks'
// combined rates and Sage's "GP" codes), and the calculator returns each
// component with its RecoverableAmount / NonRecoverableAmount and the GL
// accounts it posts to: each authority has its own payable (and, where tax is
// recoverable, its own receivable), so the returns can be filed from the
// ledger.
package tax

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/shopspring/decimal"

	"citus/core/contracts"
	"citus/core/engineapi"
	glapi "citus/core/gl/api"
	"citus/core/platform"
	taxmig "citus/modules/accounting/tax/migrations"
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
		{Key: "tax.return.write", Description: "File and pay sales tax returns"},
	}
}

func (m taxModule) Register(reg engineapi.Registrar) error {
	// The calculator is injected at assembly time (engine.WithTax) because the
	// PostgreSQL store lives in a sub-package that imports this one. Keeping
	// Register minimal avoids an import cycle.
	_ = reg
	// The chart asks before deactivating or retyping a tax code's account.
	glapi.RegisterReferenceCheck("tax", func(ctx context.Context, tx platform.Tx, code string) ([]string, error) {
		if ok, err := glapi.TableExists(ctx, tx, "tax.codes"); err != nil || !ok {
			return nil, err
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT code FROM tax.codes
			WHERE company_id = $1 AND is_active AND (sales_account = $2 OR purchase_account = $2)
			ORDER BY code`, string(tx.CompanyID()), code)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var c string
			if err := rows.Scan(&c); err != nil {
				return nil, err
			}
			out = append(out, "Tax code "+c)
		}
		return out, rows.Err()
	})
	return nil
}

// ErrTaxCodeNotFound is returned by the store when the requested tax code
// does not exist.
var ErrTaxCodeNotFound = errors.New("tax: tax code not found")

// Refuse builds a coded refusal (contracts.TaxError).
func Refuse(code, format string, args ...any) *contracts.TaxError {
	return &contracts.TaxError{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// TaxCode is a persisted consumption-tax code. A group code (IsGroup) has no
// rate of its own: its Parts are applied, each to the pre-tax amount.
type TaxCode struct {
	ID                  string         `json:"id"`
	Code                string         `json:"code"`
	Name                string         `json:"name"`
	TaxType             string         `json:"tax_type"`     // GST|HST|PST|RST|QST, GROUP for a group
	Jurisdiction        string         `json:"jurisdiction"` // CRA|BC|SK|MB|QC
	Rate                platform.Money `json:"rate"`         // 0.05 for 5%; a group: the sum
	RecoverablePct      platform.Money `json:"recoverable_pct"`
	CreditableMechanism string         `json:"creditable_mechanism"` // ITC|ITR|NONE
	ReportingForm       string         `json:"reporting_form"`       // GST34|QST|PST
	SalesAccount        string         `json:"sales_account"`
	PurchaseAccount     string         `json:"purchase_account"`
	EffectiveFrom       string         `json:"effective_from"` // YYYY-MM-DD or ""
	EffectiveTo         string         `json:"effective_to"`
	IsActive            bool           `json:"is_active"`
	IsGroup             bool           `json:"is_group"`
	// Parts are the components of a group code, in order.
	Parts []TaxCode `json:"parts,omitempty"`
	// InUse says journal lines carry the code (its rate and parts are fixed).
	InUse bool `json:"in_use"`
	// Version changes with every edit; send it back with one (CodeInput).
	Version int64 `json:"version"`
}

// CodeInput creates or updates a code. A group names its Parts (codes);
// a single code its type, jurisdiction, rate, recoverable share and
// accounts.
type CodeInput struct {
	Code            string   `json:"code"`
	Name            string   `json:"name"`
	TaxType         string   `json:"tax_type"`
	Jurisdiction    string   `json:"jurisdiction"`
	Rate            string   `json:"rate"`            // 0.05 for 5%
	RecoverablePct  string   `json:"recoverable_pct"` // 0..1
	SalesAccount    string   `json:"sales_account"`
	PurchaseAccount string   `json:"purchase_account"`
	EffectiveFrom   string   `json:"effective_from"`
	EffectiveTo     string   `json:"effective_to"`
	IsActive        *bool    `json:"is_active"`
	Parts           []string `json:"parts"`
	// Version is the one an edit started from; 0 does not check.
	Version int64 `json:"version"`
}

// CodeAdmin maintains the tax codes (tax_store.Store implements it).
type CodeAdmin interface {
	List(ctx context.Context, tx platform.Tx, all bool) ([]TaxCode, error)
	Create(ctx context.Context, tx platform.Tx, in CodeInput) (TaxCode, error)
	Update(ctx context.Context, tx platform.Tx, code string, in CodeInput) (TaxCode, error)
}

// Store is the persistence boundary for tax codes.
type Store interface {
	// Code loads a code (active or not) with its parts; ErrTaxCodeNotFound
	// if it does not exist.
	Code(ctx context.Context, tx platform.Tx, code string) (TaxCode, error)
}

// Calculator implements contracts.TaxCalculator.
type Calculator struct {
	store Store
}

// NewCalculator constructs the tax calculator.
func NewCalculator(s Store) *Calculator { return &Calculator{store: s} }

// usable checks that a code may be applied on a date.
func usable(c TaxCode, date platform.Date) error {
	if !c.IsActive {
		return Refuse("tax.code_inactive", "tax: code %s is inactive", c.Code)
	}
	d := string(date)
	if d != "" && ((c.EffectiveFrom != "" && d < c.EffectiveFrom) || (c.EffectiveTo != "" && d > c.EffectiveTo)) {
		return Refuse("tax.code_not_effective", "tax: code %s is not in effect on %s (%s to %s)",
			c.Code, d, orOpen(c.EffectiveFrom), orOpen(c.EffectiveTo))
	}
	return nil
}

func orOpen(s string) string {
	if s == "" {
		return "…"
	}
	return s
}

// Components resolves the codes a line's code applies: the code itself, or
// a group's parts, each checked to be usable on the date.
func Components(code TaxCode, date platform.Date) ([]TaxCode, error) {
	if err := usable(code, date); err != nil {
		return nil, err
	}
	if !code.IsGroup {
		return []TaxCode{code}, nil
	}
	if len(code.Parts) == 0 {
		return nil, Refuse("tax.bad_group", "tax: group code %s has no components", code.Code)
	}
	for _, p := range code.Parts {
		if err := usable(p, date); err != nil {
			return nil, err
		}
	}
	return code.Parts, nil
}

// Calculate computes the tax components of an amount.
//
// For an exclusive request (the usual case) the amount is the pre-tax base:
// each component is applied to it independently (never tax-on-tax), the
// Canadian rule for GST, PST and QST, and rounded to cents.
//
// For an inclusive request the amount includes the tax: the net is
// amount / (1 + total rate), rounded, and the components are computed on
// that net; any cent left by the rounding goes to the largest component, so
// that net + tax equals the amount exactly.
func (c *Calculator) Calculate(ctx context.Context, tx platform.Tx, req contracts.TaxRequest) (contracts.TaxResult, error) {
	code, err := c.store.Code(ctx, tx, req.TaxCodeID)
	if errors.Is(err, ErrTaxCodeNotFound) {
		return contracts.TaxResult{}, Refuse("tax.code_not_found", "tax: no tax code %s", req.TaxCodeID)
	}
	if err != nil {
		return contracts.TaxResult{}, err
	}
	parts, err := Components(code, req.Date)
	if err != nil {
		return contracts.TaxResult{}, err
	}

	net := req.Amount
	if req.Inclusive {
		total := decimal.Zero
		for _, p := range parts {
			total = total.Add(p.Rate.Decimal())
		}
		n, _ := platform.NewMoneyFromString(req.Amount.Decimal().Div(decimal.NewFromInt(1).Add(total)).Round(2).String())
		net = n
	}

	res := contracts.TaxResult{Net: net}
	var sum platform.Money
	largest := -1
	for _, p := range parts {
		amt := net.MulNoRound(p.Rate.Decimal()).RoundToMinorUnits(2)
		sum = sum.Add(amt)
		res.Lines = append(res.Lines, contracts.TaxLine{
			Code:            p.Code,
			Amount:          amt,
			TaxType:         p.TaxType,
			Jurisdiction:    p.Jurisdiction,
			Mechanism:       p.CreditableMechanism,
			RecoverablePct:  p.RecoverablePct,
			SalesAccount:    p.SalesAccount,
			PurchaseAccount: p.PurchaseAccount,
		})
		if largest < 0 || amt.Cmp(res.Lines[largest].Amount) > 0 {
			largest = len(res.Lines) - 1
		}
	}
	if req.Inclusive && largest >= 0 {
		if diff := req.Amount.Sub(net).Sub(sum); !diff.IsZero() && !res.Lines[largest].Amount.IsZero() {
			res.Lines[largest].Amount = res.Lines[largest].Amount.Add(diff)
		}
	}
	for i := range res.Lines {
		SplitRecoverable(&res.Lines[i])
	}
	return res, nil
}

// SplitRecoverable sets a component's recoverable and non-recoverable parts
// from its amount and recoverable percentage (used again after a user
// overrides the amount to match a vendor's invoice).
func SplitRecoverable(l *contracts.TaxLine) {
	l.RecoverableAmount = l.Amount.MulNoRound(l.RecoverablePct.Decimal()).RoundToMinorUnits(2)
	l.NonRecoverableAmount = l.Amount.Sub(l.RecoverableAmount)
}

var _ contracts.TaxCalculator = (*Calculator)(nil)
