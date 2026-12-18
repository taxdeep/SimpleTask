package glapi

import (
	"context"

	"simpletask/accounting/internal/engine/platform"
)

// BalanceRow is one row of the trial balance, balance sheet or income
// statement, in base currency. Debit and Credit are the summed sides; the
// net is Debit - Credit.
type BalanceRow struct {
	AccountCode string
	AccountName string
	AccountType AccountType
	Debit       platform.Money
	Credit      platform.Money
	// Computed is set on a row that is not a GL account but a derived figure
	// a report needs in order to balance (see the Computed* constants). Its
	// AccountCode is empty and it has no account detail.
	Computed string `json:",omitempty"`
}

// Derived report rows (BalanceRow.Computed).
const (
	// ComputedUnclosedEarnings — balance sheet: income/expense not yet closed
	// into equity, i.e. the current year's profit so far (plus any earlier
	// year that was never year-end closed). Shown under equity so the sheet
	// balances before and after closing alike.
	ComputedUnclosedEarnings = "unclosed_earnings"
	// ComputedPriorUnclosedEarnings — trial balance: income/expense of EARLIER
	// fiscal years that were never year-end closed. The trial balance shows
	// only the selected year's P&L, so earlier P&L is carried as one equity
	// line to keep debits equal to credits.
	ComputedPriorUnclosedEarnings = "prior_unclosed_earnings"
)

// AccountPeriodRow is one period of an account's detail.
type AccountPeriodRow struct {
	FiscalYear int
	PeriodNo   int
	StartDate  string
	EndDate    string
	// Activity in the period, excluding closing entries.
	Debit  platform.Money
	Credit platform.Money
	// Closing entries (month-end / year-end) in the period, shown apart so the
	// account's real activity isn't hidden by the close that zeroes it.
	ClosingDebit  platform.Money
	ClosingCredit platform.Money
	// Running balance (debit - credit) at the end of the period, everything
	// included.
	Balance platform.Money
}

// AccountDetail is an account with its per-period activity.
type AccountDetail struct {
	AccountCode string
	AccountName string
	AccountType AccountType
	Periods     []AccountPeriodRow
}

// ReportQuery is the read-only surface for the gl engine's report data.
// Only the gl engine implements it; a functional module depends on this
// interface, never on gl tables directly (ADR D4).
//
// Reports are computed from posted journal lines, by fiscal year (the
// period's fiscal year, so non-calendar years work), in base currency.
// "Closing" entries (month-end and year-end close) only move P&L into
// equity; reports treat them as described on each method so that closing a
// period never changes what profit was earned.
type ReportQuery interface {
	// TrialBalance is the pre-closing trial balance of a fiscal year: every
	// account; balance-sheet accounts cumulative through the year end,
	// income/expense accounts with the year's activity; the year's own
	// closing entries excluded. Earlier years' unclosed P&L is one
	// ComputedPriorUnclosedEarnings row. Total debits equal total credits.
	TrialBalance(ctx context.Context, tx platform.Tx, fiscalYear int) ([]BalanceRow, error)
	// BalanceSheet returns asset, liability and equity accounts cumulative
	// through the fiscal year end (closing entries included), plus a
	// ComputedUnclosedEarnings row for P&L not yet closed into equity.
	// Assets = liabilities + equity.
	BalanceSheet(ctx context.Context, tx platform.Tx, fiscalYear int) ([]BalanceRow, error)
	// IncomeStatement returns income and expense accounts with the fiscal
	// year's activity, closing entries excluded (a month-end close does not
	// zero the profit and loss).
	IncomeStatement(ctx context.Context, tx platform.Tx, fiscalYear int) ([]BalanceRow, error)
	// AccountPeriods returns an account's per-period activity and running
	// balance. ErrAccountNotFound if the code does not exist.
	AccountPeriods(ctx context.Context, tx platform.Tx, accountCode string) (AccountDetail, error)
	// CurrentFiscalYear is the fiscal year of the period containing today.
	CurrentFiscalYear(ctx context.Context, tx platform.Tx) (int, error)
}
