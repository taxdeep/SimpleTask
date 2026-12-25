package contracts

import (
	"context"

	"citus/core/platform"
)

// Bills is what a module that reads vendor bills needs of the accounting
// modules. Amounts are positive on a vendor credit too: Credit says which
// way it goes.
type Bills interface {
	// Vendors lists the active vendors.
	Vendors(ctx context.Context, tx platform.Tx) ([]Vendor, error)
	// Billed are the lines of a vendor's last bills, the latest first.
	Billed(ctx context.Context, tx platform.Tx, vendorID string) ([]BilledLine, error)
	// SimilarBills are the bills (or credits) of a vendor that a new one may
	// repeat: the same number of the vendor, or the same total within a few
	// days.
	SimilarBills(ctx context.Context, tx platform.Tx, b BillPosting, total platform.Money) ([]SimilarBill, error)
	// BaseCurrency is the currency of the books.
	BaseCurrency(ctx context.Context, tx platform.Tx) (string, error)
	// BillTotals works out a bill as posting it would.
	BillTotals(ctx context.Context, tx platform.Tx, b BillPosting) (BillTotals, error)
	// PostBill posts a bill or vendor credit by the ordinary way.
	PostBill(ctx context.Context, tx platform.Tx, b BillPosting, idemKey string) (Posted, error)
	// VoidBill takes a posted one back; it is refused once something is paid.
	VoidBill(ctx context.Context, tx platform.Tx, p Posted, reason string) error
}

// Kinds of Posted for bills.
const (
	PostedBill   = "bill"
	PostedCredit = "vcredit"
)

// Vendor is somebody the company buys from, with what new bills start with.
type Vendor struct {
	ID       string
	Name     string
	TaxRegNo string
	Email    string
	Currency string
	Terms    *int // days until a bill is due; nil: not set
	Account  string
	TaxCode  string
}

// BilledLine is a line of an earlier bill.
type BilledLine struct {
	BillID      string
	Description string
	Account     string
	TaxCode     string
}

// SimilarBill is a bill that is already in the books.
type SimilarBill struct {
	ID      string         `json:"id"`
	Number  string         `json:"number"`
	Ref     string         `json:"ref"`
	Date    platform.Date  `json:"date"`
	Total   platform.Money `json:"total"`
	SameRef bool           `json:"same_ref"`
}

// BillPosting is a bill or vendor credit to post. It is also the input of
// the AI action "bill.post": amounts are texts, never floats.
type BillPosting struct {
	Credit   bool            `json:"credit"`
	Number   string          `json:"number"` // ours; empty: the next one
	GoOn     bool            `json:"continue_numbering"`
	VendorID string          `json:"vendor_id"`
	Currency string          `json:"currency"`
	Date     platform.Date   `json:"date"`
	Due      platform.Date   `json:"due_date"`
	Ref      string          `json:"vendor_ref"` // the vendor's number
	Memo     string          `json:"memo"`
	Rate     string          `json:"exchange_rate"` // empty: the day's own
	Lines    []BillLine      `json:"lines"`
	Taxes    []BillTaxAmount `json:"tax_overrides"` // where the vendor's tax differs from the computed
}

// BillLine is a line before tax.
type BillLine struct {
	Account     string `json:"account_code"`
	Description string `json:"description"`
	Qty         string `json:"qty"`
	UnitPrice   string `json:"unit_price"`
	TaxCode     string `json:"tax_code_id"`
}

// BillTaxAmount is the amount of one tax as the vendor charged it.
type BillTaxAmount struct {
	Code   string `json:"code"`
	Amount string `json:"amount"`
}

// BillTotals are the amounts of a bill.
type BillTotals struct {
	Net   platform.Money
	Tax   platform.Money
	Total platform.Money
	Taxes []BillTax
}

// BillTax is one tax of a bill, computed or as set by Taxes.
type BillTax struct {
	Code   string
	Type   string // GST, HST, PST, RST or QST
	Amount platform.Money
}
