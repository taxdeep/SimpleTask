// Package identity_store implements identity.Store against PostgreSQL.
// Sessions live in platform.sessions (no RLS — they are user-global, keyed by
// token hash, resolved before a company is chosen).
package identity_store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"simpletask/accounting/internal/engine/identity"
	"simpletask/accounting/internal/engine/platform"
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

func (s *Store) SessionUser(ctx context.Context, tx platform.Tx, tokenHash string) (platform.UserID, error) {
	var uid string
	var expires int64
	if err := tx.QueryRowContext(ctx, `
		SELECT s.user_id::text, extract(epoch from s.expires_at)::bigint
		FROM platform.sessions s
		JOIN identity.users u ON u.id = s.user_id
		-- A deactivated user loses access immediately, even with a live session.
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > now()
		  AND u.is_active`,
		tokenHash).Scan(&uid, &expires); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", identity.ErrNotFound
		}
		return "", err
	}
	return platform.UserID(uid), nil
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