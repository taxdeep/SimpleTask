// Journal read store: the list of posted entries and one entry's detail.
package gl_store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

var _ glapi.Journal = (*Store)(nil)

// entryColumns selects one listed entry; e is the entry, o the entry it
// reverses, r the entry reversing it (at most one: ux_gl_entries_reverses),
// c the entry it corrects, k the entry correcting it (ux_gl_entries_corrects).
const entryColumns = `
	e.id::text, e.entry_no, e.fiscal_year, e.entry_date::text, e.entry_type::text,
	e.memo, COALESCE((SELECT l.memo FROM gl.journal_lines l
	          WHERE l.company_id = e.company_id AND l.entry_id = e.id AND l.memo <> ''
	          ORDER BY l.line_no LIMIT 1), ''), e.source_module, e.source_id,
	COALESCE((SELECT SUM(l.base_debit) FROM gl.journal_lines l
	          WHERE l.company_id = e.company_id AND l.entry_id = e.id), 0)::text,
	COALESCE(o.id::text, ''), COALESCE(o.entry_no, 0), COALESCE(o.fiscal_year, 0),
	COALESCE(r.id::text, ''), COALESCE(r.entry_no, 0), COALESCE(r.fiscal_year, 0),
	COALESCE(c.id::text, ''), COALESCE(c.entry_no, 0), COALESCE(c.fiscal_year, 0),
	COALESCE(k.id::text, ''), COALESCE(k.entry_no, 0), COALESCE(k.fiscal_year, 0)`

const entryJoins = `
	FROM gl.journal_entries e
	LEFT JOIN gl.journal_entries o ON o.id = e.reverses_id
	LEFT JOIN gl.journal_entries r ON r.company_id = e.company_id AND r.reverses_id = e.id
	LEFT JOIN gl.journal_entries c ON c.id = e.corrects_id
	LEFT JOIN gl.journal_entries k ON k.company_id = e.company_id AND k.corrects_id = e.id`

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// isUUID reports whether s is a UUID, so a malformed id from a URL is "not
// found" rather than a cast error.
func isUUID(s string) bool { return uuidRe.MatchString(s) }

type scanner interface{ Scan(dest ...any) error }

func scanEntry(row scanner, extra ...any) (glapi.JournalEntry, error) {
	var e glapi.JournalEntry
	var typ, total string
	dest := append([]any{&e.ID, &e.EntryNo, &e.FiscalYear, &e.EntryDate, &typ,
		&e.Memo, &e.LineMemo, &e.SourceModule, &e.SourceID, &total,
		&e.ReversesID, &e.ReversesNo, &e.ReversesYear, &e.ReversedByID, &e.ReversedByNo, &e.ReversedByYear,
		&e.CorrectsID, &e.CorrectsNo, &e.CorrectsYear, &e.CorrectedByID, &e.CorrectedByNo, &e.CorrectedByYear}, extra...)
	if err := row.Scan(dest...); err != nil {
		return e, err
	}
	e.EntryType = glapi.EntryType(typ)
	e.Total = mustMoney(total)
	e.Reversible = e.ReversedByID == "" &&
		gl_domain.ManuallyReversible(e.SourceModule, gl_domain.EntryType(e.EntryType)) == nil
	return e, nil
}

var entryNumberRe = regexp.MustCompile(`^(?i:JE-)?(?:([0-9]{4})-)?([0-9]{1,9})$`)

// entryNumber reads an entry number as people write it: "JE-2026-00012",
// "2026-12" or just "12" (year 0 = any). no is -1 when q is not one.
func entryNumber(q string) (year, no int) {
	m := entryNumberRe.FindStringSubmatch(q)
	if m == nil {
		return 0, -1
	}
	year, _ = strconv.Atoi(m[1])
	no, _ = strconv.Atoi(m[2])
	return year, no
}

// ListEntries returns posted entries, newest first. A query that is an amount
// also finds the entries with that total or with a line of it.
func (s *Store) ListEntries(ctx context.Context, tx platform.Tx, f glapi.JournalFilter) (glapi.JournalPage, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	q := strings.TrimSpace(f.Query)
	year, no := entryNumber(q)
	rows, err := tx.QueryContext(ctx, `
		SELECT`+entryColumns+`, count(*) OVER ()`+entryJoins+`
		WHERE e.company_id = $1 AND e.status = 'posted'
		  AND ($2::int = 0 OR e.fiscal_year = $2::int)
		  AND (NULLIF($3::text, '') IS NULL OR e.entry_date >= NULLIF($3::text, '')::date)
		  AND (NULLIF($4::text, '') IS NULL OR e.entry_date <= NULLIF($4::text, '')::date)
		  AND ($5::text = '' OR EXISTS (
		        SELECT 1 FROM gl.journal_lines l JOIN gl.accounts a ON a.id = l.account_id
		        WHERE l.company_id = e.company_id AND l.entry_id = e.id AND a.code = $5::text))
		  AND ($6::text = '' OR (e.entry_no = $11::bigint AND $12::int IN (0, e.fiscal_year))
		       OR e.memo ILIKE '%' || $6::text || '%' OR e.source_id ILIKE '%' || $6::text || '%'
		       OR EXISTS (SELECT 1 FROM gl.journal_lines l WHERE l.company_id = e.company_id
		                  AND l.entry_id = e.id AND l.memo ILIKE '%' || $6::text || '%')
		       OR ($13::text <> '' AND (EXISTS (
		             SELECT 1 FROM gl.journal_lines l WHERE l.company_id = e.company_id AND l.entry_id = e.id
		             AND NULLIF($13::text, '')::numeric IN (l.debit, l.credit, l.base_debit, l.base_credit)
		             AND NULLIF($13::text, '')::numeric <> 0)
		           OR (SELECT SUM(l.base_debit) FROM gl.journal_lines l
		               WHERE l.company_id = e.company_id AND l.entry_id = e.id) = NULLIF($13::text, '')::numeric)))
		  AND ($9::text = '' OR e.entry_type::text = $9::text)
		  AND ($10::text = ''
		       OR ($10::text = 'manual' AND e.source_module IN ('', 'gl') AND e.entry_type <> 'closing')
		       OR ($10::text = 'close' AND e.entry_type = 'closing')
		       OR e.source_module = $10::text)
		ORDER BY e.entry_date DESC, e.fiscal_year DESC, e.entry_no DESC
		LIMIT $7 OFFSET $8`,
		string(tx.CompanyID()), f.FiscalYear, f.From, f.To, strings.TrimSpace(f.Account), q, f.Limit, f.Offset,
		string(f.Type), f.Source, no, year, platform.SearchAmount(q))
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

// EntryDetail returns one posted entry with its lines, in the order they were
// entered (entries older than line numbers: debits first).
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
		       l.base_debit::text, l.base_credit::text, l.tax_code,
		       COALESCE(l.contact_id::text, ''), l.memo
		FROM gl.journal_lines l
		JOIN gl.accounts a ON a.id = l.account_id
		WHERE l.company_id = $1 AND l.entry_id = $2
		ORDER BY l.line_no, (l.base_debit > 0) DESC, a.code`, string(tx.CompanyID()), entryID)
	if err != nil {
		return d, fmt.Errorf("gl: load lines: %w", err)
	}
	defer rows.Close()
	d.Lines = []glapi.JournalLine{}
	for rows.Next() {
		var l glapi.JournalLine
		var debit, credit, rate, bd, bc string
		if err := rows.Scan(&l.AccountCode, &l.AccountName, &debit, &credit, &l.Currency, &rate, &bd, &bc,
			&l.TaxCode, &l.ContactID, &l.Memo); err != nil {
			return d, err
		}
		l.Debit, l.Credit, l.Rate = mustMoney(debit), mustMoney(credit), mustMoney(rate)
		l.BaseDebit, l.BaseCredit = mustMoney(bd), mustMoney(bc)
		d.Lines = append(d.Lines, l)
	}
	return d, rows.Err()
}

// NextEntryPreview returns the number the next entry on this date would get,
// without reserving it.
func (s *Store) NextEntryPreview(ctx context.Context, tx platform.Tx, date platform.Date) (glapi.NextEntry, error) {
	var n glapi.NextEntry
	err := tx.QueryRowContext(ctx, `
		SELECT p.fiscal_year, COALESCE(c.last_entry_no, 0) + 1
		FROM gl.periods p
		LEFT JOIN gl.entry_counters c ON c.company_id = p.company_id AND c.fiscal_year = p.fiscal_year
		WHERE p.company_id = $1 AND p.start_date <= $2::date AND p.end_date >= $2::date
		LIMIT 1`, string(tx.CompanyID()), string(date)).Scan(&n.FiscalYear, &n.EntryNo)
	if errors.Is(err, sql.ErrNoRows) {
		return glapi.NextEntry{}, nil
	}
	return n, err
}
