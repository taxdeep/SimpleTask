package tax_test

import (
	"context"
	"errors"
	"testing"

	gl_domain "citus/core/gl/domain"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
	"citus/modules/accounting/ap"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/settle"
	"citus/modules/accounting/tax"
)

// TestRealizedFX (COA audit D10): a USD invoice booked at 1.35 and received
// at 1.40 leaves nothing on AR in base currency; the 5.00 difference is a
// realized exchange gain. Removing the allocation takes it back. A bill
// paid at a higher rate is a loss the same way.
func TestRealizedFX(t *testing.T) {
	f := newST(t)
	ctx := context.Background()
	gl := gl_service.NewService(gl_store.New())
	f.rate("USD", "2026-01-14", "1.35")
	f.rate("USD", "2026-02-14", "1.40")

	f.must(f.invoice("2026-01-15", "USD", "100.00", ""))
	f.wantBal("1200", "135.00")
	var inv string
	f.must(f.tx(func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT id::text FROM ar.invoices`).Scan(&inv)
	}))
	var rcpt ar.Payment
	f.must(f.tx(func(tx platform.Tx) error {
		var err error
		rcpt, err = f.ar.RecordReceipt(ctx, tx, ar.PaymentInput{PaymentNo: "R-1", Currency: "USD",
			PaymentDate: "2026-02-15", Amount: m("100"), InvoiceID: inv, IdemKey: "r1"})
		return err
	}))
	f.wantBal("1200", "0.00")
	f.wantBal("7900", "-5.00")

	// Unallocate: the receipt is open again and the gain is gone.
	f.must(f.tx(func(tx platform.Tx) error {
		list, err := settle.List(ctx, tx, ar.Settle, rcpt.ID, "")
		if err != nil {
			return err
		}
		return settle.Unallocate(ctx, tx, gl, ar.Settle, list[0].ID)
	}))
	f.wantBal("1200", "-5.00")
	f.wantBal("7900", "0.00")

	// Re-allocate in two parts: the parts add up to the same gain.
	for _, part := range []string{"40", "60"} {
		f.must(f.tx(func(tx platform.Tx) error {
			return settle.Allocate(ctx, tx, gl, ar.Settle, rcpt.ID, []settle.Item{{DocID: inv, Amount: m(part)}})
		}))
	}
	f.wantBal("1200", "0.00")
	f.wantBal("7900", "-5.00")

	// AP: a bill at 1.35 paid at 1.40 costs 5.00 more: a loss.
	f.must(f.bill("2026-01-15", "USD", "100.00", ""))
	var bill string
	f.must(f.tx(func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT id::text FROM ap.bills`).Scan(&bill)
	}))
	f.must(f.tx(func(tx platform.Tx) error {
		_, err := f.ap.RecordPayment(ctx, tx, ap.PaymentInput{PaymentNo: "P-1", Currency: "USD",
			PaymentDate: "2026-02-15", Amount: m("100"), BillID: bill, IdemKey: "p1"})
		return err
	}))
	f.wantBal("2100", "0.00")
	f.wantBal("7900", "0.00") // -5 gain + 5 loss
}

// TestReferencedAccounts: the chart refuses to deactivate an account a tax
// code or the AR settings point at (COA audit D5), and one with a role.
func TestReferencedAccounts(t *testing.T) {
	f := newST(t)
	ctx := context.Background()
	if err := tax.Module().Register(nil); err != nil {
		t.Fatal(err)
	}
	if err := ar.Module().Register(nil); err != nil {
		t.Fatal(err)
	}
	chart := gl_store.New()
	deactivate := func(code string) error {
		return f.tx(func(tx platform.Tx) error { return chart.Deactivate(ctx, tx, code) })
	}
	wantGL := func(what string, err error, code string) {
		t.Helper()
		var ie *gl_domain.InputError
		if !errors.As(err, &ie) || ie.Code != code {
			t.Fatalf("%s: want %s, got %v", what, code, err)
		}
	}
	wantGL("tax account", deactivate("2210"), "gl.account_referenced") // QST payable
	wantGL("AR default income", deactivate("4000"), "gl.account_referenced")
	wantGL("system account", deactivate("2200"), "gl.account_system") // sales tax role
	wantGL("exchange gain or loss", deactivate("7900"), "gl.account_system")
}
