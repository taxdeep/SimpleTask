// Package gl_domain holds the general-ledger domain rules as pure functions.
// It imports no database driver, no HTTP and no time source: date and rate are
// passed in as values (ADR 4.7 "函数式核心"). This is what the property tests
// target.
package gl_domain

import (
	"fmt"
	"strings"

	"citus/core/platform"
)

// ValidateBalanced checks that a set of lines balances in base currency and has
// at least two lines. It returns a descriptive error, which the Poster surfaces
// to the caller. The database re-checks this at posting time (trigger
// trg_gl_entries_balance) as a second line of defence.
func ValidateBalanced(lines []Line) error {
	if len(lines) < 2 {
		return &InputError{Code: "gl.too_few_lines", Msg: "gl: entry must have at least two lines"}
	}
	var debit, credit platform.Money
	for _, l := range lines {
		if l.BaseDebit.Cmp(platform.ZeroMoney()) > 0 {
			debit = debit.Add(l.BaseDebit)
		}
		if l.BaseCredit.Cmp(platform.ZeroMoney()) > 0 {
			credit = credit.Add(l.BaseCredit)
		}
	}
	if !debit.Equal(credit) {
		return &InputError{Code: "gl.unbalanced",
			Msg: fmt.Sprintf("gl: unbalanced entry (debit=%s credit=%s)", debit.String(), credit.String())}
	}
	return nil
}

// ValidateLineSides checks that each line has exactly one non-zero side, in both
// original and base currency. This mirrors the database CHECK constraints so the
// application can return a friendly error before hitting the DB. With baseOnly
// (an exchange revaluation) a line may have no original amount at all.
func ValidateLineSides(lines []Line, baseOnly bool) error {
	for i, l := range lines {
		if (l.BaseOnly() && !baseOnly) || (!l.Debit.IsZero() && !l.Credit.IsZero()) {
			return &InputError{Code: "gl.line_sides", Msg: fmt.Sprintf("gl: line %d must have exactly one non-zero side", i+1)}
		}
		if (l.BaseDebit.IsZero() && l.BaseCredit.IsZero()) || (!l.BaseDebit.IsZero() && !l.BaseCredit.IsZero()) {
			return &InputError{Code: "gl.line_sides", Msg: fmt.Sprintf("gl: line %d base amounts must have exactly one non-zero side", i+1)}
		}
	}
	return nil
}

// InputError is a request the ledger refuses for a reason the user can act on
// (bad input, a closed period, a protected account); Code is the API error
// code the HTTP layer returns, Msg the English detail.
type InputError struct{ Code, Msg string }

func (e *InputError) Error() string { return e.Msg }

// Refuse builds an InputError.
func Refuse(code, format string, args ...any) *InputError {
	return &InputError{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// ManualEntryType checks the type of a manually entered journal entry. Closing
// and reversal entries are produced only by the period close and by Reverse:
// a manual "closing" entry would be left out of the income statement and the
// trial balance. An empty type means normal.
func ManualEntryType(t EntryType) (EntryType, error) {
	switch t {
	case "":
		return EntryNormal, nil
	case EntryNormal, EntryAdjusting, EntryOpening:
		return t, nil
	}
	return "", &InputError{Code: "gl.bad_entry_type",
		Msg: fmt.Sprintf("gl: entry type %q cannot be posted manually (normal, adjusting or opening)", string(t))}
}

// ManuallyReversible checks that a user may reverse an entry by hand: only
// one entered by hand (source module "gl", or "" for older rows) of a type a
// user may post. An entry a module posted is undone in that module, which
// keeps its own documents in step with the ledger; closing and reversal
// entries belong to the period close and to Reverse.
func ManuallyReversible(sourceModule string, t EntryType) error {
	if sourceModule != "" && sourceModule != "gl" {
		return Refuse("gl.reverse_module_entry",
			"gl: this entry was posted by the %s module; void or reverse it there", sourceModule)
	}
	switch t {
	case EntryNormal, EntryAdjusting, EntryOpening:
		return nil
	}
	return Refuse("gl.reverse_system_entry", "gl: a %s entry cannot be reversed by hand", string(t))
}

// PriceManualLines sets the currency, rate and base amounts of manually
// entered lines; base amounts sent by the client are ignored. A line without
// currency is in the base currency; a base-currency line always has rate 1;
// a foreign line needs a rate > 0 and its base amount is amount × rate rounded
// to cents, the same rule the modules use. Whether the result balances in
// base currency is checked afterwards by ValidateBalanced.
func PriceManualLines(lines []Line, base string) error {
	zero := platform.ZeroMoney()
	one := platform.NewMoneyFromInt(1)
	for i := range lines {
		l := &lines[i]
		l.Currency = strings.ToUpper(strings.TrimSpace(l.Currency))
		if l.Currency == "" {
			l.Currency = base
		}
		if len(l.Currency) != 3 {
			return &InputError{Code: "gl.bad_currency", Msg: fmt.Sprintf("gl: line %d: currency %q is not an ISO code", i+1, l.Currency)}
		}
		if l.Currency == base {
			l.Rate = one
		} else if l.Rate.Cmp(zero) <= 0 {
			return &InputError{Code: "gl.bad_rate", Msg: fmt.Sprintf("gl: line %d: a %s line needs an exchange rate greater than 0", i+1, l.Currency)}
		}
		l.BaseDebit = l.Debit.MulNoRound(l.Rate.Decimal()).RoundToMinorUnits(2)
		l.BaseCredit = l.Credit.MulNoRound(l.Rate.Decimal()).RoundToMinorUnits(2)
	}
	return nil
}

// Line is the domain value object for one journal line. It is the pure-function
// input; the service converts to/from the store model.
type Line struct {
	AccountCode string
	Debit       platform.Money
	Credit      platform.Money
	Currency    string
	Rate        platform.Money
	BaseDebit   platform.Money
	BaseCredit  platform.Money
	ContactID   string
	TaxCodeID   string
}

// BaseOnly reports a line without an original amount: it changes only the
// base-currency value of a foreign balance.
func (l Line) BaseOnly() bool { return l.Debit.IsZero() && l.Credit.IsZero() }

// Entry is the domain aggregate for a journal entry.
type Entry struct {
	EntryDate platform.Date
	EntryType EntryType
	Memo      string
	Lines     []Line
}

// EntryType mirrors glapi.EntryType; kept here so the domain package doesn't
// import the api package (api imports platform only, but we keep domain
// self-contained).
type EntryType string

const (
	EntryNormal    EntryType = "normal"
	EntryAdjusting EntryType = "adjusting"
	EntryClosing   EntryType = "closing"
	EntryReversal  EntryType = "reversal"
	EntryOpening   EntryType = "opening"
)

// CheckAccountCurrency enforces which currency an account may be kept in
// (the QuickBooks rule): the base currency always; a foreign currency only on
// an asset or liability account (bank, card, receivable, payable, loan), and
// only one the company has enabled. Income, expense and equity accounts are
// kept in the base currency: their totals feed the base-currency income
// statement and closes directly, and are never revalued.
func CheckAccountCurrency(accountType, currency, base string, allowed []string) error {
	if currency == base {
		return nil
	}
	if accountType != "asset" && accountType != "liability" {
		return Refuse("gl.account_currency_type",
			"gl: %s accounts are kept in the base currency %s; only asset and liability accounts may use %s",
			accountType, base, currency)
	}
	for _, a := range allowed {
		if a == currency {
			return nil
		}
	}
	return Refuse("gl.currency_not_enabled",
		"gl: %s is not enabled for this company; add it under Company › Currencies first", currency)
}
