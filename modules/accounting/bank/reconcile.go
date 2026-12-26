package bank

// Bank reconciliation (银行对账).
//
// A reconciliation compares one bank statement with the ledger. The user
// enters the statement date and ending balance, then ticks the ledger lines on
// the bank account's GL account that the bank has cleared. It can be
// completed when
//
//	opening (previous statement's balance) + cleared lines = statement balance
//
// Lines cleared by a completed reconciliation never show up again; uncleared
// ones are carried to the next statement as outstanding items. Only the most
// recent completed reconciliation can be reopened (undone), so the chain of
// opening balances stays consistent.
//
// Every mutating call locks the bank account row first: operations on one
// account are serialised, and operations on different accounts never wait.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// RecError is a reconciliation rule violation; Code is stable
// (bank.recon.<reason>), Message is for people.
type RecError struct {
	Code    string
	Message string
}

func (e *RecError) Error() string { return e.Message }

func recFail(code, format string, args ...any) error {
	return &RecError{Code: "bank.recon." + code, Message: fmt.Sprintf(format, args...)}
}

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isUUID(s string) bool { return uuidRE.MatchString(s) }

// Reconciliation is one statement's reconciliation with its running totals.
type Reconciliation struct {
	ID               string         `json:"id"`
	AccountID        string         `json:"account_id"`
	StatementDate    string         `json:"statement_date"`
	StatementBalance platform.Money `json:"statement_balance"`
	OpeningBalance   platform.Money `json:"opening_balance"`
	Status           string         `json:"status"` // draft | completed
	// Sums of the cleared lines: deposits (+) and withdrawals (as a positive number).
	ClearedDeposits    platform.Money `json:"cleared_deposits"`
	ClearedWithdrawals platform.Money `json:"cleared_withdrawals"`
	ClearedCount       int            `json:"cleared_count"`
	// ClearedBalance = opening + deposits - withdrawals (ticked lines only).
	ClearedBalance platform.Money `json:"cleared_balance"`
	// Statement adjustments already applied by the bank but not yet in the
	// books. Both are positive amounts; the account codes name the GL expense
	// / income account used when the adjustment is posted on completion.
	ServiceCharge        platform.Money `json:"service_charge"`
	ServiceChargeAccount string         `json:"service_charge_account"`
	InterestEarned       platform.Money `json:"interest_earned"`
	InterestAccount      string         `json:"interest_account"`
	// AdjustedBalance = cleared - service charge + interest earned, counting
	// only adjustments not yet posted: once completed, each adjustment is a
	// posted entry whose bank line is cleared in this reconciliation.
	AdjustedBalance platform.Money `json:"adjusted_balance"`
	// Difference = statement - adjusted balance, which must be 0 to complete.
	Difference  platform.Money `json:"difference"`
	CompletedAt string         `json:"completed_at"`
}

// RecLine is a ledger line on the bank's GL account.
type RecLine struct {
	LineID     string         `json:"line_id"`
	EntryID    string         `json:"entry_id"`
	EntryNo    int            `json:"entry_no"`
	FiscalYear int            `json:"fiscal_year"`
	Date       string         `json:"date"`
	Memo       string         `json:"memo"`
	Source     string         `json:"source"`
	Amount     platform.Money `json:"amount"` // signed: + deposit, - withdrawal
	Cleared    bool           `json:"cleared"`
	ChequeNo   string         `json:"cheque_no"`
}

// RecReport is a reconciliation with its lines. Lines are the ones cleared by
// this reconciliation. Outstanding are lines on or before the statement date
// not cleared as of that statement (for a draft: exactly the lines that can
// still be ticked). BookBalance is the ledger balance at the statement date;
// once balanced, BookBalance = StatementBalance + outstanding deposits -
// outstanding withdrawals.
type RecReport struct {
	Reconciliation
	Lines               []RecLine      `json:"lines"`
	Outstanding         []RecLine      `json:"outstanding"`
	OutstandingDeposits platform.Money `json:"outstanding_deposits"`
	OutstandingPayments platform.Money `json:"outstanding_withdrawals"`
	BookBalance         platform.Money `json:"book_balance"`
}

// lockAccount locks a bank account and returns its GL account id.
func lockAccount(ctx context.Context, tx platform.Tx, accountID string) (string, error) {
	if !isUUID(accountID) {
		return "", recFail("account_not_found", "bank account %s not found", accountID)
	}
	var gl string
	err := tx.QueryRowContext(ctx, `
		SELECT gl_account_id::text FROM bank.accounts WHERE id = $1::uuid FOR UPDATE`,
		accountID).Scan(&gl)
	if errors.Is(err, sql.ErrNoRows) {
		return "", recFail("account_not_found", "bank account %s not found", accountID)
	}
	if err != nil {
		return "", fmt.Errorf("bank: lock account: %w", err)
	}
	return gl, nil
}

// lastCompleted returns the latest completed reconciliation of an account
// (statement date and balance), or ok=false.
func lastCompleted(ctx context.Context, tx platform.Tx, accountID, exceptID string) (id, date string, bal platform.Money, ok bool, err error) {
	var b string
	err = tx.QueryRowContext(ctx, `
		SELECT id::text, statement_date::text, statement_balance::text
		FROM bank.reconciliations
		WHERE account_id = $1::uuid AND status = 'completed' AND id::text <> $2
		ORDER BY statement_date DESC, completed_at DESC LIMIT 1`, accountID, exceptID).
		Scan(&id, &date, &b)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", platform.ZeroMoney(), false, nil
	}
	if err != nil {
		return "", "", platform.ZeroMoney(), false, fmt.Errorf("bank: last reconciliation: %w", err)
	}
	bal, _ = platform.NewMoneyFromString(b)
	return id, date, bal, true, nil
}

// loadRec reads a reconciliation with its totals.
func loadRec(ctx context.Context, tx platform.Tx, id string) (Reconciliation, error) {
	if !isUUID(id) {
		return Reconciliation{}, recFail("not_found", "reconciliation %s not found", id)
	}
	var r Reconciliation
	var stmt, open, dep, wd, svc, interest string
	var svcPosted, interestPosted bool
	err := tx.QueryRowContext(ctx, `
		SELECT r.id::text, r.account_id::text, r.statement_date::text, r.statement_balance::text,
		       r.opening_balance::text, r.status, COALESCE(r.completed_at::text, ''),
		       COALESCE(sum(c.amount) FILTER (WHERE c.amount > 0), 0)::text,
		       COALESCE(-sum(c.amount) FILTER (WHERE c.amount < 0), 0)::text,
		       count(c.journal_line_id),
		       r.service_charge::text, r.interest_earned::text,
		       r.service_charge_account, r.interest_account,
		       r.service_charge_entry_id IS NOT NULL, r.interest_entry_id IS NOT NULL
		FROM bank.reconciliations r
		LEFT JOIN bank.cleared_lines c ON c.reconciliation_id = r.id
		WHERE r.id = $1::uuid
		GROUP BY r.id`, id).
		Scan(&r.ID, &r.AccountID, &r.StatementDate, &stmt, &open, &r.Status, &r.CompletedAt,
			&dep, &wd, &r.ClearedCount, &svc, &interest, &r.ServiceChargeAccount, &r.InterestAccount,
			&svcPosted, &interestPosted)
	if errors.Is(err, sql.ErrNoRows) {
		return Reconciliation{}, recFail("not_found", "reconciliation %s not found", id)
	}
	if err != nil {
		return Reconciliation{}, fmt.Errorf("bank: load reconciliation: %w", err)
	}
	r.StatementBalance, _ = platform.NewMoneyFromString(stmt)
	r.OpeningBalance, _ = platform.NewMoneyFromString(open)
	r.ClearedDeposits, _ = platform.NewMoneyFromString(dep)
	r.ClearedWithdrawals, _ = platform.NewMoneyFromString(wd)
	r.ServiceCharge, _ = platform.NewMoneyFromString(svc)
	r.InterestEarned, _ = platform.NewMoneyFromString(interest)
	r.ClearedBalance = r.OpeningBalance.Add(r.ClearedDeposits).Sub(r.ClearedWithdrawals)
	r.AdjustedBalance = r.ClearedBalance
	if !svcPosted {
		r.AdjustedBalance = r.AdjustedBalance.Sub(r.ServiceCharge)
	}
	if !interestPosted {
		r.AdjustedBalance = r.AdjustedBalance.Add(r.InterestEarned)
	}
	r.Difference = r.StatementBalance.Sub(r.AdjustedBalance)
	return r, nil
}

// Adjustments are statement items the bank has already applied but the books
// have not. Amounts are positive (zero means the item is unused and its
// account code may be blank). Optional in the API so older callers keep
// working.
type Adjustments struct {
	ServiceCharge        platform.Money
	ServiceChargeAccount string
	InterestEarned       platform.Money
	InterestAccount      string
}

// validateAdjustments checks that each non-zero adjustment names an existing,
// postable account of the right type (expense for a service charge, income for
// interest earned). Zero adjustments need no account.
func (s *Service) validateAdjustments(ctx context.Context, tx platform.Tx, adj Adjustments) (Adjustments, error) {
	neg := func(m platform.Money) bool { return m.Cmp(platform.ZeroMoney()) < 0 }
	if neg(adj.ServiceCharge) || neg(adj.InterestEarned) {
		return adj, recFail("bad_adjustment", "service charge and interest must not be negative")
	}
	check := func(code string, want glapi.AccountType, label string) error {
		if strings.TrimSpace(code) == "" {
			return recFail("adjustment_account_required", "%s account is required when the amount is non-zero", label)
		}
		_, err := glapi.CheckAccount(ctx, tx, code, glapi.Requirement{
			Types: []glapi.AccountType{want}, Control: glapi.NoControl})
		var p *glapi.AccountProblem
		if errors.As(err, &p) {
			if p.Reason == "not_found" {
				return recFail("adjustment_account_not_found", "%s account %s not found", label, code)
			}
			return recFail("bad_adjustment_account", "%s account %s must be an active, postable %s account", label, code, want)
		}
		return err
	}
	if !adj.ServiceCharge.IsZero() {
		if err := check(adj.ServiceChargeAccount, glapi.AccountExpense, "service charge"); err != nil {
			return adj, err
		}
	} else {
		adj.ServiceChargeAccount = ""
	}
	if !adj.InterestEarned.IsZero() {
		if err := check(adj.InterestAccount, glapi.AccountIncome, "interest"); err != nil {
			return adj, err
		}
	} else {
		adj.InterestAccount = ""
	}
	return adj, nil
}

// lockDraft loads a reconciliation, locks its account and requires it to be a draft.
func lockDraft(ctx context.Context, tx platform.Tx, id string) (Reconciliation, string, error) {
	r, err := loadRec(ctx, tx, id)
	if err != nil {
		return Reconciliation{}, "", err
	}
	gl, err := lockAccount(ctx, tx, r.AccountID)
	if err != nil {
		return Reconciliation{}, "", err
	}
	if r, err = loadRec(ctx, tx, id); err != nil { // re-read under the lock
		return Reconciliation{}, "", err
	}
	if r.Status != "draft" {
		return Reconciliation{}, "", recFail("not_draft", "this reconciliation is already completed")
	}
	return r, gl, nil
}

func validStatement(date string, balance platform.Money, lastDate string, hasLast bool) error {
	if date == "" {
		return recFail("bad_date", "statement date is required")
	}
	if hasLast && date <= lastDate {
		return recFail("date_not_after_last", "statement date must be after the last reconciled statement (%s)", lastDate)
	}
	return nil
}

// StartReconciliation opens a reconciliation for a statement. Its opening
// balance is the last completed statement's ending balance.
func (s *Service) StartReconciliation(ctx context.Context, tx platform.Tx, accountID, date string, balance platform.Money, adjust ...Adjustments) (Reconciliation, error) {
	if _, err := lockAccount(ctx, tx, accountID); err != nil {
		return Reconciliation{}, err
	}
	adj := Adjustments{}
	if len(adjust) > 0 {
		adj = adjust[0]
	}
	adj, err := s.validateAdjustments(ctx, tx, adj)
	if err != nil {
		return Reconciliation{}, err
	}
	var draft string
	err = tx.QueryRowContext(ctx, `SELECT id::text FROM bank.reconciliations
		WHERE account_id = $1::uuid AND status = 'draft'`, accountID).Scan(&draft)
	if err == nil {
		return Reconciliation{}, recFail("draft_exists", "a reconciliation is already in progress for this account")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Reconciliation{}, fmt.Errorf("bank: find draft: %w", err)
	}
	_, lastDate, lastBal, hasLast, err := lastCompleted(ctx, tx, accountID, "")
	if err != nil {
		return Reconciliation{}, err
	}
	if err := validStatement(date, balance, lastDate, hasLast); err != nil {
		return Reconciliation{}, err
	}
	var id string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO bank.reconciliations (company_id, account_id, statement_date,
		    statement_balance, opening_balance, service_charge, service_charge_account,
		    interest_earned, interest_account, created_by)
		VALUES ($1, $2::uuid, $3::date, $4, $5, $6, $7, $8, $9, NULLIF($10,'')::uuid)
		RETURNING id::text`,
		string(tx.CompanyID()), accountID, date, balance.String(), lastBal.String(),
		adj.ServiceCharge.String(), adj.ServiceChargeAccount,
		adj.InterestEarned.String(), adj.InterestAccount,
		string(tx.UserID())).Scan(&id); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: start reconciliation: %w", err)
	}
	return loadRec(ctx, tx, id)
}

// UpdateStatement changes a draft's statement date and ending balance.
func (s *Service) UpdateStatement(ctx context.Context, tx platform.Tx, id, date string, balance platform.Money, adjust ...Adjustments) (Reconciliation, error) {
	r, _, err := lockDraft(ctx, tx, id)
	if err != nil {
		return Reconciliation{}, err
	}
	adj := Adjustments{}
	if len(adjust) > 0 {
		adj = adjust[0]
	}
	adj, err = s.validateAdjustments(ctx, tx, adj)
	if err != nil {
		return Reconciliation{}, err
	}
	_, lastDate, _, hasLast, err := lastCompleted(ctx, tx, r.AccountID, "")
	if err != nil {
		return Reconciliation{}, err
	}
	if err := validStatement(date, balance, lastDate, hasLast); err != nil {
		return Reconciliation{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE bank.reconciliations SET statement_date = $1::date, statement_balance = $2,
		       service_charge = $3, service_charge_account = $4,
		       interest_earned = $5, interest_account = $6,
		       version = version + 1
		WHERE id = $7::uuid`, date, balance.String(),
		adj.ServiceCharge.String(), adj.ServiceChargeAccount,
		adj.InterestEarned.String(), adj.InterestAccount, id); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: update reconciliation: %w", err)
	}
	return loadRec(ctx, tx, id)
}

// SetCleared ticks (cleared=true) or unticks ledger lines in a draft.
// All or nothing: a line that is not on this account, not posted, dated after
// the statement, or cleared by another reconciliation fails the whole call.
func (s *Service) SetCleared(ctx context.Context, tx platform.Tx, id string, lineIDs []string, cleared bool) (Reconciliation, error) {
	r, gl, err := lockDraft(ctx, tx, id)
	if err != nil {
		return Reconciliation{}, err
	}
	if len(lineIDs) == 0 {
		return r, nil
	}
	for _, l := range lineIDs {
		if !isUUID(l) {
			return Reconciliation{}, recFail("line_not_available", "ledger line %s cannot be cleared here", l)
		}
	}
	if !cleared {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM bank.cleared_lines
			WHERE reconciliation_id = $1::uuid AND journal_line_id = ANY($2::uuid[])`,
			id, lineIDs); err != nil {
			return Reconciliation{}, fmt.Errorf("bank: unclear lines: %w", err)
		}
		return loadRec(ctx, tx, id)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO bank.cleared_lines (journal_line_id, company_id, reconciliation_id, amount, created_by)
		SELECT l.id, l.company_id, $1::uuid, l.debit - l.credit, NULLIF($5,'')::uuid
		FROM gl.journal_lines l
		JOIN gl.journal_entries e ON e.id = l.entry_id
		WHERE l.id = ANY($2::uuid[]) AND l.account_id = $3::uuid
		  AND (l.debit <> 0 OR l.credit <> 0)
		  AND e.status = 'posted' AND e.entry_date <= $4::date
		ON CONFLICT (journal_line_id) DO NOTHING`,
		id, lineIDs, gl, r.StatementDate, string(tx.UserID())); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: clear lines: %w", err)
	}
	// Every requested line must now be cleared in THIS reconciliation.
	var missing int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM unnest($1::uuid[]) AS want(id)
		WHERE NOT EXISTS (SELECT 1 FROM bank.cleared_lines c
		                  WHERE c.journal_line_id = want.id AND c.reconciliation_id = $2::uuid)`,
		lineIDs, id).Scan(&missing); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: verify cleared lines: %w", err)
	}
	if missing > 0 {
		return Reconciliation{}, recFail("line_not_available",
			"%d line(s) cannot be cleared: not on this account, dated after the statement, or already reconciled", missing)
	}
	return loadRec(ctx, tx, id)
}

// Complete finishes a draft whose difference is zero.
func (s *Service) CompleteReconciliation(ctx context.Context, tx platform.Tx, id string) (Reconciliation, error) {
	r, gl, err := lockDraft(ctx, tx, id)
	if err != nil {
		return Reconciliation{}, err
	}
	// From here on none of the ticked entries can be reversed: a reversal
	// waits, then finds the entry reconciled.
	if err := lockLines(ctx, tx, `SELECT DISTINCT l.entry_id::text FROM bank.cleared_lines c
		JOIN gl.journal_lines l ON l.id = c.journal_line_id WHERE c.reconciliation_id = $1::uuid`, id); err != nil {
		return Reconciliation{}, err
	}
	if !r.Difference.IsZero() {
		return Reconciliation{}, recFail("not_balanced",
			"cleared balance %s does not match the statement balance %s (difference %s)",
			r.AdjustedBalance, r.StatementBalance, r.Difference)
	}
	var late int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM bank.cleared_lines c
		JOIN gl.journal_lines l ON l.id = c.journal_line_id
		JOIN gl.journal_entries e ON e.id = l.entry_id
		WHERE c.reconciliation_id = $1::uuid AND e.entry_date > $2::date`,
		id, r.StatementDate).Scan(&late); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: check cleared dates: %w", err)
	}
	if late > 0 {
		return Reconciliation{}, recFail("cleared_after_statement",
			"%d cleared line(s) are dated after the statement date; untick them or change the date", late)
	}
	// Resolve the bank's GL code and currency for the adjustment postings.
	var bankCode, currency string
	if err := tx.QueryRowContext(ctx, `
		SELECT acc.code, acc.currency FROM gl.accounts acc
		JOIN bank.accounts ba ON ba.gl_account_id = acc.id
		WHERE ba.id = $1::uuid`, r.AccountID).Scan(&bankCode, &currency); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: reconciliation gl account: %w", err)
	}
	// A reopened reconciliation is completed again: the keys must differ per
	// completion, and the version moves on every change.
	var version int64
	if err := tx.QueryRowContext(ctx, `SELECT version FROM bank.reconciliations WHERE id = $1::uuid`,
		id).Scan(&version); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: reconciliation version: %w", err)
	}
	keySuffix := fmt.Sprintf("%s:v%d", id, version)
	// Adjustments are in the account currency; their base uses the
	// statement-date rate (1 for a base-currency account).
	var rate platform.Money
	if !r.ServiceCharge.IsZero() || !r.InterestEarned.IsZero() {
		var err error
		if rate, err = s.rate(ctx, tx, currency, platform.Date(r.StatementDate), platform.ZeroMoney()); err != nil {
			return Reconciliation{}, recFail("adjustment_post_failed", "%v", err)
		}
	}
	var svcEntryID, interestEntryID string
	// Service charge: bank already deducted it, so debit the expense and credit
	// the bank asset to bring the books in line with the statement.
	if !r.ServiceCharge.IsZero() {
		post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
			IdempotencyKey: "bank:recon:svc:" + keySuffix,
			Source:         glapi.SourceRef{Module: "bank", ID: id},
			EntryDate:      platform.Date(r.StatementDate),
			EntryType:      glapi.EntryNormal,
			Memo:           "Bank service charge (reconciliation " + r.StatementDate + ")",
			Lines: balanced([]glapi.Line{
				fxLine(r.ServiceChargeAccount, r.ServiceCharge, rate, true, currency, ""),
				fxLine(bankCode, r.ServiceCharge, rate, false, currency, ""),
			}),
		})
		if err != nil {
			return Reconciliation{}, recFail("adjustment_post_failed", "cannot post the service charge: %v", err)
		}
		svcEntryID = post.EntryID
	}
	// Interest earned: bank already added it, so debit the bank asset and
	// credit the income account.
	if !r.InterestEarned.IsZero() {
		post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
			IdempotencyKey: "bank:recon:interest:" + keySuffix,
			Source:         glapi.SourceRef{Module: "bank", ID: id},
			EntryDate:      platform.Date(r.StatementDate),
			EntryType:      glapi.EntryNormal,
			Memo:           "Bank interest earned (reconciliation " + r.StatementDate + ")",
			Lines: balanced([]glapi.Line{
				fxLine(r.InterestAccount, r.InterestEarned, rate, false, currency, ""),
				fxLine(bankCode, r.InterestEarned, rate, true, currency, ""),
			}),
		})
		if err != nil {
			return Reconciliation{}, recFail("adjustment_post_failed", "cannot post the interest: %v", err)
		}
		interestEntryID = post.EntryID
	}
	// The bank already applied both, so their bank lines are cleared by this
	// statement; left uncleared they would show up as outstanding forever.
	for _, entry := range []string{svcEntryID, interestEntryID} {
		if err := clearEntryLines(ctx, tx, id, gl, entry); err != nil {
			return Reconciliation{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE bank.reconciliations SET status = 'completed', completed_at = now(),
		       completed_by = NULLIF($2,'')::uuid, version = version + 1,
		       service_charge_entry_id = NULLIF($3,'')::uuid,
		       interest_entry_id = NULLIF($4,'')::uuid
		WHERE id = $1::uuid`, id, string(tx.UserID()), svcEntryID, interestEntryID); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: complete reconciliation: %w", err)
	}
	return loadRec(ctx, tx, id)
}

// clearEntryLines marks an entry's lines on the bank's GL account as cleared
// by reconciliation recID. A blank entry is a no-op.
func clearEntryLines(ctx context.Context, tx platform.Tx, recID, glAccountID, entryID string) error {
	if entryID == "" {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO bank.cleared_lines (journal_line_id, company_id, reconciliation_id, amount, created_by)
		SELECT l.id, l.company_id, $1::uuid, l.debit - l.credit, NULLIF($4,'')::uuid
		FROM gl.journal_lines l
		WHERE l.entry_id = $2::uuid AND l.account_id = $3::uuid`,
		recID, entryID, glAccountID, string(tx.UserID())); err != nil {
		return fmt.Errorf("bank: clear adjustment lines: %w", err)
	}
	return nil
}

// DiscardReconciliation deletes a draft and un-ticks its lines.
func (s *Service) DiscardReconciliation(ctx context.Context, tx platform.Tx, id string) error {
	if _, _, err := lockDraft(ctx, tx, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM bank.reconciliations WHERE id = $1::uuid`, id)
	return err
}

// ReopenReconciliation turns the latest completed reconciliation of an
// account back into a draft (its ticks are kept), e.g. to fix a mistake.
func (s *Service) ReopenReconciliation(ctx context.Context, tx platform.Tx, id string) (Reconciliation, error) {
	r, err := loadRec(ctx, tx, id)
	if err != nil {
		return Reconciliation{}, err
	}
	if _, err := lockAccount(ctx, tx, r.AccountID); err != nil {
		return Reconciliation{}, err
	}
	if r, err = loadRec(ctx, tx, id); err != nil {
		return Reconciliation{}, err
	}
	if r.Status != "completed" {
		return Reconciliation{}, recFail("not_completed", "only a completed reconciliation can be reopened")
	}
	lastID, _, _, _, err := lastCompleted(ctx, tx, r.AccountID, "")
	if err != nil {
		return Reconciliation{}, err
	}
	if lastID != id {
		return Reconciliation{}, recFail("not_latest", "only the most recent reconciliation can be reopened")
	}
	var draft int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM bank.reconciliations
		WHERE account_id = $1::uuid AND status = 'draft'`, r.AccountID).Scan(&draft); err != nil {
		return Reconciliation{}, err
	}
	if draft > 0 {
		return Reconciliation{}, recFail("draft_exists", "discard the reconciliation in progress first")
	}
	// Back to draft first: the adjustments reversed below are cleared by
	// this very statement, and a completed statement's lines may not be
	// reversed (the reversal guard).
	if _, err := tx.ExecContext(ctx, `
		UPDATE bank.reconciliations SET status = 'draft', completed_at = NULL, completed_by = NULL,
		       version = version + 1
		WHERE id = $1::uuid`, id); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: reopen reconciliation: %w", err)
	}
	// Reverse the adjustment entries posted at completion so the bank GL
	// balance returns to what it was before this statement was reconciled.
	var svcEntry, interestEntry string
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(service_charge_entry_id::text, ''), COALESCE(interest_entry_id::text, '')
		FROM bank.reconciliations WHERE id = $1::uuid`, id).Scan(&svcEntry, &interestEntry); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: read adjustment entries: %w", err)
	}
	// The reversal is dated on the statement date and cleared here alongside
	// the original, so the pair nets to zero inside this reconciliation and
	// neither line lingers as outstanding. The draft then counts the
	// adjustments as pending again, and completing posts them afresh.
	var gl string
	if err := tx.QueryRowContext(ctx, `SELECT gl_account_id::text FROM bank.accounts WHERE id = $1::uuid`,
		r.AccountID).Scan(&gl); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: reconciliation account: %w", err)
	}
	for _, entry := range []string{svcEntry, interestEntry} {
		if entry == "" {
			continue
		}
		rev, err := s.eng.GL().Poster().Reverse(ctx, tx, glapi.ReverseRequest{
			IdempotencyKey: "bank:recon:undo:" + entry,
			EntryID:        entry,
			ReverseDate:    platform.Date(r.StatementDate),
			Reason:         "reopen reconciliation " + r.StatementDate,
			Source:         glapi.SourceRef{Module: "bank", ID: id},
		})
		if err != nil {
			return Reconciliation{}, recFail("adjustment_reverse_failed",
				"cannot reverse the adjustment posted on %s (is that period closed?): %v", r.StatementDate, err)
		}
		if err := clearEntryLines(ctx, tx, id, gl, rev.EntryID); err != nil {
			return Reconciliation{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE bank.reconciliations SET service_charge_entry_id = NULL, interest_entry_id = NULL
		WHERE id = $1::uuid`, id); err != nil {
		return Reconciliation{}, fmt.Errorf("bank: reopen reconciliation: %w", err)
	}
	return loadRec(ctx, tx, id)
}

// ListReconciliations returns an account's reconciliations, newest first.
func (s *Service) ListReconciliations(ctx context.Context, tx platform.Tx, accountID string) ([]Reconciliation, error) {
	out := make([]Reconciliation, 0)
	if !isUUID(accountID) {
		return out, nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id::text FROM bank.reconciliations WHERE account_id = $1::uuid
		ORDER BY (status = 'draft') DESC, statement_date DESC`, accountID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		r, err := loadRec(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// ReconciliationReport returns a reconciliation with its lines (see RecReport).
func (s *Service) ReconciliationReport(ctx context.Context, tx platform.Tx, id string) (RecReport, error) {
	r, err := loadRec(ctx, tx, id)
	if err != nil {
		return RecReport{}, err
	}
	var gl string
	if err := tx.QueryRowContext(ctx, `SELECT gl_account_id::text FROM bank.accounts WHERE id = $1::uuid`,
		r.AccountID).Scan(&gl); err != nil {
		return RecReport{}, fmt.Errorf("bank: reconciliation account: %w", err)
	}
	rep := RecReport{Reconciliation: r, OutstandingDeposits: platform.ZeroMoney(), OutstandingPayments: platform.ZeroMoney()}

	// A line's state at this statement: cleared here, cleared by an earlier
	// statement (so not shown), or outstanding (uncleared, or cleared only by
	// a later statement / another draft).
	rows, err := tx.QueryContext(ctx, `
		SELECT l.id::text, e.id::text, e.entry_no, e.fiscal_year, e.entry_date::text, e.memo,
		       e.source_module, (l.debit - l.credit)::text,
		       COALESCE(c.reconciliation_id = $2::uuid, false) AS here,
		       (c.journal_line_id IS NULL OR c.reconciliation_id <> $2::uuid AND
		        (rr.status = 'draft' OR rr.statement_date > $3::date)) AS outstanding,
		       `+chequeNoSQL+`
		FROM gl.journal_lines l
		JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted'
		LEFT JOIN bank.cleared_lines c ON c.journal_line_id = l.id
		LEFT JOIN bank.reconciliations rr ON rr.id = c.reconciliation_id
		WHERE l.account_id = $1::uuid
		  AND (c.reconciliation_id = $2::uuid OR e.entry_date <= $3::date)
		  -- An exchange revaluation moves no money (gl migration 0011).
		  AND (l.debit <> 0 OR l.credit <> 0)
		  -- A voided bank transaction and its reversal cancel out: neither
		  -- is an outstanding item (a void is refused once reconciled).
		  AND NOT EXISTS (SELECT 1 FROM bank.transactions bt
		                  WHERE bt.status = 'void' AND c.journal_line_id IS NULL
		                    AND (bt.gl_entry_id = e.id OR bt.void_entry_id = e.id))
		ORDER BY e.entry_date, e.entry_no, l.id`, gl, id, r.StatementDate)
	if err != nil {
		return RecReport{}, fmt.Errorf("bank: reconciliation lines: %w", err)
	}
	defer rows.Close()
	rep.Lines, rep.Outstanding = make([]RecLine, 0), make([]RecLine, 0)
	for rows.Next() {
		var l RecLine
		var amt string
		var here, outstanding bool
		if err := rows.Scan(&l.LineID, &l.EntryID, &l.EntryNo, &l.FiscalYear, &l.Date, &l.Memo,
			&l.Source, &amt, &here, &outstanding, &l.ChequeNo); err != nil {
			return RecReport{}, err
		}
		l.Amount, _ = platform.NewMoneyFromString(amt)
		l.Cleared = here
		switch {
		case here:
			rep.Lines = append(rep.Lines, l)
		case outstanding:
			rep.Outstanding = append(rep.Outstanding, l)
			if l.Amount.Cmp(platform.ZeroMoney()) > 0 {
				rep.OutstandingDeposits = rep.OutstandingDeposits.Add(l.Amount)
			} else {
				rep.OutstandingPayments = rep.OutstandingPayments.Sub(l.Amount)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return RecReport{}, err
	}
	var book string
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(sum(l.debit - l.credit), 0)::text
		FROM gl.journal_lines l JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted'
		WHERE l.account_id = $1::uuid AND e.entry_date <= $2::date`, gl, r.StatementDate).Scan(&book); err != nil {
		return RecReport{}, fmt.Errorf("bank: book balance: %w", err)
	}
	rep.BookBalance, _ = platform.NewMoneyFromString(book)
	return rep, nil
}
