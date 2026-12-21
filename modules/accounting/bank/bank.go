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

	"citus/core/contracts"
	"citus/core/engineapi"
	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
	bankmig "citus/modules/accounting/bank/migrations"
)

// GL account codes used by the bank module.
const (
	// BankAccountCodeBase is the first code allocated to a dedicated bank asset
	// account. Each new bank account takes the next free code from 1010 upward,
	// so bank balances never mix with the generic cash account (1000) that AR/AP
	// receipts and payments post to.
	BankAccountCodeBase = 1010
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

// Account is one bank account as seen by the UI.
type Account struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	AccountNumber string `json:"account_number"`
	Currency      string `json:"currency"`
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
	Name           string
	AccountNumber  string
	Currency       string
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
	// A bank account is an asset: it may be kept in the base currency or in a
	// foreign currency the company has enabled.
	cur, err := glapi.AccountCurrency(ctx, tx, "asset", in.Currency)
	if err != nil {
		return Account{}, err
	}
	in.Currency = cur

	// Pick the next free code in the bank block (1010, 1011, …).
	code, err := s.nextBankAccountCode(ctx, tx)
	if err != nil {
		return Account{}, err
	}

	var glID string
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO gl.accounts (company_id, code, name, type, currency,
			is_postable, control_module)
		VALUES ($1, $2, $3, 'asset', $4, TRUE, 'bank')
		RETURNING id::text`,
		string(tx.CompanyID()), code, in.Name, in.Currency).Scan(&glID); err != nil {
		return Account{}, fmt.Errorf("bank: create gl account: %w", err)
	}

	var acc Account
	var opening string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO bank.accounts (company_id, name, account_number, currency,
			gl_account_id, opening_balance, created_by)
		VALUES ($1, $2, $3, $4, $5::uuid, $6, NULLIF($7,'')::uuid)
		RETURNING id::text, name, account_number, currency, is_active,
		        opening_balance::text`,
		string(tx.CompanyID()), in.Name, in.AccountNumber, in.Currency, glID,
		in.OpeningBalance.String(), string(tx.UserID())).
		Scan(&acc.ID, &acc.Name, &acc.AccountNumber, &acc.Currency, &acc.IsActive,
			&opening)
	if err != nil {
		return Account{}, fmt.Errorf("bank: insert account: %w", err)
	}
	ob, _ := platform.NewMoneyFromString(opening)
	acc.OpeningBalance = ob
	acc.GLEntryID = glID

	// Post the opening balance so the bank figure always equals the ledger
	// (debit cash / credit opening-balance equity). This is the standard
	// treatment: the user can later reclassify the equity side with a journal
	// entry if the opening position belongs to another account.
	if !ob.IsZero() {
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
			IdempotencyKey: "bank:opening:" + acc.ID,
			Source:         glapi.SourceRef{Module: "bank", ID: acc.ID},
			EntryDate:      platform.Date(openDate),
			EntryType:      glapi.EntryOpening,
			Memo:           "Bank opening balance " + in.Name,
			Lines: balanced([]glapi.Line{
				fxLine(code, ob, rate, true, cur, ""),
				fxLine(equity, ob, rate, false, cur, ""),
			}),
		}); perr != nil {
			return Account{}, fmt.Errorf("bank: post opening balance: %w", perr)
		}
	}
	return acc, nil
}

// nextBankAccountCode returns the next unused bank account code, starting at
// 1010 and counting up. The 1000–1099 block is reserved for cash and bank
// accounts, so these codes never collide with the AR/AP control accounts.
func (s *Service) nextBankAccountCode(ctx context.Context, tx platform.Tx) (string, error) {
	var n int
	// Serialise allocations per company: two bank accounts created at once
	// would otherwise both take MAX+1 and collide on the unique code.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('bank.code:' || $1))`,
		string(tx.CompanyID())); err != nil {
		return "", fmt.Errorf("bank: lock code block: %w", err)
	}
	// MAX over the numeric codes in the 10xx block; 1009 is the base so the
	// first allocation is 1010. Codes that are not purely numeric are excluded
	// by the regex before the cast.
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(code::int), $2) + 1
		FROM gl.accounts
		WHERE company_id = $1 AND code ~ '^10[0-9]{2}$'`,
		string(tx.CompanyID()), BankAccountCodeBase-1).Scan(&n); err != nil {
		return "", fmt.Errorf("bank: next account code: %w", err)
	}
	if n < BankAccountCodeBase {
		n = BankAccountCodeBase
	}
	if n > 1099 {
		return "", gl_domain.Refuse("bank.code_block_full",
			"bank: the bank account codes 1010–1099 are all used; deactivate unused bank accounts' codes first")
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

// ListTransactions returns a bank account's transactions.
func (s *Service) ListTransactions(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, accountID string) ([]Transaction, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id::text, account_id::text, tx_date::text, description, amount::text,
		       status, COALESCE(gl_entry_id::text,''), tax_code
		FROM bank.transactions
		WHERE company_id = $1 AND account_id = $2::uuid
		ORDER BY tx_date DESC, created_at DESC`, string(companyID), accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Transaction, 0)
	for rows.Next() {
		var t Transaction
		var amount string
		if err := rows.Scan(&t.ID, &t.AccountID, &t.Date, &t.Description,
			&amount, &t.Status, &t.GLEntryID, &t.TaxCode); err != nil {
			return nil, err
		}
		t.Amount, _ = platform.NewMoneyFromString(amount)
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
	if in.Amount.IsZero() {
		return Transaction{}, refuse("amount_required", "enter a deposit or a withdrawal")
	}
	if in.Date == "" {
		return Transaction{}, refuse("date_required", "enter a date")
	}
	if in.IdemKey == "" {
		return Transaction{}, refuse("idempotency_required", "idempotency_key required")
	}
	// The counter account must be named explicitly: the correct side of a bank
	// movement depends on the business event (sale, expense, transfer), so we
	// never guess a default that may not exist in the chart of accounts.
	if in.CounterAccount == "" {
		return Transaction{}, refuse("counter_required", "choose the counter account")
	}

	// Resolve the bank account's GL asset code and currency.
	if !isUUID(in.AccountID) {
		return Transaction{}, refuse("account_not_found", "bank account %s not found", in.AccountID)
	}
	var bankCode, currency string
	var active bool
	err := tx.QueryRowContext(ctx, `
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

	positive := in.Amount.Cmp(platform.ZeroMoney()) >= 0
	abs := in.Amount
	if !positive {
		abs = platform.ZeroMoney().Sub(in.Amount)
	}
	// A foreign-currency account posts at the day's rate, like AR / AP.
	rate, err := s.rate(ctx, tx, currency, in.Date)
	if err != nil {
		return Transaction{}, err
	}

	// The counter side: the whole amount, or with a tax code its net and the
	// tax components. A deposit credits it (and the output tax), a
	// withdrawal debits it (and the recoverable input tax).
	deposit := positive
	var lines []glapi.Line
	in.TaxCode = strings.TrimSpace(in.TaxCode)
	if in.TaxCode == "" {
		lines = append(lines, fxLine(in.CounterAccount, abs, rate, !deposit, currency, ""))
	} else {
		calc, err := s.eng.Tax()
		if err != nil {
			return Transaction{}, fmt.Errorf("bank: tax code %s but no tax calculator: %w", in.TaxCode, err)
		}
		res, err := calc.Calculate(ctx, tx, contracts.TaxRequest{Amount: abs, TaxCodeID: in.TaxCode, Date: in.Date, Inclusive: true})
		if err != nil {
			return Transaction{}, err
		}
		lines = append(lines, fxLine(in.CounterAccount, res.Net, rate, !deposit, currency, in.TaxCode))
		for _, tl := range res.Lines {
			if tl.Amount.IsZero() {
				continue
			}
			if deposit {
				acct := tl.SalesAccount
				if acct == "" {
					if acct, err = glapi.RoleCode(ctx, tx, glapi.RoleSalesTax); err != nil {
						return Transaction{}, err
					}
				}
				lines = append(lines, fxLine(acct, tl.Amount, rate, false, currency, tl.Code))
				continue
			}
			if !tl.RecoverableAmount.IsZero() {
				acct := tl.PurchaseAccount
				if acct == "" {
					if acct, err = glapi.RoleCode(ctx, tx, glapi.RolePurchaseTax); err != nil {
						return Transaction{}, err
					}
				}
				lines = append(lines, fxLine(acct, tl.RecoverableAmount, rate, true, currency, tl.Code))
			}
			if !tl.NonRecoverableAmount.IsZero() {
				lines = append(lines, fxLine(in.CounterAccount, tl.NonRecoverableAmount, rate, true, currency, tl.Code))
			}
		}
	}
	lines = append(lines, fxLine(bankCode, abs, rate, deposit, currency, ""))
	lines = balanced(lines)

	post, err := s.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: in.IdemKey,
		Source:         glapi.SourceRef{Module: "bank", ID: in.AccountID},
		EntryDate:      in.Date,
		EntryType:      glapi.EntryNormal,
		Memo:           "Bank " + in.Description,
		Lines:          lines,
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("bank: post to gl: %w", err)
	}

	var t Transaction
	var amount string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO bank.transactions (company_id, account_id, tx_date, description,
			amount, status, gl_entry_id, idempotency_key, created_by, tax_code)
		VALUES ($1, $2::uuid, $3, $4, $5, 'posted', $6, NULLIF($7,''), NULLIF($8,'')::uuid, $9)
		RETURNING id::text, account_id::text, tx_date::text, description, amount::text,
		        status, COALESCE(gl_entry_id::text,''), tax_code`,
		string(tx.CompanyID()), in.AccountID, string(in.Date), in.Description,
		in.Amount.String(), post.EntryID, in.IdemKey, string(tx.UserID()), in.TaxCode).
		Scan(&t.ID, &t.AccountID, &t.Date, &t.Description, &amount,
			&t.Status, &t.GLEntryID, &t.TaxCode)
	if err != nil {
		return Transaction{}, fmt.Errorf("bank: insert transaction: %w", err)
	}
	t.Amount, _ = platform.NewMoneyFromString(amount)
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
