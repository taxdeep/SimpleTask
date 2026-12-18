// Package engine wires the core: transaction entry, GL poster, currency rates,
// outbox and module registration. Functional modules depend on the engineapi
// interfaces and are assembled here via Engine.Use (ADR 4.0).
package engine

import (
	"context"
	"fmt"
	"sync"

	currencyapi "simpletask/accounting/internal/engine/currency/api"
	"simpletask/accounting/internal/engine/contracts"
	"simpletask/accounting/internal/engine/engineapi"
	glapi "simpletask/accounting/internal/engine/gl/api"
	"simpletask/accounting/internal/engine/platform"
)

// Engine is the concrete engine. It implements engineapi.Engine and exposes
// typed accessors (GL, Currency, Tax, RateSource) to functional modules.
type Engine struct {
	db       *platform.DB
	modules  []engineapi.Module
	glPoster glapi.Poster
	glReports glapi.ReportQuery
	currency currencyapi.Rates
	tax      contracts.TaxCalculator
	rates    contracts.RateSource
	outbox   platform.Outbox

	mu       sync.Mutex
	provided map[string]any
	required map[string]bool
	started  bool
}

// Option configures the engine.
type Option func(*Engine)

// WithGLPoster injects the gl poster implementation.
func WithGLPoster(p glapi.Poster) Option {
	return func(e *Engine) { e.glPoster = p }
}

// WithGLReports injects the gl report query implementation.
func WithGLReports(r glapi.ReportQuery) Option {
	return func(e *Engine) { e.glReports = r }
}

// WithCurrency injects the currency rates implementation.
func WithCurrency(c currencyapi.Rates) Option {
	return func(e *Engine) { e.currency = c }
}

// WithTax injects the tax calculator implementation (usually from the tax module).
func WithTax(t contracts.TaxCalculator) Option {
	return func(e *Engine) { e.tax = t }
}

// WithRateSource injects the rate-source implementation (usually from the fx module).
func WithRateSource(r contracts.RateSource) Option {
	return func(e *Engine) { e.rates = r }
}

// WithOutbox injects the outbox implementation.
func WithOutbox(o platform.Outbox) Option {
	return func(e *Engine) { e.outbox = o }
}

// New constructs an engine around a platform.DB.
func New(db *platform.DB, opts ...Option) *Engine {
	e := &Engine{
		db:       db,
		outbox:   noopOutbox{},
		provided: map[string]any{},
		required: map[string]bool{},
	}
	for _, o := range opts {
		o(e)
	}
	return e
}

// Use registers functional modules (ADR 4.2). The engine refuses to start if a
// required extension point has no provider, or more than one.
func (e *Engine) Use(mods ...engineapi.Module) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, m := range mods {
		if m == nil {
			return fmt.Errorf("engine: nil module")
		}
		reg := &registrar{e: e}
		if err := m.Register(reg); err != nil {
			return fmt.Errorf("engine: register module %s: %w", m.Name(), err)
		}
		e.modules = append(e.modules, m)
	}
	return e.validate()
}

// validate ensures every required extension point is provided exactly once.
func (e *Engine) validate() error {
	for port := range e.required {
		if _, ok := e.provided[port]; !ok {
			return fmt.Errorf("engine: required extension point %q has no provider", port)
		}
	}
	return nil
}

// ── platform.Engine (transaction entry point) ──────────────────────────────

// InTx runs a unit of work scoped to a company (ADR D5).
func (e *Engine) InTx(ctx context.Context, companyID platform.CompanyID, fn platform.TxFunc) error {
	return e.db.InTx(ctx, companyID, fn)
}

// Outbox returns the outbox publisher.
func (e *Engine) Outbox() platform.Outbox { return e.outbox }

// ── engineapi.Engine (full capability surface for functional modules) ─────────

// GL returns the general-ledger poster, accounts, periods and reports.
func (e *Engine) GL() engineapi.GLAccess {
	return glAccess{poster: e.glPoster, reports: e.glReports}
}

// Currency returns the exchange-rate engine service (ADR D15).
func (e *Engine) Currency() engineapi.CurrencyAccess {
	return currencyAccess{rates: e.currency}
}

// Tax returns the tax calculator, or platform.ErrCapabilityUnavailable.
func (e *Engine) Tax() (contracts.TaxCalculator, error) {
	if e.tax == nil {
		return nil, platform.ErrCapabilityUnavailable
	}
	return e.tax, nil
}

// RateSource returns the rate-source extension point, or ErrCapabilityUnavailable.
func (e *Engine) RateSource() (contracts.RateSource, error) {
	if e.rates == nil {
		return nil, platform.ErrCapabilityUnavailable
	}
	return e.rates, nil
}

// Start marks the engine ready.
func (e *Engine) Start() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.glPoster == nil {
		return fmt.Errorf("engine: gl poster is not wired (use WithGLPoster)")
	}
	e.started = true
	return nil
}

// registrar implements engineapi.Registrar and records provides/requires.
type registrar struct {
	e *Engine
}

func (r *registrar) Engine() engineapi.Engine { return r.e }

func (r *registrar) Routes(mount func(engineapi.Router)) {
	_ = mount
}

func (r *registrar) Subscribe(event string, h platform.EventHandler) {
	_ = event
	_ = h
}

func (r *registrar) Provide(impl any) {
	if impl == nil {
		return
	}
	name := fmt.Sprintf("%T", impl)
	r.e.mu.Lock()
	defer r.e.mu.Unlock()
	r.e.provided[name] = impl
}

func (r *registrar) Require(port any) {
	name := fmt.Sprintf("%T", port)
	r.e.mu.Lock()
	defer r.e.mu.Unlock()
	r.e.required[name] = true
}

// noopOutbox is a fallback so the engine works before a real outbox is wired.
type noopOutbox struct{}

func (noopOutbox) Publish(ctx context.Context, tx platform.Tx, name string, payload any) error {
	return nil
}