// Package outbox implements the transactional event outbox (ADR 4.5). A module
// publishes an event inside its own InTx body; the event is committed with the
// business transaction, guaranteeing at-least-once delivery. A poller then
// dispatches unpublished rows to subscribers and records them in event_inbox
// for consumer-side deduplication.
package outbox

import (
	"context"
	"encoding/json"

	"simpletask/accounting/internal/engine/platform"
)

// Store persists outbox rows and records inbox dedup rows.
type Store interface {
	// InsertOutbox appends an outbox row (payload is JSON-encoded).
	InsertOutbox(ctx context.Context, tx platform.Tx, name string, payload []byte) error
	// ClaimUnpublished fetches up to limit unpublished rows and marks them
	// claimed (or just returns them; the poller decides).
	ClaimUnpublished(ctx context.Context, tx platform.Tx, limit int) ([]OutboxRow, error)
	// MarkPublished marks a row published.
	MarkPublished(ctx context.Context, tx platform.Tx, id int64) error
	// InboxInsert dedups a consumer/event pair; returns false if already seen.
	InboxInsert(ctx context.Context, tx platform.Tx, consumer string, eventID int64) (bool, error)
}

// OutboxRow is an unpublished event.
type OutboxRow struct {
	ID        int64
	Name      string
	CompanyID platform.CompanyID
	Payload   []byte
}

// Publisher implements platform.Outbox.
type Publisher struct {
	store Store
}

// NewPublisher constructs the outbox publisher.
func NewPublisher(store Store) *Publisher { return &Publisher{store: store} }

// Publish enqueues an event in the caller's transaction (ADR 4.5).
func (p *Publisher) Publish(ctx context.Context, tx platform.Tx, name string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return p.store.InsertOutbox(ctx, tx, name, b)
}