package ai_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"citus/core/audit"
	"citus/core/contracts"
	"citus/core/fieldcrypt"
	"citus/core/platform"
	platform_store "citus/core/platform/store"
	engsetup "citus/core/setup"
	"citus/core/testdb"
	"citus/modules/ai"
)

// provider is a stand-in for an OpenAI-compatible service with the models
// "good", "blind" (no pictures) and "down". It wants the key "sk-secret-9876".
type provider struct {
	mu    sync.Mutex
	asked []string // the models asked, in order
	last  string
	srv   *httptest.Server
}

func newProvider(t *testing.T) *provider {
	p := &provider{}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fail := func(status int, msg string) {
			w.WriteHeader(status)
			fmt.Fprintf(w, `{"error":{"message":%q}}`, msg)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-secret-9876" {
			fail(401, "wrong key "+strings.TrimPrefix(got, "Bearer "))
			return
		}
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"good"},{"id":"blind"},{"id":"down"},{"id":"good"}]}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var q struct {
			Model string `json:"model"`
		}
		_ = json.Unmarshal(b, &q)
		p.mu.Lock()
		p.asked, p.last = append(p.asked, q.Model), string(b)
		p.mu.Unlock()
		picture := strings.Contains(string(b), "image_url")
		switch {
		case q.Model == "down":
			fail(503, "overloaded")
			return
		case q.Model == "blind" && picture:
			fail(400, "image input is not supported")
			return
		}
		text := `{"ok":true}`
		if _, n, ok := strings.Cut(string(b), "The number is "); ok {
			text = `{"number":"` + n[:4] + `"}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]string{"content": text}, "finish_reason": "stop"}},
			"usage":   map[string]int{"prompt_tokens": 1000, "completion_tokens": 100}})
	}))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *provider) models() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := strings.Join(p.asked, " ")
	p.asked = nil
	return s
}

type fixture struct {
	t    *testing.T
	pool *sql.DB
	db   *platform.DB
	svc  *ai.Service
	cid  platform.CompanyID
	web  http.Handler
}

var migrating sync.Mutex

var features = []contracts.AIFeature{
	{ID: "intake", Purposes: []contracts.AIPurpose{{ID: "intake.read", Pictures: true}, {ID: "intake.suggest"}}},
	{ID: "reports", Purposes: []contracts.AIPurpose{{ID: "reports.explain"}}},
}

func newCipher(t *testing.T) *fieldcrypt.Cipher {
	c, err := fieldcrypt.New(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func setup(t *testing.T, cipher *fieldcrypt.Cipher, server ai.ServerModel) *fixture {
	t.Parallel()
	pool := func() *sql.DB {
		migrating.Lock() // goose keeps its settings in globals
		defer migrating.Unlock()
		return testdb.Fresh(t)
	}()
	adm, err := engsetup.NewService(pool).CreateFirstAdmin(context.Background(), "owner@example.com", "correct-horse-battery-9", "One", "CAD")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, pool: pool, db: platform.NewDB(pool, platform.DBConfig{}), cid: platform.CompanyID(adm.CompanyID)}
	f.svc = ai.NewService(f.db, cipher, audit.NewService(platform_store.New()), server, features...)
	f.svc.RetryWait = time.Millisecond
	r := chi.NewRouter()
	ai.NewServer(f.svc, f.db, func(next http.Handler) http.Handler { return next }).Register(r)
	f.web = r
	return f
}

// call uses a route; code is that of the refusal, "" for success.
func (f *fixture) call(method, path string, in, out any) (code string) {
	f.t.Helper()
	b, _ := json.Marshal(in)
	w := httptest.NewRecorder()
	f.web.ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(b)))
	if strings.Contains(w.Body.String(), "secret") {
		f.t.Fatalf("%s %s gives the key away: %s", method, path, w.Body)
	}
	if w.Code != http.StatusOK {
		var e struct{ Code string }
		_ = json.Unmarshal(w.Body.Bytes(), &e)
		return e.Code
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			f.t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
		}
	}
	return ""
}

func (f *fixture) must(method, path string, in, out any) {
	f.t.Helper()
	if code := f.call(method, path, in, out); code != "" {
		f.t.Fatalf("%s %s: %s", method, path, code)
	}
}

func (f *fixture) company() string { return "/api/c/" + string(f.cid) + "/ai" }

func (f *fixture) ask(purpose string, picture bool) error {
	parts := []contracts.AIPart{{Text: "account 1234567890"}}
	if picture {
		parts = append(parts, contracts.AIPart{MIME: "image/png", Data: []byte("x")})
	}
	_, err := f.svc.Ask(context.Background(), f.cid, contracts.AIQuestion{Purpose: purpose, Ref: "doc", JSON: true, Turns: []contracts.AITurn{{Parts: parts}}})
	return err
}

func want(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: got %q, want %q", what, got, want)
	}
}

func codeOf(err error) string {
	var e *contracts.AIError
	if errors.As(err, &e) {
		return e.Code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

type in = map[string]any

// models sets up the provider and its models, "good" being the default.
func (f *fixture) models(p *provider) (provider string, ids map[string]string) {
	f.t.Helper()
	var c ai.Config
	f.must("POST", "/api/admin/ai/providers", in{"name": "Test", "base_url": p.srv.URL + "/v1/chat/completions", "key": " sk-secret-9876 "}, &c)
	provider = c.Providers[0].ID
	for _, m := range []string{"good", "blind", "down"} {
		f.must("POST", "/api/admin/ai/models", in{"provider_id": provider, "name": m, "price_in": 2, "price_out": 10}, &c)
	}
	ids = map[string]string{}
	for _, m := range c.Providers[0].Models {
		ids[m.Name] = m.ID
	}
	want(f.t, "the first model is the default", c.Purposes[0].ModelID, ids["good"])
	return provider, ids
}

// TestProviders: the key is stored encrypted, shown by its end only, and
// does not follow the provider to another server.
func TestProviders(t *testing.T) {
	p := newProvider(t)
	f := setup(t, newCipher(t), ai.ServerModel{})
	id, ids := f.models(p)
	var c ai.Config
	f.must("GET", "/api/admin/ai", nil, &c)
	got := c.Providers[0]
	if !got.HasKey || got.Last4 != "9876" || got.BaseURL != p.srv.URL+"/v1" || !c.CanStore || c.Server != nil || len(c.Purposes) != 4 {
		t.Fatalf("config: %+v", c)
	}
	var sealed []byte
	if err := f.pool.QueryRow(`SELECT key_sealed FROM ai.providers`).Scan(&sealed); err != nil || bytes.Contains(sealed, []byte("secret")) {
		t.Fatalf("stored key: %q, %v", sealed, err)
	}

	path := "/api/admin/ai/providers/" + id
	var offered []string
	f.must("GET", path+"/models", nil, &offered)
	want(t, "offered", strings.Join(offered, " "), "blind down good")
	var res ai.TestResult
	f.must("POST", "/api/admin/ai/models/"+ids["blind"]+"/test", nil, &res)
	if res.Vision {
		t.Fatal("a model without pictures passed for one with")
	}
	want(t, "a model that is down", f.call("POST", "/api/admin/ai/models/"+ids["down"]+"/test", nil, nil), "ai.busy")
	f.must("GET", "/api/admin/ai", nil, &c)
	for _, m := range c.Providers[0].Models {
		if tested := m.Vision != nil; tested != (m.Name == "blind") {
			t.Fatalf("model %+v", m)
		}
	}

	want(t, "another server", f.call("PUT", path, in{"name": "Test", "base_url": "https://evil.example.com/v1"}, nil), "ai.key_again")
	f.must("PUT", path, in{"name": "Renamed", "base_url": p.srv.URL + "/v1"}, &c)
	if !c.Providers[0].HasKey {
		t.Fatal("renaming lost the key")
	}
	for _, u := range []string{"", "api.example.com/v1", "ftp://example.com", "https://user:pw@example.com", "https://example.com/v1?key=1"} {
		want(t, "address "+u, f.call("PUT", path, in{"name": "Test", "base_url": u}, nil), "ai.bad_url")
	}
	want(t, "same name", f.call("POST", "/api/admin/ai/providers", in{"name": "RENAMED", "base_url": "https://example.com"}, nil), "ai.exists")
	want(t, "no name", f.call("POST", "/api/admin/ai/providers", in{"name": " ", "base_url": "https://example.com"}, nil), "ai.name_required")
	want(t, "same model", f.call("POST", "/api/admin/ai/models", in{"provider_id": id, "name": "good"}, nil), "ai.exists")
	want(t, "one price", f.call("PUT", "/api/admin/ai/models/"+ids["good"], in{"price_in": 1}, nil), "ai.bad_price")
	want(t, "unknown model", f.call("PUT", "/api/admin/ai/purposes", []in{{"purpose": "default", "model_id": id}}, nil), "ai.not_found")
	want(t, "unknown purpose", f.call("PUT", "/api/admin/ai/purposes", []in{{"purpose": "nope", "model_id": ids["good"]}}, nil), "ai.not_found")
	want(t, "model in use", f.call("DELETE", "/api/admin/ai/models/"+ids["good"], nil, nil), "ai.in_use")
	want(t, "provider in use", f.call("DELETE", path, nil, nil), "ai.in_use")
	want(t, "no such provider", f.call("DELETE", "/api/admin/ai/providers/x", nil, nil), "ai.not_found")
	f.must("PUT", "/api/admin/ai/purposes", []in{{"purpose": "default"}}, nil)
	f.must("DELETE", path, nil, &c)
	if len(c.Providers) != 0 {
		t.Fatal("not deleted")
	}

	// Without the server's key nothing is stored.
	bare := ai.NewService(f.db, nil, nil, ai.ServerModel{}, features...)
	err := f.db.InTx(context.Background(), "", func(tx platform.Tx) error {
		_, err := bare.SaveProvider(context.Background(), tx, "", ai.ProviderInput{Name: "X", BaseURL: "https://example.com", Key: ptr("sk-secret-1")})
		return err
	})
	want(t, "no cipher", codeOf(err), "ai.no_cipher")
}

func ptr(s string) *string { return &s }

// TestAsk: switch, feature switches and the limit are kept; the backup steps
// in; each question is counted.
func TestAsk(t *testing.T) {
	p := newProvider(t)
	f := setup(t, newCipher(t), ai.ServerModel{})
	want(t, "no model", codeOf(f.ask("reports.explain", false)), "ai.no_model")
	_, ids := f.models(p)
	want(t, "off at first", codeOf(f.ask("reports.explain", false)), "ai.off")
	f.must("PUT", f.company(), in{"enabled": true, "monthly_tokens": 100000, "features_off": []string{"reports", "unknown"}}, nil)
	want(t, "feature off", codeOf(f.ask("reports.explain", false)), "ai.feature_off")
	want(t, "nothing was sent", p.models(), "")

	want(t, "asked", codeOf(f.ask("intake.read", false)), "")
	if strings.Contains(p.last, "1234567890") || !strings.Contains(p.last, "****7890") {
		t.Fatalf("not masked: %s", p.last)
	}
	want(t, "default model", p.models(), "good")

	f.must("PUT", "/api/admin/ai/purposes", []in{{"purpose": "intake.read", "model_id": ids["down"], "backup_id": ids["good"]},
		{"purpose": "intake.suggest", "model_id": ids["down"], "backup_id": ids["blind"]}}, nil)
	want(t, "backup", codeOf(f.ask("intake.read", true)), "")
	want(t, "tried three times, then the backup", p.models(), "down down down good")
	f.must("POST", "/api/admin/ai/models/"+ids["blind"]+"/test", nil, nil)
	p.models()
	want(t, "the first model's problem is told", codeOf(f.ask("intake.suggest", true)), "ai.busy")
	want(t, "a blind backup gets no picture", p.models(), "down down down")

	var o ai.Overview
	f.must("GET", f.company(), nil, &o)
	if o.Used != 2200 || !slices.Equal(o.Off, []string{"reports"}) || len(o.Features) != 2 || len(o.Features[0].Purposes[0].Models) != 2 {
		t.Fatalf("overview: %+v", o)
	}
	var rows []string
	for _, u := range o.Usage {
		rows = append(rows, fmt.Sprintf("%s %s %d-%d %.4f", u.Purpose, u.Model, u.Calls, u.Failed, *u.Cost))
	}
	want(t, "usage", strings.Join(rows, "; "), "intake.read down 1-1 0.0000; intake.read good 2-0 0.0060; intake.suggest down 1-1 0.0000")

	f.must("PUT", f.company(), in{"enabled": true, "monthly_tokens": 2200}, nil)
	want(t, "limit", codeOf(f.ask("intake.read", false)), "ai.limit_reached")
	want(t, "bad limit", f.call("PUT", f.company(), in{"monthly_tokens": -1}, nil), "ai.bad_limit")

	// Another company starts with nothing: not on, nothing used.
	var other string
	if err := f.pool.QueryRow(`INSERT INTO tenancy.companies (org_id, name, base_currency) SELECT org_id, 'Two', 'CAD' FROM tenancy.companies LIMIT 1 RETURNING id::text`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	f.must("GET", "/api/c/"+other+"/ai", nil, &o)
	if o.Enabled || o.Used != 0 || len(o.Usage) != 0 {
		t.Fatalf("another company: %+v", o)
	}
	var all []ai.CompanyUsage
	f.must("GET", "/api/admin/ai/usage", nil, &all)
	if len(all) != 2 || all[0].Used != 2200 || !all[0].Enabled || all[1].Used != 0 {
		t.Fatalf("all companies: %+v", all)
	}
}

// TestServerModel: the model of the environment serves until one is chosen,
// and a wrong key is told without showing it.
func TestServerModel(t *testing.T) {
	p := newProvider(t)
	f := setup(t, newCipher(t), ai.ServerModel{BaseURL: p.srv.URL + "/v1/", Key: "sk-secret-0000", Model: "good"})
	f.must("PUT", f.company(), in{"enabled": true, "monthly_tokens": 100000}, nil)
	err := f.ask("intake.read", false)
	want(t, "wrong key", codeOf(err), "ai.auth")
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("the key is in the message: %v", err)
	}
	var c ai.Config
	f.must("GET", "/api/admin/ai", nil, &c)
	if c.Server == nil || c.Server.Model != "good" {
		t.Fatalf("server model: %+v", c)
	}
	_, ids := f.models(p)
	want(t, "the chosen one", codeOf(f.ask("intake.read", false)), "")
	if ids["good"] == "" {
		t.Fatal("no model")
	}

	// A lost CITUS_FIELD_KEY shows as such.
	other, _ := fieldcrypt.New(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{8}, 32)))
	lost := ai.NewService(f.db, other, nil, ai.ServerModel{}, features...)
	_, err = lost.Ask(context.Background(), f.cid, contracts.AIQuestion{Purpose: "intake.read", Turns: []contracts.AITurn{{Parts: []contracts.AIPart{{Text: "x"}}}}})
	want(t, "lost key", codeOf(err), "ai.key_lost")
}
