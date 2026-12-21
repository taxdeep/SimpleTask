package settle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// Realized exchange gain / loss (COA audit D10).
//
// A foreign-currency invoice debits the control account at the invoice's
// rate; the receipt that settles it credits the control account at the
// receipt's rate. Once the two are matched, the foreign amounts cancel but
// the base amounts do not: the difference is a realized exchange gain or
// loss. Allocation posts it, so a fully settled document leaves nothing on
// the control account in base currency either:
//
//	left  = base share of the document + base share of the payment
//	        (signed, debit positive; the two have opposite signs)
//	left > 0: Dr exchange gain/loss, Cr control  (a loss)
//	left < 0: Dr control, Cr exchange gain/loss  (a gain)
//
// Each side's share of an allocation is its control-account base amount
// pro rata: round(allocated x base / foreign). An allocation of a whole
// document (or a whole payment) takes its exact base amount.
//
// The amount posted for an allocation is fx(total after) - fx(total before),
// and unallocating posts -fx(total), so whatever was posted for an
// allocation row is exactly undone when it is removed. The entries are
// dated on the later of the two documents' dates.

// docSide is one side of an allocation as the general ledger saw it.
type docSide struct {
	date    string
	control string         // control account code ("" = no control line)
	foreign decimal.Decimal // |sum(debit - credit)| on the control account
	base    decimal.Decimal // sum(base_debit - base_credit), signed
}

// share is this side's base amount of an allocation of amt.
func (d docSide) share(amt platform.Money) decimal.Decimal {
	if d.control == "" || d.foreign.IsZero() {
		return decimal.Zero
	}
	return amt.Decimal().Mul(d.base).Div(d.foreign).Round(2)
}

func readSide(ctx context.Context, tx platform.Tx, module, table, dateCol, id, currency string) (docSide, error) {
	var d docSide
	var entry sql.NullString
	err := tx.QueryRowContext(ctx, fmt.Sprintf(
		`SELECT %s::text, gl_entry_id::text FROM %s WHERE id = $1::uuid`, dateCol, table), id).
		Scan(&d.date, &entry)
	if err != nil {
		return d, fmt.Errorf("settle: read %s: %w", table, err)
	}
	if !entry.Valid {
		return d, nil
	}
	var foreign, base string
	err = tx.QueryRowContext(ctx, `
		SELECT a.code, abs(sum(l.debit - l.credit))::text, sum(l.base_debit - l.base_credit)::text
		FROM gl.journal_lines l JOIN gl.accounts a ON a.id = l.account_id
		WHERE l.entry_id = $1::uuid AND a.control_module = $2 AND l.currency = $3
		GROUP BY a.code
		ORDER BY a.code
		LIMIT 1`, entry.String, module, currency).Scan(&d.control, &foreign, &base)
	if errors.Is(err, sql.ErrNoRows) {
		return docSide{date: d.date}, nil
	}
	if err != nil {
		return d, fmt.Errorf("settle: read control lines: %w", err)
	}
	d.foreign, _ = decimal.NewFromString(foreign)
	d.base, _ = decimal.NewFromString(base)
	return d, nil
}

// fxPair holds both sides of one payment / document pair.
type fxPair struct {
	pay, doc docSide
}

// left is the base amount an allocation of amt leaves on the control
// account (debit positive).
func (p fxPair) left(amt platform.Money) decimal.Decimal {
	if amt.IsZero() {
		return decimal.Zero
	}
	return p.pay.share(amt).Add(p.doc.share(amt))
}

func (p fxPair) date() platform.Date {
	if p.pay.date > p.doc.date {
		return platform.Date(p.pay.date)
	}
	return platform.Date(p.doc.date)
}

// loadPair reads both sides, or reports ok=false when the pair is in the
// base currency (nothing to realize).
func loadPair(ctx context.Context, tx platform.Tx, s Spec, currency, paymentID, docID string) (fxPair, bool, error) {
	base, err := glapi.BaseCurrency(ctx, tx)
	if err != nil {
		return fxPair{}, false, err
	}
	if currency == "" || currency == base {
		return fxPair{}, false, nil
	}
	var p fxPair
	if p.pay, err = readSide(ctx, tx, s.Module, s.Payments, s.payDate(), paymentID, currency); err != nil {
		return fxPair{}, false, err
	}
	if p.doc, err = readSide(ctx, tx, s.Module, s.Docs, s.DocDate, docID, currency); err != nil {
		return fxPair{}, false, err
	}
	return p, true, nil
}

// postFX posts a realized exchange difference: delta is the base amount to
// move off the control account (debit positive, as left reports it).
func postFX(ctx context.Context, tx platform.Tx, gl glapi.Poster, s Spec, p fxPair, delta decimal.Decimal, ref string) error {
	if delta.IsZero() {
		return nil
	}
	control := p.doc.control
	if control == "" {
		control = p.pay.control
	}
	if control == "" {
		return nil
	}
	if gl == nil {
		return fmt.Errorf("settle: a realized exchange difference needs the gl poster")
	}
	fxCode, err := glapi.RoleCode(ctx, tx, glapi.RoleFXGainLoss)
	if err != nil {
		return err
	}
	base, err := glapi.BaseCurrency(ctx, tx)
	if err != nil {
		return err
	}
	amt, _ := platform.NewMoneyFromString(delta.Abs().StringFixed(2))
	one, _ := platform.NewMoneyFromString("1")
	zero := platform.ZeroMoney()
	controlLine := glapi.Line{AccountCode: control, Currency: base, Rate: one}
	fxLine := glapi.Line{AccountCode: fxCode, Currency: base, Rate: one}
	if delta.IsPositive() { // a loss: clear a debit left on the control account
		controlLine.Credit, controlLine.BaseCredit, controlLine.Debit, controlLine.BaseDebit = amt, amt, zero, zero
		fxLine.Debit, fxLine.BaseDebit, fxLine.Credit, fxLine.BaseCredit = amt, amt, zero, zero
	} else { // a gain
		controlLine.Debit, controlLine.BaseDebit, controlLine.Credit, controlLine.BaseCredit = amt, amt, zero, zero
		fxLine.Credit, fxLine.BaseCredit, fxLine.Debit, fxLine.BaseDebit = amt, amt, zero, zero
	}
	var nonce string
	if err := tx.QueryRowContext(ctx, `SELECT gen_random_uuid()::text`).Scan(&nonce); err != nil {
		return fmt.Errorf("settle: nonce: %w", err)
	}
	_, err = gl.Post(ctx, tx, glapi.PostRequest{
		IdempotencyKey: "settle-fx:" + nonce,
		Source:         glapi.SourceRef{Module: s.Module, ID: ref},
		EntryDate:      p.date(),
		EntryType:      glapi.EntryNormal,
		Memo:           "Realized exchange difference " + ref,
		Lines:          []glapi.Line{controlLine, fxLine},
	})
	if err != nil {
		return fmt.Errorf("settle: post realized exchange difference: %w", err)
	}
	return nil
}
