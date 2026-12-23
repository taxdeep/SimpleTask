// Journal read surface: the posted entries of a company, for the journal list
// and the entry detail (with its lines).
package glapi

import (
	"context"

	"citus/core/platform"
)

// JournalFilter narrows the journal list. Zero values mean "any".
type JournalFilter struct {
	FiscalYear int
	From, To   string // entry date range, YYYY-MM-DD, inclusive
	Account    string // entries with a line on this account code
	Query      string // memo / line memo / source id contains, or the entry number
	Type       EntryType
	// Source is a posting module (ar, ap, bank, payroll, fx…), "manual" for
	// entries typed in by hand (and their reversals) or "close" for the
	// month-end and year-end closing entries.
	Source string
	Limit  int
	Offset int
}

// JournalEntry is one posted entry as listed. Total is the sum of the base
// debits. Reversible says whether a user may reverse it by hand now.
type JournalEntry struct {
	ID         string    `json:"id"`
	EntryNo    int       `json:"entry_no"`
	FiscalYear int       `json:"fiscal_year"`
	EntryDate  string    `json:"entry_date"`
	EntryType  EntryType `json:"entry_type"`
	Memo       string    `json:"memo"`
	// LineMemo is the first line memo, shown when the entry has none of its own.
	LineMemo       string         `json:"line_memo"`
	SourceModule   string         `json:"source_module"`
	SourceID       string         `json:"source_id"`
	Total          platform.Money `json:"total"`
	ReversesID     string         `json:"reverses_id"`
	ReversesNo     int            `json:"reverses_no"`
	ReversesYear   int            `json:"reverses_year"`
	ReversedByID   string         `json:"reversed_by_id"`
	ReversedByNo   int            `json:"reversed_by_no"`
	ReversedByYear int            `json:"reversed_by_year"`
	// CorrectsID is the reversed entry this one replaces; CorrectedByID the
	// entry that replaced this one.
	CorrectsID      string `json:"corrects_id"`
	CorrectsNo      int    `json:"corrects_no"`
	CorrectsYear    int    `json:"corrects_year"`
	CorrectedByID   string `json:"corrected_by_id"`
	CorrectedByNo   int    `json:"corrected_by_no"`
	CorrectedByYear int    `json:"corrected_by_year"`
	Reversible      bool   `json:"reversible"`
}

// JournalLine is one line of an entry, with its account.
type JournalLine struct {
	AccountCode string         `json:"account_code"`
	AccountName string         `json:"account_name"`
	Debit       platform.Money `json:"debit"`
	Credit      platform.Money `json:"credit"`
	Currency    string         `json:"currency"`
	Rate        platform.Money `json:"rate"`
	BaseDebit   platform.Money `json:"base_debit"`
	BaseCredit  platform.Money `json:"base_credit"`
	TaxCode     string         `json:"tax_code"`
	ContactID   string         `json:"contact_id"`
	Memo        string         `json:"memo"`
}

// NextEntry is the number the next entry dated in a fiscal year would get. It
// is a preview: another posting may take it first.
type NextEntry struct {
	FiscalYear int `json:"fiscal_year"`
	EntryNo    int `json:"entry_no"`
}

// JournalEntryDetail is an entry with its lines.
type JournalEntryDetail struct {
	JournalEntry
	Lines []JournalLine `json:"lines"`
}

// JournalPage is one page of the journal list; Total counts every match.
type JournalPage struct {
	Items []JournalEntry `json:"items"`
	Total int            `json:"total"`
}

// Journal reads posted entries. Only the gl store implements it.
type Journal interface {
	ListEntries(ctx context.Context, tx platform.Tx, f JournalFilter) (JournalPage, error)
	// EntryDetail returns ErrEntryNotFound for an unknown or unposted entry.
	EntryDetail(ctx context.Context, tx platform.Tx, entryID string) (JournalEntryDetail, error)
	// NextEntryPreview returns a zero value when no period contains the date.
	NextEntryPreview(ctx context.Context, tx platform.Tx, date platform.Date) (NextEntry, error)
}
