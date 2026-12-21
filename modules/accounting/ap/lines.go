package ap

import (
	"context"
	"fmt"

	"citus/core/contracts"
	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
)

// purchase is a document's gl lines and amounts before posting.
type purchase struct {
	gl      []glapi.Line
	net     platform.Money
	tax     platform.Money
	gross   platform.Money
	lineTax []platform.Money
	taxes   bizdoc.TaxSum
}

// glLine puts amt on the debit or credit side, with its base amount.
func glLine(account string, amt, rate platform.Money, debit bool, currency, taxCode string) glapi.Line {
	base := amt.MulNoRound(rate.Decimal()).RoundToMinorUnits(2)
	l := glapi.Line{AccountCode: account, Currency: currency, Rate: rate, TaxCodeID: taxCode}
	if debit {
		l.Debit, l.BaseDebit = amt, base
	} else {
		l.Credit, l.BaseCredit = amt, base
	}
	return l
}

// buildPurchase computes the gl lines of a bill or, with credit set, of a
// vendor credit (the same entry the other way round). Each line debits its
// expense account for the net amount; the tax on it is split:
//   - recoverable part (GST/HST/QST) -> input-tax receivable (ITC/ITR)
//   - non-recoverable part (PST/RST) -> the SAME expense account (it becomes
//     part of cost, not claimable)
//
// AP control takes the gross (net + all tax).
func (s *Service) buildPurchase(ctx context.Context, tx platform.Tx, currency string, date platform.Date,
	in []BillLineInput, rate platform.Money, credit bool) (purchase, error) {
	out := purchase{gl: make([]glapi.Line, 0, len(in)*2+1), lineTax: make([]platform.Money, len(in))}
	debit := !credit
	calc, taxErr := s.eng.Tax()
	for i, l := range in {
		amt := l.UnitPrice.MulNoRound(l.Qty.Decimal()).RoundToMinorUnits(2)
		out.gl = append(out.gl, glLine(l.AccountCode, amt, rate, debit, currency, l.TaxCodeID))
		out.net = out.net.Add(amt)
		if l.TaxCodeID == "" || taxErr != nil {
			continue
		}
		res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{Amount: amt, TaxCodeID: l.TaxCodeID, Date: date})
		if err != nil {
			return purchase{}, fmt.Errorf("ap: compute tax for line %s: %w", l.AccountCode, err)
		}
		for _, tl := range res.Lines {
			if tl.Amount.IsZero() {
				continue
			}
			if !tl.RecoverableAmount.IsZero() {
				out.gl = append(out.gl, glLine(DefaultTaxInput, tl.RecoverableAmount, rate, debit, currency, tl.Code))
			}
			if !tl.NonRecoverableAmount.IsZero() {
				out.gl = append(out.gl, glLine(l.AccountCode, tl.NonRecoverableAmount, rate, debit, currency, tl.Code))
			}
			out.tax = out.tax.Add(tl.Amount)
			out.lineTax[i] = out.lineTax[i].Add(tl.Amount)
			out.taxes.Add(tl.Code, tl.TaxType, tl.Amount, tl.RecoverableAmount)
		}
	}
	out.gross = out.net.Add(out.tax)
	out.gl = append(out.gl, glLine(DefaultAPControl, out.gross, rate, credit, currency, ""))
	return out, nil
}

// insertLines stores a document's lines and its tax by component.
func insertLines(ctx context.Context, tx platform.Tx, linesTable, taxTable, fk, docID string,
	in []BillLineInput, pu purchase) error {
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
