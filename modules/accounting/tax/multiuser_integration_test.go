package tax_test

import (
	"context"
	"testing"

	"citus/core/platform"
	"citus/modules/accounting/tax"
)

// TestCodeVersion (WEB-040): the later of two edits of a tax code is refused.
func TestCodeVersion(t *testing.T) {
	f := newST(t)
	ctx := context.Background()
	var c tax.TaxCode
	f.must(f.tx(func(tx platform.Tx) (e error) {
		c, e = f.codes.Create(ctx, tx, tax.CodeInput{Code: "HST13T", Name: "HST", TaxType: "HST", Rate: "0.13", RecoverablePct: "1", SalesAccount: "2200", PurchaseAccount: "1300"})
		return e
	}))
	update := func(name string, v int64) error {
		return f.tx(func(tx platform.Tx) error {
			_, err := f.codes.Update(ctx, tx, c.Code, tax.CodeInput{Name: name, TaxType: "HST", Rate: "0.13", RecoverablePct: "1",
				SalesAccount: "2200", PurchaseAccount: "1300", Version: v})
			return err
		})
	}
	f.must(update("HST Ontario", c.Version))
	f.refused(update("HST 13%", c.Version), "tax.version_conflict")
	f.must(update("HST 13%", 0))
}

// TestFileWhatWasReviewed: a return is filed only with the figures the user
// saw; a bill entered meanwhile stops it.
func TestFileWhatWasReviewed(t *testing.T) {
	f := newST(t)
	ctx := context.Background()
	f.must(f.invoice("2026-01-15", "CAD", "200.00", "GST5"))
	jan := tax.ReturnSpec{Form: "GST34", From: "2026-01-01", To: "2026-01-31"}
	preview := func() *tax.ReturnFigures {
		var r tax.Return
		f.must(f.tx(func(tx platform.Tx) (e error) { r, e = f.ret.Preview(ctx, tx, jan); return e }))
		return &tax.ReturnFigures{Sales: r.Sales, OutputTax: r.OutputTax, InputTax: r.InputTax, Lines: len(r.Lines)}
	}
	file := func(seen *tax.ReturnFigures) error {
		sp := jan
		sp.Expected = seen
		return f.tx(func(tx platform.Tx) error { _, err := f.ret.File(ctx, tx, sp); return err })
	}
	seen := preview()
	f.must(f.bill("2026-01-16", "CAD", "100.00", "GST5"))
	f.refused(file(seen), "tax.changed")
	f.must(file(preview()))
}
