// Package purchase turns the lines of something bought into ledger lines: the
// cost of each line, and the tax on it split into what can be claimed back
// and what is part of the cost. Bills, vendor credits and cheques all post
// through it, so the same purchase is taxed the same way whichever is used.
package purchase

import (
	"context"
	"fmt"

	"citus/core/contracts"
	"citus/core/engineapi"
	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
)

// Line is one line bought: Amount before tax or, on an inclusive document,
// with its tax.
type Line struct {
	Account string
	Amount  platform.Money
	TaxCode string
}

// TaxOverride sets a document's total for one tax component (code) to the
// amount on the vendor's invoice, when it differs from the computed one by
// rounding: the claimable input tax is what the invoice shows.
type TaxOverride struct {
	Code   string
	Amount platform.Money
}

// Document is what Build needs to know.
type Document struct {
	Currency string
	Date     platform.Date
	Rate     platform.Money // base per unit of Currency
	Lines    []Line
	// Inclusive says the line amounts include their tax.
	Inclusive bool
	// Reverse posts the other way round: a vendor credit.
	Reverse   bool
	Overrides []TaxOverride
}

// Result is a document's ledger lines, all but the one that pays it, and its
// amounts.
type Result struct {
	GL    []glapi.Line
	Net   platform.Money
	Tax   platform.Money
	Gross platform.Money
	// LineTax is the tax of each line.
	LineTax []platform.Money
	Taxes   bizdoc.TaxSum
}

// GLLine puts amt on the debit or credit side, with its base amount.
func GLLine(account string, amt, rate platform.Money, debit bool, currency, taxCode string) glapi.Line {
	base := amt.MulNoRound(rate.Decimal()).RoundToMinorUnits(2)
	l := glapi.Line{AccountCode: account, Currency: currency, Rate: rate, TaxCodeID: taxCode}
	if debit {
		l.Debit, l.BaseDebit = amt, base
	} else {
		l.Credit, l.BaseCredit = amt, base
	}
	return l
}

// Build computes the ledger lines of a purchase. Each line debits its account
// for the net amount; the tax on it is split:
//   - recoverable part (GST/HST/QST) -> the component's input-tax account
//     (GST/HST ITC, QST ITR…), named by the tax code
//   - non-recoverable part (PST/RST) -> the SAME account (it becomes part of
//     cost, not claimable)
//
// Overrides replace a component's computed total; the difference goes to that
// component on the line where it is largest, and its recoverable split is
// recomputed. On an inclusive document the amounts paid stay as they are, so
// that line's net takes the difference.
func Build(ctx context.Context, tx platform.Tx, eng engineapi.Engine, d Document) (Result, error) {
	out := Result{GL: make([]glapi.Line, 0, len(d.Lines)*2+1), LineTax: make([]platform.Money, len(d.Lines))}
	debit := !d.Reverse
	inputTax, err := glapi.RoleCode(ctx, tx, glapi.RolePurchaseTax)
	if err != nil {
		return Result{}, err
	}
	calc, taxErr := eng.Tax()

	// 1. Net amounts and the tax components of every line.
	type comp struct {
		line int
		tl   contracts.TaxLine
	}
	var comps []comp
	net := make([]platform.Money, len(d.Lines))
	for i, l := range d.Lines {
		net[i] = l.Amount
		if l.TaxCode == "" {
			continue
		}
		if taxErr != nil {
			// A tax code with no tax module: refuse rather than post untaxed.
			return Result{}, fmt.Errorf("tax code %s on line %d but no tax calculator: %w", l.TaxCode, i+1, taxErr)
		}
		res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{Amount: l.Amount, TaxCodeID: l.TaxCode, Date: d.Date, Inclusive: d.Inclusive})
		if err != nil {
			return Result{}, fmt.Errorf("compute tax for line %s: %w", l.Account, err)
		}
		if d.Inclusive {
			net[i] = res.Net
		}
		for _, tl := range res.Lines {
			comps = append(comps, comp{line: i, tl: tl})
		}
	}

	// 2. The vendor's tax amounts, where given.
	for _, o := range d.Overrides {
		if o.Amount.Cmp(platform.ZeroMoney()) < 0 {
			return Result{}, &contracts.TaxError{Code: "tax.bad_override", Msg: "a tax amount cannot be negative"}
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
			return Result{}, &contracts.TaxError{Code: "tax.override_unknown",
				Msg: fmt.Sprintf("no line carries tax %s; its amount cannot be set", o.Code)}
		}
		diff := o.Amount.Sub(total)
		if diff.IsZero() {
			continue
		}
		c := &comps[best].tl
		c.Amount = c.Amount.Add(diff)
		if d.Inclusive {
			net[comps[best].line] = net[comps[best].line].Sub(diff)
		}
		if c.Amount.Cmp(platform.ZeroMoney()) < 0 || (d.Inclusive && net[comps[best].line].Cmp(platform.ZeroMoney()) < 0) {
			return Result{}, &contracts.TaxError{Code: "tax.bad_override",
				Msg: fmt.Sprintf("tax %s of %s is too far from the computed %s", o.Code, o.Amount, total)}
		}
		c.RecoverableAmount = c.Amount.MulNoRound(c.RecoverablePct.Decimal()).RoundToMinorUnits(2)
		c.NonRecoverableAmount = c.Amount.Sub(c.RecoverableAmount)
	}

	// 3. The gl lines: each line's net, then its tax components.
	for i, l := range d.Lines {
		out.Net = out.Net.Add(net[i])
		out.GL = append(out.GL, GLLine(l.Account, net[i], d.Rate, debit, d.Currency, l.TaxCode))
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
				out.GL = append(out.GL, GLLine(acct, tl.RecoverableAmount, d.Rate, debit, d.Currency, tl.Code))
			}
			if !tl.NonRecoverableAmount.IsZero() {
				out.GL = append(out.GL, GLLine(l.Account, tl.NonRecoverableAmount, d.Rate, debit, d.Currency, tl.Code))
			}
			out.Tax = out.Tax.Add(tl.Amount)
			out.LineTax[i] = out.LineTax[i].Add(tl.Amount)
			out.Taxes.Add(tl.Code, tl.TaxType, tl.Amount, tl.RecoverableAmount)
		}
	}
	out.Gross = out.Net.Add(out.Tax)
	return out, nil
}

// PaidFrom is the line that settles a document: the gross on account (the AP
// control account, a bank account). Its base amount is the balance of the
// other lines' base amounts, not gross × rate rounded once: on a
// foreign-currency document each line's base is rounded on its own, and the
// rounded parts may differ from the rounded whole by a cent, which would
// leave the entry unbalanced in base currency.
func PaidFrom(account string, gross, rate platform.Money, debit bool, currency string, others []glapi.Line) glapi.Line {
	l := GLLine(account, gross, rate, debit, currency, "")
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
