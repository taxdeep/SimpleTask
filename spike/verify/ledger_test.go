package verify

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"acctspike/engine/gl"
	"acctspike/engine/platform"
)

func TestPosterBasics(t *testing.T) {
	ctx := context.Background()
	c := newCompany(t)

	e1 := mustPost(t, c, simpleEntry("k1", date(1, 10), c.Cash, c.Revenue, "100.25"))
	e2 := mustPost(t, c, simpleEntry("k2", date(1, 11), c.Expense, c.Cash, "40"))
	if e1.EntryNo != 1 || e2.EntryNo != 2 {
		t.Errorf("entry numbers = %d, %d; want 1, 2", e1.EntryNo, e2.EntryNo)
	}

	t.Run("idempotent replay returns the same entry", func(t *testing.T) {
		again := mustPost(t, c, simpleEntry("k1", date(1, 10), c.Cash, c.Revenue, "100.25"))
		if again.ID != e1.ID || !again.Replayed {
			t.Errorf("replay returned %+v; want id %s with Replayed", again, e1.ID)
		}
	})

	t.Run("unbalanced entry is refused by the application", func(t *testing.T) {
		req := simpleEntry("k-unbal", date(1, 10), c.Cash, c.Revenue, "10")
		req.Lines[1].Credit = dec("9.99")
		err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			_, err := poster.Post(ctx, tx, req)
			return err
		})
		if !errors.Is(err, gl.ErrUnbalanced) {
			t.Errorf("want ErrUnbalanced, got %v", err)
		}
	})

	t.Run("reverse posts a mirror entry in the reversal date's period", func(t *testing.T) {
		var rev gl.PostedEntry
		err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			var err error
			rev, err = poster.Reverse(ctx, tx, gl.ReverseRequest{
				IdempotencyKey: "rev-k2", EntryID: e2.ID, ReverseDate: date(2, 3), Reason: "wrong amount"})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if rev.EntryNo != 3 {
			t.Errorf("reversal number = %d; want 3", rev.EntryNo)
		}
		// Second reversal with a different key must fail.
		err = appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			_, err := poster.Reverse(ctx, tx, gl.ReverseRequest{
				IdempotencyKey: "rev-k2-again", EntryID: e2.ID, ReverseDate: date(2, 4)})
			return err
		})
		if !errors.Is(err, gl.ErrAlreadyReversed) {
			t.Errorf("want ErrAlreadyReversed, got %v", err)
		}
	})

	t.Run("closed period refuses posting but its entries can be reversed later", func(t *testing.T) {
		err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE gl.periods SET status = 'closed' WHERE company_id = $1 AND period_no = 1`, c.ID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		err = appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			_, err := poster.Post(ctx, tx, simpleEntry("k-closed", date(1, 20), c.Cash, c.Revenue, "5"))
			return err
		})
		if !errors.Is(err, gl.ErrPeriodNotOpen) {
			t.Errorf("want ErrPeriodNotOpen, got %v", err)
		}
		// e1 is dated in closed January; reversing it in March must work.
		err = appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			_, err := poster.Reverse(ctx, tx, gl.ReverseRequest{
				IdempotencyKey: "rev-k1", EntryID: e1.ID, ReverseDate: date(3, 1)})
			return err
		})
		if err != nil {
			t.Errorf("reversing an entry of a closed period into an open one failed: %v", err)
		}
	})

	checkLedger(t, c)
}

// These go around the Poster with raw SQL as the application role. The
// database itself must refuse every one of them.
func TestDatabaseRefusesBypass(t *testing.T) {
	ctx := context.Background()
	c := newCompany(t)
	posted := mustPost(t, c, simpleEntry("imm-1", date(1, 10), c.Cash, c.Revenue, "100"))

	var periodID uuid.UUID
	if err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
		return tx.QueryRow(ctx, `SELECT id FROM gl.periods WHERE company_id = $1 AND period_no = 1`, c.ID).Scan(&periodID)
	}); err != nil {
		t.Fatal(err)
	}

	insertDraft := func(tx platform.Tx, id uuid.UUID, period uuid.UUID) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO gl.journal_entries (id, company_id, period_id, fiscal_year, entry_date, entry_type, status, idempotency_key, source_module, source_id)
			 VALUES ($1, $2, $3, 2026, '2026-01-10', 'normal', 'draft', $4, 'raw', 'raw')`,
			id, c.ID, period, "raw-"+id.String())
		return err
	}
	insertLine := func(tx platform.Tx, entry, account uuid.UUID, no int, debit, credit string) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO gl.journal_lines (company_id, entry_id, line_no, account_id, currency, debit, credit, base_debit, base_credit)
			 VALUES ($1, $2, $3, $4, 'CAD', $5::numeric, $6::numeric, $5::numeric, $6::numeric)`,
			c.ID, entry, no, account, debit, credit)
		return err
	}

	cases := []struct {
		name string
		code string
		fn   func(tx platform.Tx) error
	}{
		{"update a posted entry", "GL002", func(tx platform.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE gl.journal_entries SET memo = 'edited' WHERE id = $1`, posted.ID)
			return err
		}},
		{"un-post a posted entry", "GL002", func(tx platform.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE gl.journal_entries SET status = 'draft' WHERE id = $1`, posted.ID)
			return err
		}},
		{"delete a posted entry", "GL002", func(tx platform.Tx) error {
			_, err := tx.Exec(ctx, `DELETE FROM gl.journal_entries WHERE id = $1`, posted.ID)
			return err
		}},
		{"update a line of a posted entry", "GL002", func(tx platform.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE gl.journal_lines SET debit = debit + 1, base_debit = base_debit + 1 WHERE entry_id = $1 AND debit > 0`, posted.ID)
			return err
		}},
		{"delete a line of a posted entry", "GL002", func(tx platform.Tx) error {
			_, err := tx.Exec(ctx, `DELETE FROM gl.journal_lines WHERE entry_id = $1`, posted.ID)
			return err
		}},
		{"add a line to a posted entry", "GL002", func(tx platform.Tx) error {
			return insertLine(tx, posted.ID, c.Cash, 3, "1", "0")
		}},
		{"insert an entry already posted", "GL001", func(tx platform.Tx) error {
			_, err := tx.Exec(ctx,
				`INSERT INTO gl.journal_entries (id, company_id, period_id, fiscal_year, entry_no, entry_date, entry_type, status, idempotency_key, source_module, source_id)
				 VALUES ($1, $2, $3, 2026, 999, '2026-01-10', 'normal', 'posted', 'raw-posted', 'raw', 'raw')`,
				uuid.New(), c.ID, periodID)
			return err
		}},
		{"post an unbalanced entry", "GL005", func(tx platform.Tx) error {
			id := uuid.New()
			if err := insertDraft(tx, id, periodID); err != nil {
				return err
			}
			if err := insertLine(tx, id, c.Cash, 1, "100", "0"); err != nil {
				return err
			}
			if err := insertLine(tx, id, c.Revenue, 2, "0", "99"); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE gl.journal_entries SET status = 'posted', entry_no = 500 WHERE id = $1`, id)
			return err
		}},
		{"post an entry with one line", "GL004", func(tx platform.Tx) error {
			id := uuid.New()
			if err := insertDraft(tx, id, periodID); err != nil {
				return err
			}
			if err := insertLine(tx, id, c.Cash, 1, "100", "0"); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE gl.journal_entries SET status = 'posted', entry_no = 501 WHERE id = $1`, id)
			return err
		}},
		{"post without a number", "GL003", func(tx platform.Tx) error {
			id := uuid.New()
			if err := insertDraft(tx, id, periodID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE gl.journal_entries SET status = 'posted' WHERE id = $1`, id)
			return err
		}},
		{"line on a non-postable account", "GL007", func(tx platform.Tx) error {
			id := uuid.New()
			if err := insertDraft(tx, id, periodID); err != nil {
				return err
			}
			return insertLine(tx, id, c.Parent, 1, "100", "0")
		}},
		{"line with both debit and credit", "23514", func(tx platform.Tx) error {
			id := uuid.New()
			if err := insertDraft(tx, id, periodID); err != nil {
				return err
			}
			return insertLine(tx, id, c.Cash, 1, "100", "100")
		}},
		{"post into a closed period", "GL006", func(tx platform.Tx) error {
			var closed uuid.UUID
			if err := tx.QueryRow(ctx,
				`UPDATE gl.periods SET status = 'closed' WHERE company_id = $1 AND period_no = 12 RETURNING id`, c.ID).Scan(&closed); err != nil {
				return err
			}
			id := uuid.New()
			if err := insertDraft(tx, id, closed); err != nil {
				return err
			}
			if err := insertLine(tx, id, c.Cash, 1, "100", "0"); err != nil {
				return err
			}
			if err := insertLine(tx, id, c.Revenue, 2, "0", "100"); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE gl.journal_entries SET status = 'posted', entry_no = 502 WHERE id = $1`, id)
			return err
		}},
		{"repair ticket set by the application role is ignored", "GL002", func(tx platform.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.repair_ticket', 'FAKE-1', true)`); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE gl.journal_entries SET memo = 'edited' WHERE id = $1`, posted.ID)
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := appDB.InTx(ctx, c.ID, tc.fn)
			if got := platform.PgCode(err); got != tc.code {
				t.Errorf("want SQLSTATE %s, got %q (%v)", tc.code, got, err)
			}
		})
	}

	t.Run("migration role with a repair ticket may correct a posted entry", func(t *testing.T) {
		tx, err := migratorPool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true), set_config('app.repair_ticket', 'TICKET-42', true)`, c.ID.String()); err != nil {
			t.Fatal(err)
		}
		tag, err := tx.Exec(ctx, `UPDATE gl.journal_entries SET memo = 'repaired' WHERE id = $1`, posted.ID)
		if err != nil || tag.RowsAffected() != 1 {
			t.Errorf("repair update: rows=%d err=%v", tag.RowsAffected(), err)
		}
	})

	t.Run("migration role without a ticket is refused too", func(t *testing.T) {
		tx, err := migratorPool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true)`, c.ID.String()); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, `UPDATE gl.journal_entries SET memo = 'x' WHERE id = $1`, posted.ID)
		if platform.PgCode(err) != "GL002" {
			t.Errorf("want GL002, got %v", err)
		}
	})

	checkLedger(t, c)
}
