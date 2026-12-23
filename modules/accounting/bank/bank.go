// Package bank owns bank accounts and their transactions. Each bank account is
// backed by a gl.accounts row with control_module='bank': the bank module
// maintains it, but any source may post to it (a manual entry, say), and the
// balance and reconciliation read the ledger lines. A transaction is
// recorded in bank.transactions AND posted to GL through gl.Poster (ADR D10):
//   - deposit  (+) -> debit bank asset, credit a clearing/other account
//   - withdraw (-) -> credit bank asset, debit a clearing/other account
//
// The module never writes gl rows itself; it posts through the engine so the
// bank balance reconciles with the ledger.
package bank

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"citus/core/engineapi"
	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
	bankmig "citus/modules/accounting/bank/migrations"
	"citus/modules/accounting/cheques"
)

// GL account codes used by the bank module.
const (
	// BankAccountCodeBase is the first code allocated to a dedicated bank asset
	// account. Each new bank account takes the next free code from 1010 upward,
	// so bank balances never mix with the generic cash account (1000) that AR/AP
	// receipts and payments post to.
	BankAccountCodeBase = 1010
	// CardAccountCodeBase is the first code of a credit card's liability
	// account (2010–2099; 2100 is the AP control account).
	CardAccountCodeBase = 2010
	// DefaultOpeningEquity is the default of the opening-balance-equity role
	// (glapi.RoleOpeningEquity), credited when a bank account is created with
	// a non-zero opening balance. Opening balances are kept apart from
	// retained earnings until the books are reconciled (QuickBooks' Opening
	// Balance Equity); the company's own account comes from the role.
	DefaultOpeningEquity = "3900"
)

// Module returns the bank functional module.
func Module() engineapi.Module { return bankModule{} }

type bankModule struct{}

func (bankModule) Name() string { return "bank" }

func (bankModule) Migrations() fs.FS { return bankmig.FS }

func (bankModule) Permissions() []platform.Permission {
	return []platform.Permission{
		{Key: "bank.account.read", Description: "Read bank accounts"},
		{Key: "bank.account.write", Description: "Create bank accounts"},
		{Key: "bank.tx.post", Description: "Record and post bank transactions"},
	}
}

func (bankModule) Register(reg engineapi.Registrar) error {
	_ = reg
	// The chart asks before deactivating or retyping an account a
	// reconciliation in progress will post its adjustments to.
	glapi.RegisterReferenceCheck("bank", func(ctx context.Context, tx platform.Tx, code string) ([]string, error) {
		if ok, err := glapi.TableExists(ctx, tx, "bank.reconciliations"); err != nil || !ok {
			return nil, err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `
			SELECT count(*) FROM bank.reconciliations
			WHERE company_id = $1 AND status = 'draft'
			  AND (service_charge_account = $2 OR interest_account = $2)`,
			string(tx.CompanyID()), code).Scan(&n); err != nil {
			return nil, err
		}
		if n > 0 {
			return []string{"Bank reconciliation in progress (service charge / interest)"}, nil
		}
		return nil, nil
	})
	// No reversal undoes an entry the bank cleared in a completed
	// reconciliation (bank plan B3).
	glapi.RegisterReverseGuard("bank", reconciledGuard)
	return nil
}

// Service implements bank operations against the engine.
type Service struct {
	eng engineapi.Engine
}

// NewService constructs the bank service.
func NewService(eng engineapi.Engine) *Service { return &Service{eng: eng} }

// Account kinds.
const (
	KindBank       = "bank"
	KindCreditCard = "credit_card"
)

// Account is one bank account or credit card as seen by the UI. Amounts are
// signed from the ledger's side (+ debit): a card's Balance is negative while
// money is owed on it; the screens show it as the amount owed.
type Account struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is bank or credit_card.
	Kind string `json:"kind"`
	// CreditLimit (cards; 0 = not set) and StatementDay (cards; 0 = not set:
	// the day of the month the statement is cut).
	CreditLimit   platform.Money `json:"credit_limit"`
	StatementDay  int            `json:"statement_day"`
	AccountNumber string         `json:"account_number"`
	Currency      string         `json:"currency"`
	// GLEntryID is (despite its name) the id of the backing gl.accounts row.
	GLEntryID string `json:"gl_entry_id"`
	// GLCode is that GL account's code (1010, 1011, …).
	GLCode         string         `json:"gl_code"`
	IsActive       bool           `json:"is_active"`
	OpeningBalance platform.Money `json:"opening_balance"`
	// Balance is opening + sum of posted transactions, in the account currency.
	Balance platform.Money `json:"balance"`
}

// AccountInput is the wire input for creating a bank account.
type AccountInput struct {
	Name          string
	AccountNumber string
	Currency      string
	// Kind: bank (default) or credit_card.
	Kind         string
	CreditLimit  platform.Money
	StatementDay int
	// OpeningBalance is signed from the ledger's side: a card that owes 500
	// opens at -500.
	OpeningBalance platform.Money
	// OpeningDate is the date the opening balance is booked on; defaults to the
	// first day of the current year.
	OpeningDate string
}

// Transaction is one bank transaction.
type Transaction struct {
	ID          string         `json:"id"`
	AccountID   string         `json:"account_id"`
	Date        platform.Date  `json:"date"`
	Description string         `json:"description"`
	Amount      platform.Money `json:"amount"` // signed: + deposit, - withdrawal
	Status      string         `json:"status"`
	GLEntryID   string         `json:"gl_entry_id"`
	TaxCode     string         `json:"tax_code"`
	// Kind: entry (deposit / withdrawal), transfer or deposit (a bank
	// deposit of undeposited receipts).
	Kind string `json:"kind"`
	// DocNo is our number for it: BNK-, TRF- or DEP-000001.
	DocNo     string `json:"doc_no"`
	Reference string `json:"reference"`
	// Transfers: the receiving account, its amount (in its currency) and the
	// base-currency exchange difference (+ gain, - loss).
	ToAccountID string          `json:"to_account_id,omitempty"`
	ToAmount    *platform.Money `json:"to_amount,omitempty"`
	FXAmount    platform.Money  `json:"fx_amount"`
	// Lines are an entry's counter lines (split transactions).
	Lines []SplitLine `json:"lines,omitempty"`
}

// TransactionInput is the wire input for a bank transaction.
type TransactionInput struct {
	AccountID      string
	Date           platform.Date
	Description    string
	Amount         platform.Money // signed
	CounterAccount string         // optional GL account for the other side
	IdemKey        string
	// TaxCode, when set, makes Amount tax included: the counter account gets
	// the net, each tax component its account (or, a non-recoverable tax on
	// a withdrawal, the counter account as cost).
	TaxCode string
	// Lines split the transaction over several counter accounts (B10); each
	// is signed like Amount and includes its own tax. With Lines,
	// CounterAccount / TaxCode are ignored and Amount, when set, must equal
	// their sum.
	Lines     []SplitLine
	Reference string
	// ChequeNo is the number of the cheque a withdrawal was paid with; it
	// also is the reference when none is given.
	ChequeNo string
}

// CreateAccount creates a bank account together with its own GL asset account.
//
// Each bank account gets a DEDICATED gl.accounts row (code 1010, 1011, …) rather
// than sharing the generic cash account: the balance shown for an account is its
// own GL net, so it must not absorb unrelated AR/AP cash movements posted to
// 1000. Sharing one account made every bank account display the company's whole
// cash balance.
func (s *Service) CreateAccount(ctx context.Context, tx platform.Tx, in AccountInput) (Account, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return Account{}, refuse("name_required", "a bank account needs a name")
	}
	if in.Kind == "" {
		in.Kind = KindBank
	}
	if err := checkCardFields(in.Kind, in.CreditLimit, in.StatementDay); err != nil {
		return Account{}, err
	}
	// A bank account is an asset, a credit card a liability; either may be
	// kept in the base currency or in a foreign currency the company has
	// enabled.
	glType := "asset"
	if in.Kind == KindCreditCard {
		glType = "liability"
	}
	cur, err := glapi.AccountCurrency(ctx, tx, glType, in.Currency)
	if err != nil {
		return Account{}, err
	}
	in.Currency = cur

	// Pick the next free code in the kind's block (1010, 1011, … / 2010, …).
	code, err := s.nextBankAccountCode(ctx, tx, in.Kind)
	if err != nil {
		return Account{}, err
	}

	var glID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO gl.accounts (company_id, code, name, type, currency,
			is_postable, control_module)
		VALUES ($1, $2, $3, $4, $5, TRUE, 'bank')
		RETURNING id::text`,
		string(tx.CompanyID()), code, in.Name, glType, in.Currency).Scan(&glID); err != nil {
		return Account{}, fmt.Errorf("bank: create gl account: %w", err)
	}

	var id string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO bank.accounts (company_id, name, account_number, currency,
			gl_account_id, opening_balance, created_by, kind, credit_limit, statement_day)
		VALUES ($1, $2, $3, $4, $5::uuid, $6, NULLIF($7,'')::uuid, $8, $9, NULLIF($10, 0))
		RETURNING id::text`,
		string(tx.CompanyID()), in.Name, in.AccountNumber, in.Currency, glID,
		in.OpeningBalance.String(), string(tx.UserID()), in.Kind, in.CreditLimit.String(),
		in.StatementDay).Scan(&id); err != nil {
		if isUniqueViolation(err) {
			return Account{}, refuse("account_exists", "a bank account named %s already exists", in.Name)
		}
		return Account{}, fmt.Errorf("bank: insert account: %w", err)
	}
	ob := in.OpeningBalance

	// Post the opening balance so the bank figure always equals the ledger
	// (debit cash / credit opening-balance equity; the other way round for a
	// negative one: an overdraft, or what a card owes). This is the standard
	// treatment: the user can later reclassify the equity side with a journal
	// entry if the opening position belongs to another account.
	if !ob.IsZero() {
		debit := ob.Cmp(platform.ZeroMoney()) > 0
		code, cur, e := s.cashAccountCode(ctx, tx, glID)
		if e != nil {
			return Account{}, fmt.Errorf("bank: resolve cash account: %w", e)
		}
		equity, e := glapi.RoleCode(ctx, tx, glapi.RoleOpeningEquity)
		if e != nil {
			return Account{}, e
		}
		if e := ensureOpeningEquity(ctx, tx, string(tx.CompanyID()), equity); e != nil {
			return Account{}, e
		}
		openDate, e := openingDate(ctx, tx, in.OpeningDate)
		if e != nil {
			return Account{}, e
		}
		rate, e := s.rate(ctx, tx, cur, platform.Date(openDate))
		if e != nil {
			return Account{}, e
		}
		if _, perr := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
			IdempotencyKey: "bank:opening:" + id,
			Source:         glapi.SourceRef{Module: "bank", ID: id},
			EntryDate:      platform.Date(openDate),
			EntryType:      glapi.EntryOpening,
			Memo:           "Bank opening balance " + in.Name,
			Lines: balanced([]glapi.Line{
				fxLine(equity, absMoney(ob), rate, !debit, cur, ""),
				fxLine(code, absMoney(ob), rate, debit, cur, ""),
			}),
		}); perr != nil {
			return Account{}, fmt.Errorf("bank: post opening balance: %w", perr)
		}
	}
	return s.AccountByID(ctx, tx, id)
}

// checkCardFields validates the kind and the card-only fields.
func checkCardFields(kind string, limit platform.Money, statementDay int) error {
	switch kind {
	case KindBank:
		if !limit.IsZero() || statementDay != 0 {
			return refuse("card_fields", "a credit limit and statement day apply to credit cards only")
		}
	case KindCreditCard:
		if limit.Cmp(platform.ZeroMoney()) < 0 {
			return refuse("bad_credit_limit", "the credit limit cannot be negative")
		}
		if statementDay < 0 || statementDay > 31 {
			return refuse("bad_statement_day", "the statement day is a day of the month (1–31)")
		}
	default:
		return refuse("bad_kind", "unknown account kind %q", kind)
	}
	return nil
}

// nextBankAccountCode returns the next unused code of a kind's block: bank
// accounts take 1010–1099 (reserved for cash and bank), credit cards
// 2010–2099, so neither collides with the AR/AP control accounts.
func (s *Service) nextBankAccountCode(ctx context.Context, tx platform.Tx, kind string) (string, error) {
	first, label := BankAccountCodeBase, "bank account"
	if kind == KindCreditCard {
		first, label = CardAccountCodeBase, "credit card"
	}
	last := first/100*100 + 99
	var n int
	// Serialise allocations per company: two bank accounts created at once
	// would otherwise both take the same free code and collide.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('bank.code:' || $1))`,
		string(tx.CompanyID())); err != nil {
		return "", fmt.Errorf("bank: lock code block: %w", err)
	}
	// The lowest free code from 1010 up: a code taken by another account
	// (1050 undeposited funds, a cash account) is skipped, not taken as the
	// high-water mark.
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MIN(c), $3::int + 1)
		FROM generate_series($2::int, $3::int) AS c
		WHERE NOT EXISTS (SELECT 1 FROM gl.accounts
		                  WHERE company_id = $1 AND code = c::text)`,
		string(tx.CompanyID()), first, last).Scan(&n); err != nil {
		return "", fmt.Errorf("bank: next account code: %w", err)
	}
	if n > last {
		return "", gl_domain.Refuse("bank.code_block_full",
			"bank: the %s codes %d–%d are all used; renumber or remove unused accounts in that range first", label, first, last)
	}
	return strconv.Itoa(n), nil
}

// cashAccountCode resolves the GL code and currency backing a bank account.
func (s *Service) cashAccountCode(ctx context.Context, tx platform.Tx, glAccountID string) (string, string, error) {
	var code, currency string
	err := tx.QueryRowContext(ctx, `
		SELECT code, currency FROM gl.accounts
		WHERE id = $1::uuid AND company_id = $2`,
		glAccountID, string(tx.CompanyID())).Scan(&code, &currency)
	return code, currency, err
}

// ensureOpeningEquity creates the opening-balance equity account on demand, so
// a company whose chart lacks it can still record an opening balance. Equity
// is kept in the base currency, whatever the bank account's currency.
func ensureOpeningEquity(ctx context.Context, tx platform.Tx, companyID, code string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable)
		SELECT $1, $2, $3, 'equity',
		       COALESCE((SELECT NULLIF(base_currency, '') FROM tenancy.companies WHERE id = $1), 'CAD'),
		       TRUE
		WHERE NOT EXISTS (
			SELECT 1 FROM gl.accounts WHERE company_id = $1 AND code = $2
		)`,
		companyID, code, "Opening Balance Equity")
	return err
}

// openingDate returns the date an opening balance is booked on: the first day
// of the company's current fiscal year, unless the caller supplies one. Using
// the fiscal-year start (rather than "today") keeps the opening entry in a
// period that exists and precedes every transaction.
//
// The date is computed by the database (CURRENT_DATE in the server's time zone)
// rather than by Go's time.Now(), so it never disagrees with the date the rest
// of the ledger sees when the application host and the database sit in
// different time zones.
func openingDate(ctx context.Context, tx platform.Tx, explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	var d string
	err := tx.QueryRowContext(ctx, `
		SELECT CASE
		         WHEN make_date(extract(year FROM CURRENT_DATE)::int,
		                        extract(month FROM c.fiscal_year_start)::int,
		                        extract(day FROM c.fiscal_year_start)::int) <= CURRENT_DATE
		           THEN make_date(extract(year FROM CURRENT_DATE)::int,
		                          extract(month FROM c.fiscal_year_start)::int,
		                          extract(day FROM c.fiscal_year_start)::int)
		         ELSE make_date(extract(year FROM CURRENT_DATE)::int - 1,
		                        extract(month FROM c.fiscal_year_start)::int,
		                        extract(day FROM c.fiscal_year_start)::int)
		       END::text
		FROM tenancy.companies c WHERE c.id = $1`, string(tx.CompanyID())).Scan(&d)
	if err != nil {
		// The company row may be invisible to this transaction; fall back to the
		// database's idea of "1 January of the current year", still using SQL so
		// the time zone stays consistent.
		if err := tx.QueryRowContext(ctx,
			`SELECT make_date(extract(year FROM CURRENT_DATE)::int, 1, 1)::text`).Scan(&d); err != nil {
			return "", fmt.Errorf("bank: resolve opening date: %w", err)
		}
	}
	return d, nil
}

// ListAccounts returns all active bank accounts. Balance is the account's net
// position in GL (opening balance + every posted journal line), in the
// account's currency, so the figure shown in the UI always equals the ledger
// and the bank statement. OpeningBalance is the amount entered
// when the account was created, kept for display.
func (s *Service) ListAccounts(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, includeInactive ...bool) ([]Account, error) {
	where := ` WHERE a.company_id = $1 AND a.is_active = TRUE ORDER BY a.name`
	if len(includeInactive) > 0 && includeInactive[0] {
		where = ` WHERE a.company_id = $1 ORDER BY a.is_active DESC, a.name`
	}
	rows, err := tx.QueryContext(ctx, accountSelect+where, string(companyID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Account, 0)
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListTransactions returns a bank account's transactions, transfers in and
// out included.
func (s *Service) ListTransactions(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, accountID string) ([]Transaction, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT `+txColumns+`
		FROM bank.transactions
		WHERE company_id = $1 AND (account_id = $2::uuid OR to_account_id = $2::uuid)
		ORDER BY tx_date DESC, created_at DESC`, string(companyID), accountID)
	if err != nil {
		return nil, err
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

// PostTransaction records and posts a bank transaction to GL.
//
// A deposit (+amount) increases the asset: debit bank, credit the counter
// account. A withdrawal (-amount) does the opposite. The bank account's GL
// asset code is looked up from bank.accounts.gl_account_id.
func (s *Service) PostTransaction(ctx context.Context, tx platform.Tx, in TransactionInput) (Transaction, error) {
	if in.AccountID == "" {
		return Transaction{}, refuse("account_required", "choose a bank account")
	}
	if in.Amount.IsZero() && len(in.Lines) == 0 {
		return Transaction{}, refuse("amount_required", "enter a deposit or a withdrawal")
	}
	if in.Date == "" {
		return Transaction{}, refuse("date_required", "enter a date")
	}
	if in.IdemKey == "" {
		return Transaction{}, refuse("idempotency_required", "idempotency_key required")
	}
	// Every line names its counter account explicitly: the correct side of a
	// bank movement depends on the business event (sale, expense, transfer),
	// so we never guess a default that may not exist in the chart.
	split, total, err := splitLines(in)
	if err != nil {
		return Transaction{}, err
	}
	in.Amount = total
	in.ChequeNo = strings.TrimSpace(in.ChequeNo)
	if in.ChequeNo != "" {
		if total.Cmp(platform.ZeroMoney()) > 0 {
			return Transaction{}, refuse("cheque_deposit", "only a withdrawal has a cheque number")
		}
		if strings.TrimSpace(in.Reference) == "" {
			in.Reference = in.ChequeNo
		}
	}

	// Resolve the bank account's GL asset code and currency.
	if !isUUID(in.AccountID) {
		return Transaction{}, refuse("account_not_found", "bank account %s not found", in.AccountID)
	}
	var bankCode, currency string
	var active bool
	err = tx.QueryRowContext(ctx, `
		SELECT acc.code, acc.currency, ba.is_active FROM gl.accounts acc
		JOIN bank.accounts ba ON ba.gl_account_id = acc.id
		WHERE ba.id = $1::uuid AND ba.company_id = $2`,
		in.AccountID, string(tx.CompanyID())).Scan(&bankCode, &currency, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, refuse("account_not_found", "bank account %s not found", in.AccountID)
	}
	if err != nil {
		return Transaction{}, fmt.Errorf("bank: resolve account: %w", err)
	}
	if !active {
		return Transaction{}, refuse("account_inactive", "this bank account is inactive; reactivate it first")
	}
	// A foreign-currency account posts at the day's rate, like AR / AP.
	rate, err := s.rate(ctx, tx, currency, in.Date)
	if err != nil {
		return Transaction{}, err
	}

	var lines []glapi.Line
	for _, sl := range split {
		if sl.Account == bankCode {
			return Transaction{}, refuse("counter_is_bank", "the counter account cannot be the bank account itself")
		}
		cl, err := s.counterLines(ctx, tx, sl, rate, currency, in.Date)
		if err != nil {
			return Transaction{}, err
		}
		lines = append(lines, cl...)
	}
	deposit := total.Cmp(platform.ZeroMoney()) > 0
	lines = append(lines, fxLine(bankCode, absMoney(total), rate, deposit, currency, ""))
	lines = balanced(lines)

	docNo, err := takeNumber(ctx, tx, "entry", in.Date, in.IdemKey)
	if err != nil {
		return Transaction{}, err
	}
	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: in.IdemKey,
		Source:         glapi.SourceRef{Module: "bank", ID: docNo},
		EntryDate:      in.Date,
		EntryType:      glapi.EntryNormal,
		Memo:           "Bank " + in.Description,
		Lines:          lines,
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("bank: post to gl: %w", err)
	}

	// The transaction's own tax code: the one code of an unsplit entry.
	taxCode := ""
	if len(split) == 1 {
		taxCode = split[0].TaxCode
	}
	t, err := insertTx(ctx, tx, txRow{
		kind: "entry", docNo: docNo, accountID: in.AccountID, date: in.Date, desc: in.Description,
		amount: total, entryID: post.EntryID, idemKey: in.IdemKey, taxCode: taxCode, reference: in.Reference,
	})
	if err != nil {
		return Transaction{}, err
	}
	for i, sl := range split {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO bank.transaction_lines (company_id, transaction_id, line_no, account_code, amount, tax_code, memo)
			VALUES ($1, $2::uuid, $3, $4, $5, $6, $7)`,
			string(tx.CompanyID()), t.ID, i+1, sl.Account, sl.Amount.String(), sl.TaxCode, sl.Memo); err != nil {
			return Transaction{}, fmt.Errorf("bank: insert line: %w", err)
		}
	}
	if in.ChequeNo != "" {
		if err := cheques.Set(ctx, tx, cheques.Doc{Source: cheques.SourceBank, ID: t.ID}, cheques.Issue{
			Account: bankCode, EntryID: post.EntryID, Date: string(in.Date), Currency: currency,
		}, []cheques.Item{{Number: in.ChequeNo, Payee: in.Description, Amount: absMoney(total)}}); err != nil {
			return Transaction{}, err
		}
	}
	t.Lines = split
	return t, nil
}

// rate is the base-currency rate of the account currency on a date (1 for
// the base currency); a foreign currency without a rate is refused.
func (s *Service) rate(ctx context.Context, tx platform.Tx, currency string, on platform.Date) (platform.Money, error) {
	_, r, err := s.eng.Currency().Rates().ConvertToBase(ctx, tx, currency, platform.NewMoneyFromInt(1), on)
	if err != nil {
		return platform.Money{}, fmt.Errorf("bank: no %s exchange rate for %s: %w", currency, on, err)
	}
	return r, nil
}

// fxLine is a line of amt in the account currency on one side, with its base
// amount at rate.
func fxLine(account string, amt, rate platform.Money, debit bool, currency, taxCode string) glapi.Line {
	base := amt.MulNoRound(rate.Decimal()).RoundToMinorUnits(2)
	l := glapi.Line{AccountCode: account, Currency: currency, Rate: rate, TaxCodeID: taxCode}
	if debit {
		l.Debit, l.BaseDebit = amt, base
	} else {
		l.Credit, l.BaseCredit = amt, base
	}
	return l
}

// balanced sets the base amount of the last line (the bank side) to what
// balances the others: each line's base is rounded on its own, and on a
// foreign account the parts may differ from the whole by a cent.
func balanced(lines []glapi.Line) []glapi.Line {
	last := len(lines) - 1
	var d, c platform.Money
	for _, l := range lines[:last] {
		d, c = d.Add(l.BaseDebit), c.Add(l.BaseCredit)
	}
	if !lines[last].Debit.IsZero() {
		lines[last].BaseDebit = c.Sub(d)
	} else {
		lines[last].BaseCredit = d.Sub(c)
	}
	return lines
}
