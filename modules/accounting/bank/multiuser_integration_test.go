package bank_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"citus/core/platform"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/bank"
)

// together runs a, holds its transaction open while b starts, then lets a
// commit; b must come after a.
func (f *recFixture) together(a, b func(tx platform.Tx) error) (errA, errB error) {
	var wg sync.WaitGroup
	done, release := make(chan struct{}), make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		errA = f.tx(func(tx platform.Tx) error {
			err := a(tx)
			close(done)
			<-release
			return err
		})
	}()
	<-done
	var early bool
	finished := make(chan struct{})
	go func() {
		defer wg.Done()
		errB = f.tx(b)
		close(finished)
	}()
	select {
	case <-finished:
		early = true
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	wg.Wait()
	if early {
		f.t.Errorf("the second did not wait for the first (it ended with %v)", errB)
	}
	return errA, errB
}

// TestDepositWhileVoiding (WEB-109): a receipt deposited by one person and
// voided by another at the same moment ends up as one or the other.
func TestDepositWhileVoiding(t *testing.T) {
	f := newRecFixture(t)
	ctx := context.Background()
	if err := bank.Module().Register(nil); err != nil { // the reversal guard
		t.Fatal(err)
	}
	acc := f.account("Chequing", "CAD", "0")
	receipt := func(no string) (id, line string) {
		f.must(f.tx(func(tx platform.Tx) error {
			p, err := f.ar.RecordReceipt(ctx, tx, ar.PaymentInput{PaymentNo: no, Currency: "CAD",
				PaymentDate: "2026-04-01", Amount: rm("100"), IdemKey: no})
			if err != nil {
				return err
			}
			id = p.ID
			items, err := f.bank.Undeposited(ctx, tx)
			for _, x := range items {
				line = x.LineID // the only one: the others are deposited or voided
			}
			return err
		}))
		return id, line
	}
	deposit := func(line, key string) func(tx platform.Tx) error {
		return func(tx platform.Tx) error {
			_, err := f.bank.Deposit(ctx, tx, bank.DepositInput{AccountID: acc.ID, Date: "2026-04-05",
				LineIDs: []string{line}, IdemKey: key})
			return err
		}
	}
	void := func(id string) func(tx platform.Tx) error {
		return func(tx platform.Tx) error { return f.ar.VoidReceipt(ctx, tx, id, "test") }
	}

	id, line := receipt("R-1")
	errA, errB := f.together(deposit(line, "d1"), void(id))
	f.must(errA)
	wantBankCode(t, "void after the deposit", errB, "bank.receipt_deposited")
	wantMoney(t, "bank", f.balance(acc), "100")
	wantMoney(t, "1050", f.baseBal("1050"), "0")

	id, line = receipt("R-2")
	errA, errB = f.together(void(id), deposit(line, "d2"))
	f.must(errA)
	wantBankCode(t, "deposit after the void", errB, "bank.deposit_item_unavailable")
	wantMoney(t, "bank still", f.balance(acc), "100")
	wantMoney(t, "1050 still", f.baseBal("1050"), "0")
}

// TestReconcileWhileVoiding: completing a reconciliation and voiding one of
// its ticked entries at the same moment.
func TestReconcileWhileVoiding(t *testing.T) {
	f := newRecFixture(t)
	ctx := context.Background()
	if err := bank.Module().Register(nil); err != nil {
		t.Fatal(err)
	}
	acc := f.account("Chequing", "CAD", "0")
	tx1 := f.post(acc, "2026-03-02", "500", "4000", "one")
	rec, err := f.start(acc, "2026-03-31", "500")
	f.must(err)
	_, err = f.clear(rec.ID, true, byAmount(t, f.report(rec.ID).Outstanding, "500"))
	f.must(err)
	complete := func(tx platform.Tx) error {
		_, err := f.bank.CompleteReconciliation(ctx, tx, rec.ID)
		return err
	}
	void := func(tx platform.Tx) error {
		_, err := f.bank.VoidTransaction(ctx, tx, tx1.ID)
		return err
	}
	errA, errB := f.together(complete, void)
	f.must(errA)
	wantBankCode(t, "void after completing", errB, "bank.entry_reconciled")
	wantMoney(t, "bank", f.balance(acc), "500")
}

// TestBankAccountVersion (WEB-040): the later of two edits is refused, also
// when the other one was made in the chart of accounts.
func TestBankAccountVersion(t *testing.T) {
	f := newRecFixture(t)
	ctx := context.Background()
	acc := f.account("Chequing", "CAD", "0")
	update := func(name string, v int64) (out bank.Account, err error) {
		err = f.tx(func(tx platform.Tx) (e error) {
			out, e = f.bank.UpdateAccount(ctx, tx, acc.ID, bank.AccountUpdate{Name: name, Version: v})
			return e
		})
		return out, err
	}
	a, err := update("Mine", acc.Version)
	f.must(err)
	_, err = update("Theirs", acc.Version)
	wantBankCode(t, "second edit", err, "bank.version_conflict")
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE gl.accounts SET name = 'Renamed', version = version + 1 WHERE code = $1`, acc.GLCode)
		return err
	}))
	_, err = update("Mine again", a.Version)
	wantBankCode(t, "edit after a rename in the chart", err, "bank.version_conflict")
	_, err = update("No version", 0)
	f.must(err)
}
