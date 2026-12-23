package bank_test

import (
	"context"
	"testing"

	"citus/core/platform"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/bank"
)

// baseBal is a GL account's base balance, debit positive.
func (f *recFixture) baseBal(code string) platform.Money {
	f.t.Helper()
	var s string
	f.must(f.tx(func(tx platform.Tx) error {
		return tx.QueryRowContext(context.Background(), `
			SELECT COALESCE(SUM(l.base_debit - l.base_credit), 0)::text
			FROM gl.journal_lines l JOIN gl.accounts a ON a.id = l.account_id
			JOIN gl.journal_entries e ON e.id = l.entry_id AND e.status = 'posted'
			WHERE a.code = $1`, code).Scan(&s)
	}))
	return rm(s)
}

func (f *recFixture) balance(acc bank.Account) platform.Money {
	f.t.Helper()
	var out platform.Money
	f.must(f.tx(func(tx platform.Tx) error {
		a, err := f.bank.AccountByID(context.Background(), tx, acc.ID)
		out = a.Balance
		return err
	}))
	return out
}

func (f *recFixture) usdRate(effective, rate string) {
	f.must(f.tx(func(tx platform.Tx) error {
		if _, err := tx.ExecContext(context.Background(), `
			INSERT INTO currency.rates (company_id, foreign_cur, base_cur, rate_type, effective_date, rate)
			VALUES ($1, 'USD', 'CAD', 'closing', $2, $3)`, string(f.cid), effective, rate); err != nil {
			return err
		}
		_, err := tx.ExecContext(context.Background(), `
			UPDATE tenancy.companies SET allowed_currencies = 'USD' WHERE id = $1`, string(f.cid))
		return err
	}))
}

func wantMoney(t *testing.T, what string, got platform.Money, want string) {
	t.Helper()
	if got.Cmp(rm(want)) != 0 {
		t.Fatalf("%s: want %s, got %s", what, want, got.String())
	}
}

// TestSplitTransaction (B10): one bank line, several counter lines; the
// lines' sum is the bank amount and must match a given amount.
func TestSplitTransaction(t *testing.T) {
	f := newRecFixture(t)
	ctx := context.Background()
	acc := f.account("Chequing", "CAD", "1000")
	post := func(in bank.TransactionInput) (bank.Transaction, error) {
		var out bank.Transaction
		err := f.tx(func(tx platform.Tx) error {
			var err error
			out, err = f.bank.PostTransaction(ctx, tx, in)
			return err
		})
		return out, err
	}
	lines := []bank.SplitLine{
		{Account: "6000", Amount: rm("-80"), Memo: "supplies"},
		{Account: "4000", Amount: rm("30"), Memo: "refund"},
	}
	tx, err := post(bank.TransactionInput{AccountID: acc.ID, Date: "2026-02-10", Description: "split",
		IdemKey: "split-1", Lines: lines})
	if err != nil {
		t.Fatal(err)
	}
	wantMoney(t, "transaction amount", tx.Amount, "-50")
	if len(tx.Lines) != 2 || tx.Kind != "entry" {
		t.Fatalf("transaction: %+v", tx)
	}
	wantMoney(t, "bank balance", f.balance(acc), "950")
	wantMoney(t, "6000", f.baseBal("6000"), "80")
	wantMoney(t, "4000", f.baseBal("4000"), "-30")
	var stored int
	f.must(f.tx(func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT count(*) FROM bank.transaction_lines`).Scan(&stored)
	}))
	if stored != 2 {
		t.Fatalf("stored lines: %d", stored)
	}

	_, err = post(bank.TransactionInput{AccountID: acc.ID, Date: "2026-02-10", Amount: rm("-40"),
		IdemKey: "split-2", Lines: lines})
	wantBankCode(t, "amount differs from the lines", err, "bank.split_mismatch")
	_, err = post(bank.TransactionInput{AccountID: acc.ID, Date: "2026-02-10", IdemKey: "split-3",
		Lines: []bank.SplitLine{{Account: "6000", Amount: rm("-10")}, {Account: "", Amount: rm("-5")}}})
	wantBankCode(t, "line without account", err, "bank.counter_required")
	_, err = post(bank.TransactionInput{AccountID: acc.ID, Date: "2026-02-10", IdemKey: "split-4",
		Amount: rm("5"), CounterAccount: acc.GLCode})
	wantBankCode(t, "counter is the bank itself", err, "bank.counter_is_bank")
}

// TestTransfer (B6): same-currency transfers move the amount; a CAD → USD
// transfer values the USD side at the day rate and books the spread to
// exchange gain / loss; a void puts everything back.
func TestTransfer(t *testing.T) {
	f := newRecFixture(t)
	ctx := context.Background()
	a := f.account("Chequing", "CAD", "1000")
	b := f.account("Savings", "CAD", "0")
	transfer := func(in bank.TransferInput) (bank.Transaction, error) {
		var out bank.Transaction
		err := f.tx(func(tx platform.Tx) error {
			var err error
			out, err = f.bank.Transfer(ctx, tx, in)
			return err
		})
		return out, err
	}
	if _, err := transfer(bank.TransferInput{FromAccountID: a.ID, ToAccountID: b.ID, Date: "2026-03-10",
		Amount: rm("300"), IdemKey: "t1"}); err != nil {
		t.Fatal(err)
	}
	wantMoney(t, "from", f.balance(a), "700")
	wantMoney(t, "to", f.balance(b), "300")
	_, err := transfer(bank.TransferInput{FromAccountID: a.ID, ToAccountID: a.ID, Date: "2026-03-10", Amount: rm("1"), IdemKey: "t2"})
	wantBankCode(t, "same account", err, "bank.transfer_same_account")
	_, err = transfer(bank.TransferInput{FromAccountID: a.ID, ToAccountID: b.ID, Date: "2026-03-10",
		Amount: rm("10"), ToAmount: rm("9"), IdemKey: "t3"})
	wantBankCode(t, "same currency, different amounts", err, "bank.transfer_amount_mismatch")

	f.usdRate("2026-03-09", "1.35")
	c := f.account("US Dollar", "USD", "0")
	_, err = transfer(bank.TransferInput{FromAccountID: a.ID, ToAccountID: c.ID, Date: "2026-03-10",
		Amount: rm("138"), IdemKey: "t4"})
	wantBankCode(t, "cross-currency without the received amount", err, "bank.to_amount_required")
	fx, err := transfer(bank.TransferInput{FromAccountID: a.ID, ToAccountID: c.ID, Date: "2026-03-10",
		Amount: rm("138"), ToAmount: rm("100"), IdemKey: "t5"})
	if err != nil {
		t.Fatal(err)
	}
	// 100 USD × 1.35 = 135 CAD received for 138 CAD paid: a 3 CAD loss.
	wantMoney(t, "fx amount", fx.FXAmount, "-3")
	wantMoney(t, "7900", f.baseBal("7900"), "3")
	wantMoney(t, "USD account", f.balance(c), "100")
	wantMoney(t, "CAD account", f.balance(a), "562")
	reg := f.register(c)
	if len(reg) != 1 || reg[0].TxKind != "transfer" || reg[0].TxID != fx.ID {
		t.Fatalf("USD register: %+v", reg)
	}

	if err := f.void(fx.ID); err != nil {
		t.Fatal(err)
	}
	wantMoney(t, "7900 after void", f.baseBal("7900"), "0")
	wantMoney(t, "USD after void", f.balance(c), "0")
	wantMoney(t, "CAD after void", f.balance(a), "700")
}

// TestDeposit (B7): AR receipts default to undeposited funds; a bank deposit
// moves a batch of them to the bank in one line; they cannot be deposited
// twice; voiding the deposit gives them back.
func TestDeposit(t *testing.T) {
	f := newRecFixture(t)
	ctx := context.Background()
	if err := bank.Module().Register(nil); err != nil { // the reversal guard
		t.Fatal(err)
	}
	acc := f.account("Chequing", "CAD", "0")
	var receipts []string
	for i, amt := range []string{"120", "80.50"} {
		f.must(f.tx(func(tx platform.Tx) error {
			p, err := f.ar.RecordReceipt(ctx, tx, ar.PaymentInput{PaymentNo: "R-" + amt, Currency: "CAD",
				PaymentDate: platform.Date("2026-04-0" + string(rune('1'+i))), Amount: rm(amt), IdemKey: "r" + amt})
			receipts = append(receipts, p.ID)
			return err
		}))
	}
	voidReceipt := func(id string) error {
		return f.tx(func(tx platform.Tx) error { return f.ar.VoidReceipt(ctx, tx, id, "test") })
	}
	wantMoney(t, "undeposited funds 1050", f.baseBal("1050"), "200.50")
	wantMoney(t, "cash 1000 untouched", f.baseBal("1000"), "0")

	list := func() []bank.UndepositedItem {
		var out []bank.UndepositedItem
		f.must(f.tx(func(tx platform.Tx) error {
			var err error
			out, err = f.bank.Undeposited(ctx, tx)
			return err
		}))
		return out
	}
	items := list()
	if len(items) != 2 {
		t.Fatalf("undeposited: %+v", items)
	}
	deposit := func(acc bank.Account, key string, ids ...string) (bank.Transaction, error) {
		var out bank.Transaction
		err := f.tx(func(tx platform.Tx) error {
			var err error
			out, err = f.bank.Deposit(ctx, tx, bank.DepositInput{AccountID: acc.ID, Date: "2026-04-05",
				LineIDs: ids, IdemKey: key})
			return err
		})
		return out, err
	}
	dep, err := deposit(acc, "d1", items[0].LineID, items[1].LineID)
	if err != nil {
		t.Fatal(err)
	}
	wantMoney(t, "deposit amount", dep.Amount, "200.50")
	wantMoney(t, "bank", f.balance(acc), "200.50")
	wantMoney(t, "1050 cleared", f.baseBal("1050"), "0")
	if len(list()) != 0 {
		t.Fatal("deposited receipts still listed")
	}
	reg := f.register(acc)
	if len(reg) != 1 || reg[0].TxKind != "deposit" {
		t.Fatalf("one register line for the deposit: %+v", reg)
	}
	_, err = deposit(acc, "d2", items[0].LineID)
	wantBankCode(t, "deposit twice", err, "bank.deposit_item_unavailable")
	wantBankCode(t, "void a deposited receipt", voidReceipt(receipts[0]), "bank.receipt_deposited")

	f.usdRate("2026-04-04", "1.35")
	usd := f.account("US Dollar", "USD", "0")
	if err := f.void(dep.ID); err != nil {
		t.Fatal(err)
	}
	if len(list()) != 2 {
		t.Fatal("void did not give the receipts back")
	}
	wantMoney(t, "1050 after void", f.baseBal("1050"), "200.50")
	_, err = deposit(usd, "d3", items[0].LineID)
	wantBankCode(t, "CAD receipt to a USD account", err, "bank.deposit_currency")
	if _, err := deposit(acc, "d4", items[1].LineID); err != nil {
		t.Fatalf("redeposit after void: %v", err)
	}
	wantMoney(t, "bank after redeposit", f.balance(acc), "80.50")
	// Its deposit voided, the other receipt may be voided.
	f.must(voidReceipt(receipts[0]))
	wantMoney(t, "1050 after voiding the receipt", f.baseBal("1050"), "0")
}

// TestChartRenameShows: a bank account renamed in the chart of accounts
// shows its new name on the bank page (the GL name wins).
func TestChartRenameShows(t *testing.T) {
	f := newRecFixture(t)
	acc := f.account("Manulife-USD-", "CAD", "0")
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := tx.ExecContext(context.Background(),
			`UPDATE gl.accounts SET name = 'Manulife-USD-1532' WHERE code = $1`, acc.GLCode)
		return err
	}))
	f.must(f.tx(func(tx platform.Tx) error {
		list, err := f.bank.ListAccounts(context.Background(), tx, f.cid)
		if err != nil {
			return err
		}
		if len(list) != 1 || list[0].Name != "Manulife-USD-1532" {
			t.Fatalf("bank list after a chart rename: %+v", list)
		}
		return nil
	}))
}
