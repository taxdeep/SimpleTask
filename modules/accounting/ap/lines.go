package ap

import (
	"context"
	"fmt"

	"citus/core/contracts"
	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/purchase"
)

// purchased is a document's gl lines and amounts before posting.
type purchased struct {
	gl      []glapi.Line
	net     platform.Money
	tax     platform.Money
	gross   platform.Money
	lineTax []platform.Money
	taxes   bizdoc.TaxSum
}

// TaxOverride sets a document's total for one tax component to the amount on
// the vendor's invoice.
type TaxOverride = purchase.TaxOverride

// buildPurchase computes the gl lines of a bill or, with credit set, of a
// vendor credit (the same entry the other way round): the lines and their
// tax (package purchase), and AP control for the gross (net + all tax).
func (s *Service) buildPurchase(ctx context.Context, tx platform.Tx, currency string, date platform.Date,
	in []BillLineInput, rate platform.Money, credit bool, overrides []TaxOverride) (purchased, error) {
	apControl, err := glapi.RoleCode(ctx, tx, glapi.RoleAPControl)
	if err != nil {
		return purchased{}, err
	}
	d := purchase.Document{Currency: currency, Date: date, Rate: rate, Reverse: credit, Overrides: overrides,
		Lines: make([]purchase.Line, len(in))}
	for i, l := range in {
		if err := bizdoc.CheckLine(i+1, l.Qty, l.UnitPrice); err != nil {
			return purchased{}, err
		}
		d.Lines[i] = purchase.Line{Account: l.AccountCode, TaxCode: l.TaxCodeID,
			Amount: l.UnitPrice.MulNoRound(l.Qty.Decimal()).RoundToMinorUnits(2)}
	}
	r, err := purchase.Build(ctx, tx, s.eng, d)
	if err != nil {
		return purchased{}, fmt.Errorf("ap: %w", err)
	}
	return purchased{net: r.Net, tax: r.Tax, gross: r.Gross, lineTax: r.LineTax, taxes: r.Taxes,
		gl: append(r.GL, purchase.PaidFrom(apControl, r.Gross, rate, credit, currency, r.GL))}, nil
}

// Totals works out the amounts of a bill as posting it would, tax and the
// vendor's tax amounts included. It posts nothing and needs no rate.
func (s *Service) Totals(ctx context.Context, tx platform.Tx, b BillInput) (contracts.BillTotals, error) {
	pu, err := s.buildPurchase(ctx, tx, b.Currency, b.BillDate, b.Lines, platform.NewMoneyFromInt(1), false, b.TaxOverrides)
	if err != nil {
		return contracts.BillTotals{}, err
	}
	out := contracts.BillTotals{Net: pu.net, Tax: pu.tax, Total: pu.gross}
	for _, t := range pu.taxes.Parts() {
		out.Taxes = append(out.Taxes, contracts.BillTax{Code: t.Code, Type: t.Type, Amount: t.Amount})
	}
	return out, nil
}

// insertLines stores a document's lines and its tax by component.
func insertLines(ctx context.Context, tx platform.Tx, linesTable, taxTable, fk, docID string,
	in []BillLineInput, pu purchased) error {
	for i, l := range in {
		amt := l.UnitPrice.MulNoRound(l.Qty.Decimal()).RoundToMinorUnits(2)
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
			INSERT INTO %s
			  (%s, company_id, account_code, description, qty, unit_price, amount, tax_code_id,
			   tax_amount, source_line_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10,'')::uuid)`, linesTable, fk),
			docID, string(tx.CompanyID()), l.AccountCode, l.Description,
			l.Qty.String(), l.UnitPrice.String(), amt.String(), l.TaxCodeID,
			pu.lineTax[i].String(), l.SourceLineID); err != nil {
			return fmt.Errorf("ap: insert line: %w", err)
		}
	}
	for _, t := range pu.taxes.Parts() {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
			INSERT INTO %s (%s, company_id, tax_code, tax_type, amount, recoverable)
			VALUES ($1, $2, $3, $4, $5, $6)`, taxTable, fk),
			docID, string(tx.CompanyID()), t.Code, t.Type, t.Amount.String(), t.Recoverable.String()); err != nil {
			return fmt.Errorf("ap: insert tax: %w", err)
		}
	}
	return nil
}
