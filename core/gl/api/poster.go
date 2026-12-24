// Package glapi is the gl engine's public contract. Functional modules may
// import this package (and this package alone) to post journal entries,
// reverse them and read accounts/periods. They must never import gl/service or
// gl/store (ADR 5, depguard rule 1).
package glapi

import (
	"context"
	"errors"

	"citus/core/platform"
)

// ErrEntryNotFound is returned when a journal entry does not exist or is not
// posted (used by reversal).
var ErrEntryNotFound = errors.New("gl: journal entry not found")

// ErrAccountNotFound is returned when an account code does not exist.
var ErrAccountNotFound = errors.New("gl: account not found")

// EntryType is one of five journal entry types (ADR 2.1).
type EntryType string

const (
	EntryNormal    EntryType = "normal"
	EntryAdjusting EntryType = "adjusting"
	EntryClosing   EntryType = "closing"
	EntryReversal  EntryType = "reversal"
	EntryOpening   EntryType = "opening"
)

// Line is one journal entry line. It carries both the original-currency amount
// and the base-currency amount; the rate is fixed at posting time (ADR 2.3,
// 2.10).
type Line struct {
	AccountCode string // must be a postable leaf account
	Debit       platform.Money
	Credit      platform.Money
	BaseDebit   platform.Money // converted amount; equals Debit when currency is base
	BaseCredit  platform.Money
	Currency    string         // ISO 4217, e.g. "CAD"
	Rate        platform.Money // base per 1 foreign unit, in 10 decimals
	ContactID   string         // optional AR/AP contact reference
	TaxCodeID   string         // optional tax code reference
	Memo        string         // optional line description
}

// SourceRef identifies the business document that produced this entry, for
// traceability and control-account validation (ADR 4.3).
type SourceRef struct {
	Module string // e.g. "ar"
	ID     string // e.g. invoice id
}

// PostRequest is what a functional module submits to the gl engine. The
// company id is NOT here: it is provided by tx.CompanyID() (ADR 4.3).
type PostRequest struct {
	IdempotencyKey string // unique per company, e.g. "ar:invoice:<id>:post"
	Source         SourceRef
	EntryDate      platform.Date
	EntryType      EntryType
	Memo           string
	Lines          []Line
	// CorrectsID is the reversed entry this one replaces (CorrectManual).
	CorrectsID string
}

// PostedEntry is the result of a successful post.
type PostedEntry struct {
	EntryID    string
	EntryNo    string
	FiscalYear int // the year EntryNo belongs to
}

// ReverseRequest asks the engine to reverse a posted entry (ADR 2.1). The
// reverse entry is posted into the open period containing ReverseDate, never
// the original entry's period.
type ReverseRequest struct {
	IdempotencyKey string
	EntryID        string
	ReverseDate    platform.Date
	Reason         string
	// Source is the module reversing its own entry. It must be the module
	// that posted the original, and the reversal is posted as that module, so
	// it may touch the module's control accounts (e.g. bank undoing a bank
	// charge). Left empty, the reversal is a plain gl entry, which control
	// accounts refuse: nothing can undo a sub-ledger's posting behind its back.
	Source SourceRef
}

// Poster is the sole path by which business data reaches the general ledger
// (ADR D10: even imports go through this). It is implemented by the gl engine;
// functional modules call it inside their own InTx body.
type Poster interface {
	Post(ctx context.Context, tx platform.Tx, req PostRequest) (PostedEntry, error)
	Reverse(ctx context.Context, tx platform.Tx, req ReverseRequest) (PostedEntry, error)
}

// Account is a chart-of-accounts node as exposed to modules.
type Account struct {
	ID         string // UUID in gl.accounts
	Code       string
	Name       string
	Type       AccountType
	IsPostable bool
	// ControlModule, if non-empty, marks an account owned by a module (e.g.
	// "ar" for Accounts Receivable): the chart keeps its type, currency and
	// active flag. Whether other sources may post to it is RestrictsPosting.
	ControlModule string
	// Currency is the account's currency: a foreign currency account takes
	// lines in that currency only (CheckLineCurrency).
	Currency string
}

// RestrictsPosting reports whether an account owned by module takes postings
// from that module only (ADR 2.4). AR and AP control accounts do: their
// balance must equal the open documents of the subledger. A bank account is
// owned by the bank module (it is created and maintained there) but open to
// every source, as in QuickBooks / Sage: a manual entry may record a
// shareholder loan deposited or a transfer, and reconciliation reads the
// ledger lines whatever their source. The one exception is a revaluation line
// (SourceFX). Keep in step with gl.fn_check_control_account (migration 0011).
func RestrictsPosting(module string) bool {
	return module != "" && module != "bank"
}

// SourceFX is the source module of exchange revaluations, the only one whose
// lines may have a base amount without an original amount.
const SourceFX = "fx"

// AccountType is one of five account categories (ADR 2.1).
type AccountType string

const (
	AccountAsset     AccountType = "asset"
	AccountLiability AccountType = "liability"
	AccountEquity    AccountType = "equity"
	AccountIncome    AccountType = "income"
	AccountExpense   AccountType = "expense"
)

// Accounts is the read-only chart-of-accounts accessor.
type Accounts interface {
	ByCode(ctx context.Context, tx platform.Tx, code string) (Account, error)
}

// PeriodStatus is the lifecycle of an accounting period (ADR 2.2).
type PeriodStatus string

const (
	PeriodOpen   PeriodStatus = "open"
	PeriodLocked PeriodStatus = "locked"
	PeriodClosed PeriodStatus = "closed"
)

// Period is one accounting period as exposed to modules.
type Period struct {
	ID         string
	FiscalYear int
	PeriodNo   int
	Status     PeriodStatus
}

// PeriodInfo is one period as exposed over HTTP, with its date range and
// whether it can be advanced further. Field names are lower-snake JSON tags.
type PeriodInfo struct {
	ID         string       `json:"id"`
	FiscalYear int          `json:"fiscal_year"`
	PeriodNo   int          `json:"period_no"`
	StartDate  string       `json:"start_date"`
	EndDate    string       `json:"end_date"`
	Status     PeriodStatus `json:"status"`
}

// Periods resolves which period a date belongs to and its status.
type Periods interface {
	ForDate(ctx context.Context, tx platform.Tx, date platform.Date) (Period, error)
}

// PeriodManager is the read/write period surface: list periods and advance
// their status. Only the gl engine implements it.
type PeriodManager interface {
	// ListPeriods returns every period for the company, ordered by fiscal year
	// then period number.
	ListPeriods(ctx context.Context, tx platform.Tx) ([]PeriodInfo, error)
	// SetPeriodStatus advances a period's status. The transition must be
	// forward only: open → locked → closed.
	SetPeriodStatus(ctx context.Context, tx platform.Tx, periodID string, status PeriodStatus) error
}

// YearEndCloser zeroes a fiscal year's income/expense into retained earnings
// and closes its periods. Implemented by the gl engine.
type YearEndCloser interface {
	// YearEndClose posts the closing entry for the year and closes every
	// period of it. Returns the posted entry (empty if nothing to close).
	YearEndClose(ctx context.Context, tx platform.Tx, fiscalYear int) (PostedEntry, error)
}

// MonthlyCloser runs the month-end close for a single period: it zeroes that
// period's income/expense into retained earnings (a P&L close for the month)
// and locks the period so only adjusting entries are allowed afterwards.
type MonthlyCloser interface {
	// MonthlyClose posts a monthly closing entry for the given period and
	// locks it. The period must be open. Returns the posted entry (empty if
	// the month has nothing to close, e.g. a zero P&L).
	MonthlyClose(ctx context.Context, tx platform.Tx, periodID string) (PostedEntry, error)
}

// YearEndLine is one closing line: an income/expense account and the amount to
// zero it out (its net balance, signed).
type YearEndLine struct {
	AccountCode string         `json:"account_code"`
	AccountName string         `json:"account_name"`
	Type        AccountType    `json:"type"`
	Net         platform.Money `json:"net"`
}

// YearEndData is what the year-end close reads: the income/expense rows to
// zero, and the equity accounts that absorb the difference.
type YearEndData struct {
	FiscalYear int           `json:"fiscal_year"`
	Lines      []YearEndLine `json:"lines"`
	// CurrentYearCode is the equity account the month-end close zeroes each
	// period's P&L into (code 3100, or the first equity account found).
	CurrentYearCode string `json:"current_year_code"`
	CurrentYearName string `json:"current_year_name"`
	// RetainedCode is the equity account the year-end close zeroes the year's
	// P&L into (code 3200, or the first equity account found).
	RetainedCode string `json:"retained_code"`
	RetainedName string `json:"retained_name"`
}
