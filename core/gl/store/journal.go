// Journal read store: the list of posted entries and one entry's detail.
package gl_store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

var _ glapi.Journal = (*Store)(nil)

// entryColumns selects one listed entry; e is the entry, o the entry it
// reverses, r the entry reversing it (at most one: ux_gl_entries_reverses).
const entryColumns = `
	e.id::text, e.entry_no, e.fiscal_year, e.entry_date::text, e.entry_type::text,
	e.memo, e.source_module, e.source_id,
	COALESCE((SELECT SUM(l.base_debit) FROM gl.journal_lines l
	          WHERE l.company_id = e.company_id AND l.entry_id = e.id), 0)::text,
	COALESCE(o.id::text, ''), COALESCE(o.entry_no, 0),
	COALESCE(r.id::text, ''), COALESCE(r.entry_no, 0)`

const entryJoins = `
	FROM gl.journal_entries e
	LEFT JOIN gl.journal_entries o ON o.id = e.reverses_id
	LEFT JOIN gl.journal_entries r ON r.company_id = e.company_id AND r.reverses_id = e.id`

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// isUUID reports whether s is a UUID, so a malformed id from a URL is "not
// found" rather than a cast error.
func isUUID(s string) bool { return uuidRe.MatchString(s) }

type scanner interface{ Scan(dest ...any) error }

func scanEntry(row scanner, extra ...any) (glapi.JournalEntry, error) {
	var e glapi.JournalEntry
	var typ, total string
	dest := append([]any{&e.ID, &e.EntryNo, &e.FiscalYear, &e.EntryDate, &typ,
		&e.Memo, &e.SourceModule, &e.SourceID, &total,
		&e.ReversesID, &e.ReversesNo, &e.ReversedByID, &e.ReversedByNo}, extra...)
	if err := row.Scan(dest...); err != nil {
		return e, err
	}
	e.EntryType = glapi.EntryType(typ)
	e.Total = mustMoney(total)
	e.Reversible = e.ReversedByID == "" &&
		gl_domain.ManuallyReversible(e.SourceModule, gl_domain.EntryType(e.EntryType)) == nil
	return e, nil
}

// ListEntries returns posted entries, newest first.
func (s *Store) ListEntries(ctx context.Context, tx platform.Tx, f glapi.JournalFilter) (glapi.JournalPage, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	q := strings.TrimSpace(f.Query)
	rows, err := tx.QueryContext(ctx, `
		SELECT`+entryColumns+`, count(*) OVER ()`+entryJoins+`
		WHERE e.company_id = $1 AND e.status = 'posted'
		  AND ($2::int = 0 OR e.fiscal_year = $2::int)
		  AND (NULLIF($3::text, '') IS NULL OR e.entry_date >= NULLIF($3::text, '')::date)
		  AND (NULLIF($4::text, '') IS NULL OR e.entry_date <= NULLIF($4::text, '')::date)
		  AND ($5::text = '' OR EXISTS (
		        SELECT 1 FROM gl.journal_lines l JOIN gl.accounts a ON a.id = l.account_id
		        WHERE l.company_id = e.company_id AND l.entry_id = e.id AND a.code = $5::text))
		  AND ($6::text = '' OR e.entry_no::text = $6::text
		       OR e.memo ILIKE '%' || $6::text || '%' OR e.source_id ILIKE '%' || $6::text || '%')
		ORDER BY e.entry_date DESC, e.fiscal_year DESC, e.entry_no DESC
		LIMIT $7 OFFSET $8`,
		string(tx.CompanyID()), f.FiscalYear, f.From, f.To, strings.TrimSpace(f.Account), q, f.Limit, f.Offset)
	if err != nil {
		return glapi.JournalPage{}, fmt.Errorf("gl: list entries: %w", err)
	}
	defer rows.Close()
	page := glapi.JournalPage{Items: []glapi.JournalEntry{}}
	for rows.Next() {
		e, err := scanEntry(rows, &page.Total)
		if err != nil {
			return glapi.JournalPage{}, err
		}
		page.Items = append(page.Items, e)
	}
	return page, rows.Err()
}

// EntryDetail returns one posted entry with its lines, debits first.
func (s *Store) EntryDetail(ctx context.Context, tx platform.Tx, entryID string) (glapi.JournalEntryDetail, error) {
	var d glapi.JournalEntryDetail
	if !isUUID(entryID) {
		return d, glapi.ErrEntryNotFound
	}
	e, err := scanEntry(tx.QueryRowContext(ctx, `
		SELECT`+entryColumns+entryJoins+`
		WHERE e.company_id = $1 AND e.id = $2 AND e.status = 'posted'`,
		string(tx.CompanyID()), entryID))
	if errors.Is(err, sql.ErrNoRows) {
		return d, glapi.ErrEntryNotFound
	}
	if err != nil {
		return d, fmt.Errorf("gl: load entry: %w", err)
	}
	d.JournalEntry = e
	rows, err := tx.QueryContext(ctx, `
		SELECT a.code, a.name, l.debit::text, l.credit::text, l.currency, l.fx_rate::text,
		       l.base_debit::text, l.base_credit::text, l.tax_code
		FROM gl.journal_lines l
		JOIN gl.accounts a ON a.id = l.account_id
		WHERE l.company_id = $1 AND l.entry_id = $2
		ORDER BY (l.base_debit > 0) DESC, a.code`, string(tx.CompanyID()), entryID)
	if err != nil {
		return d, fmt.Errorf("gl: load lines: %w", err)
	}
	defer rows.Close()
	d.Lines = []glapi.JournalLine{}
	for rows.Next() {
		var l glapi.JournalLine
		var debit, credit, rate, bd, bc string
		if err := rows.Scan(&l.AccountCode, &l.AccountName, &debit, &credit, &l.Currency, &rate, &bd, &bc, &l.TaxCode); err != nil {
			return d, err
		}
		l.Debit, l.Credit, l.Rate = mustMoney(debit), mustMoney(credit), mustMoney(rate)
		l.BaseDebit, l.BaseCredit = mustMoney(bd), mustMoney(bc)
		d.Lines = append(d.Lines, l)
	}
	return d, rows.Err()
}
