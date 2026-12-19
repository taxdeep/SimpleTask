package platform

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// DB wraps the database pool and is the single entry point for transactions.
// It owns the *sql.DB so that goose migrations, river and the engine all share
// one handle. Functional modules never see *sql.DB; they only ever receive a
// platform.Tx inside an InTx callback (ADR D5).
type DB struct {
	pool       *sql.DB
	maxRetries int
}

// DBConfig carries optional settings for the DB.
type DBConfig struct {
	// MaxRetries for serialization/deadlock errors (default 2).
	MaxRetries int
}

// NewDB wraps an existing *sql.DB. Callers are expected to have opened a
// PostgreSQL connection via database/sql (pgx stdlib driver).
func NewDB(pool *sql.DB, cfg DBConfig) *DB {
	if cfg.MaxRetries <= 0 {
		cfg.MaxRetries = 2
	}
	return &DB{pool: pool, maxRetries: cfg.MaxRetries}
}

// Pool exposes the underlying *sql.DB for engine-internal wiring (migrations,
// river). Modules should not use this; they should only use InTx.
func (db *DB) Pool() *sql.DB { return db.pool }

// isRetryablePGErr reports whether a PostgreSQL error should be retried inside
// InTx (ADR 4.1). Only serialization failures and deadlocks qualify.
func isRetryablePGErr(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		// 40001 serialization_failure, 40P01 deadlock_detected
		return pgErr.Code == "40001" || pgErr.Code == "40P01"
	}
	return false
}

// ErrRateMissing is returned when no usable exchange rate exists for a date.
// The engine refuses to post rather than defaulting to 1 (ADR 2.10).
var ErrRateMissing = errors.New("currency: no usable rate for date (refusing to default to 1)")

// ErrCapabilityUnavailable is returned by an engine extension-point accessor
// when the providing functional module is not installed or is disabled for the
// company (ADR 4.0). Use sides must not nil-check; they return this error.
var ErrCapabilityUnavailable = errors.New("engine: capability unavailable (module not installed or disabled)")

// ContextWithUserID is declared in tx.go; the underscore keeps the context
// import intentional for future wiring.
var _ = context.Background