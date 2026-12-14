// Package platform is the engine's kernel: the single transaction entry point
// (InTx), the Tx handle modules receive, and module migrations.
package platform

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Tx is the only database handle a module ever gets. It deliberately has no
// Commit or Rollback: only InTx ends a transaction. Its method set matches the
// DBTX interface sqlc generates for pgx/v5, so generated code accepts it.
type Tx interface {
	CompanyID() uuid.UUID
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type tx struct {
	raw       pgx.Tx
	companyID uuid.UUID
}

func (t *tx) CompanyID() uuid.UUID { return t.companyID }
func (t *tx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return t.raw.Exec(ctx, sql, args...)
}
func (t *tx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return t.raw.Query(ctx, sql, args...)
}
func (t *tx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return t.raw.QueryRow(ctx, sql, args...)
}

// rawTx gives engine-internal code (the job queue) the underlying pgx.Tx.
// It is unexported on purpose: feature modules cannot reach it.
func rawTx(t Tx) pgx.Tx { return t.(*tx).raw }

// DB wraps the application connection pool. The pool must connect as a role
// that is neither superuser, nor table owner, nor BYPASSRLS.
type DB struct {
	Pool *pgxpool.Pool
}

const maxAttempts = 3

// Retries counts transactions that were re-run after a serialization failure
// or deadlock. A healthy lock order keeps this at zero.
var Retries atomic.Int64

// InTx is the single way into the database. It opens a transaction, binds it
// to one company (which the RLS policies read), runs fn, and commits if fn
// returns nil. Serialization failures and deadlocks are retried, so fn must
// only perform database work.
func (db *DB) InTx(ctx context.Context, companyID uuid.UUID, fn func(tx Tx) error) error {
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		err = db.inTxOnce(ctx, companyID, fn)
		if err == nil || !isRetryable(err) {
			return err
		}
		Retries.Add(1)
	}
	return fmt.Errorf("giving up after %d attempts: %w", maxAttempts, err)
}

func (db *DB) inTxOnce(ctx context.Context, companyID uuid.UUID, fn func(tx Tx) error) error {
	raw, err := db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer raw.Rollback(ctx) // no-op after a successful commit

	// set_config(..., true) is SET LOCAL with a bind parameter.
	if _, err := raw.Exec(ctx, `SELECT set_config('app.company_id', $1, true)`, companyID.String()); err != nil {
		return err
	}
	if err := fn(&tx{raw: raw, companyID: companyID}); err != nil {
		return err
	}
	return raw.Commit(ctx)
}

func isRetryable(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "40001" || pgErr.Code == "40P01"
	}
	return false
}

// PgCode returns the SQLSTATE of err, or "" if err is not a PostgreSQL error.
func PgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}
