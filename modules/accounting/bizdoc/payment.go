package bizdoc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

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
// payment: an active, postable asset account that is not a control account
// (the Poster would refuse a control account owned by another module). It
// reads gl.accounts directly: the engine's Accounts accessor is not wired.
func CheckCashAccount(ctx context.Context, tx platform.Tx, code string) error {
	var typ, control string
	var postable, active bool
	err := tx.QueryRowContext(ctx, `
		SELECT type::text, is_postable, is_active, control_module
		FROM gl.accounts WHERE company_id = $1::uuid AND code = $2`,
		string(tx.CompanyID()), code).Scan(&typ, &postable, &active, &control)
	if errors.Is(err, sql.ErrNoRows) {
		return &InputError{Code: "bad_account", Msg: fmt.Sprintf("account %s not found", code)}
	}
	if err != nil {
		return fmt.Errorf("bizdoc: read account: %w", err)
	}
	if typ != "asset" || !postable || !active || control != "" {
		return &InputError{Code: "bad_account", Msg: fmt.Sprintf("account %s is not an active postable bank or cash account", code)}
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
