// Package tax_store implements tax.Store against PostgreSQL.
package tax_store

import (
	"context"
	"database/sql"
	"errors"

	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/modules/tax"
)

// Store implements tax.Store.
type Store struct{}

// New constructs the tax store.
func New() *Store { return &Store{} }

var _ tax.Store = (*Store)(nil)

func (s *Store) Code(ctx context.Context, tx platform.Tx, code string) (tax.TaxCode, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT id::text, code, name, tax_type, jurisdiction,
		       rate::text, recoverable_pct::text, creditable_mechanism,
		       reporting_form, is_active
		FROM tax.codes
		WHERE code = $1 AND is_active = TRUE`, code)

	var (
		out        tax.TaxCode
		rate, pct  string
	)
	if err := row.Scan(&out.ID, &out.Code, &out.Name, &out.TaxType, &out.Jurisdiction,
		&rate, &pct, &out.CreditableMechanism, &out.ReportingForm, &out.IsActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return out, tax.ErrTaxCodeNotFound
		}
		return out, err
	}
	r, ok := platform.NewMoneyFromString(rate)
	if !ok {
		return out, errors.New("tax: bad rate " + rate)
	}
	p, ok := platform.NewMoneyFromString(pct)
	if !ok {
		return out, errors.New("tax: bad recoverable_pct " + pct)
	}
	out.Rate = r
	out.RecoverablePct = p
	return out, nil
}