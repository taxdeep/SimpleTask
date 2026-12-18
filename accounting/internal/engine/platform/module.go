package platform

import "context"

// EventHandler consumes an outbox event. Handlers must be idempotent, but the
// platform deduplicates via event_inbox, so they don't have to be.
type EventHandler func(ctx context.Context, tx Tx, evt Event) error

// Event is a versioned domain event. The payload is module-defined; only the
// envelope is platform-defined.
type Event struct {
	// Name is versioned, e.g. "ar.invoice_posted.v1".
	Name string
	// CompanyID scopes the event. Consumers in a disabled module never see it.
	CompanyID CompanyID
	// Payload is the module-defined struct (JSON-serialized into the outbox).
	Payload any
}

// Outbox publishes events inside a transaction (ADR 4.5). Events are committed
// with the business transaction, guaranteeing at-least-once delivery.
type Outbox interface {
	Publish(ctx context.Context, tx Tx, name string, payload any) error
}

// Engine is the minimal engine surface every consumer shares. The full
// capability surface (GL, Currency, Tax, RateSource, and the Module/Registrar
// contracts) lives in engineapi, which sits above this package: this package
// must not import gl/api, currency/api or contracts, or it would create an
// import cycle (gl/api -> platform).
type Engine interface {
	// InTx runs a unit of work scoped to a company (ADR D5).
	InTx(ctx context.Context, companyID CompanyID, fn TxFunc) error
	// Outbox returns the outbox publisher.
	Outbox() Outbox
}

// Permission is a module-declared permission point, e.g. "ar.invoice.post".
// Format is "<module>.<resource>.<action>".
type Permission struct {
	Key         string
	Description string
}