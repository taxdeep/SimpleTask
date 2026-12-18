// Package platform_store implements the platform-level persistence: outbox
// rows, audit log append, and the event inbox dedup table.
package platform_store

import (
	"context"
	"database/sql"
	"encoding/json"

	"simpletask/accounting/internal/engine/audit"
	"simpletask/accounting/internal/engine/outbox"
	"simpletask/accounting/internal/engine/platform"
)

// Store implements outbox.Store and audit.Store against platform schema.
type Store struct{}

// New constructs the platform store.
func New() *Store { return &Store{} }

var (
	_ outbox.Store = (*Store)(nil)
	_ audit.Store  = (*Store)(nil)
)

func (s *Store) InsertOutbox(ctx context.Context, tx platform.Tx, name string, payload []byte) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO platform.outbox (company_id, event_name, payload)
		VALUES ($1, $2, $3)`,
		string(tx.CompanyID()), name, payload)
	return err
}

func (s *Store) ClaimUnpublished(ctx context.Context, tx platform.Tx, limit int) ([]outbox.OutboxRow, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, event_name, company_id::text, payload
		FROM platform.outbox
		WHERE published_at IS NULL
		ORDER BY created_at
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []outbox.OutboxRow
	for rows.Next() {
		var r outbox.OutboxRow
		var cid string
		if err := rows.Scan(&r.ID, &r.Name, &cid, &r.Payload); err != nil {
			return nil, err
		}
		r.CompanyID = platform.CompanyID(cid)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) MarkPublished(ctx context.Context, tx platform.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE platform.outbox SET published_at = now(), attempts = attempts + 1
		WHERE id = $1`, id)
	return err
}

func (s *Store) InboxInsert(ctx context.Context, tx platform.Tx, consumer string, eventID int64) (bool, error) {
	// INSERT ... ON CONFLICT DO NOTHING; if a row was actually inserted this is
	// the first time the consumer sees the event.
	res, err := tx.ExecContext(ctx, `
		INSERT INTO platform.event_inbox (consumer, event_id)
		VALUES ($1, $2)
		ON CONFLICT (consumer, event_id) DO NOTHING`, consumer, eventID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *Store) Append(ctx context.Context, tx platform.Tx, e audit.Entry) error {
	before, _ := json.Marshal(e.Before)
	after, _ := json.Marshal(e.After)
	var beforeArg, afterArg any
	if e.Before != nil {
		beforeArg = string(before)
	}
	if e.After != nil {
		afterArg = string(after)
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO platform.audit_log
		  (company_id, user_id, action, entity, entity_id, before, after, request_id)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8)`,
		string(tx.CompanyID()), nullableUID(tx.UserID()), e.Action, e.Entity, e.EntityID,
		beforeArg, afterArg, e.RequestID)
	return err
}

func nullableUID(u platform.UserID) any {
	if u == "" {
		return nil
	}
	return string(u)
}

var _ = sql.ErrNoRows