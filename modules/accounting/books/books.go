// Package books gives other modules the accounting modules' ordinary ways to
// look up, post and void bank movements (core/contracts.Books). It adds no
// rules of its own: periods, numbers, rates and tax are those of ar, ap and
// bank.
package books

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"citus/core/contracts"
	"citus/core/engineapi"
	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/accounting/ap"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/bank"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/settle"
)

// Service implements contracts.Books.
type Service struct {
	eng  engineapi.Engine
	ar   *ar.Service
	ap   *ap.Service
	bank *bank.Service
}

var _ contracts.Books = (*Service)(nil)

// New constructs the service.
func New(eng engineapi.Engine, arSvc *ar.Service, apSvc *ap.Service, bankSvc *bank.Service) *Service {
	return &Service{eng: eng, ar: arSvc, ap: apSvc, bank: bankSvc}
}

func money(s string) platform.Money {
	m, _ := platform.NewMoneyFromString(s)
	return m
}

// query reads rows into a list.
func query[T any](ctx context.Context, tx platform.Tx, what string, scan func(func(...any) error) (T, error), q string, args ...any) ([]T, error) {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("books: %s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]T, 0)
	for rows.Next() {
		v, err := scan(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("books: %s: %w", what, err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("books: %s: %w", what, err)
	}
	return out, nil
}

// BankAccounts implements contracts.Books.
func (s *Service) BankAccounts(ctx context.Context, tx platform.Tx) ([]contracts.BankAccount, error) {
	return query(ctx, tx, "bank accounts", func(scan func(...any) error) (a contracts.BankAccount, err error) {
		err = scan(&a.ID, &a.Name, &a.Number, &a.Currency, &a.GLCode, &a.Card, &a.Active)
		return a, err
	}, `
		SELECT b.id::text, b.name, b.account_number, b.currency, g.code, b.kind = 'credit_card', b.is_active
		FROM bank.accounts b JOIN gl.accounts g ON g.id = b.gl_account_id
		WHERE b.company_id = $1::uuid ORDER BY b.kind, b.name`, string(tx.CompanyID()))
}

// Movements implements contracts.Books.
func (s *Service) Movements(ctx context.Context, tx platform.Tx, accountID string, from, to platform.Date) ([]contracts.Movement, error) {
	return query(ctx, tx, "movements", func(scan func(...any) error) (m contracts.Movement, err error) {
		var amount string
		err = scan(&m.LineID, &m.EntryID, &m.EntryNo, &m.Date, &amount, &m.Memo, &m.Party, &m.ChequeNo)
		m.Amount = money(amount)
		return m, err
	}, `
		SELECT l.id::text, e.id::text, e.fiscal_year || '-' || e.entry_no, e.entry_date::text,
		       (l.debit - l.credit)::text, COALESCE(NULLIF(bt.description, ''), e.memo), COALESCE(p.name, ''),
		       COALESCE((SELECT q.number FROM bank.cheques q
		                 WHERE q.gl_entry_id = e.id AND q.gl_account_id = l.account_id LIMIT 1), '')
		FROM bank.accounts b
		JOIN gl.journal_lines l ON l.account_id = b.gl_account_id
		JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted'
		LEFT JOIN parties.parties p ON p.id = l.contact_id
		LEFT JOIN bank.transactions bt ON bt.gl_entry_id = e.id
		WHERE b.id = $1::uuid AND e.entry_date BETWEEN $2::date AND $3::date
		  AND (l.debit <> 0 OR l.credit <> 0)
		  AND e.entry_type <> 'opening' AND e.reverses_id IS NULL
		  AND NOT EXISTS (SELECT 1 FROM gl.journal_entries r WHERE r.reverses_id = e.id AND r.status = 'posted')
		ORDER BY e.entry_date, e.fiscal_year, e.entry_no, l.id`, accountID, string(from), string(to))
}

// Booked implements contracts.Books: entries of the bank page with one counter
// line, and journal entries of two lines with a bank account on one side.
func (s *Service) Booked(ctx context.Context, tx platform.Tx, since platform.Date) ([]contracts.BookedEntry, error) {
	return query(ctx, tx, "booked entries", func(scan func(...any) error) (b contracts.BookedEntry, err error) {
		var amount string
		err = scan(&b.EntryID, &b.Date, &amount, &b.Description, &b.Account, &b.TaxCode)
		b.Amount = money(amount)
		return b, err
	}, `
		WITH e AS (
			SELECT id, entry_date, memo, source_module, source_id FROM gl.journal_entries e
			WHERE company_id = $1::uuid AND entry_date >= $2::date AND status = 'posted' AND entry_type = 'normal' AND reverses_id IS NULL
			  AND NOT EXISTS (SELECT 1 FROM gl.journal_entries r WHERE r.reverses_id = e.id AND r.status = 'posted'))
		SELECT id::text, day::text, amount::text, description, code, tax FROM (
			SELECT e.id, e.entry_date AS day, t.amount, t.description, l.account_code AS code, l.tax_code AS tax
			FROM bank.transactions t
			JOIN e ON e.id = t.gl_entry_id
			JOIN bank.transaction_lines l ON l.transaction_id = t.id
			WHERE t.kind = 'entry' AND t.status = 'posted'
			  AND NOT EXISTS (SELECT 1 FROM bank.transaction_lines o WHERE o.transaction_id = t.id AND o.id <> l.id)
			  AND NOT EXISTS (SELECT 1 FROM bank.cheques q WHERE q.gl_entry_id = e.id)
			UNION ALL
			SELECT e.id, e.entry_date, b.debit - b.credit, COALESCE(NULLIF(e.memo, ''), NULLIF(b.memo, ''), o.memo), a.code, ''
			FROM e
			JOIN gl.journal_lines b ON b.entry_id = e.id
			JOIN gl.journal_lines o ON o.entry_id = e.id AND o.id <> b.id
			JOIN gl.accounts a ON a.id = o.account_id
			WHERE (e.source_module = '' OR e.source_module = 'gl' AND e.source_id = 'manual')
			  AND b.account_id IN (SELECT gl_account_id FROM bank.accounts)
			  AND o.account_id NOT IN (SELECT gl_account_id FROM bank.accounts)
			  AND (SELECT count(*) FROM gl.journal_lines n WHERE n.entry_id = e.id) = 2) x
		ORDER BY day DESC, id`, string(tx.CompanyID()), string(since))
}

// OpenDocs implements contracts.Books.
func (s *Service) OpenDocs(ctx context.Context, tx platform.Tx, sales bool, currency string) ([]contracts.OpenDoc, error) {
	q := `SELECT d.id::text, d.bill_no, d.vendor_ref, d.vendor_id::text, p.name, d.bill_date::text, (d.total - d.amount_paid)::text
		FROM ap.bills d JOIN parties.parties p ON p.id = d.vendor_id
		WHERE d.company_id = $1::uuid AND d.currency = $2 AND d.status NOT IN ('draft', 'void') AND d.total > d.amount_paid
		ORDER BY d.bill_date, d.bill_no`
	if sales {
		q = `SELECT d.id::text, d.invoice_no, d.reference, d.contact_id::text, p.name, d.issue_date::text, (d.total - d.amount_paid)::text
		FROM ar.invoices d JOIN parties.parties p ON p.id = d.contact_id
		WHERE d.company_id = $1::uuid AND d.currency = $2 AND d.status NOT IN ('draft', 'void') AND d.total > d.amount_paid
		ORDER BY d.issue_date, d.invoice_no`
	}
	return query(ctx, tx, "open documents", func(scan func(...any) error) (d contracts.OpenDoc, err error) {
		var balance string
		err = scan(&d.ID, &d.Number, &d.Ref, &d.PartyID, &d.Party, &d.Date, &balance)
		d.Balance = money(balance)
		return d, err
	}, q, string(tx.CompanyID()), currency)
}

// Undeposited implements contracts.Books.
func (s *Service) Undeposited(ctx context.Context, tx platform.Tx, currency string) ([]contracts.OpenReceipt, error) {
	items, err := s.bank.Undeposited(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := make([]contracts.OpenReceipt, 0, len(items))
	for _, it := range items {
		if it.Currency == currency {
			out = append(out, contracts.OpenReceipt{LineID: it.LineID, Date: platform.Date(it.Date),
				Party: it.Party, Memo: it.Memo, Amount: it.Amount})
		}
	}
	return out, nil
}

// CounterAccounts implements contracts.Books.
func (s *Service) CounterAccounts(ctx context.Context, tx platform.Tx) ([]contracts.CounterAccount, error) {
	return query(ctx, tx, "accounts", func(scan func(...any) error) (a contracts.CounterAccount, err error) {
		err = scan(&a.Code, &a.Name, &a.Type)
		return a, err
	}, `
		SELECT code, name, type::text FROM gl.accounts
		WHERE company_id = $1::uuid AND is_active AND is_postable AND control_module = ''
		ORDER BY code`, string(tx.CompanyID()))
}

// TaxCodes implements contracts.Books.
func (s *Service) TaxCodes(ctx context.Context, tx platform.Tx) ([]contracts.TaxCodeInfo, error) {
	return query(ctx, tx, "tax codes", func(scan func(...any) error) (c contracts.TaxCodeInfo, err error) {
		err = scan(&c.Code, &c.Name)
		return c, err
	}, `SELECT code, name FROM tax.codes WHERE company_id = $1::uuid AND is_active ORDER BY code`, string(tx.CompanyID()))
}

// OpenPeriod implements contracts.Books.
func (s *Service) OpenPeriod(ctx context.Context, tx platform.Tx, on platform.Date) (bool, error) {
	var open bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM gl.periods
		WHERE company_id = $1::uuid AND $2::date BETWEEN start_date AND end_date AND status = 'open')`,
		string(tx.CompanyID()), string(on)).Scan(&open)
	if err != nil {
		return false, fmt.Errorf("books: period: %w", err)
	}
	return open, nil
}

// Live implements contracts.Books.
func (s *Service) Live(ctx context.Context, tx platform.Tx, entryIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(entryIDs) == 0 {
		return out, nil
	}
	ids, err := query(ctx, tx, "entries", func(scan func(...any) error) (id string, err error) {
		err = scan(&id)
		return id, err
	}, `
		SELECT e.id::text FROM gl.journal_entries e
		WHERE e.id = ANY($1::uuid[]) AND e.status = 'posted'
		  AND NOT EXISTS (SELECT 1 FROM gl.journal_entries r WHERE r.reverses_id = e.id AND r.status = 'posted')`, entryIDs)
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

// PostBank implements contracts.Books.
func (s *Service) PostBank(ctx context.Context, tx platform.Tx, in contracts.BankPosting) (contracts.Posted, error) {
	out := contracts.Posted{Kind: in.Kind}
	acc, err := s.bank.AccountByID(ctx, tx, in.AccountID)
	if err != nil {
		return out, err
	}
	card := acc.Kind == bank.KindCreditCard
	in_, abs := in.Amount.Cmp(platform.ZeroMoney()) > 0, in.Amount
	if !in_ {
		abs = platform.ZeroMoney().Sub(in.Amount)
	}
	wrongWay := func() error {
		return &bizdoc.InputError{Code: "wrong_direction", Msg: "the movement goes the other way: " + in.Kind}
	}
	method, reference := "transfer", ""
	if in.ChequeNo != "" && !in_ && !card {
		method, reference = "cheque", in.ChequeNo
	} else if card {
		method = "card"
	}
	switch in.Kind {
	case contracts.BankEntry:
		t := bank.TransactionInput{AccountID: in.AccountID, Date: in.Date, Description: in.Description,
			Amount: in.Amount, IdemKey: in.IdemKey, Reference: in.ChequeNo}
		if method == "cheque" {
			t.ChequeNo = in.ChequeNo
		}
		if len(in.Splits) == 1 {
			t.CounterAccount, t.TaxCode = in.Splits[0].Account, in.Splits[0].TaxCode
		} else {
			for _, l := range in.Splits {
				t.Lines = append(t.Lines, bank.SplitLine{Account: l.Account, Amount: l.Amount, TaxCode: l.TaxCode, Memo: l.Memo})
			}
		}
		p, err := s.bank.PostTransaction(ctx, tx, t)
		out.ID, out.Number, out.EntryID = p.ID, p.DocNo, p.GLEntryID
		return out, err
	case contracts.BankTransfer:
		t := bank.TransferInput{FromAccountID: in.AccountID, ToAccountID: in.OtherAccountID, Date: in.Date,
			Amount: abs, Description: in.Description, IdemKey: in.IdemKey}
		if in_ {
			t.FromAccountID, t.ToAccountID = in.OtherAccountID, in.AccountID
		}
		p, err := s.bank.Transfer(ctx, tx, t)
		out.ID, out.Number, out.EntryID = p.ID, p.DocNo, p.GLEntryID
		return out, err
	case contracts.BankDeposit:
		if !in_ {
			return out, wrongWay()
		}
		p, err := s.bank.Deposit(ctx, tx, bank.DepositInput{AccountID: in.AccountID, Date: in.Date,
			LineIDs: in.ReceiptLines, Description: in.Description, IdemKey: in.IdemKey})
		if err == nil && !p.Amount.Equal(in.Amount) {
			err = &bizdoc.InputError{Code: "deposit_mismatch", Msg: "the receipts chosen do not add up to the deposit"}
		}
		out.ID, out.Number, out.EntryID = p.ID, p.DocNo, p.GLEntryID
		return out, err
	case contracts.BankReceipt:
		if !in_ {
			return out, wrongWay()
		}
		p, err := s.ar.RecordReceipt(ctx, tx, ar.PaymentInput{ContactID: in.PartyID, Currency: acc.Currency,
			PaymentDate: in.Date, Amount: abs, Allocations: items(in.Settle), IdemKey: in.IdemKey,
			AccountCode: acc.GLCode, Method: method, Reference: in.ChequeNo, Memo: in.Description})
		out.ID, out.Number, out.EntryID = p.ID, p.PaymentNo, p.GLEntryID
		return out, err
	case contracts.BankPayment:
		if in_ {
			return out, wrongWay()
		}
		p, err := s.ap.RecordPayment(ctx, tx, ap.PaymentInput{VendorID: in.PartyID, Currency: acc.Currency,
			PaymentDate: in.Date, Amount: abs, Allocations: items(in.Settle), IdemKey: in.IdemKey,
			AccountCode: acc.GLCode, Method: method, Reference: reference, Memo: in.Description})
		out.ID, out.Number, out.EntryID = p.ID, p.PaymentNo, p.GLEntryID
		return out, err
	}
	return out, fmt.Errorf("books: unknown kind of movement %q", in.Kind)
}

func items(in []contracts.BankSettle) []settle.Item {
	out := make([]settle.Item, 0, len(in))
	for _, a := range in {
		out = append(out, settle.Item{DocID: a.DocID, Amount: a.Amount})
	}
	return out
}

// VoidBank implements contracts.Books.
func (s *Service) VoidBank(ctx context.Context, tx platform.Tx, p contracts.Posted, reason string) error {
	var spec settle.Spec
	void := s.ar.VoidReceipt
	switch p.Kind {
	case contracts.BankReceipt:
		spec = ar.Settle
	case contracts.BankPayment:
		spec, void = ap.Settle, s.ap.VoidPayment
	default:
		_, err := s.bank.VoidTransaction(ctx, tx, p.ID)
		return err
	}
	allocs, err := settle.List(ctx, tx, spec, p.ID, "")
	if err != nil {
		return err
	}
	for _, a := range allocs {
		if err := settle.Unallocate(ctx, tx, s.eng.GL().Poster(), spec, a.ID); err != nil {
			return err
		}
	}
	return void(ctx, tx, p.ID, reason)
}

// Refusal implements contracts.Books.
func (s *Service) Refusal(err error) (code, msg string, ok bool) {
	var re *bank.RecError
	if errors.As(err, &re) {
		return re.Code, re.Message, true
	}
	if e, isSettle := settle.AsError(err); isSettle {
		_, code, msg := settle.HTTPError(ar.Settle, e)
		return code, msg, true
	}
	if status, code, msg, ok := bizdoc.HTTPError("bank", err); ok && status != http.StatusInternalServerError {
		return code, msg, true
	}
	if errors.Is(err, platform.ErrRateMissing) {
		return "currency.rate_missing", err.Error(), true
	}
	var p *glapi.AccountProblem
	if errors.As(err, &p) {
		return "gl.bad_account", p.Msg, true
	}
	return "", "", false
}
