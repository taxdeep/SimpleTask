package bank

// Split transactions, transfers between bank accounts and bank deposits of
// undeposited funds (bank plan v0.15: B10, B6, B7). All three are rows of
// bank.transactions (kind entry / transfer / deposit), so voiding, the
// register and reconciliation treat them alike.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"citus/core/contracts"
	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// SplitLine is one counter line of a bank entry: Amount is signed like the
// transaction (+ money in, - money out) and includes the tax of TaxCode.
type SplitLine struct {
	Account string         `json:"account"`
	Amount  platform.Money `json:"amount"`
	TaxCode string         `json:"tax_code"`
	Memo    string         `json:"memo"`
}

func absMoney(m platform.Money) platform.Money {
	if m.Cmp(platform.ZeroMoney()) < 0 {
		return platform.ZeroMoney().Sub(m)
	}
	return m
}

// splitLines returns the counter lines of an entry and their signed total:
// the request's Lines, or its single counter account.
func splitLines(in TransactionInput) ([]SplitLine, platform.Money, error) {
	if len(in.Lines) == 0 {
		code := strings.TrimSpace(in.CounterAccount)
		if code == "" {
			return nil, platform.Money{}, refuse("counter_required", "choose the counter account")
		}
		return []SplitLine{{Account: code, Amount: in.Amount, TaxCode: strings.TrimSpace(in.TaxCode)}}, in.Amount, nil
	}
	out := make([]SplitLine, 0, len(in.Lines))
	total := platform.ZeroMoney()
	for i, l := range in.Lines {
		l.Account = strings.TrimSpace(l.Account)
		l.TaxCode = strings.TrimSpace(l.TaxCode)
		l.Memo = strings.TrimSpace(l.Memo)
		if l.Account == "" {
			return nil, platform.Money{}, refuse("counter_required", "line %d: choose the counter account", i+1)
		}
		if l.Amount.IsZero() {
			return nil, platform.Money{}, refuse("amount_required", "line %d: enter an amount", i+1)
		}
		total = total.Add(l.Amount)
		out = append(out, l)
	}
	if total.IsZero() {
		return nil, platform.Money{}, refuse("amount_required", "the lines add up to zero")
	}
	if !in.Amount.IsZero() && !in.Amount.Equal(total) {
		return nil, platform.Money{}, refuse("split_mismatch", "the lines add up to %s, not %s", total.String(), in.Amount.String())
	}
	return out, total, nil
}

// counterLines are the ledger lines of one counter line: the whole amount,
// or with a tax code its net and the tax components. Money in credits the
// counter account (and the output tax), money out debits it (and the
// recoverable input tax; a non-recoverable tax is cost on the counter
// account).
func (s *Service) counterLines(ctx context.Context, tx platform.Tx, sl SplitLine, rate platform.Money, currency string, date platform.Date) ([]glapi.Line, error) {
	deposit := sl.Amount.Cmp(platform.ZeroMoney()) > 0
	abs := absMoney(sl.Amount)
	if sl.TaxCode == "" {
		return []glapi.Line{fxLine(sl.Account, abs, rate, !deposit, currency, "")}, nil
	}
	calc, err := s.eng.Tax()
	if err != nil {
		return nil, fmt.Errorf("bank: tax code %s but no tax calculator: %w", sl.TaxCode, err)
	}
	res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{Amount: abs, TaxCodeID: sl.TaxCode, Date: date, Inclusive: true})
	if err != nil {
		return nil, err
	}
	lines := []glapi.Line{fxLine(sl.Account, res.Net, rate, !deposit, currency, sl.TaxCode)}
	for _, tl := range res.Lines {
		if tl.Amount.IsZero() {
			continue
		}
		if deposit {
			acct := tl.SalesAccount
			if acct == "" {
				if acct, err = glapi.RoleCode(ctx, tx, glapi.RoleSalesTax); err != nil {
					return nil, err
				}
			}
			lines = append(lines, fxLine(acct, tl.Amount, rate, false, currency, tl.Code))
			continue
		}
		if !tl.RecoverableAmount.IsZero() {
			acct := tl.PurchaseAccount
			if acct == "" {
				if acct, err = glapi.RoleCode(ctx, tx, glapi.RolePurchaseTax); err != nil {
					return nil, err
				}
			}
			lines = append(lines, fxLine(acct, tl.RecoverableAmount, rate, true, currency, tl.Code))
		}
		if !tl.NonRecoverableAmount.IsZero() {
			lines = append(lines, fxLine(sl.Account, tl.NonRecoverableAmount, rate, true, currency, tl.Code))
		}
	}
	return lines, nil
}

// txColumns / scanTx read a bank.transactions row.
const txColumns = `id::text, account_id::text, tx_date::text, description, amount::text,
	status, COALESCE(gl_entry_id::text, ''), tax_code, kind, reference,
	COALESCE(to_account_id::text, ''), COALESCE(to_amount::text, ''), fx_amount::text, doc_no`

func scanTx(row interface{ Scan(...any) error }) (Transaction, error) {
	var t Transaction
	var amount, toAmount, fx string
	if err := row.Scan(&t.ID, &t.AccountID, &t.Date, &t.Description, &amount, &t.Status,
		&t.GLEntryID, &t.TaxCode, &t.Kind, &t.Reference, &t.ToAccountID, &toAmount, &fx, &t.DocNo); err != nil {
		return Transaction{}, err
	}
	t.Amount, _ = platform.NewMoneyFromString(amount)
	t.FXAmount, _ = platform.NewMoneyFromString(fx)
	if toAmount != "" {
		m, _ := platform.NewMoneyFromString(toAmount)
		t.ToAmount = &m
	}
	return t, nil
}

type txRow struct {
	kind, docNo, accountID, toAccountID, desc, entryID, idemKey, taxCode, reference string
	date                                                                            platform.Date
	amount, fx                                                                      platform.Money
	toAmount                                                                        *platform.Money
}

var errDuplicate = refuse("duplicate", "this request was already recorded, with different contents or since voided")

func insertTx(ctx context.Context, tx platform.Tx, r txRow) (Transaction, error) {
	toAmount := ""
	if r.toAmount != nil {
		toAmount = r.toAmount.String()
	}
	fx := r.fx
	if fx.Decimal().IsZero() {
		fx = platform.ZeroMoney()
	}
	t, err := scanTx(tx.QueryRowContext(ctx, `
		INSERT INTO bank.transactions (company_id, account_id, tx_date, description, amount, status,
			gl_entry_id, idempotency_key, created_by, tax_code, kind, reference,
			to_account_id, to_amount, fx_amount, doc_no)
		VALUES ($1, $2::uuid, $3, $4, $5, 'posted', $6::uuid, NULLIF($7,''), NULLIF($8,'')::uuid,
			$9, $10, $11, NULLIF($12,'')::uuid, NULLIF($13,'')::numeric, $14, $15)
		RETURNING `+txColumns,
		string(tx.CompanyID()), r.accountID, string(r.date), r.desc, r.amount.String(),
		r.entryID, r.idemKey, string(tx.UserID()), r.taxCode, r.kind, r.reference,
		r.toAccountID, toAmount, fx.String(), r.docNo))
	if isUniqueViolation(err) {
		return Transaction{}, errDuplicate
	}
	if err != nil {
		return Transaction{}, fmt.Errorf("bank: insert transaction: %w", err)
	}
	return t, nil
}

// lockAccounts locks bank accounts in id order (no deadlock between two
// transfers in opposite directions).
func lockAccounts(ctx context.Context, tx platform.Tx, ids ...string) error {
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	for i, id := range sorted {
		if i > 0 && id == sorted[i-1] {
			continue
		}
		if _, err := lockAccount(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

// TransferInput moves money between two bank accounts (B6).
type TransferInput struct {
	FromAccountID string
	ToAccountID   string
	Date          platform.Date
	// Amount leaves the from account, in its currency (> 0).
	Amount platform.Money
	// ToAmount reaches the to account, in its currency: required when the
	// currencies differ; for the same currency it is Amount.
	ToAmount    platform.Money
	Description string
	Reference   string
	IdemKey     string
}

// Transfer posts a transfer: credit the from account, debit the to account,
// each foreign side at its day rate; a base-currency difference between the
// two (the bank's exchange spread) goes to the exchange gain / loss account.
func (s *Service) Transfer(ctx context.Context, tx platform.Tx, in TransferInput) (Transaction, error) {
	switch {
	case in.FromAccountID == "" || in.ToAccountID == "":
		return Transaction{}, refuse("account_required", "choose both bank accounts")
	case in.FromAccountID == in.ToAccountID:
		return Transaction{}, refuse("transfer_same_account", "a transfer needs two different accounts")
	case in.Amount.Cmp(platform.ZeroMoney()) <= 0:
		return Transaction{}, refuse("amount_required", "enter the amount to transfer")
	case in.Date == "":
		return Transaction{}, refuse("date_required", "enter a date")
	case in.IdemKey == "":
		return Transaction{}, refuse("idempotency_required", "idempotency_key required")
	}
	if !isUUID(in.FromAccountID) || !isUUID(in.ToAccountID) {
		return Transaction{}, refuse("account_not_found", "bank account not found")
	}
	prev, err := recorded(ctx, tx, "transfer", in.IdemKey)
	if err != nil {
		return Transaction{}, err
	}
	if err := lockAccounts(ctx, tx, in.FromAccountID, in.ToAccountID); err != nil {
		return Transaction{}, err
	}
	from, err := s.AccountByID(ctx, tx, in.FromAccountID)
	if err != nil {
		return Transaction{}, err
	}
	to, err := s.AccountByID(ctx, tx, in.ToAccountID)
	if err != nil {
		return Transaction{}, err
	}
	if !from.IsActive || !to.IsActive {
		return Transaction{}, refuse("account_inactive", "an inactive bank account takes no transfers")
	}
	if from.Currency == to.Currency {
		if in.ToAmount.IsZero() {
			in.ToAmount = in.Amount
		}
		if !in.ToAmount.Equal(in.Amount) {
			return Transaction{}, refuse("transfer_amount_mismatch", "both accounts are in %s: the amounts must be equal", from.Currency)
		}
	} else if in.ToAmount.Cmp(platform.ZeroMoney()) <= 0 {
		return Transaction{}, refuse("to_amount_required", "enter the %s amount received", to.Currency)
	}

	rateFrom, err := s.rate(ctx, tx, from.Currency, in.Date, platform.ZeroMoney())
	if err != nil {
		return Transaction{}, err
	}
	rateTo, err := s.rate(ctx, tx, to.Currency, in.Date, platform.ZeroMoney())
	if err != nil {
		return Transaction{}, err
	}
	debit := fxLine(to.GLCode, in.ToAmount, rateTo, true, to.Currency, "")
	credit := fxLine(from.GLCode, in.Amount, rateFrom, false, from.Currency, "")
	lines := []glapi.Line{debit, credit}
	// + gain: the base value received exceeds the base value paid.
	fx := debit.BaseDebit.Sub(credit.BaseCredit)
	if !fx.IsZero() {
		base, err := glapi.BaseCurrency(ctx, tx)
		if err != nil {
			return Transaction{}, err
		}
		code, err := glapi.RoleCode(ctx, tx, glapi.RoleFXGainLoss)
		if err != nil {
			return Transaction{}, err
		}
		one := platform.NewMoneyFromInt(1)
		l := glapi.Line{AccountCode: code, Currency: base, Rate: one}
		if fx.Cmp(platform.ZeroMoney()) > 0 {
			l.Credit, l.BaseCredit = fx, fx
		} else {
			l.Debit, l.BaseDebit = absMoney(fx), absMoney(fx)
		}
		lines = append(lines, l)
	}
	memo := "Transfer " + from.Name + " → " + to.Name
	if d := strings.TrimSpace(in.Description); d != "" {
		memo += " " + d
	}
	docNo, err := takeNumber(ctx, tx, "transfer", in.Date, prev)
	if err != nil {
		return Transaction{}, err
	}
	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: in.IdemKey,
		Source:         glapi.SourceRef{Module: "bank", ID: docNo},
		EntryDate:      in.Date,
		EntryType:      glapi.EntryNormal,
		Memo:           memo,
		Lines:          lines,
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("bank: post transfer: %w", prev.sameAs(err))
	}
	if prev != nil {
		return *prev, nil
	}
	desc := strings.TrimSpace(in.Description)
	if desc == "" {
		desc = "Transfer to " + to.Name
	}
	toAmount := in.ToAmount
	return insertTx(ctx, tx, txRow{
		kind: "transfer", docNo: docNo, accountID: from.ID, toAccountID: to.ID, desc: desc,
		date: in.Date, amount: platform.ZeroMoney().Sub(in.Amount), toAmount: &toAmount, fx: fx,
		entryID: post.EntryID, idemKey: in.IdemKey, reference: strings.TrimSpace(in.Reference),
	})
}

// UndepositedItem is a receipt waiting in undeposited funds: a debit line
// on that account not yet in a live bank deposit (and not reversed).
type UndepositedItem struct {
	LineID     string         `json:"line_id"`
	EntryID    string         `json:"entry_id"`
	EntryNo    int            `json:"entry_no"`
	FiscalYear int            `json:"fiscal_year"`
	Date       string         `json:"date"`
	Source     string         `json:"source"`
	Memo       string         `json:"memo"`
	Party      string         `json:"party"`
	Currency   string         `json:"currency"`
	Amount     platform.Money `json:"amount"`
	BaseAmount platform.Money `json:"base_amount"`

	rate, contactID string
}

// undepositedAccount is the code and id of the undeposited funds account.
func undepositedAccount(ctx context.Context, tx platform.Tx) (code, id string, err error) {
	code, err = glapi.RoleCode(ctx, tx, glapi.RoleUndepositedFunds)
	if err != nil {
		return "", "", err
	}
	err = tx.QueryRowContext(ctx, `SELECT id::text FROM gl.accounts WHERE company_id = $1 AND code = $2`,
		string(tx.CompanyID()), code).Scan(&id)
	if err != nil {
		if isNoRows(err) {
			return code, "", nil
		}
		return "", "", fmt.Errorf("bank: undeposited funds account: %w", err)
	}
	return code, id, nil
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

// undepositedQuery lists the open receipts; $1 the account id, $2 an
// optional line id filter (NULL = all).
const undepositedQuery = `
	SELECT l.id::text, e.id::text, e.entry_no, e.fiscal_year, e.entry_date::text,
	       e.source_module, e.memo, COALESCE(p.name, ''), l.currency,
	       l.debit::text, l.base_debit::text, l.fx_rate::text, COALESCE(l.contact_id::text, '')
	FROM gl.journal_lines l
	JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted'
	LEFT JOIN parties.parties p ON p.id = l.contact_id
	WHERE l.account_id = $1::uuid AND l.debit > 0
	  AND e.reverses_id IS NULL
	  AND NOT EXISTS (SELECT 1 FROM gl.journal_entries r WHERE r.reverses_id = e.id)
	  AND NOT EXISTS (SELECT 1 FROM bank.deposit_items d
	                  WHERE d.journal_line_id = l.id AND NOT d.released)
	  AND ($2::uuid[] IS NULL OR l.id = ANY($2::uuid[]))
	ORDER BY e.entry_date, e.fiscal_year, e.entry_no, l.id`

func queryUndeposited(ctx context.Context, tx platform.Tx, accountID string, lineIDs []string) ([]UndepositedItem, error) {
	var filter any
	if lineIDs != nil {
		filter = lineIDs
	}
	rows, err := tx.QueryContext(ctx, undepositedQuery, accountID, filter)
	if err != nil {
		return nil, fmt.Errorf("bank: undeposited funds: %w", err)
	}
	defer rows.Close()
	out := make([]UndepositedItem, 0)
	for rows.Next() {
		var it UndepositedItem
		var amt, base string
		if err := rows.Scan(&it.LineID, &it.EntryID, &it.EntryNo, &it.FiscalYear, &it.Date,
			&it.Source, &it.Memo, &it.Party, &it.Currency, &amt, &base, &it.rate, &it.contactID); err != nil {
			return nil, err
		}
		it.Amount, _ = platform.NewMoneyFromString(amt)
		it.BaseAmount, _ = platform.NewMoneyFromString(base)
		out = append(out, it)
	}
	return out, rows.Err()
}

// Undeposited lists the receipts held in undeposited funds, oldest first.
func (s *Service) Undeposited(ctx context.Context, tx platform.Tx) ([]UndepositedItem, error) {
	_, id, err := undepositedAccount(ctx, tx)
	if err != nil || id == "" {
		return []UndepositedItem{}, err
	}
	return queryUndeposited(ctx, tx, id, nil)
}

// DepositInput deposits receipts held in undeposited funds to a bank
// account in one amount (B7).
type DepositInput struct {
	AccountID   string
	Date        platform.Date
	LineIDs     []string
	Description string
	Reference   string
	IdemKey     string
}

// Deposit posts a bank deposit: debit the bank account with the total,
// credit undeposited funds with each receipt at its own amounts (so the
// account clears exactly, also in the base currency). The receipts must be
// in the bank account's currency.
func (s *Service) Deposit(ctx context.Context, tx platform.Tx, in DepositInput) (Transaction, error) {
	switch {
	case in.AccountID == "":
		return Transaction{}, refuse("account_required", "choose a bank account")
	case len(in.LineIDs) == 0:
		return Transaction{}, refuse("deposit_empty", "choose the receipts to deposit")
	case in.Date == "":
		return Transaction{}, refuse("date_required", "enter a date")
	case in.IdemKey == "":
		return Transaction{}, refuse("idempotency_required", "idempotency_key required")
	}
	for _, id := range in.LineIDs {
		if !isUUID(id) {
			return Transaction{}, refuse("deposit_item_unavailable", "receipt line %s is not in undeposited funds", id)
		}
	}
	if prev, err := recorded(ctx, tx, "deposit", in.IdemKey); err != nil {
		return Transaction{}, err
	} else if prev != nil {
		return sameDeposit(ctx, tx, *prev, in)
	}
	if _, err := lockAccount(ctx, tx, in.AccountID); err != nil {
		return Transaction{}, err
	}
	acc, err := s.AccountByID(ctx, tx, in.AccountID)
	if err != nil {
		return Transaction{}, err
	}
	if !acc.IsActive {
		return Transaction{}, refuse("account_inactive", "this bank account is inactive; reactivate it first")
	}
	if acc.Kind == KindCreditCard {
		return Transaction{}, refuse("deposit_to_card", "receipts are deposited to a bank account, not a credit card")
	}
	udCode, udID, err := undepositedAccount(ctx, tx)
	if err != nil {
		return Transaction{}, err
	}
	if udID == "" {
		return Transaction{}, refuse("no_undeposited_account", "the chart has no undeposited funds account (%s)", udCode)
	}
	// A receipt being voided right now is waited for, then found gone.
	if err := lockLines(ctx, tx, `SELECT DISTINCT entry_id::text FROM gl.journal_lines WHERE id = ANY($1::uuid[])`, in.LineIDs); err != nil {
		return Transaction{}, err
	}
	items, err := queryUndeposited(ctx, tx, udID, in.LineIDs)
	if err != nil {
		return Transaction{}, err
	}
	if len(items) != len(dedupe(in.LineIDs)) {
		return Transaction{}, refuse("deposit_item_unavailable", "some receipts are no longer in undeposited funds (deposited or voided); reload")
	}
	var lines []glapi.Line
	total, base := platform.ZeroMoney(), platform.ZeroMoney()
	for _, it := range items {
		if it.Currency != acc.Currency {
			return Transaction{}, refuse("deposit_currency", "a %s receipt cannot be deposited to a %s account", it.Currency, acc.Currency)
		}
		rate, _ := platform.NewMoneyFromString(it.rate)
		lines = append(lines, glapi.Line{AccountCode: udCode, Credit: it.Amount, BaseCredit: it.BaseAmount,
			Currency: it.Currency, Rate: rate, ContactID: it.contactID})
		total, base = total.Add(it.Amount), base.Add(it.BaseAmount)
	}
	rate, _ := platform.NewMoneyFromString(items[0].rate)
	lines = append(lines, glapi.Line{AccountCode: acc.GLCode, Debit: total, BaseDebit: base,
		Currency: acc.Currency, Rate: rate})
	desc := strings.TrimSpace(in.Description)
	if desc == "" {
		desc = fmt.Sprintf("Deposit (%d)", len(items))
	}
	docNo, err := takeNumber(ctx, tx, "deposit", in.Date, nil)
	if err != nil {
		return Transaction{}, err
	}
	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: in.IdemKey,
		Source:         glapi.SourceRef{Module: "bank", ID: docNo},
		EntryDate:      in.Date,
		EntryType:      glapi.EntryNormal,
		Memo:           "Bank deposit " + desc,
		Lines:          lines,
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("bank: post deposit: %w", err)
	}
	t, err := insertTx(ctx, tx, txRow{
		kind: "deposit", docNo: docNo, accountID: acc.ID, desc: desc, date: in.Date, amount: total,
		entryID: post.EntryID, idemKey: in.IdemKey, reference: strings.TrimSpace(in.Reference),
	})
	if err != nil {
		return Transaction{}, err
	}
	for _, it := range items {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO bank.deposit_items (company_id, transaction_id, journal_line_id, amount)
			VALUES ($1, $2::uuid, $3::uuid, $4)`,
			string(tx.CompanyID()), t.ID, it.LineID, it.Amount.String()); err != nil {
			if isUniqueViolation(err) {
				return Transaction{}, refuse("deposit_item_unavailable", "a receipt was deposited meanwhile; reload")
			}
			return Transaction{}, fmt.Errorf("bank: deposit item: %w", err)
		}
	}
	return t, nil
}

// lockLines locks the journal entries a query returns (glapi.LockEntries).
func lockLines(ctx context.Context, tx platform.Tx, query string, arg any) error {
	rows, err := tx.QueryContext(ctx, query, arg)
	if err != nil {
		return fmt.Errorf("bank: entries to lock: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	return glapi.LockEntries(ctx, tx, ids...)
}

// sameDeposit returns the deposit a request already made, when it asks for
// the same receipts on the same day to the same account. Its receipts are no
// longer in undeposited funds, so it cannot be worked out again to compare.
func sameDeposit(ctx context.Context, tx platform.Tx, prev Transaction, in DepositInput) (Transaction, error) {
	ids := dedupe(in.LineIDs)
	var all, asked int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*), count(*) FILTER (WHERE journal_line_id::text = ANY($2))
		FROM bank.deposit_items WHERE transaction_id = $1::uuid`, prev.ID, lower(ids)).Scan(&all, &asked); err != nil {
		return Transaction{}, fmt.Errorf("bank: read deposit: %w", err)
	}
	if prev.AccountID != strings.ToLower(in.AccountID) || prev.Date != in.Date || all != len(ids) || asked != len(ids) {
		return Transaction{}, errDuplicate
	}
	return prev, nil
}

func lower(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = strings.ToLower(id)
	}
	return out
}

func dedupe(ids []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// ListTransfers lists the transfers between bank accounts, newest first.
func (s *Service) ListTransfers(ctx context.Context, tx platform.Tx) ([]Transaction, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT `+txColumns+`
		FROM bank.transactions
		WHERE company_id = $1 AND kind = 'transfer'
		ORDER BY tx_date DESC, created_at DESC
		LIMIT 200`, string(tx.CompanyID()))
	if err != nil {
		return nil, fmt.Errorf("bank: list transfers: %w", err)
	}
	defer rows.Close()
	out := make([]Transaction, 0)
	for rows.Next() {
		t, err := scanTx(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
