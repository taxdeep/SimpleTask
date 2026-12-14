package verify

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"acctspike/engine/gl"
	"acctspike/engine/platform"
	"acctspike/modules/ar"
)

// A feature module writes its own table and posts to the ledger atomically.
func TestModulePostsThroughEngineAtomically(t *testing.T) {
	ctx := context.Background()
	c := newCompany(t)
	svc := &ar.Service{DB: appDB, GL: poster, Receivable: c.Receivable, Revenue: c.Revenue, Currency: "CAD"}

	invoiceState := func(id uuid.UUID) (status string, entry *uuid.UUID) {
		t.Helper()
		if err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			return tx.QueryRow(ctx, `SELECT status, journal_entry_id FROM ar.invoices WHERE company_id = $1 AND id = $2`,
				c.ID, id).Scan(&status, &entry)
		}); err != nil {
			t.Fatal(err)
		}
		return
	}

	t.Run("success writes invoice and entry together", func(t *testing.T) {
		id, err := svc.CreateInvoice(ctx, c.ID, "INV-1", date(2, 5), dec("1234.56"))
		if err != nil {
			t.Fatal(err)
		}
		entry, err := svc.PostInvoice(ctx, c.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		status, ref := invoiceState(id)
		if status != "posted" || ref == nil || *ref != entry.ID {
			t.Errorf("invoice status=%s entry=%v; want posted with entry %s", status, ref, entry.ID)
		}
		if _, err := svc.PostInvoice(ctx, c.ID, id); !errors.Is(err, ar.ErrAlreadyPosted) {
			t.Errorf("second post: want ErrAlreadyPosted, got %v", err)
		}
	})

	t.Run("ledger failure rolls back the module's own write", func(t *testing.T) {
		if err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE gl.periods SET status = 'closed' WHERE company_id = $1 AND period_no = 3`, c.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		id, err := svc.CreateInvoice(ctx, c.ID, "INV-2", date(3, 5), dec("50"))
		if err != nil {
			t.Fatal(err)
		}
		// PostInvoice marks the invoice posted BEFORE calling the ledger, so a
		// correct rollback is observable.
		if _, err := svc.PostInvoice(ctx, c.ID, id); !errors.Is(err, gl.ErrPeriodNotOpen) {
			t.Fatalf("want ErrPeriodNotOpen, got %v", err)
		}
		if status, ref := invoiceState(id); status != "draft" || ref != nil {
			t.Errorf("after failed post invoice is %s with entry %v; want untouched draft", status, ref)
		}
	})

	checkLedger(t, c)
}

// ---- background jobs --------------------------------------------------------

type countInvoicesArgs struct {
	CompanyID uuid.UUID `json:"company_id"`
}

func (countInvoicesArgs) Kind() string { return "count_invoices" }

type countInvoicesWorker struct {
	river.WorkerDefaults[countInvoicesArgs]
	results chan int
}

// The handler reaches the database only through InTx, with the company id that
// travelled in the job arguments.
func (w *countInvoicesWorker) Work(ctx context.Context, job *river.Job[countInvoicesArgs]) error {
	return appDB.InTx(ctx, job.Args.CompanyID, func(tx platform.Tx) error {
		var n int
		// No WHERE clause on purpose: RLS must scope it to the job's company.
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM ar.invoices`).Scan(&n); err != nil {
			return err
		}
		w.results <- n
		return nil
	})
}

func TestJobQueueWithRLS(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	a, b := newCompany(t), newCompany(t)
	svcA := &ar.Service{DB: appDB, GL: poster, Receivable: a.Receivable, Revenue: a.Revenue, Currency: "CAD"}
	svcB := &ar.Service{DB: appDB, GL: poster, Receivable: b.Receivable, Revenue: b.Revenue, Currency: "CAD"}
	for i, n := range []string{"A-1", "A-2", "A-3"} {
		if _, err := svcA.CreateInvoice(ctx, a.ID, n, date(1, 1+i), dec("10")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svcB.CreateInvoice(ctx, b.ID, "B-1", date(1, 1), dec("10")); err != nil {
		t.Fatal(err)
	}

	worker := &countInvoicesWorker{results: make(chan int, 10)}
	workers := river.NewWorkers()
	river.AddWorker(workers, worker)
	client, err := river.NewClient(riverpgxv5.New(appDB.Pool), &river.Config{
		Schema:  platform.JobSchema,
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 4}},
		Workers: workers,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop(context.Background())

	jobCount := func() (n int) {
		t.Helper()
		if err := appDB.Pool.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE kind = 'count_invoices'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return
	}

	t.Run("job enqueued in a rolled-back transaction never exists", func(t *testing.T) {
		boom := errors.New("business failure")
		err := appDB.InTx(ctx, a.ID, func(tx platform.Tx) error {
			if err := platform.EnqueueTx(ctx, client, tx, countInvoicesArgs{CompanyID: a.ID}); err != nil {
				return err
			}
			return boom
		})
		if !errors.Is(err, boom) {
			t.Fatal(err)
		}
		if n := jobCount(); n != 0 {
			t.Errorf("%d jobs exist after rollback; want 0", n)
		}
		select {
		case n := <-worker.results:
			t.Errorf("a rolled-back job ran (result %d)", n)
		case <-time.After(1500 * time.Millisecond):
		}
	})

	t.Run("committed job runs and sees only its own company", func(t *testing.T) {
		for _, co := range []struct {
			id   uuid.UUID
			want int
		}{{a.ID, 3}, {b.ID, 1}} {
			if err := appDB.InTx(ctx, co.id, func(tx platform.Tx) error {
				return platform.EnqueueTx(ctx, client, tx, countInvoicesArgs{CompanyID: co.id})
			}); err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-worker.results:
				if got != co.want {
					t.Errorf("job for company saw %d invoices; want %d", got, co.want)
				}
			case <-ctx.Done():
				t.Fatal("job did not run")
			}
		}
	})
}

// ---- migrations -------------------------------------------------------------

func TestMigrationsPerModule(t *testing.T) {
	ctx := context.Background()
	root, _ := filepath.Abs("..")

	t.Run("each module has its own version table", func(t *testing.T) {
		rows, err := migratorPool.Query(ctx,
			`SELECT table_schema FROM information_schema.tables WHERE table_name = 'goose_db_version' ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		schemas, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(schemas, ","); got != "ar,audit,gl,platform,tenancy" {
			t.Errorf("version tables in schemas %q; want ar,audit,gl,platform,tenancy", got)
		}
	})

	t.Run("re-running applies nothing", func(t *testing.T) {
		n, err := migrateAll(ctx, "spike", append(engineModules(root), glModule(root), arModule(root)))
		if err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("second run applied %d migrations; want 0", n)
		}
	})

	t.Run("feature modules can migrate in any order after the engine core", func(t *testing.T) {
		if err := createDatabase(ctx, "spike_reordered"); err != nil {
			t.Fatal(err)
		}
		// ar BEFORE gl: possible only because ar has no foreign key into gl.
		n, err := migrateAll(ctx, "spike_reordered", append(engineModules(root), arModule(root), glModule(root)))
		if err != nil {
			t.Fatalf("reordered migration failed: %v", err)
		}
		if n != 5 {
			t.Errorf("applied %d migrations; want 5", n)
		}
	})
}

// ---- sqlc module boundary ---------------------------------------------------

func TestSqlcRejectsCrossModuleQuery(t *testing.T) {
	sqlc, err := exec.LookPath("sqlc")
	if err != nil {
		t.Skip("sqlc not installed; boundary check not verified")
	}
	root, _ := filepath.Abs("..")

	t.Run("module's own queries compile", func(t *testing.T) {
		cmd := exec.Command(sqlc, "compile")
		cmd.Dir = filepath.Join(root, "modules", "ar")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("sqlc compile failed: %v\n%s", err, out)
		}
	})

	t.Run("generated code is up to date", func(t *testing.T) {
		cmd := exec.Command(sqlc, "diff")
		cmd.Dir = filepath.Join(root, "modules", "ar")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("generated store is stale: %v\n%s", err, out)
		}
	})

	t.Run("query touching another module's table fails to compile", func(t *testing.T) {
		cmd := exec.Command(sqlc, "compile")
		cmd.Dir = filepath.Join(root, "modules", "ar", "sqlc_negative")
		cmd.Env = os.Environ()
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("cross-module query compiled; the boundary is NOT enforced\n%s", out)
		}
		if !strings.Contains(string(out), `"gl"`) {
			t.Errorf("failed for an unexpected reason:\n%s", out)
		}
		t.Logf("sqlc refused it: %s", strings.TrimSpace(string(out)))
	})
}
