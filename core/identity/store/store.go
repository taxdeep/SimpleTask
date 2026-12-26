// Package identity_store implements identity.Store against PostgreSQL.
// Sessions live in platform.sessions (no RLS — they are user-global, keyed by
// token hash, resolved before a company is chosen).
package identity_store

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"citus/core/identity"
	"citus/core/platform"
)

// Store implements identity.Store.
type Store struct{}

// New constructs the identity store.
func New() *Store { return &Store{} }

var _ identity.Store = (*Store)(nil)

func (s *Store) UserByEmail(ctx context.Context, tx platform.Tx, email string) (identity.UserRecord, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT id::text, email, password_hash, is_sysadmin
		FROM identity.users
		WHERE email = $1 AND is_active = TRUE`, email)
	var rec identity.UserRecord
	if err := row.Scan(&rec.ID, &rec.Email, &rec.PasswordHash, &rec.IsSysadmin); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return rec, identity.ErrNotFound
		}
		return rec, err
	}
	return rec, nil
}

func (s *Store) InsertSession(ctx context.Context, tx platform.Tx, r identity.SessionRecord) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO platform.sessions (user_id, token_hash, expires_at)
		VALUES ($1, $2, to_timestamp($3))`,
		string(r.UserID), r.TokenHash, r.ExpiresAt)
	return err
}

func (s *Store) SessionUser(ctx context.Context, tx platform.Tx, tokenHash string, terms identity.SessionTerms) (platform.UserID, error) {
	var uid string
	var extend bool
	if err := tx.QueryRowContext(ctx, `
		SELECT s.user_id::text,
		       s.expires_at < now() + make_interval(secs => $2::float8 / 2)
		       AND s.expires_at < s.created_at + make_interval(secs => $3::float8)
		FROM platform.sessions s
		JOIN identity.users u ON u.id = s.user_id
		-- A deactivated user loses access immediately, even with a live session.
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > now()
		  AND u.is_active`,
		tokenHash, terms.IdleSec, terms.LongestSec).Scan(&uid, &extend); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", identity.ErrNotFound
		}
		return "", err
	}
	if extend {
		// The condition again: of several requests at once, one writes.
		if _, err := tx.ExecContext(ctx, `
			UPDATE platform.sessions
			SET expires_at = LEAST(now() + make_interval(secs => $2::float8), created_at + make_interval(secs => $3::float8))
			WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at < now() + make_interval(secs => $2::float8 / 2)`,
			tokenHash, terms.IdleSec, terms.LongestSec); err != nil {
			return "", err
		}
	}
	return platform.UserID(uid), nil
}

// DropOldSessions deletes the sessions that ended more than 30 days ago.
func DropOldSessions(ctx context.Context, tx platform.Tx) (int64, error) {
	res, err := tx.ExecContext(ctx, `
		DELETE FROM platform.sessions
		WHERE LEAST(expires_at, revoked_at) < now() - interval '30 days'`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// KeepSessionsTidy drops old sessions now and once a day until ctx is done.
func KeepSessionsTidy(ctx context.Context, db *platform.DB) {
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		err := db.InTx(ctx, "", func(tx platform.Tx) error {
			_, err := DropOldSessions(ctx, tx)
			return err
		})
		if err != nil {
			log.Printf("drop old sessions: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Store) DeleteSession(ctx context.Context, tx platform.Tx, tokenHash string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE platform.sessions SET revoked_at = now()
		WHERE token_hash = $1`, tokenHash)
	return err
}

func (s *Store) InsertUser(ctx context.Context, tx platform.Tx, in identity.CreateUserInput) (platform.UserID, error) {
	var id string
	err := tx.QueryRowContext(ctx, `
		INSERT INTO identity.users (email, password_hash, is_sysadmin)
		VALUES ($1, $2, $3)
		RETURNING id::text`,
		strings.ToLower(strings.TrimSpace(in.Email)), in.PasswordHash, in.IsSysadmin).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return "", identity.ErrEmailTaken
		}
		return "", err
	}
	return platform.UserID(id), nil
}

func (s *Store) CountUsers(ctx context.Context, tx platform.Tx) (int, error) {
	var n int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM identity.users WHERE is_active = TRUE`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Store) IsSysadmin(ctx context.Context, tx platform.Tx, userID platform.UserID) (bool, error) {
	var ok bool
	err := tx.QueryRowContext(ctx, `
		SELECT is_sysadmin FROM identity.users WHERE id = $1 AND is_active = TRUE`,
		string(userID)).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return false, identity.ErrNotFound
	}
	return ok, err
}

func (s *Store) ListUsers(ctx context.Context, tx platform.Tx) ([]identity.User, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id::text, email, is_sysadmin, is_active
		FROM identity.users
		ORDER BY email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []identity.User
	for rows.Next() {
		var u identity.User
		if err := rows.Scan(&u.ID, &u.Email, &u.IsSysadmin, &u.Active); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UserByID(ctx context.Context, tx platform.Tx, userID platform.UserID) (identity.User, error) {
	var u identity.User
	err := tx.QueryRowContext(ctx, `
		SELECT id::text, email, is_sysadmin, is_active
		FROM identity.users WHERE id = $1`, string(userID)).
		Scan(&u.ID, &u.Email, &u.IsSysadmin, &u.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.User{}, identity.ErrNotFound
	}
	return u, err
}

func (s *Store) SetActive(ctx context.Context, tx platform.Tx, userID platform.UserID, active bool) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE identity.users SET is_active = $2, updated_at = now()
		WHERE id = $1`, string(userID), active)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return identity.ErrNotFound
	}
	return nil
}