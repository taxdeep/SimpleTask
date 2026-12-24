package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"citus/core/contracts"
	"citus/core/platform"
)

// States of a document.
const (
	stQueued    = "queued"
	stReading   = "reading"
	stMapping   = "mapping" // a CSV whose columns a person must name
	stReview    = "review"
	stDone      = "done"
	stFailed    = "failed"
	stDiscarded = "discarded"
)

// States of a line.
const (
	lnPending   = "pending"
	lnPosted    = "posted"
	lnExisting  = "existing"  // it is in the books already
	lnDuplicate = "duplicate" // another statement has it
	lnSkipped   = "skipped"
)

// Document is an uploaded file and what is known of it.
type Document struct {
	ID          string          `json:"id"`
	FileName    string          `json:"file_name"`
	MimeType    string          `json:"mime_type"`
	Size        int64           `json:"size"`
	Status      string          `json:"status"`
	ErrorCode   string          `json:"error_code"`
	ErrorDetail string          `json:"error_detail"`
	Source      string          `json:"source"`
	AccountID   string          `json:"account_id"`
	AccountHint string          `json:"account_hint"`
	BankName    string          `json:"bank_name"`
	Currency    string          `json:"currency"`
	Pages       int             `json:"pages"`
	From        string          `json:"period_start"`
	To          string          `json:"period_end"`
	Opening     *platform.Money `json:"opening"`
	Closing     *platform.Money `json:"closing"`
	Layout      *Layout         `json:"layout"`
	CreatedAt   time.Time       `json:"created_at"`
	Counts      map[string]int  `json:"counts"` // lines by state

	key, attachment, createdBy string
}

// Line is a line of a statement and what is to become of it.
type Line struct {
	ID          string          `json:"id"`
	LineNo      int             `json:"line_no"`
	Page        int             `json:"page"`
	Date        string          `json:"date"`
	Description string          `json:"description"`
	Amount      platform.Money  `json:"amount"`
	Balance     *platform.Money `json:"balance"`
	ChequeNo    string          `json:"cheque_no"`
	Status      string          `json:"status"`

	Action         string                 `json:"action"`
	AccountCode    string                 `json:"account_code"`
	TaxCode        string                 `json:"tax_code"`
	Splits         []contracts.BankSplit  `json:"splits"`
	PartyID        string                 `json:"party_id"`
	Settle         []contracts.BankSettle `json:"settle"`
	ReceiptLines   []string               `json:"receipt_lines"`
	OtherAccountID string                 `json:"other_account_id"`
	SuggestedBy    string                 `json:"suggested_by"`
	Reasons        []string               `json:"reasons"`
	Ticked         bool                   `json:"ticked"`
	Edited         bool                   `json:"edited"`
	ForceNew       bool                   `json:"force_new"`

	LedgerEntryID string `json:"ledger_entry_id"`
	LedgerLabel   string `json:"ledger_label"`
	DuplicateOf   string `json:"duplicate_of"`   // a line
	DuplicateFile string `json:"duplicate_file"` // its document
	DuplicateDoc  string `json:"duplicate_doc"`
	PostedKind    string `json:"posted_kind"`
	PostedID      string `json:"posted_id"`
	PostedNo      string `json:"posted_no"`
	ErrorCode     string `json:"error_code"`
	ErrorText     string `json:"error_text"`

	fitid, fingerprint  string
	seen, tickUser      bool
	readConf            *float64
	aiAccount, aiTax    string
	aiConf              *float64
	ledgerLine, account string
	seq                 int
}

func (l *Line) in() bool { return zero(l.Amount) > 0 }

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

func isUUID(s string) bool { return uuidRe.MatchString(s) }

func company(tx platform.Tx) string { return string(tx.CompanyID()) }

func optMoney(s sql.NullString) *platform.Money {
	if !s.Valid {
		return nil
	}
	m, _ := platform.NewMoneyFromString(s.String)
	return &m
}

func moneyArg(m *platform.Money) any {
	if m == nil {
		return nil
	}
	return m.String()
}

func jsonArg(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

const docCols = `d.id::text, d.file_name, d.mime_type, d.size_bytes, d.status, d.error_code, d.error_detail, d.source,
	COALESCE(d.account_id::text, ''), d.account_hint, d.bank_name, d.currency, d.pages,
	COALESCE(d.period_start::text, ''), COALESCE(d.period_end::text, ''), d.opening::text, d.closing::text,
	d.layout::text, d.created_at, d.storage_key, COALESCE(d.attachment_id::text, ''), COALESCE(d.created_by::text, '')`

func scanDoc(scan func(...any) error) (Document, error) {
	var d Document
	var opening, closing, layout sql.NullString
	err := scan(&d.ID, &d.FileName, &d.MimeType, &d.Size, &d.Status, &d.ErrorCode, &d.ErrorDetail, &d.Source,
		&d.AccountID, &d.AccountHint, &d.BankName, &d.Currency, &d.Pages, &d.From, &d.To, &opening, &closing,
		&layout, &d.CreatedAt, &d.key, &d.attachment, &d.createdBy)
	if err != nil {
		return d, err
	}
	d.Opening, d.Closing, d.Counts = optMoney(opening), optMoney(closing), map[string]int{}
	if layout.Valid {
		d.Layout = &Layout{}
		if err := json.Unmarshal([]byte(layout.String), d.Layout); err != nil {
			return d, fmt.Errorf("intake: layout: %w", err)
		}
	}
	return d, nil
}

// getDoc reads a document, locking it for a change.
func getDoc(ctx context.Context, tx platform.Tx, id string, lock bool) (Document, error) {
	if !isUUID(id) {
		return Document{}, refuse("not_found", "document not found")
	}
	q := `SELECT ` + docCols + ` FROM intake.documents d WHERE d.id = $1::uuid AND d.company_id = $2::uuid AND d.status <> 'discarded'`
	if lock {
		q += ` FOR UPDATE`
	}
	d, err := scanDoc(tx.QueryRowContext(ctx, q, id, company(tx)).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return d, refuse("not_found", "document not found")
	}
	if err != nil {
		return d, fmt.Errorf("intake: read document: %w", err)
	}
	return d, nil
}

// setStatus moves a document on; code and detail explain a failure.
func setStatus(ctx context.Context, tx platform.Tx, id, status, code, detail string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE intake.documents SET status = $2, error_code = $3, error_detail = $4, updated_at = now()
		WHERE id = $1::uuid`, id, status, code, clean(detail, 500)); err != nil {
		return fmt.Errorf("intake: document status: %w", err)
	}
	return nil
}

// loadLines reads the lines of a document.
func loadLines(ctx context.Context, tx platform.Tx, docID string) ([]*Line, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT l.id::text, l.line_no, l.page, l.tx_date::text, l.description, l.amount::text, l.balance::text, l.cheque_no, l.status,
		       l.action, l.account_code, l.tax_code, l.splits::text, COALESCE(l.party_id::text, ''), l.settle::text, l.receipt_lines::text,
		       COALESCE(l.other_account_id::text, ''), l.suggested_by, l.reasons::text, l.ticked, l.edited, l.force_new,
		       COALESCE(l.ledger_entry_id::text, ''), l.ledger_label, COALESCE(l.duplicate_of::text, ''),
		       COALESCE(o.file_name, ''), COALESCE(o.id::text, ''),
		       l.posted_kind, COALESCE(l.posted_id::text, ''), l.posted_no, l.error_code, l.error_text,
		       l.fitid, l.fingerprint, l.seen, l.tick_user, l.read_confidence, l.ai_account, l.ai_tax, l.ai_confidence,
		       COALESCE(l.ledger_line_id::text, ''), l.post_seq
		FROM intake.lines l
		LEFT JOIN intake.lines ol ON ol.id = l.duplicate_of
		LEFT JOIN intake.documents o ON o.id = ol.document_id
		WHERE l.document_id = $1::uuid ORDER BY l.line_no`, docID)
	if err != nil {
		return nil, fmt.Errorf("intake: read lines: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]*Line, 0)
	for rows.Next() {
		l := &Line{}
		var amount, splits, settle, receipts, reasons string
		var balance sql.NullString
		if err := rows.Scan(&l.ID, &l.LineNo, &l.Page, &l.Date, &l.Description, &amount, &balance, &l.ChequeNo, &l.Status,
			&l.Action, &l.AccountCode, &l.TaxCode, &splits, &l.PartyID, &settle, &receipts,
			&l.OtherAccountID, &l.SuggestedBy, &reasons, &l.Ticked, &l.Edited, &l.ForceNew,
			&l.LedgerEntryID, &l.LedgerLabel, &l.DuplicateOf, &l.DuplicateFile, &l.DuplicateDoc,
			&l.PostedKind, &l.PostedID, &l.PostedNo, &l.ErrorCode, &l.ErrorText,
			&l.fitid, &l.fingerprint, &l.seen, &l.tickUser, &l.readConf, &l.aiAccount, &l.aiTax, &l.aiConf,
			&l.ledgerLine, &l.seq); err != nil {
			return nil, fmt.Errorf("intake: read line: %w", err)
		}
		l.Amount, _ = platform.NewMoneyFromString(amount)
		l.Balance = optMoney(balance)
		for _, j := range []struct {
			s string
			v any
		}{{splits, &l.Splits}, {settle, &l.Settle}, {receipts, &l.ReceiptLines}, {reasons, &l.Reasons}} {
			if err := json.Unmarshal([]byte(j.s), j.v); err != nil {
				return nil, fmt.Errorf("intake: read line: %w", err)
			}
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// saveLine writes back what the checks, a person or a posting changed.
func saveLine(ctx context.Context, tx platform.Tx, l *Line) error {
	for _, v := range []*[]string{&l.ReceiptLines, &l.Reasons} {
		if *v == nil {
			*v = []string{}
		}
	}
	if l.Splits == nil {
		l.Splits = []contracts.BankSplit{}
	}
	if l.Settle == nil {
		l.Settle = []contracts.BankSettle{}
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE intake.lines SET tx_date = $2::date, description = $3, amount = $4, status = $5, action = $6, account_code = $7, tax_code = $8,
		       splits = $9::jsonb, party_id = NULLIF($10,'')::uuid, settle = $11::jsonb, receipt_lines = $12::jsonb,
		       other_account_id = NULLIF($13,'')::uuid, suggested_by = $14, reasons = $15::jsonb, ticked = $16, tick_user = $17,
		       edited = $18, force_new = $19, ledger_line_id = NULLIF($20,'')::uuid, ledger_entry_id = NULLIF($21,'')::uuid,
		       ledger_label = $22, duplicate_of = NULLIF($23,'')::uuid, posted_kind = $24, posted_id = NULLIF($25,'')::uuid,
		       posted_no = $26, posted_at = CASE WHEN $5 = 'posted' THEN COALESCE(posted_at, now()) END,
		       posted_by = CASE WHEN $5 = 'posted' THEN COALESCE(posted_by, NULLIF($27,'')::uuid) END,
		       post_seq = $28, error_code = $29, error_text = $30, fingerprint = $31, seen = $32,
		       ai_account = $33, ai_tax = $34, ai_confidence = $35, cheque_no = $36
		WHERE id = $1::uuid`,
		l.ID, l.Date, l.Description, l.Amount.String(), l.Status, l.Action, l.AccountCode, l.TaxCode,
		jsonArg(l.Splits), l.PartyID, jsonArg(l.Settle), jsonArg(l.ReceiptLines),
		l.OtherAccountID, l.SuggestedBy, jsonArg(l.Reasons), l.Ticked, l.tickUser,
		l.Edited, l.ForceNew, l.ledgerLine, l.LedgerEntryID, l.LedgerLabel, l.DuplicateOf, l.PostedKind, l.PostedID,
		l.PostedNo, string(tx.UserID()), l.seq, l.ErrorCode, clean(l.ErrorText, 500), l.fingerprint, l.seen,
		l.aiAccount, l.aiTax, l.aiConf, l.ChequeNo)
	if err != nil {
		return fmt.Errorf("intake: save line: %w", err)
	}
	return nil
}

// addLines stores what was read.
func addLines(ctx context.Context, tx platform.Tx, docID string, lines []rawLine) error {
	for i, r := range lines {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO intake.lines (company_id, document_id, line_no, page, tx_date, description, amount, balance, fitid,
			                          cheque_no, fingerprint, seen, read_confidence)
			VALUES ($1, $2::uuid, (SELECT COALESCE(max(line_no), 0) + 1 FROM intake.lines WHERE document_id = $2::uuid),
			        $3, $4::date, $5, $6, $7, $8, $9, $10, $11, $12)`,
			company(tx), docID, r.Page, r.Date, r.Description, r.Amount.String(), moneyArg(r.Balance), r.FITID,
			r.ChequeNo, fingerprint(r.Date, r.Description, r.Amount), !r.Unseen, r.Confidence); err != nil {
			return fmt.Errorf("intake: store line %d: %w", i+1, err)
		}
	}
	return nil
}

// Settings are a company's.
type Settings struct {
	Enabled       bool  `json:"enabled"`
	MonthlyTokens int64 `json:"monthly_tokens"`
}

func getSettings(ctx context.Context, tx platform.Tx) (Settings, error) {
	s := Settings{MonthlyTokens: 2_000_000}
	err := tx.QueryRowContext(ctx, `SELECT enabled, monthly_tokens FROM intake.settings WHERE company_id = $1::uuid`,
		company(tx)).Scan(&s.Enabled, &s.MonthlyTokens)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return s, fmt.Errorf("intake: settings: %w", err)
	}
	return s, nil
}

// used are the tokens of this month.
func used(ctx context.Context, tx platform.Tx) (in, out int64, err error) {
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(sum(input_tokens), 0), COALESCE(sum(output_tokens), 0) FROM intake.usage
		WHERE company_id = $1::uuid AND created_at >= date_trunc('month', now())`, company(tx)).Scan(&in, &out)
	if err != nil {
		err = fmt.Errorf("intake: usage: %w", err)
	}
	return in, out, err
}

func unmarshal(s string, v any) error { return json.Unmarshal([]byte(s), v) }
