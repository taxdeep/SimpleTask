package ai

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"bytes"

	"github.com/jackc/pgx/v5/pgconn"

	"citus/core/contracts"
	"citus/core/platform"
)

// Config is the page of system administrators. Keys never leave the server;
// only their last four characters are shown.
type Config struct {
	Providers []Provider `json:"providers"`
	Purposes  []Choice   `json:"purposes"`
	// Server is the model of the server's environment, nil for none.
	Server *ModelName `json:"server"`
	// CanStore: the server can encrypt keys (CITUS_FIELD_KEY).
	CanStore bool `json:"can_store"`
}

// Provider is a service with models.
type Provider struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	BaseURL string  `json:"base_url"`
	HasKey  bool    `json:"has_key"`
	Last4   string  `json:"key_last4"`
	Models  []Model `json:"models"`
}

// Model is a model of a provider.
type Model struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Vision   *bool    `json:"vision"`
	PriceIn  *float64 `json:"price_in"`
	PriceOut *float64 `json:"price_out"`
	TestedAt string   `json:"tested_at"`
}

// Choice is the model of a purpose. The first one, "default", is for those
// without a choice of their own.
type Choice struct {
	Purpose  string `json:"purpose"`
	Feature  string `json:"feature"`
	Pictures bool   `json:"pictures"`
	ModelID  string `json:"model_id"`
	BackupID string `json:"backup_id"`
}

// Config returns the providers and the choices.
func (s *Service) Config(ctx context.Context, tx platform.Tx) (Config, error) {
	c := Config{Providers: make([]Provider, 0), CanStore: s.cipher != nil}
	if s.server.BaseURL != "" && s.server.Model != "" {
		c.Server = &ModelName{Host: hostOf(s.server.BaseURL), Model: s.server.Model}
	}
	rows, err := tx.QueryContext(ctx, `SELECT id::text, name, base_url, key_sealed IS NOT NULL, key_last4 FROM ai.providers ORDER BY lower(name)`)
	if err != nil {
		return c, fmt.Errorf("ai: providers: %w", err)
	}
	defer func() { _ = rows.Close() }()
	at := map[string]int{}
	for rows.Next() {
		p := Provider{Models: make([]Model, 0)}
		if err := rows.Scan(&p.ID, &p.Name, &p.BaseURL, &p.HasKey, &p.Last4); err != nil {
			return c, err
		}
		at[p.ID] = len(c.Providers)
		c.Providers = append(c.Providers, p)
	}
	if err := rows.Err(); err != nil {
		return c, err
	}
	_ = rows.Close()
	models, err := tx.QueryContext(ctx, `SELECT provider_id::text, id::text, name, vision, price_in::float8, price_out::float8,
		COALESCE(to_char(tested_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') FROM ai.models ORDER BY name`)
	if err != nil {
		return c, fmt.Errorf("ai: models: %w", err)
	}
	defer func() { _ = models.Close() }()
	for models.Next() {
		var p string
		var m Model
		if err := models.Scan(&p, &m.ID, &m.Name, &m.Vision, &m.PriceIn, &m.PriceOut, &m.TestedAt); err != nil {
			return c, err
		}
		c.Providers[at[p]].Models = append(c.Providers[at[p]].Models, m)
	}
	if err := models.Err(); err != nil {
		return c, err
	}
	_ = models.Close()

	c.Purposes = []Choice{{Purpose: defaultPurpose}}
	for _, f := range s.features {
		for _, p := range f.Purposes {
			c.Purposes = append(c.Purposes, Choice{Purpose: p.ID, Feature: f.ID, Pictures: p.Pictures})
		}
	}
	chosen, err := tx.QueryContext(ctx, `SELECT purpose, COALESCE(model_id::text, ''), COALESCE(backup_id::text, '') FROM ai.purposes`)
	if err != nil {
		return c, fmt.Errorf("ai: purposes: %w", err)
	}
	defer func() { _ = chosen.Close() }()
	for chosen.Next() {
		var p, m, b string
		if err := chosen.Scan(&p, &m, &b); err != nil {
			return c, err
		}
		for i := range c.Purposes {
			if c.Purposes[i].Purpose == p {
				c.Purposes[i].ModelID, c.Purposes[i].BackupID = m, b
			}
		}
	}
	return c, chosen.Err()
}

// ProviderInput is what an administrator enters. A nil key keeps the stored
// one, an empty key removes it.
type ProviderInput struct {
	Name    string  `json:"name"`
	BaseURL string  `json:"base_url"`
	Key     *string `json:"key"`
}

// SaveProvider adds a provider (id "") or changes one.
func (s *Service) SaveProvider(ctx context.Context, tx platform.Tx, id string, in ProviderInput) (string, error) {
	in.Name, in.BaseURL = clean(in.Name, 60), tidyURL(in.BaseURL)
	if in.Name == "" {
		return "", refuse("name_required", "the provider needs a name")
	}
	u, err := url.Parse(in.BaseURL)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", refuse("bad_url", "the address must look like https://api.example.com/v1")
	}
	if id == "" {
		if err := tx.QueryRowContext(ctx, `SELECT gen_random_uuid()::text`).Scan(&id); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO ai.providers (id, name, base_url, updated_by) VALUES ($1::uuid, $2, $3, NULLIF($4,'')::uuid)`,
			id, in.Name, in.BaseURL, string(tx.UserID())); err != nil {
			return "", taken(err, "a provider with this name exists")
		}
	} else {
		var old string
		var hasKey bool
		err := tx.QueryRowContext(ctx, `SELECT base_url, key_sealed IS NOT NULL FROM ai.providers WHERE id = $1::uuid FOR UPDATE`, id).Scan(&old, &hasKey)
		if errors.Is(err, sql.ErrNoRows) {
			return "", refuse("not_found", "provider not found")
		}
		if err != nil {
			return "", fmt.Errorf("ai: provider: %w", err)
		}
		// A stored key goes only where it was entered for.
		if hasKey && in.Key == nil && !sameServer(old, in.BaseURL) {
			return "", refuse("key_again", "the address is another server's; enter the API key again")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ai.providers SET name = $2, base_url = $3, updated_at = now(), updated_by = NULLIF($4,'')::uuid WHERE id = $1::uuid`,
			id, in.Name, in.BaseURL, string(tx.UserID())); err != nil {
			return "", taken(err, "a provider with this name exists")
		}
		if old != in.BaseURL { // what the models can do has to be tested again
			if _, err := tx.ExecContext(ctx, `UPDATE ai.models SET vision = NULL, tested_at = NULL WHERE provider_id = $1::uuid`, id); err != nil {
				return "", err
			}
		}
	}
	if in.Key != nil {
		key := strings.TrimSpace(*in.Key)
		var sealed []byte
		last4 := ""
		if key != "" {
			if s.cipher == nil {
				return "", refuse("no_cipher", "the server has no key to encrypt with (CITUS_FIELD_KEY)")
			}
			if sealed, err = s.cipher.Seal(key, keyContext(id)); err != nil {
				return "", fmt.Errorf("ai: seal key: %w", err)
			}
			if len(key) >= 12 { // of a short key four characters would say too much
				last4 = key[len(key)-4:]
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ai.providers SET key_sealed = $2, key_last4 = $3 WHERE id = $1::uuid`, id, sealed, last4); err != nil {
			return "", fmt.Errorf("ai: store key: %w", err)
		}
	}
	log.Printf("ai: provider %q (%s) saved by user %s, key changed: %v", in.Name, hostOf(in.BaseURL), tx.UserID(), in.Key != nil)
	return id, nil
}

func sameServer(a, b string) bool {
	x, err1 := url.Parse(a)
	y, err2 := url.Parse(b)
	return err1 == nil && err2 == nil && x.Scheme == y.Scheme && strings.EqualFold(x.Host, y.Host)
}

func hostOf(s string) string {
	if u, err := url.Parse(s); err == nil {
		return u.Hostname()
	}
	return ""
}

// taken turns a violated unique or foreign key into a refusal.
func taken(err error, msg string) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return refuse("exists", msg)
		case "23503", "23001":
			return refuse("in_use", "the model is still chosen for a purpose")
		}
	}
	return fmt.Errorf("ai: %w", err)
}

// DeleteProvider removes a provider with its models and its key.
func (s *Service) DeleteProvider(ctx context.Context, tx platform.Tx, id string) error {
	return s.remove(ctx, tx, "providers", id)
}

// DeleteModel removes a model no purpose uses.
func (s *Service) DeleteModel(ctx context.Context, tx platform.Tx, id string) error {
	return s.remove(ctx, tx, "models", id)
}

func (s *Service) remove(ctx context.Context, tx platform.Tx, table, id string) error {
	res, err := tx.ExecContext(ctx, `DELETE FROM ai.`+table+` WHERE id = $1::uuid`, id)
	if err != nil {
		return taken(err, "")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return refuse("not_found", "not found")
	}
	log.Printf("ai: %s %s deleted by user %s", table, id, tx.UserID())
	return nil
}

// ModelInput is a model as entered; prices are US dollars per million tokens.
type ModelInput struct {
	ProviderID string   `json:"provider_id"`
	Name       string   `json:"name"`
	PriceIn    *float64 `json:"price_in"`
	PriceOut   *float64 `json:"price_out"`
}

// SaveModel adds a model (id "") or changes its prices. The first model of
// all becomes the default one.
func (s *Service) SaveModel(ctx context.Context, tx platform.Tx, id string, in ModelInput) (string, error) {
	in.Name = clean(in.Name, 120)
	for _, p := range []*float64{in.PriceIn, in.PriceOut} {
		if p != nil && !(*p >= 0 && *p <= 100_000) {
			return "", refuse("bad_price", "the price is per million tokens, in US dollars")
		}
	}
	if (in.PriceIn == nil) != (in.PriceOut == nil) {
		return "", refuse("bad_price", "enter both prices or none")
	}
	if id != "" {
		res, err := tx.ExecContext(ctx, `UPDATE ai.models SET price_in = $2, price_out = $3 WHERE id = $1::uuid`, id, in.PriceIn, in.PriceOut)
		if err != nil {
			return "", fmt.Errorf("ai: model: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "", refuse("not_found", "model not found")
		}
		return id, nil
	}
	if in.Name == "" {
		return "", refuse("name_required", "the model needs a name")
	}
	var there bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ai.providers WHERE id = $1::uuid)`, in.ProviderID).Scan(&there); err != nil {
		return "", fmt.Errorf("ai: model: %w", err)
	}
	if !there {
		return "", refuse("not_found", "provider not found")
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO ai.models (provider_id, name, price_in, price_out) VALUES ($1::uuid, $2, $3, $4) RETURNING id::text`,
		in.ProviderID, in.Name, in.PriceIn, in.PriceOut).Scan(&id); err != nil {
		return "", taken(err, "the provider has this model already")
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ai.purposes (purpose, model_id) SELECT $1, $2::uuid
		WHERE (SELECT count(*) FROM ai.models) = 1 ON CONFLICT (purpose) DO UPDATE SET model_id = excluded.model_id WHERE ai.purposes.model_id IS NULL`,
		defaultPurpose, id); err != nil {
		return "", fmt.Errorf("ai: default model: %w", err)
	}
	log.Printf("ai: model %q added by user %s", in.Name, tx.UserID())
	return id, nil
}

// Choose sets the models of the purposes; those left out keep theirs.
func (s *Service) Choose(ctx context.Context, tx platform.Tx, list []Choice) error {
	for _, c := range list {
		if _, ok := s.feature(c.Purpose); !ok && c.Purpose != defaultPurpose {
			return refuse("not_found", "unknown purpose")
		}
		for _, id := range []string{c.ModelID, c.BackupID} {
			if id != "" && !isUUID(id) {
				return refuse("not_found", "model not found")
			}
		}
		if c.BackupID == c.ModelID {
			c.BackupID = ""
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO ai.purposes (purpose, model_id, backup_id) VALUES ($1, NULLIF($2,'')::uuid, NULLIF($3,'')::uuid)
			ON CONFLICT (purpose) DO UPDATE SET model_id = excluded.model_id, backup_id = excluded.backup_id`, c.Purpose, c.ModelID, c.BackupID); err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23503" {
				return refuse("not_found", "model not found")
			}
			return fmt.Errorf("ai: choose: %w", err)
		}
	}
	log.Printf("ai: models chosen by user %s", tx.UserID())
	return nil
}

// Offered asks a provider which models it has.
func (s *Service) Offered(ctx context.Context, id string) ([]string, error) {
	var t target
	if err := s.db.InTx(ctx, "", func(tx platform.Tx) error {
		var sealed []byte
		err := tx.QueryRowContext(ctx, `SELECT base_url, key_sealed FROM ai.providers WHERE id = $1::uuid`, id).Scan(&t.baseURL, &sealed)
		if errors.Is(err, sql.ErrNoRows) {
			return refuse("not_found", "provider not found")
		}
		t.key, t.keyBroken = s.open(id, sealed)
		return err
	}); err != nil {
		return nil, err
	}
	if t.keyBroken {
		return nil, refuse("key_lost", "the stored API key cannot be read; enter it again")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	status, raw, err := s.http(ctx, t, http.MethodGet, "/models", nil)
	if err != nil {
		return nil, late(err)
	}
	if status != http.StatusOK {
		err, _ := failure(status, t.hide(errorText(raw)), false)
		return nil, err
	}
	var r struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, refuse("failed", "the service's list of models is not in the OpenAI format")
	}
	out := make([]string, 0, len(r.Data))
	for _, m := range r.Data {
		if n := clean(m.ID, 120); n != "" {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Compare(strings.ToLower(a), strings.ToLower(b)) })
	out = slices.Compact(out)
	return out[:min(len(out), 1000)], nil
}

func late(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return refuse("busy", "the service did not answer in time")
	}
	return err
}

// TestResult is what the test of a model found.
type TestResult struct {
	Model  string `json:"model"`
	Vision bool   `json:"vision"`
	Millis int64  `json:"millis"`
}

// Test asks a model to read a number, once as text and once as a picture,
// and remembers whether it can see. id "" is the server's own model.
func (s *Service) Test(ctx context.Context, id string) (TestResult, error) {
	var t target
	if id == "" {
		if s.server.BaseURL == "" || s.server.Model == "" {
			return TestResult{}, refuse("no_model", "no AI model is set up on this server")
		}
		t = target{baseURL: s.server.BaseURL, key: s.server.Key, model: s.server.Model}
	} else if err := s.db.InTx(ctx, "", func(tx platform.Tx) (err error) {
		t, err = s.target(ctx, tx, id)
		return err
	}); err != nil {
		return TestResult{}, err
	}
	out := TestResult{Model: t.model}
	limited, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	try := func(number string, p contracts.AIPart) (bool, error) {
		a, err := s.ask(limited, t, contracts.AIQuestion{JSON: true, Turns: []contracts.AITurn{{Parts: []contracts.AIPart{
			{Text: `Reply with a JSON object {"number":"..."} holding the four-digit number given here.`}, p}}}})
		return err == nil && strings.Contains(a.Text, number), err
	}
	start := time.Now()
	number := fourDigits()
	ok, err := try(number, contracts.AIPart{Text: "The number is " + number})
	if err != nil {
		return out, late(err)
	}
	if !ok {
		return out, refuse("bad_answer", "the model answered, but not what was asked")
	}
	out.Millis = time.Since(start).Milliseconds()
	number = fourDigits()
	img, err := digits(number)
	if err != nil {
		return out, err
	}
	seen, err := try(number, contracts.AIPart{MIME: "image/png", Data: img})
	out.Vision = seen
	var e *contracts.AIError
	if err != nil && !(errors.As(err, &e) && (e.Code == "ai.no_vision" || e.Code == "ai.model")) {
		return out, late(err) // busy just now says nothing about the model
	}
	if id != "" {
		err = s.db.InTx(ctx, "", func(tx platform.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE ai.models SET vision = $2, tested_at = now() WHERE id = $1::uuid`, id, out.Vision)
			return err
		})
		return out, err
	}
	return out, nil
}

func fourDigits() string { return fmt.Sprintf("%04d", 1000+rand.IntN(9000)) }

// digits draws a number in seven segments.
func digits(s string) ([]byte, error) {
	const w, h, t, gap = 60, 110, 12, 30
	img := image.NewGray(image.Rect(0, 0, (w+gap)*len(s)+gap, h+2*gap))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	segments := [10]string{"abcdef", "bc", "abged", "abgcd", "fgbc", "afgcd", "afgedc", "abc", "abcdefg", "abcdfg"}
	for i, r := range s {
		x := gap + i*(w+gap)
		at := map[rune]image.Rectangle{
			'a': image.Rect(0, 0, w, t), 'g': image.Rect(0, (h-t)/2, w, (h+t)/2), 'd': image.Rect(0, h-t, w, h),
			'f': image.Rect(0, 0, t, h/2), 'b': image.Rect(w-t, 0, w, h/2), 'e': image.Rect(0, h/2, t, h), 'c': image.Rect(w-t, h/2, w, h),
		}
		for _, seg := range segments[r-'0'] {
			draw.Draw(img, at[seg].Add(image.Pt(x, gap)), image.NewUniform(color.Black), image.Point{}, draw.Src)
		}
	}
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}

// CompanyUsage is what a company used this month.
type CompanyUsage struct {
	CompanyID string  `json:"company_id"`
	Name      string  `json:"name"`
	Enabled   bool    `json:"enabled"`
	Limit     int64   `json:"monthly_tokens"`
	Used      int64   `json:"used_tokens"`
	Usage     []Usage `json:"usage"`
}

// UsageOfAll lists every company's usage of this month, the largest first.
func (s *Service) UsageOfAll(ctx context.Context) ([]CompanyUsage, error) {
	out := make([]CompanyUsage, 0)
	if err := s.db.InTx(ctx, "", func(tx platform.Tx) error {
		out = out[:0]
		rows, err := tx.QueryContext(ctx, `SELECT id::text, name FROM tenancy.companies ORDER BY name`)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var c CompanyUsage
			if err := rows.Scan(&c.CompanyID, &c.Name); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	}); err != nil {
		return nil, fmt.Errorf("ai: companies: %w", err)
	}
	for i := range out {
		c := &out[i]
		// Each company's rows are only visible in a transaction of its own.
		if err := s.db.InTx(ctx, platform.CompanyID(c.CompanyID), func(tx platform.Tx) error {
			set, err := getSettings(ctx, tx)
			if err != nil {
				return err
			}
			c.Enabled, c.Limit = set.Enabled, set.MonthlyTokens
			if c.Used, err = usedTokens(ctx, tx); err != nil {
				return err
			}
			c.Usage, err = usage(ctx, tx)
			return err
		}); err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(out, func(a, b CompanyUsage) int { return cmp.Compare(b.Used, a.Used) })
	return out, nil
}
