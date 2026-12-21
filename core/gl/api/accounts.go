package glapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"citus/core/platform"
)

// ControlPolicy says which owned (control) accounts a module may use for a
// purpose.
type ControlPolicy int

const (
	// NoControl refuses every account a module owns (AR, AP, bank): for
	// accounts the module itself does not post through its own subledger,
	// such as tax, payroll or income / expense mappings.
	NoControl ControlPolicy = iota
	// OpenControl allows accounts whose owner leaves them open to every
	// source (bank accounts, see RestrictsPosting) but refuses AR / AP
	// control accounts. Used for the bank / cash side of a receipt, payment
	// or tax remittance.
	OpenControl
)

// Requirement is what a module needs of an account it is about to store in a
// setting or post to. Every account is also required to exist, be active and
// be postable.
type Requirement struct {
	// Types lists the account types accepted; empty accepts any.
	Types []AccountType
	// Control is the policy for owned accounts.
	Control ControlPolicy
	// Currency, when set, is the currency the lines will carry: a foreign
	// currency account only takes lines in its own currency (see
	// CheckLineCurrency); a base currency account takes any.
	Currency string
}

// AccountProblem is why an account does not meet a Requirement. Modules map
// Reason to their own error codes; Msg is a readable English sentence.
type AccountProblem struct {
	Reason string // not_found | inactive | not_postable | type | control | currency
	Code   string // the account code
	Msg    string
}

func (p *AccountProblem) Error() string { return p.Msg }

// AccountInfo is an account as CheckAccount read it.
type AccountInfo struct {
	Account
	Currency string
	IsActive bool
}

// CheckAccount is the single implementation of "may this module use account
// code for this purpose" (it replaces the per-module SQL checks). It returns
// the account read, or an *AccountProblem.
func CheckAccount(ctx context.Context, tx platform.Tx, code string, req Requirement) (AccountInfo, error) {
	code = strings.TrimSpace(code)
	var a AccountInfo
	var typ string
	err := tx.QueryRowContext(ctx, `
		SELECT id::text, code, name, type::text, is_postable, control_module, currency, is_active
		FROM gl.accounts WHERE company_id = $1 AND code = $2`,
		string(tx.CompanyID()), code).
		Scan(&a.ID, &a.Code, &a.Name, &typ, &a.IsPostable, &a.ControlModule, &a.Currency, &a.IsActive)
	if errors.Is(err, sql.ErrNoRows) {
		return a, &AccountProblem{Reason: "not_found", Code: code, Msg: fmt.Sprintf("account %s not found", code)}
	}
	if err != nil {
		return a, fmt.Errorf("gl: read account %s: %w", code, err)
	}
	a.Type = AccountType(typ)
	switch {
	case !a.IsActive:
		return a, &AccountProblem{Reason: "inactive", Code: code, Msg: fmt.Sprintf("account %s is inactive", code)}
	case !a.IsPostable:
		return a, &AccountProblem{Reason: "not_postable", Code: code, Msg: fmt.Sprintf("account %s is not postable", code)}
	}
	if len(req.Types) > 0 {
		ok := false
		for _, t := range req.Types {
			ok = ok || t == a.Type
		}
		if !ok {
			return a, &AccountProblem{Reason: "type", Code: code,
				Msg: fmt.Sprintf("account %s is a %s account; %s expected", code, a.Type, joinTypes(req.Types))}
		}
	}
	if a.ControlModule != "" && (req.Control == NoControl || RestrictsPosting(a.ControlModule)) {
		return a, &AccountProblem{Reason: "control", Code: code,
			Msg: fmt.Sprintf("account %s is a control account of the %s module", code, a.ControlModule)}
	}
	if req.Currency != "" {
		base, err := BaseCurrency(ctx, tx)
		if err != nil {
			return a, err
		}
		if err := CheckLineCurrency(a.Code, a.Currency, req.Currency, base); err != nil {
			return a, &AccountProblem{Reason: "currency", Code: code, Msg: err.Error()}
		}
	}
	return a, nil
}

// CheckLineCurrency is the posting rule for currencies (the QuickBooks
// model): a foreign currency account takes lines in its own currency only; an
// account in the base currency takes lines in any currency, since the ledger
// keeps it in base amounts. An empty line currency is the base currency. Keep
// in step with gl.fn_check_postable_account (migration 0007).
func CheckLineCurrency(accountCode, accountCurrency, lineCurrency, base string) error {
	if lineCurrency == "" {
		lineCurrency = base
	}
	if accountCurrency == base || accountCurrency == lineCurrency {
		return nil
	}
	return fmt.Errorf("account %s is kept in %s; it only takes %s amounts, not %s",
		accountCode, accountCurrency, accountCurrency, lineCurrency)
}

// BaseCurrency returns the company's base currency; CAD when unset or when
// the company row is missing (schema-level tests only).
func BaseCurrency(ctx context.Context, tx platform.Tx) (string, error) {
	base, _, err := companyCurrencies(ctx, tx)
	return base, err
}

// companyCurrencies reads the base currency and the enabled foreign ones.
func companyCurrencies(ctx context.Context, tx platform.Tx) (string, []string, error) {
	var base, allowed string
	err := tx.QueryRowContext(ctx, `
		SELECT base_currency, allowed_currencies FROM tenancy.companies WHERE id = $1`,
		string(tx.CompanyID())).Scan(&base, &allowed)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", nil, fmt.Errorf("gl: company currencies: %w", err)
	}
	if base == "" {
		base = "CAD"
	}
	var list []string
	for _, c := range strings.Split(allowed, ",") {
		if c = strings.TrimSpace(c); c != "" {
			list = append(list, c)
		}
	}
	return base, list, nil
}

func joinTypes(ts []AccountType) string {
	s := make([]string, len(ts))
	for i, t := range ts {
		s[i] = string(t)
	}
	return strings.Join(s, " / ")
}
