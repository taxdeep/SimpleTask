// Package settle implements payment allocation (核销) for the AR and AP
// modules: matching a receipt/payment against open invoices/bills.
//
// The payment already moved the money between cash and the control account;
// allocation records WHICH documents the money settles. In the base currency
// it posts nothing and can be changed (or undone) at any time. A foreign
// pair posts its realized exchange difference (fx.go), dated on the later of
// the two documents, so that period must be open.
//
// Rules, enforced here under row locks so two concurrent requests cannot
// over-settle:
//   - the payment and the document must be posted (not void/draft);
//   - same currency (a foreign-currency pair at two rates posts the realized
//     exchange difference: see fx.go);
//   - same customer/vendor when both sides name one;
//   - each amount > 0, no more than the document's open balance, and in
//     total no more than the payment's unallocated amount.
//
// Lock order is always payment first, then documents by id, so concurrent
// allocations and unallocations cannot deadlock.
package settle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// Spec names the tables and columns of one module. All values are fixed
// identifiers chosen in code, never user input.
type Spec struct {
	Module   string // "ar" | "ap": the error-code prefix
	Payments string // e.g. ar.payments
	PayParty string // party column on the payments table
	Docs     string // e.g. ar.invoices
	DocParty string // party column on the documents table
	DocNo    string // document number column
	DocDate  string // document date column
	Allocs   string // e.g. ar.payment_allocations
	DocFK    string // allocation column referencing the document

	// The allocating side defaults to a receipt / payment table; a credit
	// note is allocated the same way with these set (empty = default).
	PayNo     string // number column, default payment_no
	PayAmount string // amount column, default amount
	PayFK     string // allocation column referencing it, default payment_id
	PayDate   string // date column, default payment_date
	Kind      string // reported in Allocation.Kind, e.g. receipt, credit
}

func (s Spec) payNo() string     { return or(s.PayNo, "payment_no") }
func (s Spec) payAmount() string { return or(s.PayAmount, "amount") }
func (s Spec) payFK() string     { return or(s.PayFK, "payment_id") }
func (s Spec) payDate() string   { return or(s.PayDate, "payment_date") }

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// Item is one requested allocation.
type Item struct {
	DocID  string
	Amount platform.Money
}

// Allocation is a stored allocation, with both documents' numbers.
type Allocation struct {
	ID string `json:"id"`
	// Kind is the allocating document type (receipt, payment, credit,
	// vcredit); PaymentID / PaymentNo identify it whatever its kind.
	Kind      string `json:"kind"`
	PaymentID string `json:"payment_id"`
	PaymentNo string `json:"payment_no"`
	DocID     string `json:"doc_id"`
	DocNo     string `json:"doc_no"`
	DocDate   string `json:"doc_date"`
	Amount    string `json:"amount"`
	CreatedAt string `json:"created_at"`
}

// Error is a rule violation. Code is stable (the HTTP layer prefixes it with
// the module, e.g. ar.alloc.exceeds_balance); Message is for people.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func fail(code, format string, args ...any) error {
	return &Error{Code: "alloc." + code, Message: fmt.Sprintf(format, args...)}
}

// AsError reports whether err is (or wraps) a rule violation.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsUUID reports whether s is a canonical UUID (so a bad id is "not found",
// not a SQL cast error).
func IsUUID(s string) bool { return uuidRE.MatchString(s) }

// StatusFor is a document's stored status after settlement: paid when fully
// settled, posted otherwise. (Lists show "partial" for posted documents with
// something settled; see DisplayStatusSQL.)
func StatusFor(paid, total platform.Money) string {
	if !paid.IsZero() && paid.Cmp(total) >= 0 {
		return "paid"
	}
	return "posted"
}

// DisplayStatusSQL is the status a list shows for a document aliased `d`.
func DisplayStatusSQL(d string) string {
	return fmt.Sprintf(`CASE WHEN %[1]s.status = 'posted' AND %[1]s.amount_paid > 0 THEN 'partial' ELSE %[1]s.status END`, d)
}

type payment struct {
	no, status, currency, party string
	amount, allocated          platform.Money
}

func (p payment) unallocated() platform.Money { return p.amount.Sub(p.allocated) }

// lockPayment locks the payment row and then reads its allocated total. The
// total needs a statement of its own: one that waited for the lock still sees
// the allocations as they were before it waited, because allocating does not
// change the payment row, and would let two requests use the same money.
func lockPayment(ctx context.Context, tx platform.Tx, s Spec, id string) (payment, error) {
	if !IsUUID(id) {
		return payment{}, fail("payment_not_found", "payment %s not found", id)
	}
	var p payment
	var amount, allocated string
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT %[3]s, status, currency, COALESCE(%[2]s::text,''), %[4]s::text
		FROM %[1]s WHERE id = $1::uuid
		FOR UPDATE`, s.Payments, s.PayParty, s.payNo(), s.payAmount()), id).
		Scan(&p.no, &p.status, &p.currency, &p.party, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		return payment{}, fail("payment_not_found", "payment %s not found", id)
	}
	if err != nil {
		return payment{}, fmt.Errorf("settle: lock payment: %w", err)
	}
	if err := tx.QueryRowContext(ctx, fmt.Sprintf(
		`SELECT COALESCE(sum(amount),0)::text FROM %s WHERE %s = $1::uuid`, s.Allocs, s.payFK()), id).
		Scan(&allocated); err != nil {
		return payment{}, fmt.Errorf("settle: read allocated: %w", err)
	}
	p.amount, _ = platform.NewMoneyFromString(amount)
	p.allocated, _ = platform.NewMoneyFromString(allocated)
	return p, nil
}

type doc struct {
	no, status, currency, party string
	total, paid                 platform.Money
}

func (d doc) balance() platform.Money { return d.total.Sub(d.paid) }

func lockDoc(ctx context.Context, tx platform.Tx, s Spec, id string) (doc, error) {
	if !IsUUID(id) {
		return doc{}, fail("doc_not_found", "document %s not found", id)
	}
	var d doc
	var total, paid string
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT %[2]s, status, currency, COALESCE(%[3]s::text,''), total::text, amount_paid::text
		FROM %[1]s WHERE id = $1::uuid
		FOR UPDATE`, s.Docs, s.DocNo, s.DocParty), id).
		Scan(&d.no, &d.status, &d.currency, &d.party, &total, &paid)
	if errors.Is(err, sql.ErrNoRows) {
		return doc{}, fail("doc_not_found", "document %s not found", id)
	}
	if err != nil {
		return doc{}, fmt.Errorf("settle: lock document: %w", err)
	}
	d.total, _ = platform.NewMoneyFromString(total)
	d.paid, _ = platform.NewMoneyFromString(paid)
	return d, nil
}

func setPaid(ctx context.Context, tx platform.Tx, s Spec, id string, d doc, paid platform.Money) error {
	_, err := tx.ExecContext(ctx, fmt.Sprintf(`
		UPDATE %s SET amount_paid = $1, status = $2, version = version + 1
		WHERE id = $3::uuid`, s.Docs),
		paid.String(), StatusFor(paid, d.total), id)
	if err != nil {
		return fmt.Errorf("settle: update document: %w", err)
	}
	return nil
}

// Allocate settles documents with a payment. Either every item is applied or
// none is (the caller's transaction rolls back on error). Two items for the
// same document are merged; an existing allocation to a document is increased.
// gl posts the realized exchange difference of a foreign pair (fx.go).
func Allocate(ctx context.Context, tx platform.Tx, gl glapi.Poster, s Spec, paymentID string, items []Item) error {
	return AllocateExpecting(ctx, tx, gl, s, paymentID, items, nil)
}

// AllocateExpecting is Allocate for a request that says what the payment had
// left to allocate when it was made: when that is no longer so (the request
// was sent twice, or someone else allocated meanwhile), nothing is allocated.
// A nil expected is not checked.
func AllocateExpecting(ctx context.Context, tx platform.Tx, gl glapi.Poster, s Spec, paymentID string, items []Item, expected *platform.Money) error {
	if len(items) == 0 {
		return fail("empty", "nothing to allocate")
	}
	merged := map[string]platform.Money{}
	for _, it := range items {
		if it.Amount.Cmp(platform.ZeroMoney()) <= 0 {
			return fail("bad_amount", "allocation amount must be greater than 0")
		}
		if cur, ok := merged[it.DocID]; ok {
			merged[it.DocID] = cur.Add(it.Amount)
		} else {
			merged[it.DocID] = it.Amount
		}
	}
	ids := make([]string, 0, len(merged))
	for id := range merged {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	p, err := lockPayment(ctx, tx, s, paymentID)
	if err != nil {
		return err
	}
	if p.status != "posted" {
		return fail("payment_not_open", "payment %s is %s", p.no, p.status)
	}
	if expected != nil && !expected.Equal(p.unallocated()) {
		return fail("changed", "payment %s now has %s unallocated, not %s", p.no, p.unallocated(), *expected)
	}
	want := platform.ZeroMoney()
	for _, id := range ids {
		want = want.Add(merged[id])
	}
	if want.Cmp(p.unallocated()) > 0 {
		return fail("exceeds_unallocated", "payment %s has %s unallocated; cannot allocate %s",
			p.no, p.unallocated(), want)
	}

	for _, id := range ids {
		amt := merged[id]
		d, err := lockDoc(ctx, tx, s, id)
		if err != nil {
			return err
		}
		if d.status != "posted" && d.status != "paid" {
			return fail("doc_not_open", "%s is %s", d.no, d.status)
		}
		if d.currency != p.currency {
			return fail("currency_mismatch", "%s is in %s but payment %s is in %s",
				d.no, d.currency, p.no, p.currency)
		}
		if p.party != "" && d.party != "" && p.party != d.party {
			return fail("party_mismatch", "%s belongs to a different customer/vendor than payment %s", d.no, p.no)
		}
		if amt.Cmp(d.balance()) > 0 {
			return fail("exceeds_balance", "%s has %s open; cannot allocate %s", d.no, d.balance(), amt)
		}
		var total string
		if err := tx.QueryRowContext(ctx, fmt.Sprintf(`
			INSERT INTO %[1]s AS a (company_id, %[3]s, %[2]s, amount, created_by)
			VALUES ($1, $2::uuid, $3::uuid, $4, NULLIF($5,'')::uuid)
			ON CONFLICT (%[3]s, %[2]s) DO UPDATE SET amount = a.amount + EXCLUDED.amount
			RETURNING amount::text`,
			s.Allocs, s.DocFK, s.payFK()),
			string(tx.CompanyID()), paymentID, id, amt.String(), string(tx.UserID())).Scan(&total); err != nil {
			return fmt.Errorf("settle: insert allocation: %w", err)
		}
		if err := setPaid(ctx, tx, s, id, d, d.paid.Add(amt)); err != nil {
			return err
		}
		pair, foreign, err := loadPair(ctx, tx, s, p.currency, paymentID, id)
		if err != nil {
			return err
		}
		if foreign {
			after, _ := platform.NewMoneyFromString(total)
			delta := pair.left(after).Sub(pair.left(after.Sub(amt)))
			if err := postFX(ctx, tx, gl, s, pair, delta, p.no+" / "+d.no); err != nil {
				return err
			}
		}
	}
	return nil
}

// Matches reports whether a payment is allocated exactly as items ask, and
// how much that is. It recognises a payment request that is sent again.
func Matches(ctx context.Context, tx platform.Tx, s Spec, paymentID string, items []Item) (platform.Money, bool, error) {
	want := map[string]platform.Money{}
	for _, it := range items {
		want[strings.ToLower(it.DocID)] = want[strings.ToLower(it.DocID)].Add(it.Amount)
	}
	total, same := platform.ZeroMoney(), true
	have, err := List(ctx, tx, s, paymentID, "")
	if err != nil {
		return total, false, err
	}
	for _, a := range have {
		m, _ := platform.NewMoneyFromString(a.Amount)
		w, ok := want[a.DocID]
		same = same && ok && w.Equal(m)
		total = total.Add(m)
	}
	return total, same && len(have) == len(want), nil
}

// AllocateUpTo settles one document with as much of the payment as both
// allow, up to max: min(max, unallocated, open balance). It returns the
// amount allocated, which is zero when either side has nothing left.
// It backs the "record a receipt for this invoice" shortcut.
func AllocateUpTo(ctx context.Context, tx platform.Tx, gl glapi.Poster, s Spec, paymentID, docID string, max platform.Money) (platform.Money, error) {
	p, err := lockPayment(ctx, tx, s, paymentID)
	if err != nil {
		return platform.ZeroMoney(), err
	}
	d, err := lockDoc(ctx, tx, s, docID)
	if err != nil {
		return platform.ZeroMoney(), err
	}
	amt := minMoney(max, minMoney(p.unallocated(), d.balance()))
	if amt.Cmp(platform.ZeroMoney()) <= 0 {
		return platform.ZeroMoney(), nil
	}
	return amt, Allocate(ctx, tx, gl, s, paymentID, []Item{{DocID: docID, Amount: amt}})
}

// Unallocate removes one allocation and reopens its document by its amount,
// reversing the realized exchange difference a foreign pair posted.
func Unallocate(ctx context.Context, tx platform.Tx, gl glapi.Poster, s Spec, allocationID string) error {
	if !IsUUID(allocationID) {
		return fail("not_found", "allocation %s not found", allocationID)
	}
	var paymentID, docID string
	err := tx.QueryRowContext(ctx, fmt.Sprintf(
		`SELECT %s::text, %s::text FROM %s WHERE id = $1::uuid`, s.payFK(), s.DocFK, s.Allocs),
		allocationID).Scan(&paymentID, &docID)
	if errors.Is(err, sql.ErrNoRows) {
		return fail("not_found", "allocation %s not found", allocationID)
	}
	if err != nil {
		return fmt.Errorf("settle: read allocation: %w", err)
	}
	// Same lock order as Allocate: payment, then document.
	p, err := lockPayment(ctx, tx, s, paymentID)
	if err != nil {
		return err
	}
	d, err := lockDoc(ctx, tx, s, docID)
	if err != nil {
		return err
	}
	var amount string
	err = tx.QueryRowContext(ctx, fmt.Sprintf(
		`DELETE FROM %s WHERE id = $1::uuid RETURNING amount::text`, s.Allocs),
		allocationID).Scan(&amount)
	if errors.Is(err, sql.ErrNoRows) { // removed concurrently
		return fail("not_found", "allocation %s not found", allocationID)
	}
	if err != nil {
		return fmt.Errorf("settle: delete allocation: %w", err)
	}
	amt, _ := platform.NewMoneyFromString(amount)
	paid := d.paid.Sub(amt)
	if paid.Cmp(platform.ZeroMoney()) < 0 {
		paid = platform.ZeroMoney()
	}
	if err := setPaid(ctx, tx, s, docID, d, paid); err != nil {
		return err
	}
	pair, foreign, err := loadPair(ctx, tx, s, p.currency, paymentID, docID)
	if err != nil || !foreign {
		return err
	}
	return postFX(ctx, tx, gl, s, pair, pair.left(amt).Neg(), p.no+" / "+d.no+" (removed)")
}

// List returns allocations of a payment, or of a document (one of the two
// ids is set), oldest first.
func List(ctx context.Context, tx platform.Tx, s Spec, paymentID, docID string) ([]Allocation, error) {
	out := make([]Allocation, 0)
	col, id := "a."+s.payFK(), paymentID
	if paymentID == "" {
		col, id = "a."+s.DocFK, docID
	}
	if !IsUUID(id) {
		return out, nil
	}
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT a.id::text, a.%[8]s::text, p.%[9]s, d.id::text, d.%[4]s,
		       d.%[5]s::text, a.amount::text, a.created_at::text
		FROM %[1]s a
		JOIN %[2]s p ON p.id = a.%[8]s
		JOIN %[3]s d ON d.id = a.%[6]s
		WHERE %[7]s = $1::uuid
		ORDER BY a.created_at, d.%[4]s`,
		s.Allocs, s.Payments, s.Docs, s.DocNo, s.DocDate, s.DocFK, col, s.payFK(), s.payNo()), id)
	if err != nil {
		return nil, fmt.Errorf("settle: list allocations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		a := Allocation{Kind: s.Kind}
		if err := rows.Scan(&a.ID, &a.PaymentID, &a.PaymentNo, &a.DocID, &a.DocNo,
			&a.DocDate, &a.Amount, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func minMoney(a, b platform.Money) platform.Money {
	if a.Cmp(b) <= 0 {
		return a
	}
	return b
}
