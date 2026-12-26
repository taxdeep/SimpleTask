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
// only matters on purchases): each component goes to its own authority's
// payable (GST/HST collected, PST payable BC, QST payable…), named by the
// tax code.
func (s *Service) buildSale(ctx context.Context, tx platform.Tx, currency string, date platform.Date,
	contact string, in []InvoiceLineInput, rate platform.Money, credit bool) (sale, error) {
	out := sale{gl: make([]glapi.Line, 0, len(in)+2), lineTax: make([]platform.Money, len(in))}
	arControl, err := glapi.RoleCode(ctx, tx, glapi.RoleARControl)
	if err != nil {
		return sale{}, err
	}
	calc, taxErr := s.eng.Tax()
	for i, l := range in {
		if err := bizdoc.CheckLine(i+1, l.Qty, l.UnitPrice); err != nil {
			return sale{}, err
		}
		amt := l.UnitPrice.MulNoRound(l.Qty.Decimal()).RoundToMinorUnits(2)
		out.gl = append(out.gl, glLine(l.AccountCode, amt, rate, credit, currency, contact, l.TaxCodeID))
		out.net = out.net.Add(amt)
		if l.TaxCodeID == "" {
			continue
		}
		if taxErr != nil {
			// A tax code with no tax module: refuse rather than post untaxed.
			return sale{}, fmt.Errorf("ar: tax code %s on line %d but no tax calculator: %w", l.TaxCodeID, i+1, taxErr)
		}
		res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{Amount: amt, TaxCodeID: l.TaxCodeID, Date: date})
		if err != nil {
			return sale{}, fmt.Errorf("ar: compute tax for line %s: %w", l.AccountCode, err)
		}
		for _, tl := range res.Lines {
			if tl.Amount.IsZero() {
				continue
			}
			acct := tl.SalesAccount
			if acct == "" {
				if acct, err = glapi.RoleCode(ctx, tx, glapi.RoleSalesTax); err != nil {
					return sale{}, err
				}
			}
			out.gl = append(out.gl, glLine(acct, tl.Amount, rate, credit, currency, contact, tl.Code))
			out.tax = out.tax.Add(tl.Amount)
			out.lineTax[i] = out.lineTax[i].Add(tl.Amount)
			out.taxes.Add(tl.Code, tl.TaxType, tl.Amount, platform.ZeroMoney())
		}
	}
	out.gross = out.net.Add(out.tax)
	out.gl = append(out.gl, controlLine(arControl, out.gross, rate, !credit, currency, contact, out.gl))
	return out, nil
}

// controlLine is the AR control line for the gross. Its base amount is the
// balance of the other lines' base amounts, not gross × rate rounded once: on
// a foreign-currency document each line's base is rounded on its own, and
// the rounded parts may differ from the rounded whole by a cent, which would
// leave the entry unbalanced in base currency.
func controlLine(account string, gross, rate platform.Money, debit bool, currency, contact string, others []glapi.Line) glapi.Line {
	l := glLine(account, gross, rate, debit, currency, contact, "")
	var d, c platform.Money
	for _, o := range others {
		d, c = d.Add(o.BaseDebit), c.Add(o.BaseCredit)
	}
	if debit {
		l.BaseDebit = c.Sub(d)
	} else {
		l.BaseCredit = d.Sub(c)
	}
	return l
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
