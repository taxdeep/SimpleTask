// Package verify holds the spike's verification tests. Each test corresponds to
// an assumption in docs/accounting-system-tech-decisions.md (section 8, step 0).
package verify

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/shopspring/decimal"

	"acctspike/engine/gl"
	"acctspike/engine/platform"
)

const (
	pgPort       = 54329
	appRole      = "app_user"
	migratorRole = "migrator"
)

var (
	appDB        *platform.DB  // connects as app_user: what production code uses
	migratorPool *pgxpool.Pool // connects as migrator: owner of all objects
	adminURL     string
	poster       gl.Poster
)

func urlFor(user, pass, db string) string {
	return fmt.Sprintf("postgres://%s:%s@localhost:%d/%s?sslmode=disable", user, pass, pgPort, db)
}

// engineModules is the fixed order for engine schemas. Feature modules come after.
func engineModules(root string) []platform.ModuleMigrations {
	return []platform.ModuleMigrations{
		{Name: "platform", FS: os.DirFS(filepath.Join(root, "engine", "platform", "migrations"))},
		{Name: "tenancy", FS: os.DirFS(filepath.Join(root, "engine", "tenancy", "migrations"))},
		{Name: "audit", FS: os.DirFS(filepath.Join(root, "engine", "audit", "migrations"))},
	}
}

func glModule(root string) platform.ModuleMigrations {
	return platform.ModuleMigrations{Name: "gl", FS: os.DirFS(filepath.Join(root, "engine", "gl", "migrations"))}
}

func arModule(root string) platform.ModuleMigrations {
	return platform.ModuleMigrations{Name: "ar", FS: os.DirFS(filepath.Join(root, "modules", "ar", "migrations"))}
}

func migrateAll(ctx context.Context, dbName string, mods []platform.ModuleMigrations) (int, error) {
	db, err := sql.Open("pgx", urlFor(migratorRole, "migrator", dbName))
	if err != nil {
		return 0, err
	}
	defer db.Close()
	total := 0
	for _, m := range mods {
		n, err := platform.Migrate(ctx, db, appRole, m)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

func createDatabase(ctx context.Context, name string) error {
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return err
	}
	defer admin.Close(ctx)
	_, err = admin.Exec(ctx, fmt.Sprintf(`CREATE DATABASE %s OWNER %s`, name, migratorRole))
	return err
}

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()

	runtime, err := os.MkdirTemp("", "acctspike-pg-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "tempdir:", err)
		return 1
	}
	defer os.RemoveAll(runtime)

	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Version(embeddedpostgres.V16).
		Port(pgPort).
		Username("postgres").Password("postgres").Database("postgres").
		RuntimePath(runtime).
		Logger(io.Discard).
		StartParameters(map[string]string{"max_connections": "200"}).
		StartTimeout(120 * time.Second))
	if err := pg.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "start postgres:", err)
		return 1
	}
	defer pg.Stop()

	adminURL = urlFor("postgres", "postgres", "postgres")
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "admin connect:", err)
		return 1
	}
	for _, stmt := range []string{
		// Neither role is superuser or BYPASSRLS. migrator owns the objects.
		`CREATE ROLE migrator LOGIN PASSWORD 'migrator'`,
		`CREATE ROLE app_user LOGIN PASSWORD 'app'`,
	} {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			fmt.Fprintln(os.Stderr, "bootstrap:", err)
			return 1
		}
	}
	admin.Close(ctx)
	if err := createDatabase(ctx, "spike"); err != nil {
		fmt.Fprintln(os.Stderr, "create db:", err)
		return 1
	}

	root, _ := filepath.Abs("..")
	mods := append(engineModules(root), glModule(root), arModule(root))
	if _, err := migrateAll(ctx, "spike", mods); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		return 1
	}

	migratorPool, err = pgxpool.New(ctx, urlFor(migratorRole, "migrator", "spike"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrator pool:", err)
		return 1
	}
	defer migratorPool.Close()

	// Job queue tables: own schema, no RLS, created by the migration role.
	if _, err := migratorPool.Exec(ctx, `CREATE SCHEMA `+platform.JobSchema); err != nil {
		fmt.Fprintln(os.Stderr, "river schema:", err)
		return 1
	}
	rm, err := rivermigrate.New(riverpgxv5.New(migratorPool), &rivermigrate.Config{Schema: platform.JobSchema})
	if err == nil {
		_, err = rm.Migrate(ctx, rivermigrate.DirectionUp, nil)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "river migrate:", err)
		return 1
	}
	for _, stmt := range []string{
		`GRANT USAGE ON SCHEMA river TO app_user`,
		`GRANT ALL ON ALL TABLES IN SCHEMA river TO app_user`,
		`GRANT ALL ON ALL SEQUENCES IN SCHEMA river TO app_user`,
		`GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA river TO app_user`,
	} {
		if _, err := migratorPool.Exec(ctx, stmt); err != nil {
			fmt.Fprintln(os.Stderr, "river grants:", err)
			return 1
		}
	}

	cfg, _ := pgxpool.ParseConfig(urlFor(appRole, "app", "spike"))
	cfg.MaxConns = 80
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "app pool:", err)
		return 1
	}
	defer pool.Close()
	appDB = &platform.DB{Pool: pool}

	return m.Run()
}

// ---- fixtures ---------------------------------------------------------------

type company struct {
	ID                                               uuid.UUID
	Cash, Receivable, Revenue, Expense, Equity, Bank uuid.UUID
	Parent                                           uuid.UUID // not postable
}

// newCompany creates a company with a small chart of accounts and twelve
// monthly periods for 2026.
func newCompany(t testing.TB) company {
	t.Helper()
	ctx := context.Background()
	c := company{ID: uuid.New(), Cash: uuid.New(), Receivable: uuid.New(), Revenue: uuid.New(),
		Expense: uuid.New(), Equity: uuid.New(), Bank: uuid.New(), Parent: uuid.New()}
	err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO tenancy.companies (id, name, base_currency) VALUES ($1, $2, 'CAD')`,
			c.ID, "Co "+c.ID.String()[:8]); err != nil {
			return err
		}
		accounts := []struct {
			id       uuid.UUID
			code, ty string
			postable bool
		}{
			{c.Parent, "1000", "asset", false},
			{c.Cash, "1010", "asset", true},
			{c.Bank, "1020", "asset", true},
			{c.Receivable, "1100", "asset", true},
			{c.Equity, "3000", "equity", true},
			{c.Revenue, "4000", "income", true},
			{c.Expense, "5000", "expense", true},
		}
		for _, a := range accounts {
			if _, err := tx.Exec(ctx,
				`INSERT INTO gl.accounts (id, company_id, code, name, type, is_postable) VALUES ($1, $2, $3, $3, $4, $5)`,
				a.id, c.ID, a.code, a.ty, a.postable); err != nil {
				return err
			}
		}
		for m := 1; m <= 12; m++ {
			start := time.Date(2026, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
			end := start.AddDate(0, 1, -1)
			if _, err := tx.Exec(ctx,
				`INSERT INTO gl.periods (id, company_id, fiscal_year, period_no, start_date, end_date) VALUES ($1, $2, 2026, $3, $4, $5)`,
				uuid.New(), c.ID, m, start, end); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("newCompany: %v", err)
	}
	return c
}

func date(month, day int) time.Time {
	return time.Date(2026, time.Month(month), day, 0, 0, 0, 0, time.UTC)
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

var one = decimal.NewFromInt(1)

// simpleEntry is a two-line CAD entry: debit one account, credit another.
func simpleEntry(key string, on time.Time, debit, credit uuid.UUID, amount string) gl.PostRequest {
	return gl.PostRequest{
		IdempotencyKey: key, SourceModule: "test", SourceID: key, EntryDate: on,
		Lines: []gl.Line{
			{AccountID: debit, Currency: "CAD", FxRate: one, Debit: dec(amount)},
			{AccountID: credit, Currency: "CAD", FxRate: one, Credit: dec(amount)},
		},
	}
}

func mustPost(t testing.TB, c company, req gl.PostRequest) gl.PostedEntry {
	t.Helper()
	var e gl.PostedEntry
	err := appDB.InTx(context.Background(), c.ID, func(tx platform.Tx) error {
		var err error
		e, err = poster.Post(context.Background(), tx, req)
		return err
	})
	if err != nil {
		t.Fatalf("post %s: %v", req.IdempotencyKey, err)
	}
	return e
}

// checkLedger asserts the two core invariants for one company:
// trial balance is zero, and gl.balances equals a recomputation from the lines.
func checkLedger(t testing.TB, c company) {
	t.Helper()
	ctx := context.Background()
	err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
		var d, cr string
		if err := tx.QueryRow(ctx,
			`SELECT coalesce(sum(base_debit),0)::text, coalesce(sum(base_credit),0)::text
			   FROM gl.journal_lines l JOIN gl.journal_entries e ON e.id = l.entry_id
			  WHERE l.company_id = $1 AND e.status = 'posted'`, c.ID).Scan(&d, &cr); err != nil {
			return err
		}
		if !dec(d).Equal(dec(cr)) {
			t.Errorf("trial balance broken: debit %s, credit %s", d, cr)
		}
		var mismatches int
		if err := tx.QueryRow(ctx, `
			WITH recomputed AS (
			    SELECT l.account_id, e.period_id, l.currency,
			           sum(l.debit) d, sum(l.credit) c, sum(l.base_debit) bd, sum(l.base_credit) bc
			      FROM gl.journal_lines l JOIN gl.journal_entries e ON e.id = l.entry_id
			     WHERE l.company_id = $1 AND e.status = 'posted'
			     GROUP BY 1, 2, 3
			)
			SELECT count(*)
			  FROM recomputed r
			  FULL JOIN gl.balances b
			    ON b.account_id = r.account_id AND b.period_id = r.period_id AND b.currency = r.currency
			 WHERE r.account_id IS NULL OR b.account_id IS NULL
			    OR r.d <> b.debit_total OR r.c <> b.credit_total
			    OR r.bd <> b.base_debit_total OR r.bc <> b.base_credit_total`, c.ID).Scan(&mismatches); err != nil {
			return err
		}
		if mismatches != 0 {
			t.Errorf("gl.balances disagrees with journal lines in %d rows", mismatches)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("checkLedger: %v", err)
	}
}
