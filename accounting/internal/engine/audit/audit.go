// Package audit implements the append-only audit log (ADR 2.5).
package audit

import (
	"context"

	"simpletask/accounting/internal/engine/platform"
)

// Entry is an audit log record. It is written in the same transaction as the
// business change, so a change is never recorded without its audit row.
type Entry struct {
	Action    string // e.g. gl.journal.post
	Entity    string
	EntityID  string
	Before    any
	After     any
	RequestID string
}

// Store persists audit entries.
type Store interface {
	Append(ctx context.Context, tx platform.Tx, e Entry) error
}

// Service writes audit entries.
type Service struct {
	store Store
}

// NewService constructs the audit service.
func NewService(store Store) *Service { return &Service{store: store} }

// Record appends an audit entry inside the caller's transaction.
func (s *Service) Record(ctx context.Context, tx platform.Tx, e Entry) error {
	return s.store.Append(ctx, tx, e)
}