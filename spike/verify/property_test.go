package verify

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"acctspike/engine/gl"
	"acctspike/engine/platform"
)

// Property: after ANY sequence of postings, reversals, replays and period
// closings, the trial balance is zero and gl.balances equals a recomputation
// from the journal lines. Rejected operations must leave no trace.
func TestLedgerInvariantsUnderRandomOperations(t *testing.T) {
	ctx := context.Background()
	const seeds, opsPerSeed = 20, 120

	for seed := int64(1); seed <= seeds; seed++ {
		r := rand.New(rand.NewSource(seed))
		c := newCompany(t)
		accounts := []uuid.UUID{c.Cash, c.Bank, c.Receivable, c.Equity, c.Revenue, c.Expense}
		currencies := []struct {
			code string
			rate string
		}{{"CAD", "1"}, {"USD", "1.3712345678"}, {"JPY", "0.0091234567"}}

		var postedIDs []uuid.UUID
		var keys []string
		accepted, rejected := 0, 0

		for op := 0; op < opsPerSeed; op++ {
			var err error
			switch k := r.Intn(100); {
			case k < 60: // post a random multi-currency entry
				key := fmt.Sprintf("p-%d-%d", seed, op)
				req := gl.PostRequest{IdempotencyKey: key, SourceModule: "prop", SourceID: key,
					EntryDate: date(1+r.Intn(12), 1+r.Intn(28))}
				cur := currencies[r.Intn(len(currencies))]
				rate := dec(cur.rate)
				pairs := 1 + r.Intn(4)
				for i := 0; i < pairs; i++ {
					amt := decimal.New(int64(1+r.Intn(9_999_999)), -2) // 0.01 .. 99999.99
					req.Lines = append(req.Lines,
						gl.Line{AccountID: accounts[r.Intn(len(accounts))], Currency: cur.code, FxRate: rate, Debit: amt},
						gl.Line{AccountID: accounts[r.Intn(len(accounts))], Currency: cur.code, FxRate: rate, Credit: amt})
				}
				var e gl.PostedEntry
				err = appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
					var err error
					e, err = poster.Post(ctx, tx, req)
					return err
				})
				if err == nil {
					postedIDs = append(postedIDs, e.ID)
					keys = append(keys, key)
				}
			case k < 80: // reverse a random earlier entry (may already be reversed)
				if len(postedIDs) == 0 {
					continue
				}
				id := postedIDs[r.Intn(len(postedIDs))]
				var e gl.PostedEntry
				err = appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
					var err error
					e, err = poster.Reverse(ctx, tx, gl.ReverseRequest{
						IdempotencyKey: fmt.Sprintf("r-%d-%d", seed, op), EntryID: id,
						ReverseDate: date(1+r.Intn(12), 1+r.Intn(28))})
					return err
				})
				if err == nil {
					postedIDs = append(postedIDs, e.ID)
				}
			case k < 90: // replay an earlier idempotency key with the same source
				if len(keys) == 0 {
					continue
				}
				key := keys[r.Intn(len(keys))]
				err = appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
					e, err := poster.Post(ctx, tx, gl.PostRequest{IdempotencyKey: key, SourceModule: "prop", SourceID: key,
						EntryDate: date(1, 1), Lines: []gl.Line{
							{AccountID: c.Cash, Currency: "CAD", FxRate: one, Debit: dec("1")},
							{AccountID: c.Bank, Currency: "CAD", FxRate: one, Credit: dec("1")}}})
					if err == nil && !e.Replayed {
						return errors.New("replay created a new entry")
					}
					return err
				})
				if err != nil {
					t.Fatalf("seed %d op %d: replay: %v", seed, op, err)
				}
			case k < 95: // close a random period
				err = appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
					_, err := tx.Exec(ctx,
						`UPDATE gl.periods SET status = 'closed' WHERE company_id = $1 AND period_no = $2`, c.ID, 1+r.Intn(12))
					return err
				})
			default: // an unbalanced entry: must be rejected and leave nothing behind
				key := fmt.Sprintf("bad-%d-%d", seed, op)
				err = appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
					_, err := poster.Post(ctx, tx, gl.PostRequest{IdempotencyKey: key, SourceModule: "prop", SourceID: key,
						EntryDate: date(1+r.Intn(12), 1), Lines: []gl.Line{
							{AccountID: c.Cash, Currency: "CAD", FxRate: one, Debit: dec("10")},
							{AccountID: c.Bank, Currency: "CAD", FxRate: one, Credit: dec("10.01")}}})
					return err
				})
				if err == nil {
					t.Fatalf("seed %d op %d: unbalanced entry was accepted", seed, op)
				}
			}
			if err != nil {
				rejected++
				// Only business rejections are acceptable; anything else is a bug.
				if !(errors.Is(err, gl.ErrPeriodNotOpen) || errors.Is(err, gl.ErrAlreadyReversed) ||
					errors.Is(err, gl.ErrUnbalanced)) {
					t.Fatalf("seed %d op %d: unexpected error: %v", seed, op, err)
				}
			} else {
				accepted++
			}
		}

		checkLedger(t, c)

		// No drafts may survive: every rejected posting rolled back completely.
		err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			var drafts, orphanLines int
			if err := tx.QueryRow(ctx,
				`SELECT (SELECT count(*) FROM gl.journal_entries WHERE company_id = $1 AND status <> 'posted'),
				        (SELECT count(*) FROM gl.journal_lines l WHERE l.company_id = $1
				           AND NOT EXISTS (SELECT 1 FROM gl.journal_entries e WHERE e.id = l.entry_id AND e.status = 'posted'))`,
				c.ID).Scan(&drafts, &orphanLines); err != nil {
				return err
			}
			if drafts != 0 || orphanLines != 0 {
				t.Errorf("seed %d: %d leftover drafts, %d orphan lines", seed, drafts, orphanLines)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if t.Failed() {
			t.Fatalf("seed %d failed (accepted %d, rejected %d)", seed, accepted, rejected)
		}
	}
	t.Logf("RESULT property: %d seeds x %d random operations, invariants held", seeds, opsPerSeed)
}
