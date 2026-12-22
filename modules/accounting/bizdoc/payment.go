package bizdoc

import (
	"context"
	"errors"
	"fmt"

	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// Methods are the accepted receipt / payment methods ("" = not given).
var Methods = map[string]bool{"": true, "cash": true, "cheque": true, "transfer": true, "card": true, "other": true}

// InputError is a request the module refuses before posting anything (bad
// method, unusable account, number already used). Code is the error-code
// suffix, e.g. "bad_account"; handlers prefix it with the module.
type InputError struct {
	Code string
	Msg  string
}

func (e *InputError) Error() string { return e.Msg }

// CheckMethod validates a receipt / payment method.
func CheckMethod(m string) error {
	if !Methods[m] {
		return &InputError{Code: "bad_method", Msg: fmt.Sprintf("unknown method %q", m)}
	}
	return nil
}

// CheckCashAccount validates the bank / cash account of a receipt or
// payment in currency: an active, postable asset account that is not an AR /
// AP control account (bank-module accounts are open to every source), in the
// base currency or in the payment's own currency (glapi.CheckLineCurrency).
// An empty currency skips the currency rule (a default account setting).
func CheckCashAccount(ctx context.Context, tx platform.Tx, code, currency string) error {
	_, err := glapi.CheckAccount(ctx, tx, code, glapi.Requirement{
		Types: []glapi.AccountType{glapi.AccountAsset}, Control: glapi.OpenControl, Currency: currency})
	var p *glapi.AccountProblem
	if errors.As(err, &p) {
		if p.Reason == "currency" {
			return &InputError{Code: "bad_account", Msg: p.Msg}
		}
		return &InputError{Code: "bad_account", Msg: fmt.Sprintf("account %s is not an active postable bank or cash account", code)}
	}
	return err
}

// CheckPayFromAccount validates the account a payment (AP) is made from: a
// bank or cash account as CheckCashAccount, or a credit card (a liability
// account the bank module owns): paying a bill by card moves the debt from
// the vendor to the card. Receipts never go to a card.
func CheckPayFromAccount(ctx context.Context, tx platform.Tx, code, currency string) error {
	a, err := glapi.CheckAccount(ctx, tx, code, glapi.Requirement{
		Types: []glapi.AccountType{glapi.AccountAsset, glapi.AccountLiability}, Control: glapi.OpenControl, Currency: currency})
	var p *glapi.AccountProblem
	if errors.As(err, &p) {
		if p.Reason == "currency" {
			return &InputError{Code: "bad_account", Msg: p.Msg}
		}
		return &InputError{Code: "bad_account", Msg: fmt.Sprintf("account %s is not an active postable bank, cash or credit card account", code)}
	}
	if err != nil {
		return err
	}
	if a.Type == glapi.AccountLiability && a.ControlModule != "bank" {
		return &InputError{Code: "bad_account", Msg: fmt.Sprintf("account %s is a liability but not a credit card", code)}
	}
	return nil
}

// TaxSum accumulates a document's tax by component code.
type TaxSum struct {
	order []string
	by    map[string]*TaxPart
}

// TaxPart is the tax of one component code on a document.
type TaxPart struct {
	Code        string
	Type        string
	Amount      platform.Money
	Recoverable platform.Money
}

// Add records one tax component.
func (t *TaxSum) Add(code, typ string, amount, recoverable platform.Money) {
	if t.by == nil {
		t.by = map[string]*TaxPart{}
	}
	p, ok := t.by[code]
	if !ok {
		p = &TaxPart{Code: code, Type: typ}
		t.by[code] = p
		t.order = append(t.order, code)
	}
	p.Amount = p.Amount.Add(amount)
	p.Recoverable = p.Recoverable.Add(recoverable)
}

// Parts returns the components in first-seen order.
func (t *TaxSum) Parts() []TaxPart {
	out := make([]TaxPart, 0, len(t.order))
	for _, c := range t.order {
		out = append(out, *t.by[c])
	}
	return out
}
