package verify

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"acctspike/engine/gl"
	"acctspike/engine/platform"
)

// postWithAudit posts an entry and writes its audit record in the SAME
// transaction, after the post. That is the worst placement for throughput: the
// insert happens while the per-company numbering lock is held.
func postWithAudit(ctx context.Context, c company, req gl.PostRequest, audit bool) error {
	return appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
		e, err := poster.Post(ctx, tx, req)
		if err != nil || !audit {
			return err
		}
		after, _ := json.Marshal(req) // a realistic payload: the whole 10-line entry
		_, err = tx.Exec(ctx,
			`INSERT INTO audit.log (company_id, action, entity, entity_id, after, request_id)
			 VALUES ($1, 'gl.journal.post', 'gl.journal_entry', $2, $3, $4)`,
			tx.CompanyID(), e.ID, after, req.IdempotencyKey)
		return err
	})
}

// ADR 2.5 writes the audit record in the posting transaction. This measures
// what that costs, sequentially and at saturation.
func TestAuditInSameTransactionCost(t *testing.T) {
	ctx := context.Background()

	sequential := func(audit bool) time.Duration {
		c := newCompany(t)
		r := rand.New(rand.NewSource(7))
		var lat []time.Duration
		for i := 0; i < 300; i++ {
			req := tenLineEntry(c, fmt.Sprintf("aud-seq-%d", i), date(1+r.Intn(12), 1+r.Intn(28)), r)
			t0 := time.Now()
			if err := postWithAudit(ctx, c, req, audit); err != nil {
				t.Fatal(err)
			}
			lat = append(lat, time.Since(t0))
		}
		sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
		return percentile(lat, 0.50)
	}

	saturated := func(audit bool) float64 {
		const workers, perWorker = 50, 20
		c := newCompany(t)
		var wg sync.WaitGroup
		errs := make(chan error, workers*perWorker)
		start := time.Now()
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				r := rand.New(rand.NewSource(int64(w)))
				for i := 0; i < perWorker; i++ {
					req := tenLineEntry(c, fmt.Sprintf("aud-sat-%d-%d", w, i), date(1+r.Intn(12), 1+r.Intn(28)), r)
					if err := postWithAudit(ctx, c, req, audit); err != nil {
						errs <- err
					}
				}
			}(w)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
		if audit {
			var n int
			if err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
				return tx.QueryRow(ctx, `SELECT count(*) FROM audit.log`).Scan(&n)
			}); err != nil {
				t.Fatal(err)
			}
			if n != workers*perWorker {
				t.Errorf("audit rows = %d; want %d (one per posting)", n, workers*perWorker)
			}
		}
		return float64(workers*perWorker) / time.Since(start).Seconds()
	}

	// Interleave runs so machine noise affects both variants alike.
	var seqOff, seqOn []time.Duration
	var satOff, satOn []float64
	for round := 0; round < 3; round++ {
		seqOff = append(seqOff, sequential(false))
		seqOn = append(seqOn, sequential(true))
		satOff = append(satOff, saturated(false))
		satOn = append(satOn, saturated(true))
	}
	medianD := func(d []time.Duration) time.Duration {
		sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
		return d[len(d)/2]
	}
	medianF := func(f []float64) float64 { sort.Float64s(f); return f[len(f)/2] }

	so, sa := medianD(seqOff), medianD(seqOn)
	to, ta := medianF(satOff), medianF(satOn)
	t.Logf("RESULT audit cost: sequential p50 %v -> %v (%+.0f%%); saturated throughput %.0f -> %.0f entries/s (%+.0f%%)",
		so.Round(10*time.Microsecond), sa.Round(10*time.Microsecond), 100*(float64(sa)/float64(so)-1),
		to, ta, 100*(ta/to-1))
}

func TestAuditLogIsAppendOnly(t *testing.T) {
	ctx := context.Background()
	c := newCompany(t)
	if err := postWithAudit(ctx, c, simpleEntry("aud-1", date(1, 5), c.Cash, c.Revenue, "10"), true); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{`UPDATE audit.log SET action = 'x'`, `DELETE FROM audit.log`} {
		err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error { _, err := tx.Exec(ctx, stmt); return err })
		if platform.PgCode(err) != "42501" { // application role has no such privilege
			t.Errorf("%s as app role: want 42501, got %v", stmt, err)
		}
		// Even the owner, even in repair mode, cannot rewrite the audit trail.
		tx, err := migratorPool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = tx.Exec(ctx, `SELECT set_config('app.company_id', $1, true), set_config('app.repair_ticket', 'T-1', true)`, c.ID.String())
		_, err = tx.Exec(ctx, stmt)
		tx.Rollback(ctx)
		if platform.PgCode(err) != "AU001" {
			t.Errorf("%s as owner: want AU001, got %v", stmt, err)
		}
	}
}

// A new table that forgets RLS would leave the explicit company_id filter as
// the only defence. This catalog check makes that mistake fail CI: every table
// in every module schema must carry company_id and have RLS enabled, forced,
// and backed by a policy.
func TestEveryModuleTableHasForcedRLS(t *testing.T) {
	ctx := context.Background()
	rows, err := migratorPool.Query(ctx, `
		WITH module_schemas AS (
		    SELECT table_schema AS s FROM information_schema.tables
		     WHERE table_name = 'goose_db_version' AND table_schema <> 'platform'
		)
		SELECT n.nspname || '.' || c.relname,
		       c.relrowsecurity,
		       c.relforcerowsecurity,
		       EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid),
		       EXISTS (SELECT 1 FROM pg_attribute a
		                WHERE a.attrelid = c.oid AND a.attname = 'company_id' AND a.attnotnull AND NOT a.attisdropped)
		  FROM pg_class c
		  JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE c.relkind IN ('r', 'p')
		   AND n.nspname IN (SELECT s FROM module_schemas)
		   AND c.relname <> 'goose_db_version'
		 ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		Name                           string
		Enabled, Forced, Policy, HasCo bool
	}
	tables, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) < 8 {
		t.Fatalf("only %d module tables found; the catalog query is wrong", len(tables))
	}
	var names []string
	for _, tb := range tables {
		names = append(names, tb.Name)
		if !tb.Enabled || !tb.Forced || !tb.Policy {
			t.Errorf("%s: RLS enabled=%v forced=%v policy=%v; all three are required", tb.Name, tb.Enabled, tb.Forced, tb.Policy)
		}
		// tenancy.companies is the tenant itself: its key is id, not company_id.
		if !tb.HasCo && tb.Name != "tenancy.companies" {
			t.Errorf("%s: no NOT NULL company_id column", tb.Name)
		}
	}
	t.Logf("checked %d tables: %s", len(tables), strings.Join(names, ", "))
}
