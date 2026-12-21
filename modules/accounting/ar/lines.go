package ar

import (
	"context"
	"fmt"

	"citus/core/contracts"
	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
)

// sale is a document's gl lines and amounts before posting.
type sale struct {
	gl      []glapi.Line
	net     platform.Money
	tax     platform.Money
	gross   platform.Money
	lineTax []platform.Money
	taxes   bizdoc.TaxSum
}

// glLine puts amt on the debit or credit side, with its base amount.
func glLine(account string, amt, rate platform.Money, debit bool, currency, contact, taxCode string) glapi.Line {
	base := amt.MulNoRound(rate.Decimal()).RoundToMinorUnits(2)
	l := glapi.Line{AccountCode: account, Currency: currency, Rate: rate, ContactID: contact, TaxCodeID: taxCode}
	if debit {
		l.Debit, l.BaseDebit = amt, base
	} else {
		l.Credit, l.BaseCredit = amt, base
	}
	return l
}

// buildSale computes the gl lines of an invoice — income and output tax
// credited, AR control debited for the gross — or, with credit set, of a
// credit note, which is the same entry the other way round. On a sale the
// whole tax is output tax payable to the authority (the recoverable split
// only matters on purchases).
func (s *Service) buildSale(ctx context.Context, tx platform.Tx, currency string, date platform.Date,
	contact string, in []InvoiceLineInput, rate platform.Money, credit bool) (sale, error) {
	out := sale{gl: make([]glapi.Line, 0, len(in)+2), lineTax: make([]platform.Money, len(in))}
	calc, taxErr := s.eng.Tax()
	for i, l := range in {
		amt := l.UnitPrice.MulNoRound(l.Qty.Decimal()).RoundToMinorUnits(2)
		out.gl = append(out.gl, glLine(l.AccountCode, amt, rate, credit, currency, contact, l.TaxCodeID))
		out.net = out.net.Add(amt)
		if l.TaxCodeID == "" || taxErr != nil {
			continue
		}
		res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{Amount: amt, TaxCodeID: l.TaxCodeID, Date: date})
		if err != nil {
			return sale{}, fmt.Errorf("ar: compute tax for line %s: %w", l.AccountCode, err)
		}
		for _, tl := range res.Lines {
			if tl.Amount.IsZero() {
				continue
			}
			out.gl = append(out.gl, glLine(DefaultTaxOutput, tl.Amount, rate, credit, currency, contact, tl.Code))
			out.tax = out.tax.Add(tl.Amount)
			out.lineTax[i] = out.lineTax[i].Add(tl.Amount)
			out.taxes.Add(tl.Code, tl.TaxType, tl.Amount, platform.ZeroMoney())
		}
	}
	out.gross = out.net.Add(out.tax)
	out.gl = append(out.gl, glLine(DefaultARControl, out.gross, rate, !credit, currency, contact, ""))
	return out, nil
}

// insertLines stores a document's lines and its tax by component.
func insertLines(ctx context.Context, tx platform.Tx, linesTable, taxTable, fk, docID string,
	in []InvoiceLineInput, sl sale) error {
	for i, l := range in {
		amt := l.UnitPrice.MulNoRound(l.Qty.Decimal()).RoundToMinorUnits(2)
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
			INSERT INTO %s
			  (%s, company_id, account_code, description, qty, unit_price, amount, tax_code_id,
			   tax_amount, source_line_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10,'')::uuid)`, linesTable, fk),
			docID, string(tx.CompanyID()), l.AccountCode, l.Description,
			l.Qty.String(), l.UnitPrice.String(), amt.String(), l.TaxCodeID,
			sl.lineTax[i].String(), l.SourceLineID); err != nil {
			return fmt.Errorf("ar: insert line: %w", err)
		}
	}
	for _, t := range sl.taxes.Parts() {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
			INSERT INTO %s (%s, company_id, tax_code, tax_type, amount) VALUES ($1, $2, $3, $4, $5)`, taxTable, fk),
			docID, string(tx.CompanyID()), t.Code, t.Type, t.Amount.String()); err != nil {
			return fmt.Errorf("ar: insert tax: %w", err)
		}
	}
	return nil
}
