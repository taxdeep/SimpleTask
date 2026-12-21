package bank_test

import (
	"context"
	"errors"
	"testing"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/bank"
)

func wantBankCode(t *testing.T, what string, err error, code string) {
	t.Helper()
	var ie *gl_domain.InputError
	if !errors.As(err, &ie) || ie.Code != code {
		t.Fatalf("%s: want %s, got %v", what, code, err)
	}
}

func (f *recFixture) register(acc bank.Account) []bank.RegisterLine {
	f.t.Helper()
	var out []bank.RegisterLine
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		out, err = f.bank.Register(context.Background(), tx, acc.ID)
		return err
	}))
	return out
}

func (f *recFixture) post(acc bank.Account, date, amount, counter, key string) bank.Transaction {
	f.t.Helper()
	var out bank.Transaction
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		out, err = f.bank.PostTransaction(context.Background(), tx, bank.TransactionInput{
			AccountID: acc.ID, Date: platform.Date(date), Description: key,
			Amount: rm(amount), CounterAccount: counter, IdemKey: key})
		return err
	}))
	return out
}

func (f *recFixture) void(id string) error {
	return f.tx(func(tx platform.Tx) error {
		_, err := f.bank.VoidTransaction(context.Background(), tx, id)
		return err
	})
}

// TestRegisterVoidAndReconciledGuard (bank plan B1–B3): the register lists
// every ledger line on the account whatever posted it and adds up to the
// balance; a void reverses the transaction and drops the pair from
// reconciliation; nothing reconciled may be reversed or voided until the
// reconciliation is undone.
func TestRegisterVoidAndReconciledGuard(t *testing.T) {
	f := newRecFixture(t)
	ctx := context.Background()
	if err := bank.Module().Register(nil); err != nil {
		t.Fatal(err)
	}
	acc := f.account("Chequing", "CAD", "100")
	w := f.post(acc, "2026-02-03", "-30", "6000", "w1")
	// An AR receipt deposited straight to the bank account.
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := f.ar.RecordReceipt(ctx, tx, ar.PaymentInput{PaymentNo: "R-1", Currency: "CAD",
			PaymentDate: "2026-02-05", Amount: rm("50"), IdemKey: "r1", AccountCode: acc.GLCode})
		return err
	}))

	reg := f.register(acc)
	if len(reg) != 3 || reg[0].Balance.Cmp(rm("120")) != 0 || reg[0].Source != "ar" {
		t.Fatalf("register: %+v", reg)
	}
	sum := platform.ZeroMoney()
	for _, l := range reg {
		sum = sum.Add(l.Deposit).Sub(l.Withdrawal)
	}
	if sum.Cmp(rm("120")) != 0 {
		t.Fatalf("register adds up to %s, want the balance 120", sum)
	}

	// Void: the pair stays in the register, marked void; the balance is back.
	f.must(f.void(w.ID))
	reg = f.register(acc)
	voids := 0
	for _, l := range reg {
		if l.TxStatus == "void" {
			voids++
		}
	}
	if len(reg) != 4 || reg[0].Balance.Cmp(rm("150")) != 0 || voids != 2 {
		t.Fatalf("register after void: %+v", reg)
	}
	wantBankCode(t, "void twice", f.void(w.ID), "bank.tx_not_posted")

	// Reconcile: the voided pair is not an outstanding item.
	d := f.post(acc, "2026-02-20", "20", "4000", "d1")
	r, err := f.start(acc, "2026-02-28", "170")
	f.must(err)
	rep := f.report(r.ID)
	if len(rep.Outstanding) != 3 { // opening, receipt, deposit
		t.Fatalf("outstanding: %+v", rep.Outstanding)
	}
	_, err = f.clear(r.ID, true, rep.Outstanding...)
	f.must(err)
	_, err = f.do(f.bank.CompleteReconciliation, r.ID)
	f.must(err)

	// Reconciled: neither a bank void nor a reversal of the AR receipt.
	wantBankCode(t, "void a reconciled transaction", f.void(d.ID), "bank.entry_reconciled")
	var receiptEntry string
	f.must(f.tx(func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT gl_entry_id::text FROM ar.payments WHERE payment_no = 'R-1'`).Scan(&receiptEntry)
	}))
	err = f.tx(func(tx platform.Tx) error {
		_, err := gl_service.NewService(gl_store.New()).Reverse(ctx, tx, glapi.ReverseRequest{
			EntryID: receiptEntry, ReverseDate: "2026-03-01", Reason: "test", Source: glapi.SourceRef{Module: "ar", ID: "R-1"}})
		return err
	})
	wantBankCode(t, "reverse a reconciled receipt", err, "bank.entry_reconciled")

	// Undo the reconciliation: the tick is in a draft now, so the void goes
	// through and takes the tick with it.
	_, err = f.do(f.bank.ReopenReconciliation, r.ID)
	f.must(err)
	f.must(f.void(d.ID))
	if rep := f.report(r.ID); len(rep.Lines) != 2 {
		t.Fatalf("cleared after voiding a ticked deposit: %+v", rep.Lines)
	}
}

// TestBankAccountManagement (B5): rename, deactivate (refused with a
// balance), reactivate; an inactive account takes no transactions.
func TestBankAccountManagement(t *testing.T) {
	f := newRecFixture(t)
	ctx := context.Background()
	acc := f.account("Chequing", "CAD", "100")
	spare := f.account("Spare", "CAD", "0")

	var got bank.Account
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		got, err = f.bank.UpdateAccount(ctx, tx, acc.ID, bank.AccountUpdate{Name: "Main chequing", AccountNumber: "5152"})
		return err
	}))
	var glName string
	f.must(f.tx(func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT name FROM gl.accounts WHERE code = $1`, acc.GLCode).Scan(&glName)
	}))
	if got.Name != "Main chequing" || got.AccountNumber != "5152" || glName != "Main chequing" {
		t.Fatalf("rename: %+v gl=%s", got, glName)
	}
	err := f.tx(func(tx platform.Tx) error {
		_, err := f.bank.UpdateAccount(ctx, tx, spare.ID, bank.AccountUpdate{Name: "Main chequing"})
		return err
	})
	wantBankCode(t, "duplicate name", err, "bank.account_exists")

	deactivate := func(id string) error {
		return f.tx(func(tx platform.Tx) error { _, err := f.bank.DeactivateAccount(ctx, tx, id); return err })
	}
	wantBankCode(t, "deactivate with a balance", deactivate(acc.ID), "bank.account_has_balance")
	f.must(deactivate(spare.ID))

	f.must(f.tx(func(tx platform.Tx) error {
		active, err := f.bank.ListAccounts(ctx, tx, f.cid)
		if err != nil {
			return err
		}
		all, err := f.bank.ListAccounts(ctx, tx, f.cid, true)
		if err != nil {
			return err
		}
		if len(active) != 1 || len(all) != 2 || all[1].IsActive {
			t.Fatalf("lists: active %+v all %+v", active, all)
		}
		return nil
	}))
	err = f.tx(func(tx platform.Tx) error {
		_, err := f.bank.PostTransaction(ctx, tx, bank.TransactionInput{AccountID: spare.ID, Date: "2026-02-01",
			Amount: rm("5"), CounterAccount: "4000", IdemKey: "x"})
		return err
	})
	wantBankCode(t, "post to an inactive account", err, "bank.account_inactive")
	f.must(f.tx(func(tx platform.Tx) error { _, err := f.bank.ReactivateAccount(ctx, tx, spare.ID); return err }))
	f.post(spare, "2026-02-01", "5", "4000", "y")
}
