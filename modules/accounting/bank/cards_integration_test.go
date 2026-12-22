package bank_test

import (
	"context"
	"testing"

	"citus/core/platform"
	"citus/modules/accounting/ap"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/bank"
)

func (f *recFixture) card(name, opening string, limit string, day int) bank.Account {
	f.t.Helper()
	var a bank.Account
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		a, err = f.bank.CreateAccount(context.Background(), tx, bank.AccountInput{
			Name: name, Kind: bank.KindCreditCard, OpeningBalance: rm(opening), OpeningDate: "2026-01-01",
			CreditLimit: rm(limit), StatementDay: day})
		return err
	}))
	return a
}

// TestCreditCard (credit card plan §11): a card is a liability account in
// 2010–2099 whose amounts are signed from the ledger's side; charges
// (split, with tax), a payment from the bank by transfer, a bill paid by
// card and a statement reconciliation with interest all reuse the bank flow.
func TestCreditCard(t *testing.T) {
	f := newRecFixture(t)
	ctx := context.Background()

	// 1. Opening balance owed 500: credit the card, debit opening equity.
	visa := f.card("Visa", "-500", "5000", 15)
	if visa.Kind != bank.KindCreditCard || visa.GLCode != "2010" || visa.StatementDay != 15 {
		t.Fatalf("card: %+v", visa)
	}
	wantMoney(t, "credit limit", visa.CreditLimit, "5000")
	wantMoney(t, "card balance", visa.Balance, "-500")
	wantMoney(t, "2010", f.baseBal("2010"), "-500")
	wantMoney(t, "3900", f.baseBal("3900"), "500")
	var glType string
	f.must(f.tx(func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT type::text FROM gl.accounts WHERE code = '2010'`).Scan(&glType)
	}))
	if glType != "liability" {
		t.Fatalf("card gl type: %s", glType)
	}
	if mc := f.card("MasterCard", "0", "0", 0); mc.GLCode != "2011" {
		t.Fatalf("second card code: %s", mc.GLCode)
	}

	// 2. A split charge of 113 over two lines (tax on bank lines is
	// covered by the bank tests with a tax engine).
	var charge bank.Transaction
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		charge, err = f.bank.PostTransaction(ctx, tx, bank.TransactionInput{
			AccountID: visa.ID, Date: "2026-01-10", Description: "Staples", IdemKey: "card-charge",
			Lines: []bank.SplitLine{
				{Account: "6000", Amount: rm("-105")},
				{Account: "6000", Amount: rm("-8")},
			}})
		return err
	}))
	wantMoney(t, "charge", charge.Amount, "-113")
	wantMoney(t, "owed after charge", f.balance(visa), "-613")
	wantMoney(t, "6000", f.baseBal("6000"), "113")

	// 3. Pay 613 from the bank: a transfer bank → card.
	chq := f.account("Chequing", "CAD", "1000")
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := f.bank.Transfer(ctx, tx, bank.TransferInput{FromAccountID: chq.ID, ToAccountID: visa.ID,
			Date: "2026-01-20", Amount: rm("613"), IdemKey: "card-pay"})
		return err
	}))
	wantMoney(t, "owed after payment", f.balance(visa), "0")
	wantMoney(t, "bank after payment", f.balance(chq), "387")

	// 4. A bill paid by card moves the debt from the vendor to the card.
	f.must(f.tx(func(tx platform.Tx) error {
		b, err := f.ap.PostBill(ctx, tx, ap.BillInput{BillNo: "B-1", Currency: "CAD", BillDate: "2026-01-12",
			IdemKey: "card-bill", Lines: []ap.BillLineInput{{AccountCode: "6000", Qty: rm("1"), UnitPrice: rm("200")}}})
		if err != nil {
			return err
		}
		_, err = f.ap.RecordPayment(ctx, tx, ap.PaymentInput{PaymentNo: "P-1", Currency: "CAD",
			PaymentDate: "2026-01-25", Amount: rm("200"), BillID: b.ID, IdemKey: "card-bill-pay",
			AccountCode: visa.GLCode, Method: "card"})
		return err
	}))
	wantMoney(t, "owed after bill", f.balance(visa), "-200")
	wantMoney(t, "2100", f.baseBal("2100"), "0")

	// A receipt never goes to a card, nor does a bank deposit.
	err := f.tx(func(tx platform.Tx) error {
		_, err := f.ar.RecordReceipt(ctx, tx, ar.PaymentInput{PaymentNo: "R-1", Currency: "CAD",
			PaymentDate: "2026-01-25", Amount: rm("10"), IdemKey: "card-rcpt", AccountCode: visa.GLCode})
		return err
	})
	if err == nil {
		t.Fatal("a receipt to a credit card was accepted")
	}
	err = f.tx(func(tx platform.Tx) error {
		_, err := f.bank.Deposit(ctx, tx, bank.DepositInput{AccountID: visa.ID, Date: "2026-01-25",
			LineIDs: []string{"00000000-0000-0000-0000-000000000001"}, IdemKey: "card-dep"})
		return err
	})
	wantBankCode(t, "deposit to a card", err, "bank.deposit_to_card")

	// 5. The statement of 2026-01-31 owes 212: 500 + 113 - 613 + 200 + 12
	// interest. Amounts are ledger-signed, so the balance is -212 and the
	// interest is a service charge (debit expense, credit the card).
	var rec bank.Reconciliation
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		rec, err = f.bank.StartReconciliation(ctx, tx, visa.ID, "2026-01-31", rm("-212"),
			bank.Adjustments{ServiceCharge: rm("12"), ServiceChargeAccount: "6000"})
		return err
	}))
	rep := f.report(rec.ID)
	if len(rep.Outstanding) != 4 {
		t.Fatalf("outstanding lines: %d", len(rep.Outstanding))
	}
	if rec, err = f.clear(rec.ID, true, rep.Outstanding...); err != nil {
		t.Fatal(err)
	}
	wantMoney(t, "difference", rec.Difference, "0")
	if rec, err = f.do(f.bank.CompleteReconciliation, rec.ID); err != nil {
		t.Fatal(err)
	}
	wantMoney(t, "owed after statement", f.balance(visa), "-212")

	// 6. A reconciled charge cannot be voided until the statement is reopened.
	wantBankCode(t, "void reconciled charge", f.void(charge.ID), "bank.entry_reconciled")
	if _, err := f.do(f.bank.ReopenReconciliation, rec.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.void(charge.ID); err != nil {
		t.Fatalf("void after reopening: %v", err)
	}

	// Card-only fields on a bank account are refused; an edit keeps them.
	err = f.tx(func(tx platform.Tx) error {
		_, err := f.bank.CreateAccount(ctx, tx, bank.AccountInput{Name: "Savings", CreditLimit: rm("10")})
		return err
	})
	wantBankCode(t, "limit on a bank account", err, "bank.card_fields")
	f.must(f.tx(func(tx platform.Tx) error {
		a, err := f.bank.UpdateAccount(ctx, tx, visa.ID, bank.AccountUpdate{Name: "Visa Biz", CreditLimit: rm("8000"), StatementDay: 20})
		if err == nil && (a.StatementDay != 20 || a.Name != "Visa Biz" || a.CreditLimit.Cmp(rm("8000")) != 0) {
			t.Fatalf("updated card: %+v", a)
		}
		return err
	}))
}

// TestCreditCardUSD (§11.7): a USD card values each charge at the day rate;
// paying it in CAD books the spread to exchange gain / loss.
func TestCreditCardUSD(t *testing.T) {
	f := newRecFixture(t)
	ctx := context.Background()
	// A day's rate is the previous day's closing rate.
	f.usdRate("2026-01-09", "1.35")
	f.usdRate("2026-01-19", "1.35")
	var usd bank.Account
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		usd, err = f.bank.CreateAccount(ctx, tx, bank.AccountInput{Name: "USD Visa", Kind: bank.KindCreditCard,
			Currency: "USD", OpeningDate: "2026-01-01"})
		return err
	}))
	f.post(usd, "2026-01-10", "-100", "6000", "usd-charge")
	wantMoney(t, "USD owed", f.balance(usd), "-100")
	wantMoney(t, "card in CAD", f.baseBal(usd.GLCode), "-135")

	chq := f.account("Chequing", "CAD", "1000")
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := f.bank.Transfer(ctx, tx, bank.TransferInput{FromAccountID: chq.ID, ToAccountID: usd.ID,
			Date: "2026-01-20", Amount: rm("138"), ToAmount: rm("100"), IdemKey: "usd-pay"})
		return err
	}))
	wantMoney(t, "USD owed after payment", f.balance(usd), "0")
	wantMoney(t, "card in CAD after payment", f.baseBal(usd.GLCode), "0")
	wantMoney(t, "7900 exchange loss", f.baseBal("7900"), "3")
}
