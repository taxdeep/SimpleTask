package bizdoc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// ConflictError is a 409 with a code that is not prefixed with the module
// (BL-01 §2.5: doc.has_allocations, doc.already_void, period.not_open).
type ConflictError struct {
	Code string
	Msg  string
}

func (e *ConflictError) Error() string { return e.Msg }

// VoidSpec describes a voidable document table.
type VoidSpec struct {
	Module    string // ar | ap: the gl source module
	Table     string // ar.invoices
	NumberCol string // invoice_no
	DateCol   string // issue_date
	// AllocTables are "schema.table.column" references to the document from
	// allocation tables; any row there blocks the void.
	AllocTables []string
}

// Void voids a posted document (BL-01 §2.5): no allocations may reference
// it and the period of its date must be open. The gl entry is reversed on
// the document's own date and the document keeps its number with status
// void. The reason is required.
func Void(ctx context.Context, tx platform.Tx, poster glapi.Poster, s VoidSpec, id, reason string) error {
	if !isUUID(id) {
		return ErrDocNotFound
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return &InputError{Code: "void_reason_required", Msg: "a reason is required to void a document"}
	}
	var number, status, date, entry string
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT %s, status, %s::text, COALESCE(gl_entry_id::text, '')
		FROM %s WHERE id = $1::uuid AND company_id = $2::uuid FOR UPDATE`, s.NumberCol, s.DateCol, s.Table),
		id, string(tx.CompanyID())).Scan(&number, &status, &date, &entry)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrDocNotFound
	}
	if err != nil {
		return fmt.Errorf("bizdoc: lock document: %w", err)
	}
	if status == "void" {
		return &ConflictError{Code: "doc.already_void", Msg: number + " is already void"}
	}
	for _, ref := range s.AllocTables {
		i := strings.LastIndex(ref, ".")
		table, col := ref[:i], ref[i+1:]
		var n int
		if err := tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM %s WHERE %s = $1::uuid`, table, col),
			id).Scan(&n); err != nil {
			return fmt.Errorf("bizdoc: count allocations: %w", err)
		}
		if n > 0 {
			return &ConflictError{Code: "doc.has_allocations",
				Msg: number + " has allocations; remove them first or issue a credit note"}
		}
	}
	var periodStatus sql.NullString
	if err := tx.QueryRowContext(ctx, `
		SELECT (SELECT status::text FROM gl.periods
		        WHERE company_id = $1::uuid AND $2::date BETWEEN start_date AND end_date
		        ORDER BY start_date LIMIT 1)`, string(tx.CompanyID()), date).Scan(&periodStatus); err != nil {
		return fmt.Errorf("bizdoc: read period: %w", err)
	}
	if periodStatus.String != string(glapi.PeriodOpen) {
		return &ConflictError{Code: "period.not_open", Msg: "the period of " + date + " is not open"}
	}
	if entry == "" {
		return fmt.Errorf("bizdoc: %s has no gl entry to reverse", number)
	}
	rev, err := poster.Reverse(ctx, tx, glapi.ReverseRequest{
		IdempotencyKey: s.Module + ":void:" + id,
		EntryID:        entry,
		ReverseDate:    platform.Date(date),
		Reason:         reason,
		Source:         glapi.SourceRef{Module: s.Module, ID: "void " + number},
	})
	if err != nil {
		return fmt.Errorf("bizdoc: reverse gl entry: %w", err)
	}
	_, err = tx.ExecContext(ctx, fmt.Sprintf(`
		UPDATE %s SET status = 'void', void_reason = $2, voided_at = now(),
		       voided_by = NULLIF($3,'')::uuid, void_entry_id = $4::uuid, version = version + 1
		WHERE id = $1::uuid`, s.Table), id, reason, string(tx.UserID()), rev.EntryID)
	if err != nil {
		return fmt.Errorf("bizdoc: mark void: %w", err)
	}
	return nil
}

// GLLine is one line of a document's gl entry.
type GLLine struct {
	AccountCode string `json:"account_code"`
	AccountName string `json:"account_name"`
	Debit       string `json:"debit"`
	Credit      string `json:"credit"`
	BaseDebit   string `json:"base_debit"`
	BaseCredit  string `json:"base_credit"`
	Currency    string `json:"currency"`
	Rate        string `json:"rate"`
	TaxCode     string `json:"tax_code"`
}

// GLEntry is a document's gl entry: the original, or its void reversal.
type GLEntry struct {
	Kind       string   `json:"kind"` // original | reversal
	EntryID    string   `json:"entry_id"`
	EntryNo    int      `json:"entry_no"`
	FiscalYear int      `json:"fiscal_year"`
	Date       string   `json:"date"`
	Memo       string   `json:"memo"`
	Lines      []GLLine `json:"lines"`
}

// GLEntries returns the gl entries of a document (BL-01 §2.10): its posting
// and, once voided, the reversal.
func GLEntries(ctx context.Context, tx platform.Tx, table, id string) (map[string]any, error) {
	if !isUUID(id) {
		return nil, ErrDocNotFound
	}
	var orig, rev string
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COALESCE(gl_entry_id::text, ''), COALESCE(void_entry_id::text, '')
		FROM %s WHERE id = $1::uuid AND company_id = $2::uuid`, table), id, string(tx.CompanyID())).Scan(&orig, &rev)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDocNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("bizdoc: read document: %w", err)
	}
	entries := make([]GLEntry, 0, 2)
	for _, e := range []struct{ kind, id string }{{"original", orig}, {"reversal", rev}} {
		if e.id == "" {
			continue
		}
		ent := GLEntry{Kind: e.kind, EntryID: e.id, Lines: make([]GLLine, 0)}
		if err := tx.QueryRowContext(ctx, `
			SELECT entry_no, fiscal_year, entry_date::text, memo FROM gl.journal_entries
			WHERE id = $1::uuid AND company_id = $2::uuid`, e.id, string(tx.CompanyID())).
			Scan(&ent.EntryNo, &ent.FiscalYear, &ent.Date, &ent.Memo); err != nil {
			return nil, fmt.Errorf("bizdoc: read gl entry: %w", err)
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT a.code, a.name, l.debit::text, l.credit::text, l.base_debit::text, l.base_credit::text,
			       l.currency, l.fx_rate::text, l.tax_code
			FROM gl.journal_lines l JOIN gl.accounts a ON a.id = l.account_id
			WHERE l.entry_id = $1::uuid AND l.company_id = $2::uuid
			ORDER BY (l.debit > 0) DESC, a.code, l.created_at`, e.id, string(tx.CompanyID()))
		if err != nil {
			return nil, fmt.Errorf("bizdoc: read gl lines: %w", err)
		}
		for rows.Next() {
			var l GLLine
			if err := rows.Scan(&l.AccountCode, &l.AccountName, &l.Debit, &l.Credit, &l.BaseDebit,
				&l.BaseCredit, &l.Currency, &l.Rate, &l.TaxCode); err != nil {
				rows.Close()
				return nil, err
			}
			ent.Lines = append(ent.Lines, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		entries = append(entries, ent)
	}
	return map[string]any{"entries": entries}, nil
}
