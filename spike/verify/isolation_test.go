package verify

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"acctspike/engine/platform"
)

// Company isolation is enforced by the database, not by application filters.
func TestIsolation(t *testing.T) {
	ctx := context.Background()
	a, b := newCompany(t), newCompany(t)
	mustPost(t, a, simpleEntry("iso-a", date(1, 15), a.Cash, a.Revenue, "100"))
	mustPost(t, b, simpleEntry("iso-b", date(1, 15), b.Cash, b.Revenue, "200"))

	t.Run("unfiltered query sees only own company", func(t *testing.T) {
		// Deliberately no WHERE company_id: this is the "developer forgot" case.
		err := appDB.InTx(ctx, a.ID, func(tx platform.Tx) error {
			var entries, foreign int
			if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE company_id <> $1) FROM gl.journal_entries`, a.ID).
				Scan(&entries, &foreign); err != nil {
				return err
			}
			if entries != 1 || foreign != 0 {
				t.Errorf("company A sees %d entries, %d foreign; want 1, 0", entries, foreign)
			}
			var companies int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM tenancy.companies`).Scan(&companies); err != nil {
				return err
			}
			if companies != 1 {
				t.Errorf("company A sees %d companies; want 1", companies)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("cannot read another company by id", func(t *testing.T) {
		err := appDB.InTx(ctx, a.ID, func(tx platform.Tx) error {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM gl.accounts WHERE id = $1`, b.Cash).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("company A can read company B's account")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("cannot insert a row for another company", func(t *testing.T) {
		err := appDB.InTx(ctx, a.ID, func(tx platform.Tx) error {
			_, err := tx.Exec(ctx,
				`INSERT INTO gl.accounts (id, company_id, code, name, type) VALUES ($1, $2, '9999', 'x', 'asset')`,
				uuid.New(), b.ID)
			return err
		})
		if platform.PgCode(err) != "42501" { // insufficient_privilege: RLS WITH CHECK
			t.Errorf("want RLS violation (42501), got %v", err)
		}
	})

	t.Run("cannot update or delete another company's rows", func(t *testing.T) {
		err := appDB.InTx(ctx, a.ID, func(tx platform.Tx) error {
			tag, err := tx.Exec(ctx, `UPDATE gl.accounts SET name = 'hacked' WHERE id = $1`, b.Cash)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				t.Errorf("updated %d rows of another company", tag.RowsAffected())
			}
			tag, err = tx.Exec(ctx, `DELETE FROM ar.invoices WHERE company_id = $1`, b.ID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				t.Errorf("deleted %d rows of another company", tag.RowsAffected())
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("query outside InTx fails instead of returning nothing", func(t *testing.T) {
		var n int
		err := appDB.Pool.QueryRow(ctx, `SELECT count(*) FROM gl.journal_entries`).Scan(&n)
		if err == nil {
			t.Fatalf("query without a company succeeded and returned %d rows; it must error", n)
		}
	})

	t.Run("setting does not leak to the next user of the connection", func(t *testing.T) {
		// One connection: run a transaction for A, then query with no company.
		conn, err := appDB.Pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		tx, _ := conn.Begin(ctx)
		if _, err := tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true)`, a.ID.String()); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := conn.QueryRow(ctx, `SELECT count(*) FROM gl.journal_entries`).Scan(&n); err == nil {
			t.Fatalf("company setting leaked past commit: saw %d rows", n)
		}
	})

	t.Run("table owner is also subject to RLS (FORCE)", func(t *testing.T) {
		var n int
		err := migratorPool.QueryRow(ctx, `SELECT count(*) FROM gl.journal_entries`).Scan(&n)
		if err == nil {
			t.Fatalf("owner bypassed RLS and saw %d rows", n)
		}
	})

	t.Run("COPY FROM is rejected on RLS tables", func(t *testing.T) {
		// Recorded as a finding: bulk loads must use multi-row INSERT, not COPY.
		err := appDB.InTx(ctx, a.ID, func(tx platform.Tx) error {
			_, err := tx.Exec(ctx, `SELECT 1`) // keep tx usable
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		conn, err := appDB.Pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		tx, _ := conn.Begin(ctx)
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true)`, a.ID.String()); err != nil {
			t.Fatal(err)
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"gl", "accounts"},
			[]string{"id", "company_id", "code", "name", "type"},
			pgx.CopyFromRows([][]any{{uuid.New(), a.ID, "8888", "copied", "asset"}}))
		if err == nil {
			t.Log("FINDING: COPY FROM works on RLS tables in this PostgreSQL version")
		} else if strings.Contains(err.Error(), "row-level security") {
			t.Logf("FINDING: COPY FROM is not supported with RLS: %v", err)
		} else {
			t.Errorf("unexpected COPY error: %v", err)
		}
	})
}
