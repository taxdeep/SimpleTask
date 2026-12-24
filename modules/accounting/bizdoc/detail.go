package bizdoc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"citus/core/platform"
)

// DocSpec describes an invoice-like document (AR invoice, AP bill) for the
// detail view. The *Key fields are the JSON names the line already uses in
// its list and post APIs (invoice_no / bill_no, contact_id / vendor_id…).
type DocSpec struct {
	Docs, Lines, LineFK, Taxes     string // ar.invoices, ar.invoice_lines, invoice_id, ar.invoice_taxes
	NumberCol, PartyCol, DateCol   string
	RefCol                         string // reference / vendor_ref
	NumberKey, PartyKey, PartyName string // JSON keys
	DateKey, RefKey                string
	Recoverable                    bool // the taxes table has a recoverable column (AP)

	// Credit notes have no due date and no amount_paid column: DueSQL and
	// PaidSQL replace d.due_date and d.amount_paid when set.
	DueSQL  string
	PaidSQL string
	// SourceDocs resolves source.number: source type -> table and number column.
	SourceDocs map[string][2]string
}

func (s DocSpec) due() string  { return or(s.DueSQL, "d.due_date") }
func (s DocSpec) paid() string { return or(s.PaidSQL, "d.amount_paid") }

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// DocLine is one line of a document detail.
type DocLine struct {
	ID          string `json:"id"`
	AccountCode string `json:"account_code"`
	AccountName string `json:"account_name"`
	Description string `json:"description"`
	Qty         string `json:"qty"`
	UnitPrice   string `json:"unit_price"`
	Amount      string `json:"amount"`
	TaxCodeID   string `json:"tax_code_id"`
	TaxAmount   string `json:"tax_amount"`
}

// TaxRow is one tax component of a document.
type TaxRow struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"` // the tax type: GST, HST, PST, QST…
	Amount      string  `json:"amount"`
	Recoverable *string `json:"recoverable,omitempty"`
}

// SourceRef links a document to the one it was converted from.
type SourceRef struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	Number string `json:"number"`
}

// DocDetail reads one document with its lines and tax breakdown. The result
// is a JSON object; allocations are added by the caller.
func DocDetail(ctx context.Context, tx platform.Tx, s DocSpec, statusSQL, id string) (map[string]any, error) {
	if !isUUID(id) {
		return nil, ErrDocNotFound
	}
	var (
		docID, number, party, partyName, currency, date, due, status string
		ref, memo, subtotal, taxTotal, total, paid, balance          string
		glEntry, createdBy, srcType, srcID, voidReason               string
		voidedAt                                                     sql.NullTime
		overdue                                                      bool
		createdAt                                                    time.Time
		version                                                      int64
	)
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT d.id::text, d.%[2]s, COALESCE(d.%[3]s::text,''), COALESCE(p.name,''), d.currency,
		       d.%[4]s::text, COALESCE((%[7]s)::text,''), %[5]s,
		       COALESCE(d.status <> 'void' AND (%[7]s) < current_date AND d.total > (%[8]s), false),
		       d.%[6]s, d.memo, d.subtotal::text, d.tax_total::text, d.total::text, (%[8]s)::text,
		       (d.total - (%[8]s))::text, COALESCE(d.gl_entry_id::text,''), d.created_at,
		       COALESCE(d.created_by::text,''), d.version, COALESCE(d.source_type,''), COALESCE(d.source_id::text,''),
		       d.void_reason, d.voided_at
		FROM %[1]s d LEFT JOIN parties.parties p ON p.id = d.%[3]s
		WHERE d.id = $1::uuid AND d.company_id = $2::uuid`,
		s.Docs, s.NumberCol, s.PartyCol, s.DateCol, statusSQL, s.RefCol, s.due(), s.paid()), id, string(tx.CompanyID())).
		Scan(&docID, &number, &party, &partyName, &currency, &date, &due, &status, &overdue,
			&ref, &memo, &subtotal, &taxTotal, &total, &paid, &balance, &glEntry, &createdAt,
			&createdBy, &version, &srcType, &srcID, &voidReason, &voidedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDocNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("bizdoc: read document: %w", err)
	}

	lines := make([]DocLine, 0)
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT l.id::text, l.account_code, COALESCE(a.name,''), l.description, l.qty::text,
		       l.unit_price::text, l.amount::text, COALESCE(l.tax_code_id,''), l.tax_amount::text
		FROM %s l
		LEFT JOIN gl.accounts a ON a.company_id = l.company_id AND a.code = l.account_code
		WHERE l.%s = $1::uuid ORDER BY l.id`, s.Lines, s.LineFK), id)
	if err != nil {
		return nil, fmt.Errorf("bizdoc: read lines: %w", err)
	}
	for rows.Next() {
		var l DocLine
		if err := rows.Scan(&l.ID, &l.AccountCode, &l.AccountName, &l.Description, &l.Qty,
			&l.UnitPrice, &l.Amount, &l.TaxCodeID, &l.TaxAmount); err != nil {
			rows.Close()
			return nil, err
		}
		lines = append(lines, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	taxes := make([]TaxRow, 0)
	recov := "NULL::text"
	if s.Recoverable {
		recov = "recoverable::text"
	}
	rows, err = tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT tax_code, tax_type, amount::text, %s FROM %s WHERE %s = $1::uuid ORDER BY tax_code`,
		recov, s.Taxes, s.LineFK), id)
	if err != nil {
		return nil, fmt.Errorf("bizdoc: read taxes: %w", err)
	}
	for rows.Next() {
		var t TaxRow
		var r sql.NullString
		if err := rows.Scan(&t.Code, &t.Name, &t.Amount, &r); err != nil {
			rows.Close()
			return nil, err
		}
		if r.Valid {
			t.Recoverable = &r.String
		}
		taxes = append(taxes, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	createdByName, err := UserName(ctx, tx, createdBy)
	if err != nil {
		return nil, err
	}
	rate, err := PostedRate(ctx, tx, glEntry, currency)
	if err != nil {
		return nil, err
	}
	var source *SourceRef
	if srcType != "" {
		source = &SourceRef{Type: srcType, ID: srcID}
		if t, ok := s.SourceDocs[srcType]; ok && srcID != "" {
			if err := tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE id = $1::uuid`, t[1], t[0]),
				srcID).Scan(&source.Number); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("bizdoc: read source: %w", err)
			}
		}
	}
	return map[string]any{
		"id": docID, s.NumberKey: number, s.PartyKey: party, s.PartyName: partyName,
		"currency": currency, "exchange_rate": rate, s.DateKey: date, "due_date": due, "status": status, "overdue": overdue,
		s.RefKey: ref, "memo": memo,
		"lines": lines, "subtotal": subtotal, "tax_total": taxTotal, "tax_breakdown": taxes,
		"total": total, "amount_paid": paid, "balance": balance,
		"source": source, "derived": []SourceRef{},
		"gl_entry_id": glEntry, "created_at": createdAt.UTC().Format(time.RFC3339),
		"created_by_name": createdByName, "version": version,
		"void_reason": voidReason, "voided_at": timeOrNil(voidedAt),
	}, nil
}

func timeOrNil(t sql.NullTime) any {
	if !t.Valid {
		return nil
	}
	return t.Time.UTC().Format(time.RFC3339)
}

// PaymentSpec describes a receipt / payment table for the detail view.
type PaymentSpec struct {
	Payments, Allocs, PartyCol string // ar.payments, ar.payment_allocations, contact_id
	PartyKey, PartyName        string // JSON keys
}

// PaymentDetail reads one receipt / payment header. Allocations are added
// by the caller.
func PaymentDetail(ctx context.Context, tx platform.Tx, s PaymentSpec, id string) (map[string]any, error) {
	if !isUUID(id) {
		return nil, ErrDocNotFound
	}
	var (
		payID, number, party, partyName, currency, date, status, amount, allocated, unallocated string
		account, accountName, ref, method, memo, glEntry, createdBy, voidReason                 string
		voidedAt                                                                                sql.NullTime
		createdAt                                                                               time.Time
		version                                                                                 int64
	)
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT d.id::text, d.payment_no, COALESCE(d.%[3]s::text,''), COALESCE(p.name,''), d.currency,
		       d.payment_date::text, d.status, d.amount::text, al.amt::text, (d.amount - al.amt)::text,
		       d.account_code, COALESCE(a.name,''), d.reference, d.method, d.memo,
		       COALESCE(d.gl_entry_id::text,''), d.created_at, COALESCE(d.created_by::text,''), d.version,
		       d.void_reason, d.voided_at
		FROM %[1]s d
		LEFT JOIN parties.parties p ON p.id = d.%[3]s
		LEFT JOIN gl.accounts a ON a.company_id = d.company_id AND a.code = d.account_code
		LEFT JOIN LATERAL (SELECT COALESCE(sum(amount), 0) AS amt FROM %[2]s WHERE payment_id = d.id) al ON true
		WHERE d.id = $1::uuid AND d.company_id = $2::uuid`, s.Payments, s.Allocs, s.PartyCol),
		id, string(tx.CompanyID())).
		Scan(&payID, &number, &party, &partyName, &currency, &date, &status, &amount, &allocated, &unallocated,
			&account, &accountName, &ref, &method, &memo, &glEntry, &createdAt, &createdBy, &version,
			&voidReason, &voidedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDocNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("bizdoc: read payment: %w", err)
	}
	createdByName, err := UserName(ctx, tx, createdBy)
	if err != nil {
		return nil, err
	}
	rate, err := PostedRate(ctx, tx, glEntry, currency)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id": payID, "payment_no": number, s.PartyKey: party, s.PartyName: partyName,
		"currency": currency, "exchange_rate": rate, "payment_date": date, "status": status, "amount": amount,
		"allocated": allocated, "unallocated": unallocated,
		"account_code": account, "account_name": accountName, "reference": ref, "method": method, "memo": memo,
		"gl_entry_id": glEntry, "created_at": createdAt.UTC().Format(time.RFC3339),
		"created_by_name": createdByName, "version": version,
		"void_reason": voidReason, "voided_at": timeOrNil(voidedAt),
	}, nil
}

// UserName returns the display name (the login email; users have no other
// name) of a user id, or "" when unknown. Module-only test databases have
// no identity schema, which is checked first so the transaction is not
// aborted by a failing query.
func UserName(ctx context.Context, tx platform.Tx, userID string) (string, error) {
	if userID == "" {
		return "", nil
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT to_regclass('identity.users') IS NOT NULL`).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		return "", nil
	}
	var name string
	err := tx.QueryRowContext(ctx, `SELECT email FROM identity.users WHERE id = $1::uuid`, userID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}
