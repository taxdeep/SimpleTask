package tax_test

// End-to-end sales tax tests on a provisioned company (full migrations, the
// default chart and tax setup): group codes and per-authority accounts, FX
// balancing, AP overrides, code maintenance, bank tax, and returns.

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"citus/core/contracts"
	"citus/core/currency"
	currency_store "citus/core/currency/store"
	"citus/core/engine"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
	"citus/core/provision"
	engsetup "citus/core/setup"
	"citus/core/testdb"
	"citus/modules/accounting/ap"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/bank"
	"citus/modules/accounting/tax"
	tax_store "citus/modules/accounting/tax/store"
)

type stFixture struct {
	t     *testing.T
	db    *platform.DB
	cid   platform.CompanyID
	ar    *ar.Service
	ap    *ap.Service
	bank  *bank.Service
	ret   *tax.Service
	codes *tax_store.Store
	calc  *tax.Calculator
	n     int
}

func newST(t *testing.T) *stFixture {
	t.Helper()
	pool := testdb.Fresh(t)
	adm, err := engsetup.NewService(pool).CreateFirstAdmin(context.Background(),
		"owner@example.com", "correct-horse-battery-9", "Tax Books", "CAD")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	db := platform.NewDB(pool, platform.DBConfig{})
	glStore := gl_store.New()
	codes := tax_store.New()
	calc := tax.NewCalculator(codes)
	eng := engine.New(db,
		engine.WithGLPoster(gl_service.NewService(glStore)),
		engine.WithGLReports(glStore),
		engine.WithCurrency(currency.NewService(currency_store.New())),
		engine.WithTax(calc),
	)
	return &stFixture{t: t, db: db, cid: platform.CompanyID(adm.CompanyID),
		ar: ar.NewService(eng), ap: ap.NewService(eng), bank: bank.NewService(eng),
		ret: tax.NewService(eng), codes: codes, calc: calc}
}

func (f *stFixture) tx(fn func(tx platform.Tx) error) error {
	return f.db.InTx(context.Background(), f.cid, fn)
}

func (f *stFixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatalf("%v", err)
	}
}

// refused asserts err is a coded tax or input error with the code.
func (f *stFixture) refused(err error, code string) {
	f.t.Helper()
	if err == nil {
		f.t.Fatalf("want %s, got success", code)
	}
	var te *contracts.TaxError
	if errors.As(err, &te) {
		if te.Code != code {
			f.t.Fatalf("want %s, got %s (%v)", code, te.Code, err)
		}
		return
	}
	f.t.Fatalf("want %s, got %v", code, err)
}

func m(s string) platform.Money {
	v, ok := platform.NewMoneyFromString(s)
	if !ok {
		panic("bad money " + s)
	}
	return v
}

// rate records a closing rate for the day before on (ConvertToBase uses the
// previous day's close).
func (f *stFixture) rate(cur, effective, rate string) {
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := tx.ExecContext(context.Background(), `
			INSERT INTO currency.rates (company_id, foreign_cur, base_cur, rate_type, effective_date, rate)
			VALUES ($1, $2, 'CAD', 'closing', $3, $4)`, string(f.cid), cur, effective, rate)
		if err != nil {
			return err
		}
		// A currency with a rate is one the company uses: enable it.
		_, err = tx.ExecContext(context.Background(), `
			UPDATE tenancy.companies
			SET allowed_currencies = CASE WHEN allowed_currencies = '' THEN $2
			    WHEN position($2 in allowed_currencies) > 0 THEN allowed_currencies
			    ELSE allowed_currencies || ',' || $2 END
			WHERE id = $1`, string(f.cid), cur)
		return err
	}))
}

// bal is an account's base balance, debit positive.
func (f *stFixture) bal(code string) string {
	f.t.Helper()
	var s string
	f.must(f.tx(func(tx platform.Tx) error {
		return tx.QueryRowContext(context.Background(), `
			SELECT COALESCE(SUM(l.base_debit - l.base_credit), 0)::numeric(20,2)::text
			FROM gl.journal_lines l JOIN gl.accounts a ON a.id = l.account_id
			WHERE a.code = $1`, code).Scan(&s)
	}))
	return s
}

func (f *stFixture) wantBal(code, want string) {
	f.t.Helper()
	if got := f.bal(code); got != want {
		f.t.Fatalf("account %s: balance %s, want %s", code, got, want)
	}
}

func (f *stFixture) invoice(date, cur, amount, code string) error {
	f.n++
	return f.tx(func(tx platform.Tx) error {
		_, err := f.ar.PostInvoice(context.Background(), tx, ar.InvoiceInput{
			InvoiceNo: fmt.Sprintf("INV-%d", f.n), Currency: cur, IssueDate: platform.Date(date),
			DueDate: platform.Date(date), IdemKey: fmt.Sprintf("inv:%d", f.n),
			Lines: []ar.InvoiceLineInput{{AccountCode: "4000", Qty: m("1"), UnitPrice: m(amount), TaxCodeID: code}},
		})
		return err
	})
}

func (f *stFixture) bill(date, cur, amount, code string, ovr ...ap.TaxOverride) error {
	f.n++
	return f.tx(func(tx platform.Tx) error {
		_, err := f.ap.PostBill(context.Background(), tx, ap.BillInput{
			BillNo: fmt.Sprintf("BILL-%d", f.n), Currency: cur, BillDate: platform.Date(date),
			DueDate: platform.Date(date), IdemKey: fmt.Sprintf("bill:%d", f.n), TaxOverrides: ovr,
			Lines: []ap.BillLineInput{{AccountCode: "6000", Qty: m("1"), UnitPrice: m(amount), TaxCodeID: code}},
		})
		return err
	})
}

// TestGroupCodeBC: one line carries GST and BC PST. On a bill the GST is an
// input tax credit and the PST part of the cost; on an invoice each goes to
// its own payable.
func TestGroupCodeBC(t *testing.T) {
	f := newST(t)
	f.must(f.bill("2026-01-10", "CAD", "100.00", "GST_PST_BC"))
	f.wantBal("1300", "5.00")
	f.wantBal("6000", "107.00")
	f.wantBal("2100", "-112.00")

	f.must(f.invoice("2026-01-11", "CAD", "200.00", "GST_PST_BC"))
	f.wantBal("2200", "-10.00")
	f.wantBal("2220", "-14.00")
	f.wantBal("1200", "224.00")
}

// TestQSTAccounts: QST has its own receivable and payable, not GST's.
func TestQSTAccounts(t *testing.T) {
	f := newST(t)
	f.must(f.bill("2026-01-10", "CAD", "100.00", "GST_QST"))
	f.wantBal("1300", "5.00")
	f.wantBal("1310", "9.98")
	f.wantBal("2100", "-114.98")
	f.must(f.invoice("2026-01-10", "CAD", "100.00", "GST_QST"))
	f.wantBal("2200", "-5.00")
	f.wantBal("2210", "-9.98")
}

// TestFXDocumentsBalance: each line's base is rounded on its own, so the
// control account takes the cent the parts differ by (10.01 and 0.50 at
// 1.3333 are 13.35 + 0.67 = 14.02, not round(10.51 x 1.3333) = 14.01).
func TestFXDocumentsBalance(t *testing.T) {
	f := newST(t)
	f.rate("USD", "2026-01-14", "1.3333")
	f.must(f.invoice("2026-01-15", "USD", "10.01", "GST5"))
	f.wantBal("1200", "14.02")
	f.wantBal("4000", "-13.35")
	f.wantBal("2200", "-0.67")
	f.must(f.bill("2026-01-15", "USD", "10.01", "GST5"))
	f.wantBal("2100", "-14.02")
	f.wantBal("1300", "0.67")
}

// TestAPTaxOverride: the vendor's tax amount wins; the difference goes to
// the code's component, and an unknown code is refused.
func TestAPTaxOverride(t *testing.T) {
	f := newST(t)
	f.must(f.bill("2026-01-10", "CAD", "100.00", "GST_PST_BC",
		ap.TaxOverride{Code: "PST7_BC", Amount: m("7.01")}))
	f.wantBal("6000", "107.01")
	f.wantBal("1300", "5.00")
	f.wantBal("2100", "-112.01")
	f.refused(f.bill("2026-01-10", "CAD", "100.00", "GST5",
		ap.TaxOverride{Code: "QST9975", Amount: m("1")}), "tax.override_unknown")
}

// TestCodeMaintenance covers effective dates, deactivation and the rules
// that keep a used code's rate fixed.
func TestCodeMaintenance(t *testing.T) {
	f := newST(t)
	ctx := context.Background()
	calc := func(code, date string) error {
		return f.tx(func(tx platform.Tx) error {
			_, err := f.calc.Calculate(ctx, tx, contracts.TaxRequest{
				Amount: m("100"), TaxCodeID: code, Date: platform.Date(date)})
			return err
		})
	}
	create := func(in tax.CodeInput) error {
		return f.tx(func(tx platform.Tx) error { _, err := f.codes.Create(ctx, tx, in); return err })
	}
	update := func(code string, in tax.CodeInput) error {
		return f.tx(func(tx platform.Tx) error { _, err := f.codes.Update(ctx, tx, code, in); return err })
	}

	f.must(create(tax.CodeInput{Code: "HST15_NEW", Name: "HST 15% from Feb", TaxType: "HST",
		Rate: "0.15", RecoverablePct: "1", SalesAccount: "2200", PurchaseAccount: "1300",
		EffectiveFrom: "2026-02-01"}))
	f.refused(calc("HST15_NEW", "2026-01-31"), "tax.code_not_effective")
	f.must(calc("HST15_NEW", "2026-02-01"))

	off := false
	f.must(update("HST15_NEW", tax.CodeInput{Name: "HST 15% from Feb", IsActive: &off}))
	f.refused(calc("HST15_NEW", "2026-02-01"), "tax.code_inactive")

	f.refused(create(tax.CodeInput{Code: "PST_BAD", Name: "x", TaxType: "PST", Jurisdiction: "BC",
		Rate: "0.07", RecoverablePct: "1", SalesAccount: "2220"}), "tax.bad_recoverable")
	f.refused(create(tax.CodeInput{Code: "GST_BAD", Name: "x", TaxType: "GST",
		Rate: "0.05", RecoverablePct: "1", SalesAccount: "1000", PurchaseAccount: "1300"}), "tax.bad_sales_account")
	f.refused(create(tax.CodeInput{Code: "GST5", Name: "dup", TaxType: "GST",
		Rate: "0.05", RecoverablePct: "1"}), "tax.code_exists")

	// A component of an active group stays active.
	f.refused(update("PST7_BC", tax.CodeInput{Name: "PST 7% (BC)", IsActive: &off}), "tax.code_in_group")

	// Once used, the rate is fixed; the name is not.
	f.must(f.bill("2026-01-10", "CAD", "100.00", "GST5"))
	f.refused(update("GST5", tax.CodeInput{Name: "GST 5%", TaxType: "GST", Rate: "0.06", RecoverablePct: "1"}), "tax.code_in_use")
	f.must(update("GST5", tax.CodeInput{Name: "GST (federal)"}))

	// A group of two taxes of the same type is refused.
	f.refused(create(tax.CodeInput{Code: "GST_TWICE", Name: "x", Parts: []string{"GST5", "HST13_ON"}}), "tax.bad_group")
}

// TestBankTransactionTax: a bank amount with a tax code includes the tax.
func TestBankTransactionTax(t *testing.T) {
	f := newST(t)
	ctx := context.Background()
	var acc bank.Account
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		acc, err = f.bank.CreateAccount(ctx, tx, bank.AccountInput{Name: "Chequing", Currency: "CAD",
			OpeningBalance: m("1000"), OpeningDate: "2026-01-01"})
		return err
	}))
	post := func(amount, counter, code string) error {
		f.n++
		return f.tx(func(tx platform.Tx) error {
			_, err := f.bank.PostTransaction(ctx, tx, bank.TransactionInput{AccountID: acc.ID,
				Date: "2026-01-12", Description: "x", Amount: m(amount), CounterAccount: counter,
				TaxCode: code, IdemKey: fmt.Sprintf("btx:%d", f.n)})
			return err
		})
	}
	f.must(post("-112.00", "6000", "GST_PST_BC")) // 100 + GST 5 + PST 7
	f.wantBal("6000", "107.00")
	f.wantBal("1300", "5.00")
	f.must(post("105.00", "4000", "GST5"))
	f.wantBal("4000", "-100.00")
	f.wantBal("2200", "-5.00")
	f.refused(post("-10.00", "6000", "NOPE"), "tax.code_not_found")
}

// TestBankForeignCurrency: a USD account posts at the rate, not at 1.
func TestBankForeignCurrency(t *testing.T) {
	f := newST(t)
	ctx := context.Background()
	f.rate("USD", "2025-12-31", "1.35")
	f.rate("USD", "2026-01-11", "1.3333")
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE tenancy.companies SET allowed_currencies = 'USD' WHERE id = $1`, string(tx.CompanyID()))
		return err
	}))
	var acc bank.Account
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		acc, err = f.bank.CreateAccount(ctx, tx, bank.AccountInput{Name: "USD", Currency: "USD",
			OpeningBalance: m("100"), OpeningDate: "2026-01-01"})
		return err
	}))
	var glCode string
	f.must(f.tx(func(tx platform.Tx) error {
		list, err := f.bank.ListAccounts(ctx, tx, f.cid)
		for _, a := range list {
			if a.ID == acc.ID {
				glCode = a.GLCode
				if a.Balance.String() != m("100").String() {
					t.Errorf("balance in account currency: %s, want 100", a.Balance)
				}
			}
		}
		return err
	}))
	f.wantBal(glCode, "135.00")
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := f.bank.PostTransaction(ctx, tx, bank.TransactionInput{AccountID: acc.ID,
			Date: "2026-01-12", Description: "sale", Amount: m("10.51"), CounterAccount: "4000",
			TaxCode: "GST5", IdemKey: "usd:1"})
		return err
	}))
	// 10.51 incl. 5% = 10.01 + 0.50; 13.35 + 0.67 = 14.02 on the bank line.
	f.wantBal("4000", "-13.35")
	f.wantBal("2200", "-0.67")
	f.wantBal(glCode, "149.02")
}

// TestReturnsLifecycle: preview, file, overlap, a late line picked up by the
// next return, unfile, and payment.
func TestReturnsLifecycle(t *testing.T) {
	f := newST(t)
	ctx := context.Background()
	f.must(f.invoice("2026-01-15", "CAD", "200.00", "GST5"))
	f.must(f.bill("2026-01-16", "CAD", "100.00", "GST5"))
	f.must(f.invoice("2026-01-17", "CAD", "100.00", "GST_PST_BC"))

	jan := tax.ReturnSpec{Form: "GST34", From: "2026-01-01", To: "2026-01-31"}
	var r tax.Return
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		r, err = f.ret.Preview(ctx, tx, jan)
		return err
	}))
	if r.Sales.String() != m("300").String() || r.OutputTax.String() != m("15").String() ||
		r.InputTax.String() != m("5").String() || r.NetTax.String() != m("10").String() {
		t.Fatalf("GST34 preview: sales %s output %s input %s net %s", r.Sales, r.OutputTax, r.InputTax, r.NetTax)
	}

	pst := tax.ReturnSpec{Form: "PST", Jurisdiction: "BC", From: "2026-01-01", To: "2026-01-31"}
	f.must(f.tx(func(tx platform.Tx) error {
		p, err := f.ret.Preview(ctx, tx, pst)
		if err == nil && (p.Sales.String() != m("100").String() || p.OutputTax.String() != m("7").String()) {
			t.Errorf("PST preview: sales %s output %s", p.Sales, p.OutputTax)
		}
		return err
	}))

	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		r, err = f.ret.File(ctx, tx, jan)
		return err
	}))
	f.refused(f.tx(func(tx platform.Tx) error { _, err := f.ret.File(ctx, tx, jan); return err }), "tax.return_overlap")

	// A bill dated in January but entered after the return was filed.
	f.must(f.bill("2026-01-20", "CAD", "40.00", "GST5"))
	feb := tax.ReturnSpec{Form: "GST34", From: "2026-02-01", To: "2026-02-28"}
	f.must(f.tx(func(tx platform.Tx) error {
		p, err := f.ret.Preview(ctx, tx, feb)
		if err == nil && (p.PriorLines != 1 || p.InputTax.String() != m("2").String()) {
			t.Errorf("Feb preview: prior %d input %s, want 1 and 2", p.PriorLines, p.InputTax)
		}
		return err
	}))

	// Unfile and file again: same figures.
	f.must(f.tx(func(tx platform.Tx) error { return f.ret.Unfile(ctx, tx, r.ID) }))
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		r, err = f.ret.File(ctx, tx, jan)
		return err
	}))
	if r.InputTax.String() != m("7").String() || r.NetTax.String() != m("8").String() {
		// the late bill (input 2) is now in January's return: 15 - 7
		t.Fatalf("refiled input %s net %s, want 7 and 8", r.InputTax, r.NetTax)
	}

	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		r, err = f.ret.Pay(ctx, tx, r.ID, tax.PaymentInput{Date: "2026-02-10", AccountCode: "1000"})
		return err
	}))
	if r.Status != "paid" {
		t.Fatalf("status %s, want paid", r.Status)
	}
	f.wantBal("2200", "0.00")
	f.wantBal("1300", "0.00")
	f.wantBal("1000", "-8.00")
	f.refused(f.tx(func(tx platform.Tx) error { return f.ret.Unfile(ctx, tx, r.ID) }), "tax.return_paid")
}

// TestEnsureTaxSetupBackfill: a company missing part of the default setup
// receives it, and running again changes nothing.
func TestEnsureTaxSetupBackfill(t *testing.T) {
	f := newST(t)
	ctx := context.Background()
	count := func() (codes, parts int) {
		f.must(f.tx(func(tx platform.Tx) error {
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM tax.codes`).Scan(&codes); err != nil {
				return err
			}
			return tx.QueryRowContext(ctx, `SELECT count(*) FROM tax.code_parts`).Scan(&parts)
		}))
		return
	}
	c0, p0 := count()
	if c0 != 14 || p0 != 8 {
		t.Fatalf("provisioned %d codes / %d parts, want 14 / 8", c0, p0)
	}
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := tx.ExecContext(ctx, `
			DELETE FROM tax.code_parts WHERE group_code = 'GST_QST';
			DELETE FROM tax.codes WHERE code = 'GST_QST';
			UPDATE tax.codes SET sales_account = '' WHERE code = 'PST7_BC';`)
		return err
	}))
	for i := 0; i < 2; i++ {
		f.must(f.tx(func(tx platform.Tx) error {
			return provision.EnsureTaxSetup(ctx, tx, string(f.cid))
		}))
	}
	if c, p := count(); c != c0 || p != p0 {
		t.Fatalf("after backfill %d codes / %d parts, want %d / %d", c, p, c0, p0)
	}
	f.must(f.tx(func(tx platform.Tx) error {
		var acct string
		err := tx.QueryRowContext(ctx, `SELECT sales_account FROM tax.codes WHERE code = 'PST7_BC'`).Scan(&acct)
		if err == nil && acct != "2220" {
			t.Errorf("PST7_BC sales account %q, want 2220", acct)
		}
		return err
	}))
}
