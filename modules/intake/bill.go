package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"citus/core/audit"
	"citus/core/contracts"
	"citus/core/platform"
)

// Vendor bills. A model reads the document; everything after that is code:
// whose bill it is, which accounts and tax code earlier bills used, whether
// the figures add up and whether it is in the books already. The result is a
// proposal ("bill.post", core/contracts.AIActions) that a person completes and
// approves on the review page.

// Kinds of documents.
const (
	kindStatement = "statement"
	kindBill      = "bill"
)

// Why a person should look closer before approving a bill.
const (
	whyNotBill      = "not_a_bill"
	whyNoVendor     = "no_vendor"
	whyCheckVendor  = "check_vendor"
	whyLinesOff     = "lines_off"
	whyTotalOff     = "total_off"
	whyTaxUnclear   = "tax_unclear"
	whyCheckTax     = "check_tax"
	whyTotalDiffers = "total_differs"
	whyUnsure       = "unsure"
	whyUnseenIn     = "unseen"
	whySeveral      = "several_bills"
	whyPagesLeft    = "pages_left"
	whyPaid         = "paid"
	whyDateAhead    = "date_ahead"
	whyDateOld      = "date_old"
	whyDuplicate    = "duplicate"
	whyMaybeTwice   = "maybe_duplicate"
	whyInclusive    = "tax_included"
)

// actionPostBill is the action a bill is posted by (modules/accounting/books).
const actionPostBill = "bill.post"

// BillReview is a bill as read, and what is proposed to be posted for it.
type BillReview struct {
	Read     billRead              `json:"read"`
	Draft    contracts.BillPosting `json:"draft"`
	VendorBy string                `json:"vendor_by"` // remembered | tax_number | name | similar
	// LineBy says where the account of each line of Draft comes from:
	// history, vendor, ai or "" without one.
	LineBy     []string                `json:"line_by"`
	Total      platform.Money          `json:"total"`      // of Draft, worked out by the core
	Difference platform.Money          `json:"difference"` // Total less the total printed
	Similar    []contracts.SimilarBill `json:"similar"`
	Reasons    []string                `json:"reasons"`
	PostedKind string                  `json:"posted_kind"`
	PostedID   string                  `json:"posted_id"`
	PostedNo   string                  `json:"posted_no"`
	EntryID    string                  `json:"entry_id"`

	action string
}

func (r *BillReview) why(x string) {
	if !slices.Contains(r.Reasons, x) {
		r.Reasons = append(r.Reasons, x)
	}
}

func loadBill(ctx context.Context, tx platform.Tx, doc string) (*BillReview, error) {
	r := &BillReview{LineBy: []string{}, Similar: []contracts.SimilarBill{}, Reasons: []string{}}
	var read string
	err := tx.QueryRowContext(ctx, `SELECT read::text, COALESCE(action_id::text, ''), posted_kind, COALESCE(posted_id::text, ''), posted_no, COALESCE(entry_id::text, '')
		FROM intake.bills WHERE document_id = $1::uuid`, doc).Scan(&read, &r.action, &r.PostedKind, &r.PostedID, &r.PostedNo, &r.EntryID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // not read yet
	}
	if err == nil {
		err = json.Unmarshal([]byte(read), &r.Read)
	}
	if err != nil {
		return nil, fmt.Errorf("intake: read bill: %w", err)
	}
	return r, nil
}

// reviewBill is a bill with its proposal, as the books are now.
func (s *Service) reviewBill(ctx context.Context, tx platform.Tx, doc string) (*BillReview, error) {
	r, err := loadBill(ctx, tx, doc)
	if err != nil || r == nil {
		return r, err
	}
	return r, s.proposeBill(ctx, tx, r)
}

// proposeBill works out what to post for a bill that was read.
func (s *Service) proposeBill(ctx context.Context, tx platform.Tx, r *BillReview) error {
	b := &r.Read
	r.Draft = contracts.BillPosting{Lines: []contracts.BillLine{}, Taxes: []contracts.BillTaxAmount{}}
	if b.Type == "statement" || b.Type == "other" {
		r.why(whyNotBill)
		return nil
	}
	vendors, err := s.books.Vendors(ctx, tx)
	if err != nil {
		return err
	}
	v, by, err := matchVendor(ctx, tx, b.Vendor, vendors)
	if err != nil {
		return err
	}
	r.VendorBy = by
	var past []contracts.BilledLine
	if v == nil {
		r.why(whyNoVendor)
		v = &contracts.Vendor{}
	} else if past, err = s.books.Billed(ctx, tx, v.ID); err != nil {
		return err
	}
	if by == "similar" {
		r.why(whyCheckVendor)
	}

	d := &r.Draft
	d.Credit, d.VendorID, d.Date, d.Ref = b.Type == "credit_note", v.ID, platform.Date(b.Date), b.Number
	if d.Currency = first(b.Currency, v.Currency); d.Currency == "" {
		if d.Currency, err = s.books.BaseCurrency(ctx, tx); err != nil {
			return err
		}
	}
	if !d.Credit {
		switch {
		case b.Due != "":
			d.Due = platform.Date(b.Due)
		case b.Terms != nil:
			d.Due = platform.Date(addDays(b.Date, *b.Terms))
		case v.Terms != nil:
			d.Due = platform.Date(addDays(b.Date, *v.Terms))
		}
	}

	chart, err := s.books.CounterAccounts(ctx, tx)
	if err != nil {
		return err
	}
	usable := map[string]bool{}
	for _, a := range chart {
		usable[a.Code] = true
	}
	net := b.netAmounts()
	for i, l := range b.Lines {
		account, by := billAccount(l, *v, past, usable)
		r.LineBy = append(r.LineBy, by)
		if account == "" {
			r.why(whyNoAccount)
		} else if by == "ai" && l.Confidence < sureEnough {
			r.why(whyLowConfidence)
		}
		line := contracts.BillLine{Account: account, Description: l.Description, Qty: "1", UnitPrice: net[i].String()}
		if qty, price, ok := l.each(net[i]); ok {
			line.Qty, line.UnitPrice = qty, price
		}
		d.Lines = append(d.Lines, line)
	}
	if err := s.fitTax(ctx, tx, r, *v, past); err != nil {
		return err
	}
	return s.judgeBill(ctx, tx, r)
}

// judgeBill says what a person should look at.
func (s *Service) judgeBill(ctx context.Context, tx platform.Tx, r *BillReview) error {
	b, d := &r.Read, &r.Draft
	totals, err := s.books.BillTotals(ctx, tx, *d)
	if err != nil {
		return err
	}
	r.Total, r.Difference = totals.Total, totals.Total.Sub(b.Total)
	if d.VendorID != "" && r.PostedID == "" {
		if r.Similar, err = s.books.SimilarBills(ctx, tx, *d, b.Total); err != nil {
			return err
		}
	}
	open, err := s.books.OpenPeriod(ctx, tx, d.Date)
	if err != nil {
		return err
	}
	today := time.Now().Format(time.DateOnly)
	for _, x := range []struct {
		is  bool
		why string
	}{
		{len(r.Similar) > 0 && r.Similar[0].SameRef, whyDuplicate},
		{len(r.Similar) > 0 && !r.Similar[0].SameRef, whyMaybeTwice},
		{b.TotalOff, whyTotalOff},
		{b.LinesOff, whyLinesOff},
		{!b.TotalOff && !b.LinesOff && zero(r.Difference) != 0, whyTotalDiffers},
		{len(b.Unsure) > 0, whyUnsure},
		{len(b.Unseen) > 0, whyUnseenIn},
		{b.Others > 0, whySeveral},
		{b.PagesRead < b.Pages, whyPagesLeft},
		{b.Paid, whyPaid},
		{b.Inclusive, whyInclusive},
		{!open, whyPeriod},
		{b.Date > addDays(today, 1), whyDateAhead},
		{b.Date < addDays(today, -400), whyDateOld},
	} {
		if x.is {
			r.why(x.why)
		}
	}
	return nil
}

// netAmounts are the amounts of the lines before tax. Prices that include the
// tax are reduced in proportion; the largest line takes the odd cents.
func (b *billRead) netAmounts() []platform.Money {
	out := make([]platform.Money, len(b.Lines))
	for i, l := range b.Lines {
		out[i] = l.Amount
	}
	if !b.Inclusive {
		return out
	}
	tax, left, big := b.tax(), b.tax(), 0
	for i := range out {
		part := out[i].MulNoRound(tax.Decimal().Div(b.Total.Decimal())).RoundToMinorUnits(2)
		left = left.Sub(part)
		if out[i].Cmp(out[big]) > 0 {
			big = i
		}
		out[i] = out[i].Sub(part)
	}
	if len(out) > 0 {
		out[big] = out[big].Sub(left)
	}
	return out
}

// each is the quantity and price of a line, when they come to its amount.
func (l billReadLine) each(net platform.Money) (qty, price string, ok bool) {
	q, ok1 := platform.NewMoneyFromString(strings.TrimSpace(l.Qty))
	p, ok2 := parseAmount(l.UnitPrice)
	if !ok1 || !ok2 || !q.Equal(q.RoundToMinorUnits(4)) || !p.Equal(p.RoundToMinorUnits(4)) ||
		!q.MulNoRound(p.Decimal()).RoundToMinorUnits(2).Equal(net) {
		return "", "", false
	}
	return q.String(), p.String(), true
}

// matchVendor finds whose bill it is: a name a person matched before, the tax
// number, the same name, or the only vendor whose name begins alike.
func matchVendor(ctx context.Context, tx platform.Tx, v billVendor, list []contracts.Vendor) (*contracts.Vendor, string, error) {
	key := nameKey(v.Name)
	var id string
	err := tx.QueryRowContext(ctx, `SELECT vendor_id::text FROM intake.vendor_names WHERE company_id = $1::uuid AND name = $2`, company(tx), key).Scan(&id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, "", fmt.Errorf("intake: vendor name: %w", err)
	}
	only := func(is func(contracts.Vendor) bool) *contracts.Vendor {
		at := -1
		for i := range list {
			if is(list[i]) {
				if at >= 0 {
					return nil
				}
				at = i
			}
		}
		if at < 0 {
			return nil
		}
		return &list[at]
	}
	number := taxNumberKey(v.TaxNumber)
	for _, x := range []struct {
		by string
		is func(contracts.Vendor) bool
	}{
		{"remembered", func(c contracts.Vendor) bool { return c.ID == id }},
		{"tax_number", func(c contracts.Vendor) bool { return number != "" && taxNumberKey(c.TaxRegNo) == number }},
		{"name", func(c contracts.Vendor) bool { return key != "" && nameKey(c.Name) == key }},
		{"similar", func(c contracts.Vendor) bool { return beginsAlike(nameKey(c.Name), key) }},
	} {
		if c := only(x.is); c != nil {
			return c, x.by, nil
		}
	}
	return nil, "", nil
}

// beginsAlike reports whether one name is the beginning of the other: ROGERS
// and ROGERS COMMUNICATIONS CANADA.
func beginsAlike(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return len(a) >= 4 && strings.HasPrefix(b+" ", a+" ")
}

// lineKey is what a line is for, without dates and numbers.
func lineKey(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToUpper(s), func(r rune) bool { return !unicode.IsLetter(r) }), " ")
}

// billAccount is the account of a line: that of the same line on an earlier
// bill, the only one this vendor's bills were booked to, the vendor's own, or
// what the model proposed.
func billAccount(l billReadLine, v contracts.Vendor, past []contracts.BilledLine, usable map[string]bool) (account, by string) {
	key, one, same := lineKey(l.Description), "", true
	for _, p := range past {
		if !usable[p.Account] {
			continue
		}
		if key != "" && lineKey(p.Description) == key {
			return p.Account, "history"
		}
		same = same && (one == "" || one == p.Account)
		one = p.Account
	}
	switch {
	case one != "" && same:
		return one, "history"
	case usable[v.Account]:
		return v.Account, "vendor"
	case usable[l.Account]:
		return l.Account, "ai"
	}
	return "", ""
}

// Names of taxes as they are printed, French ones included.
var taxTypes = map[string]string{"GST": "GST", "TPS": "GST", "HST": "HST", "TVH": "HST", "PST": "PST", "RST": "PST", "TVP": "PST", "QST": "QST", "TVQ": "QST"}

// fitTax finds the tax code that gives the tax printed on the bill: first
// those earlier bills used, then the vendor's, then any. The core computes;
// the bill decides. Differences of a few cents become the vendor's amounts.
func (s *Service) fitTax(ctx context.Context, tx platform.Tx, r *BillReview, v contracts.Vendor, past []contracts.BilledLine) error {
	b, d := &r.Read, &r.Draft
	all, err := s.books.TaxCodes(ctx, tx)
	if err != nil {
		return err
	}
	var codes []string
	add := func(c string) {
		if c != "" && !slices.Contains(codes, c) && slices.ContainsFunc(all, func(x contracts.TaxCodeInfo) bool { return x.Code == c }) {
			codes = append(codes, c)
		}
	}
	for _, p := range past {
		add(p.TaxCode)
	}
	add(v.TaxCode)
	printed, known := map[string]platform.Money{}, true
	for _, t := range b.Taxes {
		kind, ok := taxTypes[t.Type]
		known = known && ok
		printed[kind] = printed[kind].Add(t.Amount)
	}
	want := b.tax()
	if zero(want) != 0 { // without tax only a code this vendor is known for says more than none
		for _, c := range all {
			add(c.Code)
		}
	}
	tolerance, _ := platform.NewMoneyFromString("0.05")
	near := func(a, b platform.Money) bool { return abs(a.Sub(b)).Cmp(tolerance) <= 0 }

	marked := slices.ContainsFunc(b.Lines, func(l billReadLine) bool { return !l.Taxed })
	with := func(code string, onlyTaxed bool) contracts.BillPosting {
		x := *d
		x.Lines = slices.Clone(d.Lines)
		for i := range x.Lines {
			if !onlyTaxed || b.Lines[i].Taxed {
				x.Lines[i].TaxCode = code
			}
		}
		return x
	}
	var byAmount *contracts.BillPosting
	for _, onlyTaxed := range []bool{true, false} {
		if onlyTaxed && !marked {
			continue
		}
		for _, c := range codes {
			x := with(c, onlyTaxed)
			got, err := s.books.BillTotals(ctx, tx, x)
			var refused *contracts.TaxError
			if errors.As(err, &refused) {
				continue // not in effect on that day
			}
			if err != nil {
				return err
			}
			if !near(got.Tax, want) || zero(got.Tax) == 0 != (zero(want) == 0) {
				continue
			}
			sums := map[string]platform.Money{}
			for _, t := range got.Taxes {
				kind := first(taxTypes[t.Type], t.Type)
				sums[kind] = sums[kind].Add(t.Amount)
			}
			fits := known && len(sums) == len(printed)
			for kind, m := range sums {
				p, ok := printed[kind]
				fits = fits && ok && near(m, p)
			}
			if zero(want) == 0 || fits {
				for _, t := range got.Taxes {
					kind := first(taxTypes[t.Type], t.Type)
					// Two taxes of one kind cannot be told apart on the bill.
					if p := printed[kind]; sums[kind].Equal(t.Amount) && zero(want) != 0 && !p.Equal(t.Amount) {
						x.Taxes = append(x.Taxes, contracts.BillTaxAmount{Code: t.Code, Amount: p.Decimal().StringFixed(2)})
					}
				}
				*d = x
				return nil
			}
			if byAmount == nil {
				if len(got.Taxes) == 1 && !got.Tax.Equal(want) {
					x.Taxes = append(x.Taxes, contracts.BillTaxAmount{Code: got.Taxes[0].Code, Amount: want.Decimal().StringFixed(2)})
				}
				byAmount = &x
			}
		}
	}
	switch {
	case zero(want) == 0:
	case byAmount != nil:
		*d = *byAmount
		r.why(whyCheckTax)
	default:
		r.why(whyTaxUnclear)
	}
	return nil
}

// summary is one line for the record of AI actions.
func (b *billRead) summary() string {
	what := "Bill"
	if b.Type == "credit_note" {
		what = "Vendor credit"
	}
	return clean(fmt.Sprintf("%s %s · %s · %s %s", what, b.Number, b.Vendor.Name, b.Total.Decimal().StringFixed(2), b.Currency), 300)
}

// proposal records what is proposed for a bill, for a person to approve.
func (s *Service) proposal(ctx context.Context, tx platform.Tx, doc string, r *BillReview) error {
	if r.Read.Type == "statement" || r.Read.Type == "other" {
		return nil
	}
	id, err := s.actions.Propose(ctx, tx, contracts.AIProposal{Action: actionPostBill, Purpose: purposeBill, Model: r.Read.Model,
		Ref: doc, Summary: r.Read.summary(), Input: r.Draft})
	if err != nil {
		return err
	}
	r.action = id
	if _, err := tx.ExecContext(ctx, `UPDATE intake.bills SET action_id = $2::uuid, updated_at = now() WHERE document_id = $1::uuid`, doc, id); err != nil {
		return fmt.Errorf("intake: proposal: %w", err)
	}
	return nil
}

func saveRead(ctx context.Context, tx platform.Tx, doc string, b billRead) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO intake.bills (document_id, company_id, read) VALUES ($1::uuid, $2, $3::jsonb)
		ON CONFLICT (document_id) DO UPDATE SET read = excluded.read, updated_at = now()`, doc, company(tx), jsonArg(b)); err != nil {
		return fmt.Errorf("intake: store bill: %w", err)
	}
	return nil
}

// processBill is the whole way from a file to a bill to review.
func (s *Service) processBill(ctx context.Context, c platform.CompanyID, d *Document, file []byte) error {
	pages, source, err := s.pagesOf(ctx, d.MimeType, file)
	if err != nil {
		return err
	}
	ask := reader{s.ai, c, d.ID}
	b, err := ask.readBill(ctx, pages)
	if err != nil {
		return err
	}
	var open []int
	var past *Memory
	var chart []contracts.CounterAccount
	var taxes []contracts.TaxCodeInfo
	if err := s.db.InTx(ctx, c, func(tx platform.Tx) error {
		if _, err := getDoc(ctx, tx, d.ID, true); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE intake.documents SET source = $2, pages = $3, currency = $4, updated_at = now() WHERE id = $1::uuid`,
			d.ID, source, len(pages), b.Currency); err != nil {
			return fmt.Errorf("intake: store bill: %w", err)
		}
		r := &BillReview{Read: b}
		if err := s.proposeBill(ctx, tx, r); err != nil {
			return err
		}
		open = nil
		for i, l := range r.Draft.Lines {
			if l.Account == "" {
				open = append(open, i)
			}
		}
		ready, err := s.ai.Ready(ctx, tx, purposeSuggest)
		if err != nil || !ready.OK {
			open = nil
			return err
		}
		if chart, err = s.books.CounterAccounts(ctx, tx); err != nil {
			return err
		}
		if taxes, err = s.books.TaxCodes(ctx, tx); err != nil {
			return err
		}
		usable := map[string]bool{}
		for _, a := range chart {
			usable[a.Code] = true
		}
		past, err = remembered(ctx, tx, usable)
		return err
	}); err != nil {
		return err
	}
	// Accounts help, but a review without them is still a review.
	var problem error
	if len(open) > 0 {
		lines := make([]toSuggest, len(open))
		for n, i := range open {
			lines[n] = toSuggest{Date: b.Date, Description: b.Vendor.Name + ": " + b.Lines[i].Description, Amount: neg(b.Lines[i].Amount)}
		}
		var got []proposal
		got, problem = ask.suggest(ctx, lines, past.Rules, chart, taxes)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		for n, i := range open {
			b.Lines[i].Account, b.Lines[i].Confidence = got[n].Account, got[n].Confidence
		}
	}
	return s.db.InTx(ctx, c, func(tx platform.Tx) error {
		if _, err := getDoc(ctx, tx, d.ID, true); err != nil {
			return err
		}
		if err := saveRead(ctx, tx, d.ID, b); err != nil {
			return err
		}
		r, err := s.reviewBill(ctx, tx, d.ID)
		if err != nil {
			return err
		}
		if err := s.proposal(ctx, tx, d.ID, r); err != nil {
			return err
		}
		code, detail := "", ""
		if problem != nil {
			code, detail = s.refusal(problem, "failed")
		}
		return setStatus(ctx, tx, d.ID, stReview, code, detail)
	})
}

// refreshBill notices that a posted bill was voided in the meantime: it then
// waits for a decision again.
func (s *Service) refreshBill(ctx context.Context, tx platform.Tx, d *Document) error {
	r, err := loadBill(ctx, tx, d.ID)
	if err != nil || r == nil || r.EntryID == "" {
		return err
	}
	live, err := s.books.Live(ctx, tx, []string{r.EntryID})
	if err != nil || live[r.EntryID] {
		return err
	}
	return s.reopenBill(ctx, tx, d, r, "The posted document was voided")
}

func (s *Service) reopenBill(ctx context.Context, tx platform.Tx, d *Document, r *BillReview, why string) error {
	if err := s.actions.Close(ctx, tx, r.action, why); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE intake.bills SET action_id = NULL, posted_kind = '', posted_id = NULL, posted_no = '', entry_id = NULL,
		       posted_at = NULL, posted_by = NULL, updated_at = now() WHERE document_id = $1::uuid`, d.ID); err != nil {
		return fmt.Errorf("intake: reopen bill: %w", err)
	}
	d.Status = stReview
	if err := setStatus(ctx, tx, d.ID, stReview, "", ""); err != nil {
		return err
	}
	again, err := s.reviewBill(ctx, tx, d.ID)
	if err != nil {
		return err
	}
	return s.proposal(ctx, tx, d.ID, again)
}

// Decision is what a person approved on the review page: the bill as it was
// on the screen, and which warnings they accepted.
type Decision struct {
	Bill   contracts.BillPosting `json:"bill"`
	Accept []string              `json:"accept"` // total_differs, duplicate
}

func billDoc(ctx context.Context, tx platform.Tx, id string) (Document, *BillReview, error) {
	d, err := getDoc(ctx, tx, id, true)
	if err != nil {
		return d, nil, err
	}
	if d.Kind != kindBill {
		return d, nil, refuse("wrong_kind", "the document is not a bill")
	}
	if d.Status != stReview && d.Status != stDone {
		return d, nil, refuse("busy", "the document is not open for review")
	}
	r, err := loadBill(ctx, tx, id)
	if err == nil && r == nil {
		err = refuse("busy", "the document has not been read")
	}
	return d, r, err
}

// PostBill posts the bill a person approved.
func (s *Service) PostBill(ctx context.Context, c platform.CompanyID, id string, in Decision) (Review, error) {
	var out Review
	var action string
	err := s.db.InTx(ctx, c, func(tx platform.Tx) error {
		action = ""
		d, r, err := billDoc(ctx, tx, id)
		if err != nil {
			return err
		}
		if r.PostedID != "" {
			return refuse("line_posted", "this bill is posted; take it back first")
		}
		if r.action == "" {
			return refuse("not_a_bill", "the document is not a bill")
		}
		b := in.Bill
		if !isUUID(b.VendorID) {
			return refuse("no_vendor", "choose the vendor")
		}
		if !validDate(string(b.Date)) || b.Due != "" && !validDate(string(b.Due)) {
			return refuse("bad_date", "not a date: "+string(b.Date)+" "+string(b.Due))
		}
		b.Ref, b.Memo = clean(b.Ref, 80), clean(b.Memo, 300)
		// The page showed both to the person; the server does not rely on it.
		totals, err := s.books.BillTotals(ctx, tx, b)
		if err != nil {
			return err
		}
		if !totals.Total.Equal(r.Read.Total) && !slices.Contains(in.Accept, whyTotalDiffers) {
			return refuse("total_differs", fmt.Sprintf("the total is %s, the document says %s",
				totals.Total.Decimal().StringFixed(2), r.Read.Total.Decimal().StringFixed(2)))
		}
		same, err := s.books.SimilarBills(ctx, tx, b, totals.Total)
		if err != nil {
			return err
		}
		if len(same) > 0 && !slices.Contains(in.Accept, whyDuplicate) {
			return refuse("duplicate", "the books may already have this bill: "+same[0].Number)
		}
		action = r.action
		made, err := s.actions.Approve(ctx, tx, action, b)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE intake.bills SET posted_kind = $2, posted_id = $3::uuid, posted_no = $4, entry_id = $5::uuid,
			       posted_at = now(), posted_by = NULLIF($6,'')::uuid, updated_at = now() WHERE document_id = $1::uuid`,
			id, made.Kind, made.ID, made.Number, made.EntryID, string(tx.UserID())); err != nil {
			return fmt.Errorf("intake: posted bill: %w", err)
		}
		if key := nameKey(r.Read.Vendor.Name); key != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO intake.vendor_names (company_id, name, vendor_id, updated_by) VALUES ($1, $2, $3::uuid, NULLIF($4,'')::uuid)
				ON CONFLICT (company_id, name) DO UPDATE SET vendor_id = excluded.vendor_id, updated_at = now(), updated_by = excluded.updated_by`,
				company(tx), key, b.VendorID, string(tx.UserID())); err != nil {
				return fmt.Errorf("intake: vendor name: %w", err)
			}
		}
		if err := setStatus(ctx, tx, id, stDone, "", ""); err != nil {
			return err
		}
		if err := s.audit.Record(ctx, tx, audit.Entry{Action: "intake.post", Entity: "intake.bills", EntityID: id,
			After: map[string]any{"ai_action": action, "entry": made.EntryID, "number": made.Number, "accepted": in.Accept, "file_name": d.FileName}}); err != nil {
			return err
		}
		out, err = s.Get(ctx, tx, id)
		return err
	})
	if err != nil && action != "" && ctx.Err() == nil {
		code, msg := s.refusal(err, "post_failed")
		s.actions.Failed(ctx, c, action, &contracts.AIError{Code: code, Msg: msg})
	}
	return out, err
}

// UndoBill voids the posted bill; the document waits for a decision again.
func (s *Service) UndoBill(ctx context.Context, tx platform.Tx, id string) (Review, error) {
	d, r, err := billDoc(ctx, tx, id)
	if err != nil {
		return Review{}, err
	}
	if r.PostedID == "" {
		return Review{}, refuse("not_posted", "this bill is not posted")
	}
	if err := s.books.VoidBill(ctx, tx, contracts.Posted{Kind: r.PostedKind, ID: r.PostedID, Number: r.PostedNo, EntryID: r.EntryID},
		"Taken back from "+d.FileName); err != nil {
		return Review{}, err
	}
	if err := s.reopenBill(ctx, tx, &d, r, "Taken back"); err != nil {
		return Review{}, err
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{Action: "intake.undo", Entity: "intake.bills", EntityID: id,
		After: map[string]any{"entry": r.EntryID, "number": r.PostedNo}}); err != nil {
		return Review{}, err
	}
	return s.Get(ctx, tx, id)
}
