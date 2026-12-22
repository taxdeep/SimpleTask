package http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	httpx "citus/core/http"
	"citus/core/identity"
	identity_store "citus/core/identity/store"
	"citus/core/ops"
	"citus/core/setup"
	"citus/core/tenancy"
	tenancy_store "citus/core/tenancy/store"
)

// TestOpsNeedsSysadmin: the status and above all the backups cross companies.
func TestOpsNeedsSysadmin(t *testing.T) {
	e := newProfileEnv(t) // owner is the first user, so a system administrator
	pool := e.db.Pool()
	srv := httpx.NewServer(identity.NewService(identity_store.New(), 3600), tenancy.NewService(tenancy_store.New()), e.db, setup.NewService(pool))
	srv.UseOps(e.r, ops.NewService(pool, "test", ops.BackupConfig{}))
	const file = "/api/admin/backups/citus-20261222-020000-auto.dump"
	for _, c := range []struct {
		method, path string
		admin        int // without backups set up
	}{
		{"GET", "/api/admin/status", 200}, {"GET", "/api/admin/backups", 200}, {"POST", "/api/admin/backups", 409},
		{"GET", file, 409}, {"DELETE", file, 409},
	} {
		for who, want := range map[string]int{"": 401, e.acct: 403, e.owner: c.admin} {
			req := httptest.NewRequest(c.method, c.path, nil)
			if who != "" {
				req.AddCookie(&http.Cookie{Name: "session", Value: who})
			}
			rec := httptest.NewRecorder()
			e.r.ServeHTTP(rec, req)
			if rec.Code != want {
				t.Errorf("%s %s: %d, want %d: %s", c.method, c.path, rec.Code, want, rec.Body)
			}
		}
	}
}
