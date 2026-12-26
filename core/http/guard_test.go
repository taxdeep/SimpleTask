package http_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	gl_http "citus/core/gl/http"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	httpx "citus/core/http"
	"citus/core/identity"
	identity_store "citus/core/identity/store"
	"citus/core/platform"
	"citus/core/setup"
	"citus/core/tenancy"
	tenancy_store "citus/core/tenancy/store"
	"citus/core/testdb"
)

const pw = "correct-horse-battery-9"

// TestCompanyGuard drives the guard end to end against the real identity /
// tenancy services and schema: sessions, membership, per-route roles, and
// that the acting user reaching the database comes from the session.
func TestCompanyGuard(t *testing.T) {
	pool := testdb.Fresh(t)
	ctx := context.Background()
	db := platform.NewDB(pool, platform.DBConfig{})
	idSvc := identity.NewService(identity_store.New(), 3600)
	tnSvc := tenancy.NewService(tenancy_store.New())
	setupSvc := setup.NewService(pool)
	srv := httpx.NewServer(idSvc, tnSvc, db, setupSvc)

	// The first user is a sysadmin and the company's owner.
	adm, err := setupSvc.CreateFirstAdmin(ctx, "owner@example.com", pw, "Guard Books", "CAD")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	cid := platform.CompanyID(adm.CompanyID)

	newUser := func(email, role string, sysadmin bool) platform.UserID {
		t.Helper()
		var uid platform.UserID
		if err := db.InTx(ctx, cid, func(tx platform.Tx) error {
			var err error
			if uid, err = idSvc.CreateUser(ctx, tx, email, pw, sysadmin); err != nil {
				return err
			}
			if role != "" {
				return tnSvc.AddMember(ctx, tx, cid, uid, role)
			}
			return nil
		}); err != nil {
			t.Fatalf("create %s: %v", email, err)
		}
		return uid
	}
	login := func(email string) string {
		t.Helper()
		var s identity.Session
		if err := db.InTx(ctx, "", func(tx platform.Tx) error {
			var err error
			s, err = idSvc.Login(ctx, tx, email, pw)
			return err
		}); err != nil {
			t.Fatalf("login %s: %v", email, err)
		}
		return s.Token
	}

	accountantID := newUser("acct@example.com", tenancy.RoleAccountant, false)
	viewerID := newUser("viewer@example.com", tenancy.RoleViewer, false)
	newUser("outsider@example.com", "", false)
	otherSysadminID := newUser("ops@example.com", "", true) // sysadmin, not a member
	goneID := newUser("gone@example.com", tenancy.RoleAccountant, false)

	tok := map[string]string{
		"owner":      login("owner@example.com"),
		"accountant": login("acct@example.com"),
		"viewer":     login("viewer@example.com"),
		"outsider":   login("outsider@example.com"),
		"sysadmin":   login("ops@example.com"),
		"gone":       login("gone@example.com"),
		"none":       "",
	}
	// Deactivating a user must cut off their existing session.
	if err := db.InTx(ctx, "", func(tx platform.Tx) error { return idSvc.SetActive(ctx, tx, goneID, false) }); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	r := chi.NewRouter()
	r.Use(srv.CompanyGuard)
	srv.Register(r)
	glStore := gl_store.New()
	glSvc := gl_service.NewService(glStore)
	gl_http.NewPeriodServer(glStore, glSvc, glSvc, db).Register(r)
	// A stand-in module: replies with the acting user as the database sees it
	// (app.user_id inside InTx), which is what created_by/posted_by record.
	r.Route("/api/c/{companyID}/ar", func(r chi.Router) {
		echo := func(w http.ResponseWriter, req *http.Request) {
			var uid platform.UserID
			_ = db.InTx(req.Context(), cid, func(tx platform.Tx) error {
				return tx.QueryRowContext(req.Context(), `SELECT current_setting('app.user_id')`).Scan(&uid)
			})
			_, _ = w.Write([]byte(uid))
		}
		r.Get("/invoices", echo)
		r.Post("/invoices", echo)
	})

	do := func(who, method, path, body string, hdr map[string]string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if tok[who] != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: tok[who]})
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		b, _ := io.ReadAll(rec.Body)
		return rec.Code, string(b)
	}

	base := "/api/c/" + string(cid)
	otherCompany := "/api/c/11111111-2222-3333-4444-555555555555"

	cases := []struct {
		name, who, method, path, body string
		hdr                           map[string]string
		want                          int
		wantBody                      string // substring
	}{
		{name: "no session", who: "none", method: "GET", path: base + "/ar/invoices", want: 401},
		{name: "no session, write", who: "none", method: "POST", path: base + "/ar/invoices", want: 401},
		{name: "deactivated user's session", who: "gone", method: "GET", path: base + "/ar/invoices", want: 401},
		{name: "not a member", who: "outsider", method: "GET", path: base + "/ar/invoices", want: 403, wantBody: "company.forbidden"},
		{name: "member of another company only", who: "viewer", method: "GET", path: otherCompany + "/ar/invoices", want: 403},
		{name: "malformed company id", who: "owner", method: "GET", path: "/api/c/not-a-uuid/ar/invoices", want: 404},

		{name: "viewer reads", who: "viewer", method: "GET", path: base + "/ar/invoices", want: 200, wantBody: string(viewerID)},
		{name: "viewer cannot post", who: "viewer", method: "POST", path: base + "/ar/invoices", want: 403, wantBody: "auth.insufficient_role"},
		{name: "accountant posts as themself, X-User-Id ignored", who: "accountant", method: "POST", path: base + "/ar/invoices",
			hdr: map[string]string{"X-User-Id": adm.UserID}, want: 200, wantBody: string(accountantID)},
		{name: "accountant cannot open a fiscal year", who: "accountant", method: "POST", path: base + "/gl/periods/fiscal-years",
			body: `{"fiscal_year":2025}`, want: 403},
		{name: "viewer cannot change fiscal year start", who: "viewer", method: "PATCH", path: base + "/fiscal-year-start",
			body: `{"start":"2026-04-01"}`, want: 403},
		{name: "viewer cannot change the company's language", who: "viewer", method: "PATCH", path: base + "/language",
			body: `{"language":"en"}`, want: 403},
		{name: "owner changes the company's language", who: "owner", method: "PATCH", path: base + "/language",
			body: `{"language":"en"}`, want: 200},
		{name: "non-member sysadmin changes the language", who: "sysadmin", method: "PATCH", path: base + "/language",
			body: `{"language":"zh"}`, want: 200},
		{name: "non-member sysadmin edits the profile", who: "sysadmin", method: "PATCH", path: base + "/profile",
			body: `{"name":"Guard Books"}`, want: 200, wantBody: "Guard Books"},
		{name: "non-member sysadmin changes the fiscal year start", who: "sysadmin", method: "PATCH", path: base + "/fiscal-year-start",
			body: `{"start":"2026-01-01"}`, want: 200},
		{name: "outsider edits the profile", who: "outsider", method: "PATCH", path: base + "/profile",
			body: `{"name":"Mine now"}`, want: 403, wantBody: "company.forbidden"},
		{name: "me names the user", who: "viewer", method: "GET", path: "/api/me", want: 200, wantBody: "viewer@example.com"},
		{name: "viewer lists periods", who: "viewer", method: "GET", path: base + "/gl/periods/", want: 200},

		{name: "owner opens a past fiscal year", who: "owner", method: "POST", path: base + "/gl/periods/fiscal-years",
			body: `{"fiscal_year":2025}`, want: 200, wantBody: `"created":12`},
		{name: "re-opening is idempotent", who: "owner", method: "POST", path: base + "/gl/periods/fiscal-years",
			body: `{"fiscal_year":2025}`, want: 200, wantBody: `"created":0`},
		{name: "bad fiscal year", who: "owner", method: "POST", path: base + "/gl/periods/fiscal-years",
			body: `{"fiscal_year":12}`, want: 400},
		{name: "non-member sysadmin has full rights", who: "sysadmin", method: "POST", path: base + "/ar/invoices",
			want: 200, wantBody: string(otherSysadminID)},

		{name: "routes outside /api/c/ are untouched", who: "none", method: "GET", path: "/api/setup", want: 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, body := do(c.who, c.method, c.path, c.body, c.hdr)
			if code != c.want {
				t.Fatalf("%s %s as %s: status %d, want %d (body %s)", c.method, c.path, c.who, code, c.want, body)
			}
			if c.wantBody != "" && !strings.Contains(body, c.wantBody) {
				t.Fatalf("body %q does not contain %q", body, c.wantBody)
			}
		})
	}

	// The 403 for a missing role names the role needed, for the UI to show.
	_, body := do("viewer", "POST", base+"/ar/invoices", "", nil)
	var e struct{ Code, Message string }
	_ = json.Unmarshal([]byte(body), &e)
	if !strings.Contains(e.Message, "accountant") {
		t.Errorf("insufficient-role message = %q", e.Message)
	}
}
