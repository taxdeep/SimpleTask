package bank

// Account management, the account register, voiding and the reversal guard
// (bank plan v0.14: B1, B2, B3, B5).

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
	"citus/modules/accounting/cheques"
)

// isUniqueViolation reports a PostgreSQL unique_violation (23505).
func isUniqueViolation(err error) bool {
	var se interface{ SQLState() string }
	return err != nil && errors.As(err, &se) && se.SQLState() == "23505"
}

// refuse is a coded bank error (an InputError, so every HTTP layer maps it
// to 422 with its own code).
func refuse(code, format string, args ...any) error {
	return gl_domain.Refuse("bank."+code, "bank: "+format, args...)
}

// reconciledGuard refuses to reverse an entry with a line the bank cleared
// in a completed reconciliation (B3): the money really moved, so undoing it
// in the books would leave them silently apart from the bank. Undo the
// reconciliation first. A tick in a reconciliation still in progress does
// not block: that statement is not settled yet.
//
// It also refuses an entry whose receipt was moved from undeposited funds to
// the bank by a deposit that still stands: reversing the receipt alone would
// leave undeposited funds short. Void the deposit first.
func reconciledGuard(ctx context.Context, tx platform.Tx, entryID string) error {
	if ok, err := glapi.TableExists(ctx, tx, "bank.cleared_lines"); err != nil || !ok {
		return err
	}
	var deposited string
	err := tx.QueryRowContext(ctx, `
		SELECT t.tx_date::text
		FROM bank.deposit_items d
		JOIN gl.journal_lines l ON l.id = d.journal_line_id
		JOIN bank.transactions t ON t.id = d.transaction_id
		WHERE l.entry_id = $1::uuid AND NOT d.released
		LIMIT 1`, entryID).Scan(&deposited)
	if err == nil {
		return refuse("receipt_deposited",
			"this receipt is part of the bank deposit of %s; void that deposit first", deposited)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("bank: deposited check: %w", err)
	}
	var date, name string
	err = tx.QueryRowContext(ctx, `
		SELECT r.statement_date::text,
		       COALESCE((SELECT g.name FROM gl.accounts g WHERE g.id = ba.gl_account_id), ba.name)
		FROM bank.cleared_lines c
		JOIN gl.journal_lines l ON l.id = c.journal_line_id
		JOIN bank.reconciliations r ON r.id = c.reconciliation_id
		JOIN bank.accounts ba ON ba.id = r.account_id
		WHERE l.entry_id = $1::uuid AND r.status = 'completed'
		ORDER BY r.statement_date DESC
		LIMIT 1`, entryID).Scan(&date, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("bank: reconciled check: %w", err)
	}
	return refuse("entry_reconciled",
		"this entry was reconciled on the %s statement of %s; undo that reconciliation before reversing or voiding it", date, name)
}

const accountSelect = `
		SELECT a.id::text,
		       -- The GL account's name wins: the chart may rename it too.
		       COALESCE((SELECT g.name FROM gl.accounts g WHERE g.id = a.gl_account_id), a.name),
		       a.account_number, a.currency, a.is_active,
		       a.opening_balance::text, a.gl_account_id::text,
		       COALESCE((SELECT g.code FROM gl.accounts g WHERE g.id = a.gl_account_id), ''),
		       COALESCE((
		           SELECT SUM(l.debit) - SUM(l.credit)
		           FROM gl.journal_lines l
		           JOIN gl.journal_entries e ON e.id = l.entry_id
		           WHERE l.company_id = a.company_id
		             AND l.account_id = a.gl_account_id
		             AND e.status = 'posted'
		       ), 0)::text,
		       a.kind, a.credit_limit::text, COALESCE(a.statement_day, 0),
		       -- Both only ever go up, so the sum changes when either does.
		       a.version + COALESCE((SELECT g.version FROM gl.accounts g WHERE g.id = a.gl_account_id), 0)
		FROM bank.accounts a`

func scanAccount(row interface{ Scan(...any) error }) (Account, error) {
	var a Account
	var opening, balance, limit string
	if err := row.Scan(&a.ID, &a.Name, &a.AccountNumber, &a.Currency,
		&a.IsActive, &opening, &a.GLEntryID, &a.GLCode, &balance,
		&a.Kind, &limit, &a.StatementDay, &a.Version); err != nil {
		return Account{}, err
	}
	a.CreditLimit, _ = platform.NewMoneyFromString(limit)
	a.OpeningBalance, _ = platform.NewMoneyFromString(opening)
	a.Balance, _ = platform.NewMoneyFromString(balance)
	return a, nil
}

// AccountByID returns one bank account, active or not.
func (s *Service) AccountByID(ctx context.Context, tx platform.Tx, id string) (Account, error) {
	if !isUUID(id) {
		return Account{}, refuse("account_not_found", "bank account %s not found", id)
	}
	a, err := scanAccount(tx.QueryRowContext(ctx, accountSelect+` WHERE a.id = $1::uuid`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, refuse("account_not_found", "bank account %s not found", id)
	}
	return a, err
}

// AccountUpdate is what may change on a bank account: its name and number,
// and a card's credit limit and statement day. Its kind, currency and GL
// account follow the ledger and do not change here.
type AccountUpdate struct {
	Name          string
	AccountNumber string
	CreditLimit   platform.Money
	StatementDay  int
	// Version is the one the edit started from; 0 does not check.
	Version int64
}

// UpdateAccount renames a bank account (its GL account takes the same name)
// or changes its number.
func (s *Service) UpdateAccount(ctx context.Context, tx platform.Tx, id string, in AccountUpdate) (Account, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return Account{}, refuse("name_required", "a bank account needs a name")
	}
	gl, err := lockAccount(ctx, tx, id)
	if err != nil {
		return Account{}, err
	}
	cur, err := s.AccountByID(ctx, tx, id)
	if err != nil {
		return Account{}, err
	}
	if in.Version != 0 && in.Version != cur.Version {
		return Account{}, refuse("version_conflict", "%s was changed by someone else; reload it", cur.Name)
	}
	if err := checkCardFields(cur.Kind, in.CreditLimit, in.StatementDay); err != nil {
		return Account{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE bank.accounts SET name = $2, account_number = $3, credit_limit = $4,
		       statement_day = NULLIF($5, 0), version = version + 1
		WHERE id = $1::uuid`, id, in.Name, strings.TrimSpace(in.AccountNumber),
		in.CreditLimit.String(), in.StatementDay); err != nil {
		if isUniqueViolation(err) {
			return Account{}, refuse("account_exists", "a bank account named %s already exists", in.Name)
		}
		return Account{}, fmt.Errorf("bank: update account: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE gl.accounts SET name = $2, version = version + 1 WHERE id = $1::uuid`, gl, in.Name); err != nil {
		return Account{}, fmt.Errorf("bank: rename gl account: %w", err)
	}
	return s.AccountByID(ctx, tx, id)
}

// DeactivateAccount retires a bank account and its GL account. Refused
// while it has a balance (an inactive account takes no postings, so the
// balance could never be cleared), a reconciliation in progress, a system
// role (the default cash account) or a module setting pointing at it.
func (s *Service) DeactivateAccount(ctx context.Context, tx platform.Tx, id string) (Account, error) {
	gl, err := lockAccount(ctx, tx, id)
	if err != nil {
		return Account{}, err
	}
	acc, err := s.AccountByID(ctx, tx, id)
	if err != nil {
		return Account{}, err
	}
	if !acc.IsActive {
		return acc, nil
	}
	if !acc.Balance.IsZero() {
		return Account{}, refuse("account_has_balance",
			"%s has a balance of %s %s; transfer it out before deactivating the account", acc.Name, acc.Balance, acc.Currency)
	}
	var drafts int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM bank.reconciliations
		WHERE account_id = $1::uuid AND status = 'draft'`, id).Scan(&drafts); err != nil {
		return Account{}, err
	}
	if drafts > 0 {
		return Account{}, refuse("recon_in_progress", "%s has a reconciliation in progress; finish or discard it first", acc.Name)
	}
	for _, r := range glapi.Roles {
		code, err := glapi.RoleCode(ctx, tx, r.Role)
		if err != nil {
			return Account{}, err
		}
		if code == acc.GLCode {
			return Account{}, refuse("account_system",
				"%s (%s) is the %s account; choose another one under Chart of accounts › System accounts first", acc.Name, acc.GLCode, r.Role)
		}
	}
	refs, err := glapi.AccountReferences(ctx, tx, acc.GLCode)
	if err != nil {
		return Account{}, err
	}
	if len(refs) > 0 {
		return Account{}, refuse("account_referenced", "%s (%s) is used by: %s", acc.Name, acc.GLCode, strings.Join(refs, "; "))
	}
	if err := setActive(ctx, tx, id, gl, false); err != nil {
		return Account{}, err
	}
	return s.AccountByID(ctx, tx, id)
}

// ReactivateAccount puts a retired bank account (and its GL account) back.
func (s *Service) ReactivateAccount(ctx context.Context, tx platform.Tx, id string) (Account, error) {
	gl, err := lockAccount(ctx, tx, id)
	if err != nil {
		return Account{}, err
	}
	if err := setActive(ctx, tx, id, gl, true); err != nil {
		return Account{}, err
	}
	return s.AccountByID(ctx, tx, id)
}

func setActive(ctx context.Context, tx platform.Tx, id, gl string, active bool) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE bank.accounts SET is_active = $2, version = version + 1 WHERE id = $1::uuid`, id, active); err != nil {
		if isUniqueViolation(err) {
			return refuse("account_exists", "another bank account already has this name")
		}
		return fmt.Errorf("bank: set account active: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE gl.accounts SET is_active = $2, version = version + 1 WHERE id = $1::uuid`, gl, active); err != nil {
		return fmt.Errorf("bank: set gl account active: %w", err)
	}
	return nil
}

// RegisterLine is one line of a bank account's register: a ledger line on
// its GL account, whatever posted it (a bank transaction, an AR receipt, an
// AP payment, a journal entry, a reconciliation adjustment).
type RegisterLine struct {
	LineID     string         `json:"line_id"`
	EntryID    string         `json:"entry_id"`
	EntryNo    int            `json:"entry_no"`
	FiscalYear int            `json:"fiscal_year"`
	Date       string         `json:"date"`
	Source     string         `json:"source"`    // bank, ar, ap, gl (""), payroll…
	SourceID   string         `json:"source_id"` // document number where the module records one
	EntryType  string         `json:"entry_type"`
	Memo       string         `json:"memo"`
	Party      string         `json:"party"`
	Deposit    platform.Money `json:"deposit"`
	Withdrawal platform.Money `json:"withdrawal"`
	// Balance is the running balance after this line (account currency).
	Balance platform.Money `json:"balance"`
	// Cleared: "R" reconciled (a completed statement), "C" ticked in the
	// reconciliation in progress, "" not cleared.
	Cleared string `json:"cleared"`
	// TxID / TxStatus: the bank transaction behind the line, if any
	// (posted, or void for both the original and its reversal).
	TxID     string `json:"tx_id"`
	TxStatus string `json:"tx_status"`
	// TxKind: entry, transfer or deposit.
	TxKind string `json:"tx_kind"`
	// DocNo is the bank transaction's own number (DEP-000001).
	DocNo string `json:"doc_no"`
	// ChequeNo is the cheque that took the money out, "" for none.
	ChequeNo string `json:"cheque_no"`
}

// chequeNoSQL is the number of the cheque behind ledger line l of entry e.
const chequeNoSQL = `COALESCE((SELECT q.number FROM bank.cheques q
		        WHERE q.gl_entry_id = e.id AND q.gl_account_id = l.account_id LIMIT 1), '')`

// Register lists a bank account's ledger lines, newest first, with a running
// balance (B1): the lines add up to the account balance by construction.
func (s *Service) Register(ctx context.Context, tx platform.Tx, accountID string) ([]RegisterLine, error) {
	acc, err := s.AccountByID(ctx, tx, accountID)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT l.id::text, e.id::text, e.entry_no, e.fiscal_year, e.entry_date::text,
		       e.source_module, e.source_id, e.entry_type::text,
		       COALESCE(NULLIF(bt.description, ''), e.memo),
		       COALESCE(p.name, ''),
		       l.debit::text, l.credit::text,
		       (sum(l.debit - l.credit) OVER (ORDER BY e.entry_date, e.entry_no, l.id
		            ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW))::text,
		       CASE r.status WHEN 'completed' THEN 'R' WHEN 'draft' THEN 'C' ELSE '' END,
		       COALESCE(bt.id::text, ''), COALESCE(bt.status, ''), COALESCE(bt.kind, ''),
		       COALESCE(bt.doc_no, ''),
		       `+chequeNoSQL+`
		FROM gl.journal_lines l
		JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted'
		LEFT JOIN parties.parties p ON p.id = l.contact_id
		LEFT JOIN bank.cleared_lines c ON c.journal_line_id = l.id
		LEFT JOIN bank.reconciliations r ON r.id = c.reconciliation_id
		LEFT JOIN bank.transactions bt ON bt.gl_entry_id = e.id OR bt.void_entry_id = e.id
		WHERE l.account_id = $1::uuid
		  -- An exchange revaluation moves no money (gl migration 0011).
		  AND (l.debit <> 0 OR l.credit <> 0)
		ORDER BY e.entry_date DESC, e.entry_no DESC, l.id DESC`, acc.GLEntryID)
	if err != nil {
		return nil, fmt.Errorf("bank: register: %w", err)
	}
	defer rows.Close()
	out := make([]RegisterLine, 0)
	for rows.Next() {
		var l RegisterLine
		var dr, cr, bal string
		if err := rows.Scan(&l.LineID, &l.EntryID, &l.EntryNo, &l.FiscalYear, &l.Date,
			&l.Source, &l.SourceID, &l.EntryType, &l.Memo, &l.Party, &dr, &cr, &bal,
			&l.Cleared, &l.TxID, &l.TxStatus, &l.TxKind, &l.DocNo, &l.ChequeNo); err != nil {
			return nil, err
		}
		l.Deposit, _ = platform.NewMoneyFromString(dr)
		l.Withdrawal, _ = platform.NewMoneyFromString(cr)
		l.Balance, _ = platform.NewMoneyFromString(bal)
		out = append(out, l)
	}
	return out, rows.Err()
}

// VoidTransaction voids a bank transaction (B2): its GL entry is reversed on
// the transaction's own date and the row is marked void. A transaction the
// bank cleared in a completed reconciliation is refused (the guard); a tick
// in the reconciliation in progress is removed. The cancelled pair is left
// out of reconciliation, since the two lines net to zero.
func (s *Service) VoidTransaction(ctx context.Context, tx platform.Tx, id string) (Transaction, error) {
	if !isUUID(id) {
		return Transaction{}, refuse("tx_not_found", "bank transaction %s not found", id)
	}
	var accountID, toAccountID, kind, status, entry, date, desc, docNo string
	err := tx.QueryRowContext(ctx, `
		SELECT account_id::text, COALESCE(to_account_id::text, ''), kind, status,
		       COALESCE(gl_entry_id::text, ''), tx_date::text, description, doc_no
		FROM bank.transactions WHERE id = $1::uuid FOR UPDATE`, id).
		Scan(&accountID, &toAccountID, &kind, &status, &entry, &date, &desc, &docNo)
	if errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, refuse("tx_not_found", "bank transaction %s not found", id)
	}
	if err != nil {
		return Transaction{}, fmt.Errorf("bank: read transaction: %w", err)
	}
	if status != "posted" || entry == "" {
		return Transaction{}, refuse("tx_not_posted", "this transaction is already void")
	}
	// Same lock order as reconciliation: the account(s) first.
	locks := []string{accountID}
	if toAccountID != "" {
		locks = append(locks, toAccountID)
	}
	if err := lockAccounts(ctx, tx, locks...); err != nil {
		return Transaction{}, err
	}
	if err := reconciledGuard(ctx, tx, entry); err != nil {
		return Transaction{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM bank.cleared_lines c
		USING gl.journal_lines l, bank.reconciliations r
		WHERE c.journal_line_id = l.id AND l.entry_id = $1::uuid
		  AND r.id = c.reconciliation_id AND r.status = 'draft'`, entry); err != nil {
		return Transaction{}, fmt.Errorf("bank: untick voided lines: %w", err)
	}
	rev, err := s.eng.GL().Poster().Reverse(ctx, tx, glapi.ReverseRequest{
		IdempotencyKey: "bank:void:" + id,
		EntryID:        entry,
		ReverseDate:    platform.Date(date),
		Reason:         "Void bank " + kind + " " + desc,
		Source:         glapi.SourceRef{Module: "bank", ID: "void " + docNo},
	})
	if err != nil {
		return Transaction{}, err
	}
	// Its cheque is void but keeps its number; a pay cheque it had paid is
	// waiting again.
	if err := cheques.Void(ctx, tx, cheques.Doc{Source: cheques.SourceBank, ID: id}); err != nil {
		return Transaction{}, err
	}
	if err := cheques.Unlink(ctx, tx, entry); err != nil {
		return Transaction{}, err
	}
	// A voided deposit gives its receipts back to undeposited funds.
	if kind == "deposit" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE bank.deposit_items SET released = TRUE WHERE transaction_id = $1::uuid`, id); err != nil {
			return Transaction{}, fmt.Errorf("bank: release deposit items: %w", err)
		}
	}
	t, err := scanTx(tx.QueryRowContext(ctx, `
		UPDATE bank.transactions
		SET status = 'void', void_entry_id = $2::uuid, voided_at = now(),
		    voided_by = NULLIF($3, '')::uuid, version = version + 1
		WHERE id = $1::uuid
		RETURNING `+txColumns,
		id, rev.EntryID, string(tx.UserID())))
	if err != nil {
		return Transaction{}, fmt.Errorf("bank: mark void: %w", err)
	}
	return t, nil
}
