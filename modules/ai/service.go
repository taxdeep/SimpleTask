// Package ai lets the other modules use language models: it keeps the
// providers and their keys, picks the model for each purpose, holds companies
// to their switch and monthly limit, and counts what is used. It knows
// nothing of what it is used for; modules register that (contracts.AI,
// docs/ai.md).
package ai

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"citus/core/audit"
	"citus/core/contracts"
	"citus/core/engineapi"
	"citus/core/fieldcrypt"
	"citus/core/platform"
	"citus/modules/ai/migrations"
)

type aiModule struct{}

// Module returns the AI module.
func Module() engineapi.Module { return aiModule{} }

func (aiModule) Name() string      { return "ai" }
func (aiModule) Migrations() fs.FS { return migrations.FS }
func (aiModule) Permissions() []platform.Permission {
	return []platform.Permission{{Key: "ai.manage", Description: "Turn AI on and limit it for the company"}}
}
func (aiModule) Register(engineapi.Registrar) error { return nil }

// ServerModel is a model set in the server's environment. It serves every
// purpose until a default model is chosen on the admin page.
type ServerModel struct {
	BaseURL, Key, Model string
	PriceIn, PriceOut   *float64
}

// Service implements contracts.AI.
type Service struct {
	db       *platform.DB
	cipher   *fieldcrypt.Cipher // nil: keys cannot be stored
	audit    *audit.Service
	server   ServerModel
	features []contracts.AIFeature
	actions  []contracts.AIAction
	client   *http.Client
	plain    sync.Map // services without response_format
	// RetryWait is how long a busy service is left alone; tests shorten it.
	RetryWait time.Duration
}

var _ contracts.AI = (*Service)(nil)

// NewService constructs the service for the features the modules offer.
func NewService(db *platform.DB, cipher *fieldcrypt.Cipher, auditSvc *audit.Service, server ServerModel, features ...contracts.AIFeature) *Service {
	server.BaseURL = tidyURL(server.BaseURL)
	return &Service{db: db, cipher: cipher, audit: auditSvc, server: server, features: features,
		client: &http.Client{Timeout: 4 * time.Minute}, RetryWait: 3 * time.Second}
}

// defaultPurpose is the choice for purposes without one of their own.
const defaultPurpose = "default"

func (s *Service) feature(purpose string) (contracts.AIFeature, bool) {
	for _, f := range s.features {
		for _, p := range f.Purposes {
			if p.ID == purpose {
				return f, true
			}
		}
	}
	return contracts.AIFeature{}, false
}

// targets are the models for a purpose in the order to try them: its own or
// the default one, then the backup.
func (s *Service) targets(ctx context.Context, tx platform.Tx, purpose string) ([]target, error) {
	rows, err := tx.QueryContext(ctx, `SELECT purpose, COALESCE(model_id::text, ''), COALESCE(backup_id::text, '')
		FROM ai.purposes WHERE purpose IN ($1, $2)`, purpose, defaultPurpose)
	if err != nil {
		return nil, fmt.Errorf("ai: purposes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var model, backup [2]string // the purpose's own, the default
	for rows.Next() {
		var p, m, b string
		if err := rows.Scan(&p, &m, &b); err != nil {
			return nil, err
		}
		i := 0
		if p == defaultPurpose {
			i = 1
		}
		model[i], backup[i] = m, b
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	var out []target
	for _, id := range []string{first(model[0], model[1]), first(backup[0], backup[1])} {
		if id == "" {
			if len(out) == 0 && s.server.BaseURL != "" && s.server.Model != "" && model[1] == "" {
				out = append(out, target{baseURL: s.server.BaseURL, key: s.server.Key, model: s.server.Model, priceIn: s.server.PriceIn, priceOut: s.server.PriceOut})
			}
			continue
		}
		if len(out) > 0 && out[0].id == id {
			continue
		}
		t, err := s.target(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (s *Service) target(ctx context.Context, tx platform.Tx, id string) (target, error) {
	t := target{id: id}
	var provider string
	var sealed []byte
	err := tx.QueryRowContext(ctx, `SELECT p.id::text, p.name, p.base_url, p.key_sealed, m.name, m.vision, m.price_in::float8, m.price_out::float8
		FROM ai.models m JOIN ai.providers p ON p.id = m.provider_id WHERE m.id = $1::uuid`, id).
		Scan(&provider, &t.provider, &t.baseURL, &sealed, &t.model, &t.vision, &t.priceIn, &t.priceOut)
	if errors.Is(err, sql.ErrNoRows) {
		return t, refuse("not_found", "model not found")
	}
	if err != nil {
		return t, fmt.Errorf("ai: model: %w", err)
	}
	t.key, t.keyBroken = s.open(provider, sealed)
	return t, nil
}

// open decrypts a provider's key.
func (s *Service) open(provider string, sealed []byte) (key string, broken bool) {
	if sealed == nil {
		return "", false
	}
	if s.cipher == nil {
		return "", true
	}
	key, err := s.cipher.Open(sealed, keyContext(provider))
	if err != nil {
		log.Printf("ai: key of provider %s: %v", provider, err)
		return "", true
	}
	return key, false
}

func keyContext(provider string) string { return "ai.providers/" + provider + "/key" }

// Ready implements contracts.AI.
func (s *Service) Ready(ctx context.Context, tx platform.Tx, purpose string) (contracts.AIReady, error) {
	r, _, err := s.ready(ctx, tx, purpose)
	return r, err
}

func (s *Service) ready(ctx context.Context, tx platform.Tx, purpose string) (contracts.AIReady, []target, error) {
	no := func(code, msg string) (contracts.AIReady, []target, error) {
		return contracts.AIReady{Code: "ai." + code, Msg: msg}, nil, nil
	}
	f, ok := s.feature(purpose)
	if !ok {
		return contracts.AIReady{}, nil, fmt.Errorf("ai: purpose %q is not registered", purpose)
	}
	set, err := getSettings(ctx, tx)
	if err != nil {
		return contracts.AIReady{}, nil, err
	}
	list, err := s.targets(ctx, tx, purpose)
	switch {
	case err != nil:
		return contracts.AIReady{}, nil, err
	case len(list) == 0:
		return no("no_model", "no AI model is set up on this server")
	case !set.Enabled:
		return no("off", "AI is not turned on for this company")
	case slices.Contains(set.Off, f.ID):
		return no("feature_off", "the company turned AI off for this")
	}
	used, err := usedTokens(ctx, tx)
	if err != nil {
		return contracts.AIReady{}, nil, err
	}
	if used >= set.MonthlyTokens {
		return no("limit_reached", "the company's monthly limit is used up")
	}
	return contracts.AIReady{OK: true, Model: list[0].model}, list, nil
}

// Ask implements contracts.AI. When the model of the purpose fails for a
// reason of its own, the backup is asked.
func (s *Service) Ask(ctx context.Context, company platform.CompanyID, q contracts.AIQuestion) (contracts.AIAnswer, error) {
	var list []target
	if err := s.db.InTx(ctx, company, func(tx platform.Tx) error {
		r, l, err := s.ready(ctx, tx, q.Purpose)
		if err != nil {
			return err
		}
		list = l
		return r.Err()
	}); err != nil {
		return contracts.AIAnswer{}, err
	}
	picture := hasPicture(q)
	var problem error
	for _, t := range list {
		if picture && t.vision != nil && !*t.vision {
			if problem == nil {
				problem = refuse("no_vision", "the model cannot read pictures")
			}
			continue
		}
		start := time.Now()
		a, err := s.ask(ctx, t, q)
		if ctx.Err() != nil {
			return contracts.AIAnswer{}, ctx.Err()
		}
		s.record(ctx, company, q, t, a, time.Since(start), err)
		if err == nil {
			a.Model = t.model
			return a.AIAnswer, nil
		}
		log.Printf("ai: %s with %s: %v", q.Purpose, t.model, err)
		// The first model's problem is the one to solve.
		if problem == nil {
			problem = err
		}
	}
	return contracts.AIAnswer{}, problem
}

// record counts a question. Failing to is logged: the answer is paid for
// and still good.
func (s *Service) record(ctx context.Context, company platform.CompanyID, q contracts.AIQuestion, t target, a answer, took time.Duration, problem error) {
	code := ""
	if problem != nil {
		code = "ai.failed"
		var e *contracts.AIError
		if errors.As(problem, &e) {
			code = e.Code
		}
	}
	var cost *float64
	if problem == nil {
		cost = t.cost(a.In, a.Out)
	}
	if err := s.db.InTx(ctx, company, func(tx platform.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO ai.usage (company_id, purpose, ref, provider, model, input_tokens, output_tokens, cost_usd, millis, error_code, user_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11,'')::uuid)`,
			string(company), q.Purpose, q.Ref, t.provider, t.model, a.In, a.Out, cost, took.Milliseconds(), code, string(tx.UserID()))
		return err
	}); err != nil {
		log.Printf("ai: usage: %v", err)
	}
}

// tidyURL is an address as the client needs it: up to /v1, without the path
// of the call people copy along.
func tidyURL(s string) string {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	return strings.TrimRight(strings.TrimSuffix(s, "/chat/completions"), "/")
}
