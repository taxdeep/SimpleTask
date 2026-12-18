// Package gl_domain holds the general-ledger domain rules as pure functions.
// It imports no database driver, no HTTP and no time source: date and rate are
// passed in as values (ADR 4.7 "函数式核心"). This is what the property tests
// target.
package gl_domain

import (
	"errors"
	"fmt"

	"simpletask/accounting/internal/engine/platform"
)

// ValidateBalanced checks that a set of lines balances in base currency and has
// at least two lines. It returns a descriptive error, which the Poster surfaces
// to the caller. The database re-checks this at posting time (trigger
// trg_gl_entries_balance) as a second line of defence.
func ValidateBalanced(lines []Line) error {
	if len(lines) < 2 {
		return errors.New("gl: entry must have at least two lines")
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
		return fmt.Errorf("gl: unbalanced entry (debit=%s credit=%s)", debit.String(), credit.String())
	}
	return nil
}

// ValidateLineSides checks that each line has exactly one non-zero side, in both
// original and base currency. This mirrors the database CHECK constraints so the
// application can return a friendly error before hitting the DB.
func ValidateLineSides(lines []Line) error {
	for i, l := range lines {
		if (l.Debit.IsZero() && l.Credit.IsZero()) || (!l.Debit.IsZero() && !l.Credit.IsZero()) {
			return fmt.Errorf("gl: line %d must have exactly one non-zero side", i)
		}
		if (l.BaseDebit.IsZero() && l.BaseCredit.IsZero()) || (!l.BaseDebit.IsZero() && !l.BaseCredit.IsZero()) {
			return fmt.Errorf("gl: line %d base amounts must have exactly one non-zero side", i)
		}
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