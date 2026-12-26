// Package gl_service implements the gl engine's Poster against a store
// interface. The service enforces application-level invariants (balance, period
// status, postable account, control account, idempotency) and then delegates to
// the store, which performs the actual SQL inside the shared transaction.
package gl_service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

// Store is the persistence boundary the gl service needs. The concrete
// implementation lives in gl/store and is wired by the engine. It operates on a
// platform.Tx so that the posting, balance update and outbox event all share
// one transaction (ADR 4.4).
type Store interface {
	// AccountByCode returns an account by code within the transaction's company.
	AccountByCode(ctx context.Context, tx platform.Tx, code string) (glapi.Account, error)
	// PeriodForDate returns the period containing the date, holding a share
	// lock on its row until the transaction ends, so a month-end close or a
	// status change waits for the posting (and the posting sees the result).
	PeriodForDate(ctx context.Context, tx platform.Tx, date platform.Date) (glapi.Period, error)
	// LockPeriod loads one period and locks its row for update.
	LockPeriod(ctx context.Context, tx platform.Tx, periodID string) (glapi.PeriodInfo, error)
	// LockFiscalYear locks every period row of a fiscal year for update.
	LockFiscalYear(ctx context.Context, tx platform.Tx, fiscalYear int) error
	// EntryIDByIdempotencyKey returns the posted entry that used the key.
	EntryIDByIdempotencyKey(ctx context.Context, tx platform.Tx, key string) (string, error)
	// NextEntryNo atomically increments the counter for (company, fiscal year).
	NextEntryNo(ctx context.Context, tx platform.Tx, fiscalYear int) (int, error)
	// InsertEntry persists the header and lines, returns the entry id.
	InsertEntry(ctx context.Context, tx platform.Tx, e StoredEntry) (string, error)
	// UpdateBalances applies debit/credit deltas to gl.balances in the same tx.
	UpdateBalances(ctx context.Context, tx platform.Tx, deltas []BalanceDelta) error
	// EntryByID loads a posted entry with its lines, for reversal.
	EntryByID(ctx context.Context, tx platform.Tx, entryID string) (StoredEntry, error)
	// ReversesExists checks whether an entry already has a reversal.
	ReversesExists(ctx context.Context, tx platform.Tx, entryID string) (bool, error)
	// ListPeriods returns every period for the company, ordered.
	ListPeriods(ctx context.Context, tx platform.Tx) ([]glapi.PeriodInfo, error)
	// SetPeriodStatus advances a period's status (open → locked → closed).
	SetPeriodStatus(ctx context.Context, tx platform.Tx, periodID string, status glapi.PeriodStatus) error
	// LastPeriod returns the highest-numbered period of a fiscal year.
	LastPeriod(ctx context.Context, tx platform.Tx, fiscalYear int) (glapi.PeriodInfo, error)
	// YearEndRows returns the closing rows for a fiscal year: each income and
	// expense account with its net balance, plus the retained-earnings account
	// that receives the difference.
	YearEndRows(ctx context.Context, tx platform.Tx, fiscalYear int) (glapi.YearEndData, error)
	// PeriodIncomeRows returns the income/expense net balances for a single
	// period, plus the retained-earnings account. Used by MonthlyClose.
	PeriodIncomeRows(ctx context.Context, tx platform.Tx, periodID string) (glapi.YearEndData, error)
	// PeriodByID loads one period by id.
	PeriodByID(ctx context.Context, tx platform.Tx, periodID string) (glapi.PeriodInfo, error)
	// BaseCurrency returns the company's functional (base) currency.
	BaseCurrency(ctx context.Context, tx platform.Tx) (string, error)
	// InactiveAccounts returns the codes of the given accounts (by id) that
	// are inactive, share-locking every row read.
	InactiveAccounts(ctx context.Context, tx platform.Tx, ids []string) ([]string, error)
	// ContactExists reports whether the company has this customer / vendor.
	ContactExists(ctx context.Context, tx platform.Tx, id string) (bool, error)
}

// StoredEntry is what the store persists.
type StoredEntry struct {
	EntryNo        int
	FiscalYear     int
	EntryDate      platform.Date
	PeriodID       string
	EntryType      glapi.EntryType
	Memo           string
	SourceModule   string
	SourceID       string
	IdempotencyKey string
	ReversesID     string
	CorrectsID     string
	Lines          []StoredLine
}

// StoredLine is one persisted line.
type StoredLine struct {
	AccountID  string
	Debit      platform.Money
	Credit     platform.Money
	Currency   string
	Rate       platform.Money
	BaseDebit  platform.Money
	BaseCredit platform.Money
	ContactID  string
	TaxCodeID  string
	Memo       string
}

// BalanceDelta is a single balance row update.
type BalanceDelta struct {
	AccountID string
	PeriodID  string
	Currency  string
	Debit     platform.Money
	Credit    platform.Money
}

// Service implements glapi.Poster.
type Service struct {
	store Store
}

// NewService constructs the poster.
func NewService(store Store) *Service { return &Service{store: store} }

// Post validates, assigns a number, persists and updates balances for a
// journal entry, all inside the caller's transaction (ADR 4.4). The company id
// comes from tx.CompanyID(); it is never a parameter (ADR 4.3).
func (s *Service) Post(ctx context.Context, tx platform.Tx, req glapi.PostRequest) (glapi.PostedEntry, error) {
	if err := notAI(ctx); err != nil {
		return glapi.PostedEntry{}, err
	}
	// Idempotency: a key that already produced a posted entry is a replay.
	// The same request again returns the original entry; a different request
	// under the same key is refused.
	if req.IdempotencyKey != "" {
		if prev, ok, err := s.replay(ctx, tx, req.IdempotencyKey); err != nil {
			return glapi.PostedEntry{}, err
		} else if ok {
			same, err := s.samePost(ctx, tx, prev, req)
			if err != nil {
				return glapi.PostedEntry{}, err
			}
			if !same {
				return glapi.PostedEntry{}, idemConflict(req.IdempotencyKey)
			}
			return glapi.PostedEntry{EntryID: prev.id, EntryNo: strconv.Itoa(prev.EntryNo), FiscalYear: prev.FiscalYear}, nil
		}
	}

	// Application-level invariant checks (the DB re-checks these).
	domainLines := make([]gl_domain.Line, 0, len(req.Lines))
	for _, l := range req.Lines {
		domainLines = append(domainLines, gl_domain.Line{
			AccountCode: l.AccountCode,
			Debit:       l.Debit,
			Credit:      l.Credit,
			Currency:    l.Currency,
			Rate:        l.Rate,
			BaseDebit:   l.BaseDebit,
			BaseCredit:  l.BaseCredit,
			ContactID:   l.ContactID,
			TaxCodeID:   l.TaxCodeID,
		})
	}
	if err := gl_domain.ValidateLineSides(domainLines, req.Source.Module == glapi.SourceFX); err != nil {
		return glapi.PostedEntry{}, err
	}
	if err := gl_domain.ValidateBalanced(domainLines); err != nil {
		return glapi.PostedEntry{}, err
	}

	// Resolve period (its status is checked by the DB trigger too).
	period, err := s.store.PeriodForDate(ctx, tx, req.EntryDate)
	if err != nil {
		return glapi.PostedEntry{}, noPeriod(err, req.EntryDate)
	}
	if err := postableIn(period.Status, req.EntryType); err != nil {
		return glapi.PostedEntry{}, err
	}

	// Resolve accounts (postable, control and currency checks happen here and
	// again in the DB).
	base, err := glapi.BaseCurrency(ctx, tx)
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	accountIDs := make(map[string]string, len(req.Lines))
	for _, l := range req.Lines {
		acc, err := s.accountForLine(ctx, tx, l.AccountCode)
		if err != nil {
			return glapi.PostedEntry{}, err
		}
		if !acc.IsPostable {
			return glapi.PostedEntry{}, gl_domain.Refuse("gl.account_not_postable",
				"gl: account is not postable: %s", l.AccountCode)
		}
		// A revaluation line moves no foreign amount, so the open documents
		// still add up to a control account: the fx module may post it there.
		revalues := req.Source.Module == glapi.SourceFX && l.Debit.IsZero() && l.Credit.IsZero()
		if glapi.RestrictsPosting(acc.ControlModule) && acc.ControlModule != req.Source.Module && !revalues {
			return glapi.PostedEntry{}, gl_domain.Refuse("gl.control_account",
				"gl: account %s is a control account owned by %s", l.AccountCode, acc.ControlModule)
		}
		if err := glapi.CheckLineCurrency(acc.Code, acc.Currency, l.Currency, base); err != nil {
			return glapi.PostedEntry{}, gl_domain.Refuse("gl.account_currency_mismatch", "gl: %v", err)
		}
		// Store the account's UUID so the line row references the real id.
		accountIDs[l.AccountCode] = acc.ID
	}

	// Assign continuous entry number within (company, fiscal year).
	entryNo, err := s.store.NextEntryNo(ctx, tx, period.FiscalYear)
	if err != nil {
		return glapi.PostedEntry{}, err
	}

	stored := StoredEntry{
		EntryNo:        entryNo,
		FiscalYear:     period.FiscalYear,
		EntryDate:      req.EntryDate,
		PeriodID:       period.ID,
		EntryType:      req.EntryType,
		Memo:           req.Memo,
		SourceModule:   req.Source.Module,
		SourceID:       req.Source.ID,
		IdempotencyKey: req.IdempotencyKey,
		CorrectsID:     req.CorrectsID,
	}
	// Lines: store account id resolved above, with base amounts.
	// (Balance deltas are computed from base amounts.)
	for _, l := range req.Lines {
		stored.Lines = append(stored.Lines, StoredLine{
			AccountID:  accountIDs[l.AccountCode],
			Debit:      l.Debit,
			Credit:     l.Credit,
			Currency:   l.Currency,
			Rate:       l.Rate,
			BaseDebit:  l.BaseDebit,
			BaseCredit: l.BaseCredit,
			ContactID:  l.ContactID,
			TaxCodeID:  l.TaxCodeID,
			Memo:       l.Memo,
		})
	}

	entryID, err := s.store.InsertEntry(ctx, tx, stored)
	if err != nil {
		return glapi.PostedEntry{}, err
	}

	// Update balances in the same transaction (ADR "余额").
	deltas := make([]BalanceDelta, 0, len(stored.Lines))
	for _, l := range stored.Lines {
		deltas = append(deltas, BalanceDelta{
			AccountID: l.AccountID,
			PeriodID:  period.ID,
			Currency:  l.Currency,
			Debit:     l.BaseDebit,
			Credit:    l.BaseCredit,
		})
	}
	if err := s.store.UpdateBalances(ctx, tx, deltas); err != nil {
		return glapi.PostedEntry{}, err
	}

	return glapi.PostedEntry{EntryID: entryID, EntryNo: strconv.Itoa(entryNo), FiscalYear: period.FiscalYear}, nil
}

// postableIn applies the period rule (ADR 2.2), as the DB trigger does: an
// open period takes any entry; a locked period (month-end done) takes only
// adjusting entries, plus the closing entry of the year-end close, which
// posts into the year's last period even when its month-end close already
// locked it; a closed period takes nothing.
func postableIn(status glapi.PeriodStatus, t glapi.EntryType) error {
	switch status {
	case glapi.PeriodOpen:
		return nil
	case glapi.PeriodLocked:
		if t == glapi.EntryAdjusting || t == glapi.EntryClosing {
			return nil
		}
		return gl_domain.Refuse("gl.period_locked", "gl: period is locked; only adjusting entries may be posted")
	}
	return gl_domain.Refuse("gl.period_closed", "gl: period is closed")
}

// accountForLine resolves an active account by code for a posting.
func (s *Service) accountForLine(ctx context.Context, tx platform.Tx, code string) (glapi.Account, error) {
	acc, err := s.store.AccountByCode(ctx, tx, code)
	if err != nil && errors.Is(err, ErrNotFound) {
		return acc, gl_domain.Refuse("gl.account_not_found", "gl: no active account %s", code)
	}
	return acc, err
}

// ErrNotFound is what the store returns for a missing row (gl_store.ErrNotFound
// is this value).
var ErrNotFound = errors.New("gl_store: not found")

// noPeriod turns a missing period into a coded refusal.
func noPeriod(err error, date platform.Date) error {
	if errors.Is(err, ErrNotFound) {
		return gl_domain.Refuse("gl.no_period", "gl: no accounting period contains %s", date)
	}
	return err
}

func idemConflict(key string) error {
	return gl_domain.Refuse("gl.idempotency_conflict",
		"gl: idempotency key %q was already used by a different entry", key)
}

// postedEntry is an entry loaded for an idempotent replay.
type postedEntry struct {
	StoredEntry
	id string
}

// replay loads the posted entry that used an idempotency key, if any.
func (s *Service) replay(ctx context.Context, tx platform.Tx, key string) (postedEntry, bool, error) {
	id, err := s.store.EntryIDByIdempotencyKey(ctx, tx, key)
	if errors.Is(err, ErrNotFound) {
		return postedEntry{}, false, nil
	}
	if err != nil {
		return postedEntry{}, false, err
	}
	e, err := s.store.EntryByID(ctx, tx, id)
	if err != nil {
		return postedEntry{}, false, err
	}
	return postedEntry{StoredEntry: e, id: id}, true, nil
}

// samePost reports whether a posted entry is what req would post: same
// source, date, type and lines (in any order). The memo is not compared.
func (s *Service) samePost(ctx context.Context, tx platform.Tx, prev postedEntry, req glapi.PostRequest) (bool, error) {
	if prev.SourceModule != req.Source.Module || prev.SourceID != req.Source.ID ||
		prev.EntryDate != req.EntryDate || prev.EntryType != req.EntryType ||
		len(prev.Lines) != len(req.Lines) {
		return false, nil
	}
	want := map[string]int{}
	for _, l := range prev.Lines {
		want[lineKey(l)]++
	}
	for _, l := range req.Lines {
		acc, err := s.store.AccountByCode(ctx, tx, l.AccountCode)
		if err != nil {
			return false, nil
		}
		k := lineKey(StoredLine{AccountID: acc.ID, Debit: l.Debit, Credit: l.Credit, Currency: l.Currency,
			Rate: l.Rate, BaseDebit: l.BaseDebit, BaseCredit: l.BaseCredit, ContactID: l.ContactID, TaxCodeID: l.TaxCodeID})
		if want[k] == 0 {
			return false, nil
		}
		want[k]--
	}
	return true, nil
}

func lineKey(l StoredLine) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s|%s", l.AccountID, l.Debit, l.Credit, l.Currency,
		l.Rate, l.BaseDebit, l.BaseCredit, l.ContactID, l.TaxCodeID)
}

// PostManual posts a journal entry typed in by a user (POST
// /gl/journal-entries): the entry type must be one a user may choose, and the
// base amounts are computed here from each line's rate in the company's base
// currency; whatever base amounts the client sent are ignored.
func (s *Service) PostManual(ctx context.Context, tx platform.Tx, req glapi.PostRequest) (glapi.PostedEntry, error) {
	t, err := gl_domain.ManualEntryType(gl_domain.EntryType(req.EntryType))
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	req.EntryType = glapi.EntryType(t)
	base, err := s.store.BaseCurrency(ctx, tx)
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	lines := make([]gl_domain.Line, len(req.Lines))
	for i, l := range req.Lines {
		lines[i] = gl_domain.Line{AccountCode: l.AccountCode, Debit: l.Debit, Credit: l.Credit,
			Currency: l.Currency, Rate: l.Rate, ContactID: l.ContactID, TaxCodeID: l.TaxCodeID}
	}
	if err := gl_domain.PriceManualLines(lines, base); err != nil {
		return glapi.PostedEntry{}, err
	}
	seen := map[string]bool{"": true}
	for i, l := range req.Lines {
		req.Lines[i].Memo = strings.TrimSpace(l.Memo)
		if seen[l.ContactID] {
			continue
		}
		ok, err := s.store.ContactExists(ctx, tx, l.ContactID)
		if err != nil {
			return glapi.PostedEntry{}, err
		}
		if !ok {
			return glapi.PostedEntry{}, gl_domain.Refuse("gl.contact_not_found", "gl: line %d: no such customer or vendor", i+1)
		}
		seen[l.ContactID] = true
	}
	for i, l := range lines {
		req.Lines[i].Currency, req.Lines[i].Rate = l.Currency, l.Rate
		req.Lines[i].BaseDebit, req.Lines[i].BaseCredit = l.BaseDebit, l.BaseCredit
	}
	return s.Post(ctx, tx, req)
}

// Reverse posts a reversal entry that cancels the original (ADR 2.1 / D7).
// The reversal is a brand-new entry of type 'reversal' whose reverses_id points
// at the original; its lines are the original lines with debit/credit swapped.
// It is posted into the open period containing req.ReverseDate.
func (s *Service) Reverse(ctx context.Context, tx platform.Tx, req glapi.ReverseRequest) (glapi.PostedEntry, error) {
	if err := notAI(ctx); err != nil {
		return glapi.PostedEntry{}, err
	}
	// Everything below is read after whoever else decides about this entry.
	if err := glapi.LockEntries(ctx, tx, req.EntryID); err != nil {
		return glapi.PostedEntry{}, err
	}

	// A replayed reversal (same key, same entry, same date) returns the
	// original reversal; anything else under a used key is refused.
	if req.IdempotencyKey != "" {
		prev, ok, err := s.replay(ctx, tx, req.IdempotencyKey)
		if err != nil {
			return glapi.PostedEntry{}, err
		}
		if ok {
			if prev.ReversesID != req.EntryID || prev.EntryDate != req.ReverseDate {
				return glapi.PostedEntry{}, idemConflict(req.IdempotencyKey)
			}
			return glapi.PostedEntry{EntryID: prev.id, EntryNo: strconv.Itoa(prev.EntryNo), FiscalYear: prev.FiscalYear}, nil
		}
	}

	// Load the original posted entry.
	orig, err := s.store.EntryByID(ctx, tx, req.EntryID)
	if err != nil {
		return glapi.PostedEntry{}, err
	}

	// A module may reverse only its own entries (see ReverseRequest.Source).
	srcModule, srcID := "gl", "reversal"
	if req.Source.Module != "" {
		if req.Source.Module != orig.SourceModule {
			return glapi.PostedEntry{}, fmt.Errorf("gl: module %s cannot reverse an entry posted by %s",
				req.Source.Module, orig.SourceModule)
		}
		srcModule, srcID = req.Source.Module, req.Source.ID
	}

	// A module may still depend on the entry (the bank cleared it in a
	// completed reconciliation): it says so here.
	if err := glapi.CheckReverse(ctx, tx, req.EntryID); err != nil {
		return glapi.PostedEntry{}, err
	}

	// A reversal posts to the original accounts: each must still be active,
	// or the reversal would leave a balance on an inactive account that no
	// posting could clear. Reactivate the account first.
	ids := make([]string, 0, len(orig.Lines))
	for _, l := range orig.Lines {
		ids = append(ids, l.AccountID)
	}
	inactive, err := s.store.InactiveAccounts(ctx, tx, ids)
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	if len(inactive) > 0 {
		return glapi.PostedEntry{}, gl_domain.Refuse("gl.account_inactive",
			"gl: account %s is inactive; reactivate it before reversing this entry", strings.Join(inactive, ", "))
	}

	// An entry may be reversed at most once (ADR 2.1).
	already, err := s.store.ReversesExists(ctx, tx, req.EntryID)
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	if already {
		return glapi.PostedEntry{}, gl_domain.Refuse("gl.already_reversed", "gl: entry already reversed")
	}

	// The reversal goes into the open period containing the reverse date.
	period, err := s.store.PeriodForDate(ctx, tx, req.ReverseDate)
	if err != nil {
		return glapi.PostedEntry{}, noPeriod(err, req.ReverseDate)
	}
	if period.Status != glapi.PeriodOpen {
		return glapi.PostedEntry{}, gl_domain.Refuse("gl.reverse_period_not_open",
			"gl: the period of the reversal date %s is not open", req.ReverseDate)
	}

	// Swap debit/credit on every line. Base amounts swap too so the balance
	// deltas (computed from base amounts) undo the original exactly.
	stored := StoredEntry{
		EntryNo:        0, // assigned below
		FiscalYear:     period.FiscalYear,
		EntryDate:      req.ReverseDate,
		PeriodID:       period.ID,
		EntryType:      glapi.EntryReversal,
		Memo:           req.Reason,
		SourceModule:   srcModule,
		SourceID:       srcID,
		IdempotencyKey: req.IdempotencyKey,
		ReversesID:     req.EntryID,
	}
	for _, l := range orig.Lines {
		stored.Lines = append(stored.Lines, StoredLine{
			AccountID:  l.AccountID,
			Debit:      l.Credit, // swap
			Credit:     l.Debit,  // swap
			Currency:   l.Currency,
			Rate:       l.Rate,
			BaseDebit:  l.BaseCredit, // swap base
			BaseCredit: l.BaseDebit,  // swap base
			ContactID:  l.ContactID,
			TaxCodeID:  l.TaxCodeID,
			Memo:       l.Memo,
		})
	}

	entryNo, err := s.store.NextEntryNo(ctx, tx, period.FiscalYear)
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	stored.EntryNo = entryNo

	entryID, err := s.store.InsertEntry(ctx, tx, stored)
	if err != nil {
		return glapi.PostedEntry{}, err
	}

	// Reverse the balances (the swapped base amounts undo the original).
	deltas := make([]BalanceDelta, 0, len(stored.Lines))
	for _, l := range stored.Lines {
		deltas = append(deltas, BalanceDelta{
			AccountID: l.AccountID,
			PeriodID:  period.ID,
			Currency:  l.Currency,
			Debit:     l.BaseDebit,
			Credit:    l.BaseCredit,
		})
	}
	if err := s.store.UpdateBalances(ctx, tx, deltas); err != nil {
		return glapi.PostedEntry{}, err
	}

	return glapi.PostedEntry{EntryID: entryID, EntryNo: strconv.Itoa(entryNo), FiscalYear: period.FiscalYear}, nil
}

// ReverseManual reverses an entry at a user's request (POST
// /gl/journal-entries/{id}/reverse). Only entries typed in by hand may be
// reversed this way: an entry a module posted (an invoice, a payment, a pay
// run…) is undone in that module, which keeps its own records in step, and the
// closing and reversal entries are the system's own. The reversal may not be
// dated before the entry it reverses.
func (s *Service) ReverseManual(ctx context.Context, tx platform.Tx, req glapi.ReverseRequest) (glapi.PostedEntry, error) {
	orig, err := s.store.EntryByID(ctx, tx, req.EntryID)
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	if err := gl_domain.ManuallyReversible(orig.SourceModule, gl_domain.EntryType(orig.EntryType)); err != nil {
		return glapi.PostedEntry{}, err
	}
	if req.ReverseDate == "" {
		return glapi.PostedEntry{}, gl_domain.Refuse("gl.bad_date", "gl: reverse_date is required")
	}
	if string(req.ReverseDate) < string(orig.EntryDate) {
		return glapi.PostedEntry{}, gl_domain.Refuse("gl.reverse_before_entry",
			"gl: the reversal date %s is before the entry date %s", req.ReverseDate, orig.EntryDate)
	}
	req.Source = glapi.SourceRef{}
	return s.Reverse(ctx, tx, req)
}

// CorrectManual replaces an entry typed in by hand: it reverses the entry on
// reverseDate and posts req in its place, linked to it, in the caller's
// transaction — both happen or neither. A posted entry itself never changes.
// The reversal's idempotency key derives from req's, so a replay of the whole
// request returns the same replacement.
func (s *Service) CorrectManual(ctx context.Context, tx platform.Tx, entryID string, reverseDate platform.Date,
	reason string, req glapi.PostRequest) (glapi.PostedEntry, error) {
	rev := glapi.ReverseRequest{EntryID: entryID, ReverseDate: reverseDate, Reason: reason}
	if req.IdempotencyKey != "" {
		rev.IdempotencyKey = req.IdempotencyKey + ":reverse"
	}
	if _, err := s.ReverseManual(ctx, tx, rev); err != nil {
		return glapi.PostedEntry{}, err
	}
	req.CorrectsID = entryID
	return s.PostManual(ctx, tx, req)
}

// ── Period management ──────────────────────────────────────────────────────

// ListPeriods returns every period for the company, ordered.
func (s *Service) ListPeriods(ctx context.Context, tx platform.Tx) ([]glapi.PeriodInfo, error) {
	return s.store.ListPeriods(ctx, tx)
}

// SetPeriodStatus advances a period's status one step forward.
func (s *Service) SetPeriodStatus(ctx context.Context, tx platform.Tx, periodID string, status glapi.PeriodStatus) error {
	if err := notAI(ctx); err != nil {
		return err
	}
	return s.store.SetPeriodStatus(ctx, tx, periodID, status)
}

// YearEndClose zeroes a fiscal year's income and expense accounts into the
// retained-earnings equity account, posts it as a single closing entry, then
// closes every period of that year.
//
// The closing entry posts into the year's last period, which must still be
// open (the DB trigger refuses postings into a locked or closed period).
// Repeating the close for a year whose income/expense already balance is a
// no-op: no lines, no entry.
func (s *Service) YearEndClose(ctx context.Context, tx platform.Tx, fiscalYear int) (glapi.PostedEntry, error) {
	// Lock the year's periods first: postings into them (which share-lock
	// their period) finish before the totals are read, and none can slip in
	// between the closing entry and the closing of the periods.
	if err := s.store.LockFiscalYear(ctx, tx, fiscalYear); err != nil {
		return glapi.PostedEntry{}, err
	}
	last, err := s.store.LastPeriod(ctx, tx, fiscalYear)
	if err != nil {
		return glapi.PostedEntry{}, errors.New("gl: no periods for fiscal year")
	}
	data, err := s.store.YearEndRows(ctx, tx, fiscalYear)
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	// The closing entry is always expressed in the company's functional
	// currency. bal.amounts are already base-currency amounts, so the net per
	// account is a base amount; the closing line carries rate = 1 and the
	// base currency code. Multi-currency P&L therefore nets correctly without
	// any FX conversion at close time (ADR D15: rates are fixed at posting).
	base, err := s.store.BaseCurrency(ctx, tx)
	if err != nil {
		return glapi.PostedEntry{}, err
	}

	// Balance the closing lines. If the month/year P&L already nets to zero
	// there is nothing to post. Year-end zeroes into retained earnings (3200);
	// month-end zeroes into current-year earnings (3100).
	lines := buildClosingLines(data, base, data.RetainedCode)
	if len(lines) == 0 {
		return glapi.PostedEntry{}, nil
	}

	posted, err := s.Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: fmt.Sprintf("gl:year-end:%d", fiscalYear),
		Source:         glapi.SourceRef{Module: "gl", ID: "year-end"},
		EntryDate:      platform.Date(last.EndDate),
		EntryType:      glapi.EntryClosing,
		Memo:           fmt.Sprintf("Year-end close %d", fiscalYear),
		Lines:          lines,
	})
	if err != nil {
		return glapi.PostedEntry{}, err
	}

	// Close every period of the year, one step at a time (open → locked →
	// closed). Periods already advanced further are skipped.
	periods, err := s.store.ListPeriods(ctx, tx)
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	for _, p := range periods {
		if p.FiscalYear != fiscalYear {
			continue
		}
		for p.Status == glapi.PeriodOpen {
			if err := s.store.SetPeriodStatus(ctx, tx, p.ID, glapi.PeriodLocked); err != nil {
				return glapi.PostedEntry{}, err
			}
			p.Status = glapi.PeriodLocked
		}
		if p.Status == glapi.PeriodLocked {
			if err := s.store.SetPeriodStatus(ctx, tx, p.ID, glapi.PeriodClosed); err != nil {
				return glapi.PostedEntry{}, err
			}
		}
	}
	return posted, nil
}

// buildClosingLines turns the income/expense rows of a period or fiscal year
// into balanced closing lines, plus an equity balancing line.
//
// An income account's net is normally a credit balance (debit - credit < 0) →
// debit it out; an expense account's net is a debit balance → credit it out.
// targetCode absorbs the difference so the entry balances: month-end passes
// the current-year earnings account (3100), year-end the retained-earnings
// account (3200). Amounts are expressed in the company's functional currency:
// gl.balances stores base-currency amounts, so no FX conversion is needed at
// close time (ADR D15: rates are fixed at posting).
func buildClosingLines(data glapi.YearEndData, base, targetCode string) []glapi.Line {
	zero := platform.ZeroMoney()
	one := platform.NewMoneyFromInt(1)
	var totalDebit, totalCredit platform.Money
	var lines []glapi.Line
	for _, l := range data.Lines {
		var d, c platform.Money
		if l.Net.Cmp(zero) < 0 {
			d = zero.Sub(l.Net) // zero out the credit balance with a debit
			totalDebit = totalDebit.Add(d)
		} else {
			c = l.Net // zero out the debit balance with a credit
			totalCredit = totalCredit.Add(c)
		}
		lines = append(lines, glapi.Line{
			AccountCode: l.AccountCode,
			Debit:       d,
			Credit:      c,
			BaseDebit:   d,
			BaseCredit:  c,
			Currency:    base,
			Rate:        one,
		})
	}
	if len(lines) == 0 {
		return nil
	}
	var targetDebit, targetCredit platform.Money
	if totalDebit.Cmp(totalCredit) > 0 {
		targetCredit = totalDebit.Sub(totalCredit)
	} else if totalCredit.Cmp(totalDebit) > 0 {
		targetDebit = totalCredit.Sub(totalDebit)
	}
	return append(lines, glapi.Line{
		AccountCode: targetCode,
		Debit:       targetDebit,
		Credit:      targetCredit,
		BaseDebit:   targetDebit,
		BaseCredit:  targetCredit,
		Currency:    base,
		Rate:        one,
	})
}

// MonthlyClose runs the month-end close for one period: it zeroes that
// period's income/expense into retained earnings and locks the period, so that
// afterwards only adjusting entries may be posted into it.
//
// The closing entry is posted into the period being closed, which therefore
// must still be open. A period whose P&L already nets to zero is locked with
// no closing entry, so the operation is idempotent in effect.
func (s *Service) MonthlyClose(ctx context.Context, tx platform.Tx, periodID string) (glapi.PostedEntry, error) {
	// Lock the period row first: postings into it (which share-lock it) finish
	// before its P&L is read, and later ones wait and then find it locked, so
	// nothing posts between the closing entry and the lock.
	per, err := s.store.LockPeriod(ctx, tx, periodID)
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	if per.Status != glapi.PeriodOpen {
		return glapi.PostedEntry{}, gl_domain.Refuse("gl.period_not_open", "gl: monthly close requires an open period")
	}
	data, err := s.store.PeriodIncomeRows(ctx, tx, periodID)
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	base, err := s.store.BaseCurrency(ctx, tx)
	if err != nil {
		return glapi.PostedEntry{}, err
	}
	lines := buildClosingLines(data, base, data.CurrentYearCode)
	if len(lines) > 0 {
		posted, err := s.Post(ctx, tx, glapi.PostRequest{
			IdempotencyKey: fmt.Sprintf("gl:month-end:%d:%02d", per.FiscalYear, per.PeriodNo),
			Source:         glapi.SourceRef{Module: "gl", ID: "month-end"},
			EntryDate:      platform.Date(per.EndDate),
			EntryType:      glapi.EntryClosing,
			Memo:           fmt.Sprintf("Month-end close %d-%02d", per.FiscalYear, per.PeriodNo),
			Lines:          lines,
		})
		if err != nil {
			return glapi.PostedEntry{}, err
		}
		// Lock the period: only adjusting entries remain allowed.
		if err := s.store.SetPeriodStatus(ctx, tx, periodID, glapi.PeriodLocked); err != nil {
			return glapi.PostedEntry{}, err
		}
		return posted, nil
	}
	// Nothing to close: just lock the period.
	if err := s.store.SetPeriodStatus(ctx, tx, periodID, glapi.PeriodLocked); err != nil {
		return glapi.PostedEntry{}, err
	}
	return glapi.PostedEntry{}, nil
}

// Compile-time assertions that Service implements the gl engine interfaces it
// exposes (Poster, PeriodManager, YearEndCloser, MonthlyCloser).
var (
	_ glapi.Poster        = (*Service)(nil)
	_ glapi.PeriodManager = (*Service)(nil)
	_ glapi.YearEndCloser = (*Service)(nil)
	_ glapi.MonthlyCloser = (*Service)(nil)
)

// notAI refuses to change the books for a language model, whichever module it
// came through: only a person can approve a posting (docs/ai.md).
func notAI(ctx context.Context) error {
	if platform.ActorOf(ctx).AI() {
		return gl_domain.Refuse("gl.needs_approval", "AI cannot change the books; a person has to approve this")
	}
	return nil
}
