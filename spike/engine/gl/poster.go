// Package gl is the ledger engine. Poster is the only way to create posted
// journal entries; the database triggers reject every other path.
package gl

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"acctspike/engine/platform"
)

var (
	ErrUnbalanced      = errors.New("gl: entry is not balanced")
	ErrTooFewLines     = errors.New("gl: entry needs at least two lines")
	ErrBadLine         = errors.New("gl: each line needs exactly one of debit or credit, and it must be positive")
	ErrNoPeriod        = errors.New("gl: no period covers the entry date")
	ErrPeriodNotOpen   = errors.New("gl: period is not open")
	ErrAlreadyReversed = errors.New("gl: entry is already reversed")
	ErrNotPosted       = errors.New("gl: entry not found or not posted")
	ErrKeyReused       = errors.New("gl: idempotency key reused with different content")
)

type Line struct {
	AccountID uuid.UUID
	Currency  string
	FxRate    decimal.Decimal // 1 unit of Currency = FxRate units of base currency
	Debit     decimal.Decimal
	Credit    decimal.Decimal
}

type PostRequest struct {
	IdempotencyKey string
	SourceModule   string
	SourceID       string
	EntryDate      time.Time
	EntryType      string // defaults to "normal"
	Memo           string
	Lines          []Line

	reversesID *uuid.UUID
}

type ReverseRequest struct {
	IdempotencyKey string
	EntryID        uuid.UUID
	ReverseDate    time.Time
	Reason         string
}

type PostedEntry struct {
	ID         uuid.UUID
	FiscalYear int
	EntryNo    int64
	Replayed   bool // true when the idempotency key had already been used
}

type Poster struct{}

const baseScale = 4

// Post writes one balanced entry. Lock order is fixed for every caller:
// period row (shared) -> company-year advisory lock -> entry counter row ->
// balance rows in account order.
func (Poster) Post(ctx context.Context, tx platform.Tx, req PostRequest) (PostedEntry, error) {
	co := tx.CompanyID()
	if req.EntryType == "" {
		req.EntryType = "normal"
	}

	// Idempotent replay.
	var existing PostedEntry
	var srcModule, srcID string
	err := tx.QueryRow(ctx,
		`SELECT id, fiscal_year, entry_no, source_module, source_id
		   FROM gl.journal_entries
		  WHERE company_id = $1 AND idempotency_key = $2 AND status = 'posted'`,
		co, req.IdempotencyKey).Scan(&existing.ID, &existing.FiscalYear, &existing.EntryNo, &srcModule, &srcID)
	if err == nil {
		if srcModule != req.SourceModule || srcID != req.SourceID {
			return PostedEntry{}, ErrKeyReused
		}
		existing.Replayed = true
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return PostedEntry{}, err
	}

	// Application-level validation, for a clear error. The trigger re-checks.
	if len(req.Lines) < 2 {
		return PostedEntry{}, ErrTooFewLines
	}
	n := len(req.Lines)
	lineNos := make([]int32, n)
	accounts := make([]uuid.UUID, n)
	currencies := make([]string, n)
	rates, debits, credits, baseDebits, baseCredits := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	sumD, sumC := decimal.Zero, decimal.Zero
	type balKey struct {
		account  uuid.UUID
		currency string
	}
	type balVal struct{ d, c, bd, bc decimal.Decimal }
	bal := map[balKey]*balVal{}
	for i, l := range req.Lines {
		dPos, cPos := l.Debit.IsPositive(), l.Credit.IsPositive()
		if dPos == cPos || l.Debit.IsNegative() || l.Credit.IsNegative() {
			return PostedEntry{}, ErrBadLine
		}
		bd := l.Debit.Mul(l.FxRate).Round(baseScale)
		bc := l.Credit.Mul(l.FxRate).Round(baseScale)
		sumD, sumC = sumD.Add(bd), sumC.Add(bc)
		lineNos[i], accounts[i], currencies[i] = int32(i+1), l.AccountID, l.Currency
		rates[i], debits[i], credits[i] = l.FxRate.String(), l.Debit.String(), l.Credit.String()
		baseDebits[i], baseCredits[i] = bd.String(), bc.String()
		k := balKey{l.AccountID, l.Currency}
		v := bal[k]
		if v == nil {
			v = &balVal{}
			bal[k] = v
		}
		v.d, v.c, v.bd, v.bc = v.d.Add(l.Debit), v.c.Add(l.Credit), v.bd.Add(bd), v.bc.Add(bc)
	}
	if !sumD.Equal(sumC) {
		return PostedEntry{}, fmt.Errorf("%w: debit %s, credit %s", ErrUnbalanced, sumD, sumC)
	}

	// 1. Period, shared lock: postings do not block each other, only closing does.
	var periodID uuid.UUID
	var fiscalYear int
	var status string
	err = tx.QueryRow(ctx,
		`SELECT id, fiscal_year, status FROM gl.periods
		  WHERE company_id = $1 AND start_date <= $2 AND end_date >= $2
		    FOR SHARE`, co, req.EntryDate).Scan(&periodID, &fiscalYear, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return PostedEntry{}, ErrNoPeriod
	}
	if err != nil {
		return PostedEntry{}, err
	}
	if status == "closed" || (status == "locked" && req.EntryType != "adjusting") {
		return PostedEntry{}, fmt.Errorf("%w: %s", ErrPeriodNotOpen, status)
	}

	// Header as draft, then all lines in one statement.
	id := uuid.New()
	if _, err := tx.Exec(ctx,
		`INSERT INTO gl.journal_entries
		   (id, company_id, period_id, fiscal_year, entry_date, entry_type, status,
		    idempotency_key, source_module, source_id, reverses_id, memo)
		 VALUES ($1, $2, $3, $4, $5, $6, 'draft', $7, $8, $9, $10, $11)`,
		id, co, periodID, fiscalYear, req.EntryDate, req.EntryType,
		req.IdempotencyKey, req.SourceModule, req.SourceID, req.reversesID, req.Memo); err != nil {
		return PostedEntry{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO gl.journal_lines
		   (company_id, entry_id, line_no, account_id, currency, fx_rate, debit, credit, base_debit, base_credit)
		 SELECT $1, $2, l.line_no, l.account_id, l.currency, l.fx_rate::numeric,
		        l.debit::numeric, l.credit::numeric, l.base_debit::numeric, l.base_credit::numeric
		   FROM unnest($3::int[], $4::uuid[], $5::text[], $6::text[], $7::text[], $8::text[], $9::text[], $10::text[])
		        AS l(line_no, account_id, currency, fx_rate, debit, credit, base_debit, base_credit)`,
		co, id, lineNos, accounts, currencies, rates, debits, credits, baseDebits, baseCredits); err != nil {
		return PostedEntry{}, err
	}

	// 2. Gapless number: postings are serialized per company-year from here to
	// commit. The advisory lock is taken first because its wait queue is strictly
	// first-in-first-out; waiting on the counter row alone is not, and under load
	// some postings were overtaken repeatedly (see spike/RESULTS.md).
	if _, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended('gl.entry_counter:' || $1::text, $2))`, co, fiscalYear); err != nil {
		return PostedEntry{}, err
	}
	var entryNo int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO gl.entry_counters (company_id, fiscal_year, last_no) VALUES ($1, $2, 1)
		 ON CONFLICT (company_id, fiscal_year) DO UPDATE SET last_no = gl.entry_counters.last_no + 1
		 RETURNING last_no`, co, fiscalYear).Scan(&entryNo); err != nil {
		return PostedEntry{}, err
	}

	// The transition to posted fires the trigger that validates the entry once.
	if _, err := tx.Exec(ctx,
		`UPDATE gl.journal_entries SET status = 'posted', entry_no = $3, posted_at = now()
		  WHERE company_id = $1 AND id = $2`, co, id, entryNo); err != nil {
		return PostedEntry{}, err
	}

	// 3. Balances, always in account order.
	keys := make([]balKey, 0, len(bal))
	for k := range bal {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].account != keys[j].account {
			return keys[i].account.String() < keys[j].account.String()
		}
		return keys[i].currency < keys[j].currency
	})
	bAcc, bCur := make([]uuid.UUID, len(keys)), make([]string, len(keys))
	bD, bC, bBD, bBC := make([]string, len(keys)), make([]string, len(keys)), make([]string, len(keys)), make([]string, len(keys))
	for i, k := range keys {
		v := bal[k]
		bAcc[i], bCur[i] = k.account, k.currency
		bD[i], bC[i], bBD[i], bBC[i] = v.d.String(), v.c.String(), v.bd.String(), v.bc.String()
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO gl.balances AS b
		   (company_id, account_id, period_id, currency, debit_total, credit_total, base_debit_total, base_credit_total)
		 SELECT $1, x.account_id, $2, x.currency, x.d::numeric, x.c::numeric, x.bd::numeric, x.bc::numeric
		   FROM unnest($3::uuid[], $4::text[], $5::text[], $6::text[], $7::text[], $8::text[]) WITH ORDINALITY
		        AS x(account_id, currency, d, c, bd, bc, ord)
		  ORDER BY x.ord
		 ON CONFLICT (company_id, account_id, period_id, currency) DO UPDATE SET
		   debit_total       = b.debit_total       + EXCLUDED.debit_total,
		   credit_total      = b.credit_total      + EXCLUDED.credit_total,
		   base_debit_total  = b.base_debit_total  + EXCLUDED.base_debit_total,
		   base_credit_total = b.base_credit_total + EXCLUDED.base_credit_total`,
		co, periodID, bAcc, bCur, bD, bC, bBD, bBC); err != nil {
		return PostedEntry{}, err
	}

	return PostedEntry{ID: id, FiscalYear: fiscalYear, EntryNo: entryNo}, nil
}

// Reverse posts a mirror entry dated ReverseDate. The original is not touched:
// "reversed" is derived from the existence of an entry whose reverses_id points
// at it, and a unique index allows only one.
func (p Poster) Reverse(ctx context.Context, tx platform.Tx, req ReverseRequest) (PostedEntry, error) {
	co := tx.CompanyID()

	var status string
	err := tx.QueryRow(ctx,
		`SELECT status FROM gl.journal_entries WHERE company_id = $1 AND id = $2 FOR UPDATE`,
		co, req.EntryID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "posted") {
		return PostedEntry{}, ErrNotPosted
	}
	if err != nil {
		return PostedEntry{}, err
	}

	var reversedBy *uuid.UUID
	var reversedKey *string
	err = tx.QueryRow(ctx,
		`SELECT id, idempotency_key FROM gl.journal_entries WHERE company_id = $1 AND reverses_id = $2`,
		co, req.EntryID).Scan(&reversedBy, &reversedKey)
	if err == nil && *reversedKey != req.IdempotencyKey {
		return PostedEntry{}, ErrAlreadyReversed
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return PostedEntry{}, err
	}

	rows, err := tx.Query(ctx,
		`SELECT account_id, currency, fx_rate::text, debit::text, credit::text
		   FROM gl.journal_lines WHERE company_id = $1 AND entry_id = $2 ORDER BY line_no`,
		co, req.EntryID)
	if err != nil {
		return PostedEntry{}, err
	}
	var lines []Line
	for rows.Next() {
		var l Line
		var rate, d, c string
		if err := rows.Scan(&l.AccountID, &l.Currency, &rate, &d, &c); err != nil {
			rows.Close()
			return PostedEntry{}, err
		}
		l.FxRate = decimal.RequireFromString(rate)
		// Swap sides.
		l.Debit, l.Credit = decimal.RequireFromString(c), decimal.RequireFromString(d)
		lines = append(lines, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return PostedEntry{}, err
	}

	return p.Post(ctx, tx, PostRequest{
		IdempotencyKey: req.IdempotencyKey,
		SourceModule:   "gl",
		SourceID:       "reverse:" + req.EntryID.String(),
		EntryDate:      req.ReverseDate,
		EntryType:      "reversal",
		Memo:           req.Reason,
		Lines:          lines,
		reversesID:     &req.EntryID,
	})
}
