package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	httpx "citus/core/http"
	"citus/core/identity"
	identity_store "citus/core/identity/store"
	"citus/core/platform"
	"citus/core/setup"
	"citus/core/tenancy"
	tenancy_store "citus/core/tenancy/store"
	"citus/core/testdb"
)

// downIdentity is the identity service while the database does not answer.
type downIdentity struct{ httpx.IdentityService }

var errDown = errors.New("connection refused")

func (downIdentity) Login(context.Context, platform.Tx, string, string) (identity.Session, error) {
	return identity.Session{}, errDown
}
func (downIdentity) Authenticate(context.Context, platform.Tx, string) (platform.UserID, error) {
	return "", errDown
}

// TestSessionUnknown: a database that fails is 503, never "login required",
// which would throw everybody out.
func TestSessionUnknown(t *testing.T) {
	pool := testdb.Fresh(t)
	db := platform.NewDB(pool, platform.DBConfig{})
	real := identity.NewService(identity_store.New(), 3600)
	call := func(id httpx.IdentityService, method, path, cookie string, body any) (int, string) {
		srv := httpx.NewServer(id, tenancy.NewService(tenancy_store.New()), db, setup.NewService(pool))
		r := chi.NewRouter()
		r.Use(srv.CompanyGuard)
		srv.Register(r)
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var out struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out.Code
	}
	const company = "/api/c/00000000-0000-0000-0000-000000000001/members"
	for _, path := range []string{"/api/me", "/api/me/companies", "/api/admin/users", company} {
		if s, c := call(downIdentity{real}, "GET", path, "token", nil); s != 503 || c != "server.unavailable" {
			t.Errorf("%s, database down: %d %s", path, s, c)
		}
		for _, cookie := range []string{"", "unknown"} {
			if s, c := call(real, "GET", path, cookie, nil); s != 401 || c != "auth.required" {
				t.Errorf("%s, session %q: %d %s", path, cookie, s, c)
			}
		}
	}
	login := map[string]string{"email": "a@example.com", "password": "wrong"}
	if s, c := call(downIdentity{real}, "POST", "/api/auth/login", "", login); s != 503 || c != "server.unavailable" {
		t.Errorf("login, database down: %d %s", s, c)
	}
	if s, c := call(real, "POST", "/api/auth/login", "", login); s != 401 || c != "auth.failed" {
		t.Errorf("wrong password: %d %s", s, c)
	}
}

// TestSessionsStayAlive: a session in use is extended by a full week, up to 30
// days after the login; one unused for a week ends.
func TestSessionsStayAlive(t *testing.T) {
	pool := testdb.Fresh(t)
	ctx := context.Background()
	db := platform.NewDB(pool, platform.DBConfig{})
	id := identity.NewService(identity_store.New(), 7*24*3600)
	if _, err := setup.NewService(pool).CreateFirstAdmin(ctx, "owner@example.com", pw, "Books", "CAD"); err != nil {
		t.Fatal(err)
	}
	login := func() string {
		t.Helper()
		var s identity.Session
		if err := db.InTx(ctx, "", func(tx platform.Tx) (err error) {
			s, err = id.Login(ctx, tx, "owner@example.com", pw)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return s.Token
	}
	use := func(token string) error {
		return db.InTx(ctx, "", func(tx platform.Tx) error {
			_, err := id.Authenticate(ctx, tx, token)
			return err
		})
	}
	// later moves every session days back, as if that time had passed.
	later := func(days int) {
		t.Helper()
		if _, err := pool.Exec(`UPDATE platform.sessions SET created_at = created_at - make_interval(days => $1),
			expires_at = expires_at - make_interval(days => $1)`, days); err != nil {
			t.Fatal(err)
		}
	}
	left := func() (days float64) {
		t.Helper()
		if err := pool.QueryRow(`SELECT extract(epoch from max(expires_at) - now()) / 86400 FROM platform.sessions`).Scan(&days); err != nil {
			t.Fatal(err)
		}
		return days
	}
	token := login()
	later(2)
	if err := use(token); err != nil || left() > 5.1 {
		t.Fatalf("day 2: %v, %.2f days left; most of the week is, so nothing is written", err, left())
	}
	later(2)
	if err := use(token); err != nil || left() < 6.9 {
		t.Fatalf("day 4: %v, %.2f days left", err, left())
	}
	for day := 9; day <= 29; day += 5 { // 4 + 5 = 9, 14, ... 29
		later(5)
		if err := use(token); err != nil {
			t.Fatalf("day %d: %v", day, err)
		}
	}
	if d := left(); d < 0.9 || d > 1.1 {
		t.Fatalf("day 29: %.2f days left, want the one until day 30", d)
	}
	later(1)
	if err := use(token); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("day 30: %v", err)
	}
	token = login()
	later(7)
	if err := use(token); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("unused for a week: %v", err)
	}

	// The first ended 7 days ago; 24 later only it is more than 30 days gone.
	later(24)
	_ = login()
	var n, kept int64
	if err := db.InTx(ctx, "", func(tx platform.Tx) (err error) {
		n, err = identity_store.DropOldSessions(ctx, tx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(`SELECT count(*) FROM platform.sessions`).Scan(&kept); err != nil || n != 1 || kept != 2 {
		t.Errorf("dropped %d, kept %d (%v), want 1 and 2", n, kept, err)
	}
}
