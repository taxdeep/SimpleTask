package settle_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"citus/core/platform"
	"citus/modules/accounting/ap"
	"citus/modules/accounting/ar"
	"citus/modules/accounting/settle"
)

// race allocates one payment to two documents at once: A allocates and holds
// its transaction open, B starts meanwhile, then A commits. B must see what A
// allocated once it gets the lock, and be refused.
func (f *fixture) race(name string, S settle.Spec, payID, doc1, doc2, amount string) {
	f.t.Run(name, func(t *testing.T) {
		ctx := context.Background()
		var wg sync.WaitGroup
		var errA, errB error
		allocated, release := make(chan struct{}), make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			errA = f.tx(func(tx platform.Tx) error {
				err := settle.Allocate(ctx, tx, nil, S, payID, []settle.Item{{DocID: doc1, Amount: m(amount)}})
				close(allocated)
				<-release
				return err
			})
		}()
		<-allocated
		go func() {
			defer wg.Done()
			errB = f.allocate(S, payID, settle.Item{DocID: doc2, Amount: m(amount)})
		}()
		time.Sleep(300 * time.Millisecond) // let B reach (and block on) the payment
		close(release)
		wg.Wait()
		if errA != nil {
			t.Fatalf("first allocation: %v", errA)
		}
		wantCode(t, "second allocation", errB, "alloc.exceeds_unallocated")
	})
}

// TestOnePaymentAllocatedTwiceAtOnce: two people allocating the same receipt,
// payment or credit to different documents cannot use more than it has.
func TestOnePaymentAllocatedTwiceAtOnce(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	alice := f.party("customer", "Alice")
	v := f.party("vendor", "Paper Co")

	r, err := f.receipt(alice, "300", ar.PaymentInput{})
	f.must(err)
	f.race("receipt", ar.Settle, r.ID, f.invoice(alice, "300"), f.invoice(alice, "300"), "300")

	bill := func(no string) (id string) {
		f.must(f.tx(func(tx platform.Tx) error {
			b, err := f.ap.PostBill(ctx, tx, ap.BillInput{BillNo: no, VendorID: v, Currency: "CAD", BillDate: "2026-03-01",
				IdemKey: "bill:" + no, Lines: []ap.BillLineInput{{AccountCode: "6000", Qty: m("1"), UnitPrice: m("300")}}})
			id = b.ID
			return err
		}))
		return id
	}
	var pay ap.Payment
	var credit ap.Credit
	f.must(f.tx(func(tx platform.Tx) (err error) {
		if pay, err = f.ap.RecordPayment(ctx, tx, ap.PaymentInput{PaymentNo: "P1", VendorID: v, Currency: "CAD",
			PaymentDate: "2026-03-05", Amount: m("300"), IdemKey: "pay:P1"}); err != nil {
			return err
		}
		credit, err = f.ap.PostCredit(ctx, tx, ap.CreditInput{CreditNo: "VC1", VendorID: v, Currency: "CAD", IssueDate: "2026-03-05",
			IdemKey: "vc:1", Lines: []ap.BillLineInput{{AccountCode: "6000", Qty: m("1"), UnitPrice: m("300")}}})
		return err
	}))
	f.race("payment", ap.Settle, pay.ID, bill("B1"), bill("B2"), "300")
	f.race("vendor credit", ap.CreditSettle, credit.ID, bill("B3"), bill("B4"), "300")
}
