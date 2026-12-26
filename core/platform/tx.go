package platform

import (
	"context"
	"database/sql"
	"fmt"
)

// Tx is the only database handle a functional module can obtain (ADR D5). It
// deliberately does NOT expose Commit / Rollback, so a module cannot commit or
// roll back on its own: the transaction is opened and closed exclusively by
// (*DB).InTx.
//
// CompanyID and UserID are read from the transaction, never from a caller
// argument (ADR 4.3). They are set as session variables at transaction start,
// which is what makes the RLS policy see the right company.
type Tx interface {
	// CompanyID is the tenant this transaction is scoped to.
	CompanyID() CompanyID
	// UserID is the acting user.
	UserID() UserID

	// ExecContext / QueryContext / QueryRowContext are the sqlc-facing
	// operations. Modules normally call generated sqlc methods which wrap
	// these, so hand-written SQL is discouraged but still possible.
	ExecContext(ctx context.Context, sqlStr string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, sqlStr string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, sqlStr string, args ...any) *sql.Row
}

// dbTx is the concrete transaction. Embedding *sql.Tx would be convenient but
// would also expose Commit/Rollback, so we wrap it by hand.
type dbTx struct {
	sqlTx     *sql.Tx
	companyID CompanyID
	userID    UserID
}

func (t *dbTx) CompanyID() CompanyID { return t.companyID }
func (t *dbTx) UserID() UserID     { return t.userID }

func (t *dbTx) ExecContext(ctx context.Context, sqlStr string, args ...any) (sql.Result, error) {
	return t.sqlTx.ExecContext(ctx, sqlStr, args...)
}

func (t *dbTx) QueryContext(ctx context.Context, sqlStr string, args ...any) (*sql.Rows, error) {
	return t.sqlTx.QueryContext(ctx, sqlStr, args...)
}

func (t *dbTx) QueryRowContext(ctx context.Context, sqlStr string, args ...any) *sql.Row {
	return t.sqlTx.QueryRowContext(ctx, sqlStr, args...)
}

// TxFunc is the body of a unit of work: read, validate, write business document,
// post the journal entry, update balances, publish to the outbox. Everything
// here must be database work (ADR 4.1) because InTx may retry on
// serialization failure. Side effects such as sending mail belong in an outbox
// event that runs after commit.
type TxFunc func(tx Tx) error

// InTx opens a transaction for the given company, sets the row-level security
// session variables, runs fn and commits (or rolls back) on return.
//
// Company scoping is enforced here, not in middleware: middleware resolves
// "which company" and "does this user belong", but the transaction itself is
// opened by the service layer (ADR D5).
//
// Retry policy: PostgreSQL errors 40001 (serialization_failure) and
// 40P01 (deadlock_detected) are retried up to MaxRetries. This is why fn must
// contain only database operations — a side effect would be replayed.
func (db *DB) InTx(ctx context.Context, companyID CompanyID, fn TxFunc) error {
	// An empty company id is allowed for global transactions (login, session
	// lookup, seeding). Such a transaction cannot touch company-scoped tables
	// because FORCE RLS rejects rows when app.company_id is empty, which is
	// exactly the desired behaviour.

	var lastErr error
	for attempt := 0; attempt <= db.maxRetries; attempt++ {
		tx, err := db.pool.BeginTx(ctx, &sql.TxOptions{
			// READ COMMITTED: the default. Serialisation is obtained with
			// explicit row locks (ADR 6.1), not a heavier isolation level.
			Isolation: sql.LevelDefault,
		})
		if err != nil {
			return fmt.Errorf("platform: begin tx: %w", err)
		}

		// SET LOCAL keeps the variables confined to this transaction and
		// avoids polluting the connection for the next user.
		if _, err := tx.ExecContext(ctx, `
			SELECT set_config('app.company_id', $1, true),
			       set_config('app.user_id', $2, true),
			       set_config('app.repair_ticket', '', true)`,
			string(companyID), string(db.userIDFrom(ctx))); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("platform: set rls variables: %w", err)
		}

		t := &dbTx{sqlTx: tx, companyID: companyID, userID: db.userIDFrom(ctx)}
		if err := fn(t); err != nil {
			_ = tx.Rollback()
			lastErr = err
			if attempt < db.maxRetries && isRetryablePGErr(err) {
				continue
			}
			return err
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("platform: commit: %w", err)
		}
		return nil
	}
	if lastErr != nil {
		return fmt.Errorf("platform: tx exhausted %d retries: %w", db.maxRetries, lastErr)
	}
	return fmt.Errorf("platform: InTx failed without error")
}

// userIDFrom returns the acting user, if any, from the context.
func (db *DB) userIDFrom(ctx context.Context) UserID {
	if v, ok := ctx.Value(UserIDCtxKey{}).(UserID); ok {
		return v
	}
	return ""
}

// UserIDFromContext returns the acting user the company guard resolved, or "".
func UserIDFromContext(ctx context.Context) UserID {
	v, _ := ctx.Value(UserIDCtxKey{}).(UserID)
	return v
}

// ContextWithUserID attaches the acting user to a context so that InTx can
// stamp it as app.user_id.
func ContextWithUserID(ctx context.Context, uid UserID) context.Context {
	return context.WithValue(ctx, UserIDCtxKey{}, uid)
}

// ContextWithCompanyID attaches the current company to a context, used by
// middleware to resolve the company before a service opens a transaction.
func ContextWithCompanyID(ctx context.Context, cid CompanyID) context.Context {
	return context.WithValue(ctx, CompanyIDCtxKey{}, cid)
}

// CompanyIDFromContext retrieves the company resolved by middleware.
func CompanyIDFromContext(ctx context.Context) CompanyID {
	if v, ok := ctx.Value(CompanyIDCtxKey{}).(CompanyID); ok {
		return v
	}
	return ""
}