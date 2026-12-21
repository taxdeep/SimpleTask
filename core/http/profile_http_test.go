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

	glapi "citus/core/gl/api"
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

// profileEnv is one fresh company with an admin ("owner") and an accountant,
// behind the real router and CompanyGuard.
type profileEnv struct {
	t      *testing.T
	ctx    context.Context
	db     *platform.DB
	cid    platform.CompanyID
	r      chi.Router
	owner  string
	acct   string
	posted int
}

func newProfileEnv(t *testing.T) *profileEnv {
	t.Helper()
	pool := testdb.Fresh(t)
	ctx := context.Background()
	db := platform.NewDB(pool, platform.DBConfig{})
	idSvc := identity.NewService(identity_store.New(), 3600)
	tnSvc := tenancy.NewService(tenancy_store.New())
	setupSvc := setup.NewService(pool)
	srv := httpx.NewServer(idSvc, tnSvc, db, setupSvc)

	adm, err := setupSvc.CreateFirstAdmin(ctx, "owner@example.com", pw, "Profile Books", "CAD")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	cid := platform.CompanyID(adm.CompanyID)
	if err := db.InTx(ctx, cid, func(tx platform.Tx) error {
		uid, err := idSvc.CreateUser(ctx, tx, "acct@example.com", pw, false)
		if err != nil {
			return err
		}
		return tnSvc.AddMember(ctx, tx, cid, uid, tenancy.RoleAccountant)
	}); err != nil {
		t.Fatalf("accountant: %v", err)
	}
	login := func(email string) string {
		var s identity.Session
		if err := db.InTx(ctx, "", func(tx platform.Tx) error {
			var err error
			s, err = idSvc.Login(ctx, tx, email, pw)
			return err
		}); err != nil {
			t.Fatalf("login: %v", err)
		}
		return s.Token
	}
	r := chi.NewRouter()
	r.Use(srv.CompanyGuard)
	srv.Register(r)
	return &profileEnv{t: t, ctx: ctx, db: db, cid: cid, r: r,
		owner: login("owner@example.com"), acct: login("acct@example.com")}
}

func (e *profileEnv) patch(tok, path, body string) (int, map[string]any) {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodPatch, "/api/c/"+string(e.cid)+path, strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: "session", Value: tok})
	rec := httptest.NewRecorder()
	e.r.ServeHTTP(rec, req)
	b, _ := io.ReadAll(rec.Body)
	var obj map[string]any
	_ = json.Unmarshal(b, &obj)
	return rec.Code, obj
}

// post books a 10.00 manual entry dated date.
func (e *profileEnv) post(date string) {
	e.t.Helper()
	e.posted++
	glSvc := gl_service.NewService(gl_store.New())
	one, _ := platform.NewMoneyFromString("10")
	if err := e.db.InTx(e.ctx, e.cid, func(tx platform.Tx) error {
		_, err := glSvc.Post(e.ctx, tx, glapi.PostRequest{
			IdempotencyKey: "p:" + date + string(rune('a'+e.posted)), Source: glapi.SourceRef{Module: "gl", ID: "manual"},
			EntryDate: platform.Date(date), EntryType: glapi.EntryNormal,
			Lines: []glapi.Line{
				{AccountCode: "6000", Debit: one, BaseDebit: one, Currency: "CAD", Rate: platform.NewMoneyFromInt(1)},
				{AccountCode: "1000", Credit: one, BaseCredit: one, Currency: "CAD", Rate: platform.NewMoneyFromInt(1)},
			}})
		return err
	}); err != nil {
		e.t.Fatalf("post %s: %v", date, err)
	}
}

func (e *profileEnv) exec(q string, args ...any) {
	e.t.Helper()
	if err := e.db.InTx(e.ctx, e.cid, func(tx platform.Tx) error {
		_, err := tx.ExecContext(e.ctx, q, args...)
		return err
	}); err != nil {
		e.t.Fatalf("exec: %v", err)
	}
}

// periodShape summarises the company's periods: how many, how many fiscal
// years, how many overlapping pairs, and how many are misshapen: a period 1
// not starting on the fiscal start month/day of its labelled year, or a later
// period not contiguous with the one before it.
func (e *profileEnv) periodShape(month, day int) (n, years, overlaps, misshapen int) {
	e.t.Helper()
	if err := e.db.InTx(e.ctx, e.cid, func(tx platform.Tx) error {
		return tx.QueryRowContext(e.ctx, `
			SELECT (SELECT count(*) FROM gl.periods),
			       (SELECT count(DISTINCT fiscal_year) FROM gl.periods),
			       (SELECT count(*) FROM gl.periods a JOIN gl.periods b
			          ON a.id < b.id AND a.start_date <= b.end_date AND b.start_date <= a.end_date),
			       (SELECT count(*) FROM gl.periods p
			         WHERE (p.period_no = 1 AND (extract(month FROM p.start_date) <> $1
			                                  OR extract(day FROM p.start_date) <> $2
			                                  OR extract(year FROM p.start_date) <> p.fiscal_year))
			            OR (p.period_no > 1 AND NOT EXISTS (
			                 SELECT 1 FROM gl.periods q WHERE q.fiscal_year = p.fiscal_year
			                   AND q.period_no = p.period_no - 1 AND q.end_date = p.start_date - 1)))`,
			month, day).Scan(&n, &years, &overlaps, &misshapen)
	}); err != nil {
		e.t.Fatalf("period shape: %v", err)
	}
	return
}

func (e *profileEnv) accountCurrency(code string) string {
	e.t.Helper()
	var cur string
	if err := e.db.InTx(e.ctx, e.cid, func(tx platform.Tx) error {
		return tx.QueryRowContext(e.ctx, `SELECT currency FROM gl.accounts WHERE code = $1`, code).Scan(&cur)
	}); err != nil {
		e.t.Fatalf("account currency: %v", err)
	}
	return cur
}

// TestCompanyProfileCurrencyInUse (D13): an enabled currency that an account
// is kept in cannot be removed; once the account is gone it can.
func TestCompanyProfileCurrencyInUse(t *testing.T) {
	e := newProfileEnv(t)
	const p = "/profile"
	if code, obj := e.patch(e.owner, p, `{"name":"Profile Books","allowed_currencies":["USD"]}`); code != 200 {
		t.Fatalf("enable USD: %d %v", code, obj)
	}
	e.exec(`INSERT INTO gl.accounts (company_id, code, name, type, currency, is_postable)
		VALUES ($1, '1050', 'US cash', 'asset', 'USD', TRUE)`, string(e.cid))
	code, obj := e.patch(e.owner, p, `{"name":"Profile Books","allowed_currencies":[]}`)
	if code != http.StatusConflict || obj["code"] != "company.currency_in_use" || !strings.Contains(field(obj, "message"), "1050") {
		t.Fatalf("remove a used currency: %d %v, want 409 company.currency_in_use naming 1050", code, obj)
	}
	e.exec(`UPDATE gl.accounts SET is_active = FALSE WHERE code = '1050'`)
	if code, obj := e.patch(e.owner, p, `{"name":"Profile Books","allowed_currencies":[]}`); code != 200 {
		t.Fatalf("remove an unused currency: %d %v", code, obj)
	}
}

func field(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := obj[k].(string); ok {
			return v
		}
	}
	return ""
}

// TestCompanyProfileBaseCurrency: the base currency can be changed until the
// first journal entry is posted, never after; omitted fields keep their value.
func TestCompanyProfileBaseCurrency(t *testing.T) {
	e := newProfileEnv(t)
	const p = "/profile"

	if code, obj := e.patch(e.acct, p, `{"name":"X","base_currency":"CAD"}`); code != http.StatusForbidden {
		t.Errorf("accountant edits profile: %d %v, want 403", code, obj)
	}
	// No entries yet: the base currency may still be corrected.
	if code, obj := e.patch(e.owner, p, `{"name":"Profile Books","base_currency":"USD","fiscal_year_start":"2000-01-01"}`); code != 200 || field(obj, "BaseCurrency", "base_currency") != "USD" {
		t.Fatalf("change base before posting: %d %v", code, obj)
	}
	// The accounts kept in the old base moved with it (D14).
	if cur := e.accountCurrency("1000"); cur != "USD" {
		t.Fatalf("1000 after the base change: %s, want USD", cur)
	}
	if code, obj := e.patch(e.owner, p, `{"name":"Profile Books","base_currency":"CAD","fiscal_year_start":"2000-01-01"}`); code != 200 {
		t.Fatalf("change back: %d %v", code, obj)
	}
	if cur := e.accountCurrency("1000"); cur != "CAD" {
		t.Fatalf("1000 after changing back: %s, want CAD", cur)
	}

	e.post("2026-03-01")

	if code, obj := e.patch(e.owner, p, `{"name":"Profile Books","base_currency":"USD","fiscal_year_start":"2000-01-01"}`); code != http.StatusConflict || obj["code"] != "company.base_currency_locked" {
		t.Errorf("change base after posting: %d %v, want 409 company.base_currency_locked", code, obj)
	}
	// Other fields still save; lower case is the same currency.
	if code, obj := e.patch(e.owner, p, `{"name":"Renamed Books","base_currency":"cad","address":"1 Main St"}`); code != 200 || field(obj, "Name", "name") != "Renamed Books" {
		t.Errorf("edit other fields: %d %v", code, obj)
	}
	// Omitted base currency and fiscal year start keep their values.
	code, obj := e.patch(e.owner, p, `{"name":"Renamed Books"}`)
	if code != 200 || field(obj, "BaseCurrency", "base_currency") != "CAD" || field(obj, "FiscalYearStart", "fiscal_year_start") == "" {
		t.Errorf("omitted fields: %d %v", code, obj)
	}
}

// TestFiscalYearStartReshapesPeriods: changing the fiscal year start while the
// books are empty rebuilds the periods in the new shape (no overlap, the same
// years open, posting works); once anything is posted the change is refused
// and nothing moves.
func TestFiscalYearStartReshapesPeriods(t *testing.T) {
	e := newProfileEnv(t)

	n0, years0, ov, bad := e.periodShape(1, 1)
	if n0 == 0 || ov != 0 || bad != 0 {
		t.Fatalf("initial periods: n=%d overlaps=%d misshapen=%d", n0, ov, bad)
	}
	// A past year opened ahead of time (e.g. for opening balances) stays open.
	e.exec(`INSERT INTO gl.periods (company_id, fiscal_year, period_no, start_date, end_date)
		SELECT current_setting('app.company_id')::uuid, 2020, g,
		       make_date(2020, g, 1), (make_date(2020, g, 1) + interval '1 month')::date - 1
		FROM generate_series(1, 12) g`)

	// Via the dedicated endpoint: 01-01 → 04-01.
	if code, obj := e.patch(e.owner, "/fiscal-year-start", `{"start":"2026-04-01"}`); code != 200 {
		t.Fatalf("change start: %d %v", code, obj)
	}
	n, years, ov, bad := e.periodShape(4, 1)
	if ov != 0 || bad != 0 || years < years0+1 || n != years*12 {
		t.Fatalf("after 04-01: n=%d years=%d overlaps=%d misshapen=%d (before: %d years)", n, years, ov, bad, years0)
	}
	// Via the profile, to a 15th: periods still contiguous, none overlap.
	if code, obj := e.patch(e.owner, "/profile", `{"name":"Profile Books","fiscal_year_start":"2026-07-15"}`); code != 200 {
		t.Fatalf("profile change start: %d %v", code, obj)
	}
	if n, years, ov, bad = e.periodShape(7, 15); ov != 0 || bad != 0 || n != years*12 {
		t.Fatalf("after 07-15: n=%d years=%d overlaps=%d misshapen=%d", n, years, ov, bad)
	}

	// Books start: a posting lands in the new shape.
	e.post("2026-08-01")

	before, _, _, _ := e.periodShape(7, 15)
	code, obj := e.patch(e.owner, "/fiscal-year-start", `{"start":"2026-01-01"}`)
	if code != http.StatusConflict || obj["code"] != "company.fiscal_year_start_locked" {
		t.Errorf("change start after posting: %d %v, want 409 company.fiscal_year_start_locked", code, obj)
	}
	code, obj = e.patch(e.owner, "/profile", `{"name":"Profile Books","fiscal_year_start":"2026-01-01"}`)
	if code != http.StatusConflict || obj["code"] != "company.fiscal_year_start_locked" {
		t.Errorf("profile change start after posting: %d %v, want 409", code, obj)
	}
	// Refused changes roll back: periods untouched, start unchanged.
	if n, _, ov, bad := e.periodShape(7, 15); n != before || ov != 0 || bad != 0 {
		t.Errorf("after refused change: n=%d (want %d) overlaps=%d misshapen=%d", n, before, ov, bad)
	}
	// Same month/day (only the seed year differs) is not a change.
	if code, obj := e.patch(e.owner, "/fiscal-year-start", `{"start":"2030-07-15"}`); code != 200 || !strings.HasSuffix(field(obj, "FiscalYearStart", "fiscal_year_start"), "-07-15") {
		t.Errorf("same month/day: %d %v", code, obj)
	}
	// Profile saves that don't touch the start still work.
	if code, obj := e.patch(e.owner, "/profile", `{"name":"Still Fine"}`); code != 200 {
		t.Errorf("profile without start: %d %v", code, obj)
	}
}

// TestFiscalYearStartRepair: books kept in one shape whose start was later
// changed (possible before this check existed) can be set back to the start
// that matches their periods, even with entries posted.
func TestFiscalYearStartRepair(t *testing.T) {
	e := newProfileEnv(t)
	e.post("2026-02-01")
	// Simulate the old bug: the start moved without touching the periods.
	e.exec(`UPDATE tenancy.companies SET fiscal_year_start = '2026-04-01' WHERE id = current_setting('app.company_id')::uuid`)

	if code, obj := e.patch(e.owner, "/fiscal-year-start", `{"start":"2026-10-01"}`); code != http.StatusConflict {
		t.Errorf("move to a third shape: %d %v, want 409", code, obj)
	}
	if code, obj := e.patch(e.owner, "/fiscal-year-start", `{"start":"2026-01-01"}`); code != 200 {
		t.Fatalf("set back to the periods' shape: %d %v", code, obj)
	}
	if n, years, ov, bad := e.periodShape(1, 1); ov != 0 || bad != 0 || n != years*12 {
		t.Errorf("after repair: n=%d years=%d overlaps=%d misshapen=%d", n, years, ov, bad)
	}
}

// TestFiscalYearStartLockedPeriod: a locked (or closed) period blocks the
// change even when nothing is posted.
func TestFiscalYearStartLockedPeriod(t *testing.T) {
	e := newProfileEnv(t)
	e.exec(`UPDATE gl.periods SET status = 'locked'
		WHERE id = (SELECT id FROM gl.periods ORDER BY start_date LIMIT 1)`)
	code, obj := e.patch(e.owner, "/fiscal-year-start", `{"start":"2026-04-01"}`)
	if code != http.StatusConflict || obj["code"] != "company.fiscal_year_start_locked" {
		t.Errorf("change start with a locked period: %d %v, want 409", code, obj)
	}
	if code, obj := e.patch(e.acct, "/fiscal-year-start", `{"start":"2026-04-01"}`); code != http.StatusForbidden {
		t.Errorf("accountant changes start: %d %v, want 403", code, obj)
	}
}
