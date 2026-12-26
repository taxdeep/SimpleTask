package bizdoc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

// Request identifies the request that posts a document, to recognise one
// that is sent again: after a lost response the same form is posted once
// more, and must get the document it already made instead of a second one.
type Request struct {
	Table     string // ar.invoices
	NumberCol string // invoice_no
	PartyCol  string // contact_id
	Key       string // the request's idempotency key; "" is never recognised
	Number    string // the number asked for, "" for the next one
	Party     string // the customer or vendor, "" for none
}

// Recorded is the document a request made the first time.
type Recorded struct{ ID, Number, Status string }

// LockKey holds back other requests with the same key until the transaction
// ends, so that the second of two sent at once finds what the first made.
func LockKey(ctx context.Context, tx platform.Tx, key string) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('request:' || $1 || ':' || $2, 0))`,
		string(tx.CompanyID()), key); err != nil {
		return fmt.Errorf("bizdoc: lock request: %w", err)
	}
	return nil
}

// Recorded finds the document this request already made, nil for a new
// request. It is refused when that document is void, or has another number or
// party; the rest is compared by posting again under the same key, which the
// ledger answers with the same entry or an error for Recorded.Check.
func (r Request) Recorded(ctx context.Context, tx platform.Tx) (*Recorded, error) {
	if r.Key == "" {
		return nil, nil
	}
	if err := LockKey(ctx, tx, r.Key); err != nil {
		return nil, err
	}
	var d Recorded
	var party string
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT id::text, %s, status, COALESCE(%s::text, '') FROM %s
		WHERE company_id = $1 AND idempotency_key = $2`, r.NumberCol, r.PartyCol, r.Table),
		string(tx.CompanyID()), r.Key).Scan(&d.ID, &d.Number, &d.Status, &party)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("bizdoc: find request: %w", err)
	}
	if d.Status == "void" || party != r.Party || (r.Number != "" && r.Number != d.Number) {
		return nil, d.Differs()
	}
	return &d, nil
}

// Differs is the refusal of a request that made this document before, but
// now asks for something else.
func (d *Recorded) Differs() error {
	return &ConflictError{Code: "doc.already_recorded",
		Msg: "this request was already recorded as " + d.Number + ", with different contents"}
}

// Check turns the ledger's refusal of a used key into Differs.
func (d *Recorded) Check(err error) error {
	var e *gl_domain.InputError
	if d != nil && errors.As(err, &e) && e.Code == "gl.idempotency_conflict" {
		return d.Differs()
	}
	return err
}

// CheckLine refuses a quantity or price with more decimals than are stored
// (4): the amount would not be the one the form showed. line counts from 1.
func CheckLine(line int, qty, price platform.Money) error {
	for _, m := range []platform.Money{qty, price} {
		if !m.Equal(m.RoundToMinorUnits(4)) {
			return gl_domain.Refuse("doc.too_many_decimals", "line %d: %s has more than 4 decimals", line, m)
		}
	}
	return nil
}

// LineNumber parses a line's quantity or price; "" is zero, and anything that
// is not a number is refused instead of counting as zero.
func LineNumber(line int, s string) (platform.Money, error) {
	if s == "" {
		return platform.ZeroMoney(), nil
	}
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		return m, gl_domain.Refuse("doc.bad_number", "line %d: %q is not a number", line, s)
	}
	return m, nil
}
