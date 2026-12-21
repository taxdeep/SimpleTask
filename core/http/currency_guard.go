package http

import (
	"context"
	"fmt"
	"strings"

	"citus/core/platform"
)

// currencyInUseError: a currency the profile update removes is still used.
type currencyInUseError struct {
	Code string
	Uses []string
}

func (e *currencyInUseError) Error() string {
	return fmt.Sprintf("%s is still used by %s; it cannot be removed", e.Code, strings.Join(e.Uses, "; "))
}

// currencyUse is one place a currency can be in use. table guards modules
// that are not installed; query returns a count (or a list) for $1 company,
// $2 currency.
type currencyUse struct {
	table string
	label string
	query string
}

var currencyUses = []currencyUse{
	{"gl.accounts", "accounts", `
		SELECT COALESCE(string_agg(code, ', ' ORDER BY code), '') FROM gl.accounts
		WHERE company_id = $1 AND currency = $2 AND is_active`},
	{"ar.invoices", "open invoices", `
		SELECT CASE WHEN count(*) > 0 THEN count(*)::text ELSE '' END FROM ar.invoices
		WHERE company_id = $1 AND currency = $2 AND status = 'posted'`},
	{"ap.bills", "open bills", `
		SELECT CASE WHEN count(*) > 0 THEN count(*)::text ELSE '' END FROM ap.bills
		WHERE company_id = $1 AND currency = $2 AND status = 'posted'`},
	{"ar.payments", "receipts not fully applied", `
		SELECT CASE WHEN count(*) > 0 THEN count(*)::text ELSE '' END FROM ar.payments p
		WHERE p.company_id = $1 AND p.currency = $2 AND p.status = 'posted'
		  AND p.amount > (SELECT COALESCE(sum(amount), 0) FROM ar.payment_allocations a WHERE a.payment_id = p.id)`},
	{"ap.payments", "payments not fully applied", `
		SELECT CASE WHEN count(*) > 0 THEN count(*)::text ELSE '' END FROM ap.payments p
		WHERE p.company_id = $1 AND p.currency = $2 AND p.status = 'posted'
		  AND p.amount > (SELECT COALESCE(sum(amount), 0) FROM ap.payment_allocations a WHERE a.payment_id = p.id)`},
	{"ar.credits", "credit notes not fully applied", `
		SELECT CASE WHEN count(*) > 0 THEN count(*)::text ELSE '' END FROM ar.credits c
		WHERE c.company_id = $1 AND c.currency = $2 AND c.status = 'posted'
		  AND c.total > (SELECT COALESCE(sum(amount), 0) FROM ar.credit_allocations a WHERE a.credit_id = c.id)`},
	{"ap.credits", "vendor credits not fully applied", `
		SELECT CASE WHEN count(*) > 0 THEN count(*)::text ELSE '' END FROM ap.credits c
		WHERE c.company_id = $1 AND c.currency = $2 AND c.status = 'posted'
		  AND c.total > (SELECT COALESCE(sum(amount), 0) FROM ap.credit_allocations a WHERE a.credit_id = c.id)`},
	{"parties.parties", "customers / vendors (default currency)", `
		SELECT CASE WHEN count(*) > 0 THEN count(*)::text ELSE '' END FROM parties.parties
		WHERE company_id = $1 AND currency = $2 AND is_active`},
}

// checkRemovedCurrencies refuses a profile update that takes away an
// enabled currency something still uses (COA audit D13): an account kept in
// it, an open document, or a customer / vendor defaulting to it.
func checkRemovedCurrencies(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, before, after []string, base string) error {
	keep := map[string]bool{strings.ToUpper(base): true}
	for _, c := range after {
		keep[strings.ToUpper(strings.TrimSpace(c))] = true
	}
	for _, c := range before {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c == "" || keep[c] {
			continue
		}
		var uses []string
		for _, u := range currencyUses {
			var exists bool
			if err := tx.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL`, u.table).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				continue
			}
			var v string
			if err := tx.QueryRowContext(ctx, u.query, string(companyID), c).Scan(&v); err != nil {
				return fmt.Errorf("currency check %s: %w", u.table, err)
			}
			if v != "" {
				uses = append(uses, u.label+" "+v)
			}
		}
		if len(uses) > 0 {
			return &currencyInUseError{Code: c, Uses: uses}
		}
	}
	return nil
}

// relabelBaseCurrency moves what was kept in the old base currency to the
// new one, when the base changes before anything is posted (D14): the
// accounts (and bank accounts) and the customers / vendors defaulting to it.
// Nothing posted yet means no amount changes meaning.
func relabelBaseCurrency(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, from, to string) error {
	if from == "" || strings.EqualFold(from, to) {
		return nil
	}
	for _, t := range []string{"gl.accounts", "bank.accounts", "parties.parties"} {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL`, t).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE `+t+` SET currency = $3 WHERE company_id = $1 AND currency = $2`,
			string(companyID), from, to); err != nil {
			return fmt.Errorf("relabel %s: %w", t, err)
		}
	}
	return nil
}
