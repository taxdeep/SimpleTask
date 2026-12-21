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

// TaxOverride sets a document's total for one tax component (code) to the
// amount on the vendor's invoice, when it differs from the computed one by
// rounding: the claimable input tax is what the invoice shows.
type TaxOverride struct {
	Code   string
	Amount platform.Money
}

// buildPurchase computes the gl lines of a bill or, with credit set, of a
// vendor credit (the same entry the other way round). Each line debits its
// expense account for the net amount; the tax on it is split:
//   - recoverable part (GST/HST/QST) -> the component's input-tax account
//     (GST/HST ITC, QST ITR…), named by the tax code
//   - non-recoverable part (PST/RST) -> the SAME expense account (it becomes
//     part of cost, not claimable)
//
// overrides replace a component's computed total; the difference goes to
// that component on the line where it is largest, and its recoverable split
// is recomputed. AP control takes the gross (net + all tax).
func (s *Service) buildPurchase(ctx context.Context, tx platform.Tx, currency string, date platform.Date,
	in []BillLineInput, rate platform.Money, credit bool, overrides []TaxOverride) (purchase, error) {
	out := purchase{gl: make([]glapi.Line, 0, len(in)*2+1), lineTax: make([]platform.Money, len(in))}
	debit := !credit
	apControl, err := glapi.RoleCode(ctx, tx, glapi.RoleAPControl)
	if err != nil {
		return purchase{}, err
	}
	inputTax, err := glapi.RoleCode(ctx, tx, glapi.RolePurchaseTax)
	if err != nil {
		return purchase{}, err
	}
	calc, taxErr := s.eng.Tax()

	// 1. Net amounts and the tax components of every line.
	type comp struct {
		line int
		tl   contracts.TaxLine
	}
	var comps []comp
	amts := make([]platform.Money, len(in))
	for i, l := range in {
		amts[i] = l.UnitPrice.MulNoRound(l.Qty.Decimal()).RoundToMinorUnits(2)
		out.net = out.net.Add(amts[i])
		if l.TaxCodeID == "" {
			continue
		}
		if taxErr != nil {
			// A tax code with no tax module: refuse rather than post untaxed.
			return purchase{}, fmt.Errorf("ap: tax code %s on line %d but no tax calculator: %w", l.TaxCodeID, i+1, taxErr)
		}
		res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{Amount: amts[i], TaxCodeID: l.TaxCodeID, Date: date})
		if err != nil {
			return purchase{}, fmt.Errorf("ap: compute tax for line %s: %w", l.AccountCode, err)
		}
		for _, tl := range res.Lines {
			comps = append(comps, comp{line: i, tl: tl})
		}
	}

	// 2. The vendor's tax amounts, where given.
	for _, o := range overrides {
		if o.Amount.Cmp(platform.ZeroMoney()) < 0 {
			return purchase{}, &contracts.TaxError{Code: "tax.bad_override", Msg: "ap: a tax amount cannot be negative"}
		}
		var total platform.Money
		best := -1
		for j, c := range comps {
			if c.tl.Code != o.Code {
				continue
			}
			total = total.Add(c.tl.Amount)
			if best < 0 || c.tl.Amount.Cmp(comps[best].tl.Amount) > 0 {
				best = j
			}
		}
		if best < 0 {
			return purchase{}, &contracts.TaxError{Code: "tax.override_unknown",
				Msg: fmt.Sprintf("ap: no line carries tax %s; its amount cannot be set", o.Code)}
		}
		diff := o.Amount.Sub(total)
		if diff.IsZero() {
			continue
		}
		c := &comps[best].tl
		c.Amount = c.Amount.Add(diff)
		if c.Amount.Cmp(platform.ZeroMoney()) < 0 {
			return purchase{}, &contracts.TaxError{Code: "tax.bad_override",
				Msg: fmt.Sprintf("ap: tax %s of %s is too far from the computed %s", o.Code, o.Amount, total)}
		}
		c.RecoverableAmount = c.Amount.MulNoRound(c.RecoverablePct.Decimal()).RoundToMinorUnits(2)
		c.NonRecoverableAmount = c.Amount.Sub(c.RecoverableAmount)
	}

	// 3. The gl lines: each line's net, then its tax components.
	for i, l := range in {
		out.gl = append(out.gl, glLine(l.AccountCode, amts[i], rate, debit, currency, l.TaxCodeID))
		for _, c := range comps {
			if c.line != i || c.tl.Amount.IsZero() {
				continue
			}
			tl := c.tl
			if !tl.RecoverableAmount.IsZero() {
				acct := tl.PurchaseAccount
				if acct == "" {
					acct = inputTax
				}
				out.gl = append(out.gl, glLine(acct, tl.RecoverableAmount, rate, debit, currency, tl.Code))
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
	out.gl = append(out.gl, controlLine(apControl, out.gross, rate, credit, currency, out.gl))
	return out, nil
}

// controlLine is the AP control line for the gross. Its base amount is the
// balance of the other lines' base amounts, not gross × rate rounded once: on
// a foreign-currency document each line's base is rounded on its own, and
// the rounded parts may differ from the rounded whole by a cent, which would
// leave the entry unbalanced in base currency.
func controlLine(account string, gross, rate platform.Money, debit bool, currency string, others []glapi.Line) glapi.Line {
	l := glLine(account, gross, rate, debit, currency, "")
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
