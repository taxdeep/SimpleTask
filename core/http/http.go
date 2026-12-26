// Package http implements the platform HTTP routes: auth (login/logout/me)
// and company listing. These are company-independent, mounted at /api/auth and
// /api/me (ADR "API 约定").
package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"citus/core/identity"
	"citus/core/platform"
	"citus/core/provision"
	"citus/core/setup"
	"citus/core/tenancy"
)

// Server holds the services the HTTP layer needs.
type Server struct {
	identity IdentityService
	tenancy  *tenancy.Service
	db       *platform.DB
	setup    *setup.Service
}

// IdentityService is the subset of identity.Service the routes use.
type IdentityService interface {
	Login(ctx context.Context, tx platform.Tx, email, password string) (identity.Session, error)
	Authenticate(ctx context.Context, tx platform.Tx, token string) (platform.UserID, error)
	Logout(ctx context.Context, tx platform.Tx, token string) error

	// Administration (see admin.go).
	IsSysadmin(ctx context.Context, tx platform.Tx, userID platform.UserID) (bool, error)
	CreateUser(ctx context.Context, tx platform.Tx, email, password string, isSysadmin bool) (platform.UserID, error)
	ListUsers(ctx context.Context, tx platform.Tx) ([]identity.User, error)
	SetActive(ctx context.Context, tx platform.Tx, userID platform.UserID, active bool) error
	UserByEmail(ctx context.Context, tx platform.Tx, email string) (identity.UserRecord, error)
	UserByID(ctx context.Context, tx platform.Tx, userID platform.UserID) (identity.User, error)
}

// NewServer constructs the HTTP server.
func NewServer(id IdentityService, tn *tenancy.Service, db *platform.DB, setupSvc *setup.Service) *Server {
	return &Server{identity: id, tenancy: tn, db: db, setup: setupSvc}
}

// Register mounts auth/me/setup and the administration routes.
func (s *Server) Register(r chi.Router) {
	r.Post("/api/auth/login", s.login)
	r.Post("/api/auth/logout", s.logout)
	r.Get("/api/me", s.me)
	r.Get("/api/me/companies", s.myCompanies)
	// First-run bootstrap: open only while no user exists.
	r.Get("/api/setup", s.setupStatus)
	r.Post("/api/setup", s.setupCreate)
	// User / company / membership administration (see admin.go).
	s.registerAdmin(r)
	// These three change the company for everybody. CompanyGuard has checked the
	// session and the role by the time they run, for system administrators too.
	//
	// The language a browser starts in when its user has chosen none.
	r.Patch("/api/c/{companyID}/language", s.setCompanyLanguage)
	// Per-company fiscal year start (configurable, not hard-coded).
	r.Patch("/api/c/{companyID}/fiscal-year-start", s.setCompanyFiscalYearStart)
	// Per-company profile (name / address / tax id / currencies / year start).
	r.Patch("/api/c/{companyID}/profile", s.setCompanyProfile)
}

// errProfileChanged: somebody else saved the profile since the page was opened.
var errProfileChanged = errors.New("company profile changed")

// errBaseCurrencyLocked: the books already hold amounts in the base currency.
var errBaseCurrencyLocked = errors.New("base currency locked")

// errFiscalStartLocked: the periods are in use, so the year can't be reshaped.
var errFiscalStartLocked = errors.New("fiscal year start locked")

// reshapePeriods brings the periods in line after fiscal_year_start changed
// from before to after (both YYYY-MM-DD; only month and day shape a year).
// Run it in the same transaction, after the company row was updated.
func reshapePeriods(ctx context.Context, tx platform.Tx, companyID platform.CompanyID, before, after string) error {
	if len(before) == 10 && len(after) == 10 && before[5:] == after[5:] {
		return nil
	}
	err := provision.ReshapePeriods(ctx, tx, string(companyID), time.Now())
	if errors.Is(err, provision.ErrPeriodsInUse) {
		return errFiscalStartLocked
	}
	return err
}

// writeFiscalStartLocked is the 409 for a fiscal year start change refused
// because entries exist or a period was locked/closed.
func writeFiscalStartLocked(w http.ResponseWriter) {
	writeErr(w, http.StatusConflict, "company.fiscal_year_start_locked",
		"the fiscal year start cannot be changed once entries exist or a period has been locked or closed")
}

// setCompanyProfile updates the company-wide profile in one transaction. It is
// an admin-level configuration action (see guard.go). Every field is validated
// and normalised in the tenancy service before it reaches the database.
func (s *Server) setCompanyProfile(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body struct {
		Name              string   `json:"name"`
		Address           string   `json:"address"`
		TaxID             string   `json:"tax_id"`
		BaseCurrency      string   `json:"base_currency"`
		FiscalYearStart   string   `json:"fiscal_year_start"`
		AllowedCurrencies []string `json:"allowed_currencies"`
		// Omitted keeps the date, "" clears it.
		IncorporationDate *string `json:"incorporation_date"`
		// Omitted keeps the language.
		Language string `json:"language"`
		// The version the edit started from; omitted does not check.
		Version int64 `json:"version"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	in := tenancy.UpdateProfileInput{
		Name:              body.Name,
		Address:           body.Address,
		TaxID:             body.TaxID,
		BaseCurrency:      body.BaseCurrency,
		FiscalYearStart:   body.FiscalYearStart,
		AllowedCurrencies: body.AllowedCurrencies,
		Language:          body.Language,
	}
	var c tenancy.Company
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		// Lock the company row and read what the books already depend on.
		var curBase, curStart, curAllowed, curIncorporated string
		var booksStarted bool
		var version int64
		if err := tx.QueryRowContext(req.Context(), `
			SELECT c.base_currency, to_char(c.fiscal_year_start, 'YYYY-MM-DD'), c.allowed_currencies,
			       COALESCE(to_char(c.incorporation_date, 'YYYY-MM-DD'), ''),
			       EXISTS (SELECT 1 FROM gl.journal_entries e WHERE e.company_id = c.id), c.version
			FROM tenancy.companies c WHERE c.id = $1
			FOR UPDATE OF c`, string(companyID)).Scan(&curBase, &curStart, &curAllowed, &curIncorporated, &booksStarted, &version); err != nil {
			return err
		}
		if body.Version != 0 && body.Version != version {
			return errProfileChanged
		}
		// An omitted field keeps its value (the service would otherwise
		// default a blank base currency to CAD, and a blank date fails).
		if strings.TrimSpace(in.BaseCurrency) == "" {
			in.BaseCurrency = curBase
		}
		if strings.TrimSpace(in.FiscalYearStart) == "" {
			in.FiscalYearStart = curStart
		}
		in.IncorporationDate = curIncorporated
		if body.IncorporationDate != nil {
			in.IncorporationDate = *body.IncorporationDate
		}
		// Every posted amount's base_debit/base_credit is in the base
		// currency: once anything is posted, changing it would silently
		// relabel all of those amounts.
		if booksStarted && !strings.EqualFold(strings.TrimSpace(in.BaseCurrency), curBase) {
			return errBaseCurrencyLocked
		}
		var err error
		if c, err = s.tenancy.UpdateProfile(req.Context(), tx, companyID, in); err != nil {
			return err
		}
		// A new base before the first posting: what was kept in the old
		// base moves to the new one. Then no currency taken away may still
		// be in use.
		if err := relabelBaseCurrency(req.Context(), tx, companyID, curBase, c.BaseCurrency); err != nil {
			return err
		}
		if err := checkRemovedCurrencies(req.Context(), tx, companyID,
			strings.Split(curAllowed, ","), c.AllowedCurrencies, c.BaseCurrency); err != nil {
			return err
		}
		return reshapePeriods(req.Context(), tx, companyID, curStart, c.FiscalYearStart)
	})
	var inUse *currencyInUseError
	switch {
	case errors.As(err, &inUse):
		writeErr(w, http.StatusConflict, "company.currency_in_use", inUse.Error())
		return
	case errors.Is(err, errFiscalStartLocked):
		writeFiscalStartLocked(w)
		return
	case errors.Is(err, errProfileChanged):
		writeErr(w, http.StatusConflict, "company.version_conflict", "the company profile was changed by someone else; reload it")
		return
	case err == tenancy.ErrInvalidLanguage:
		writeErr(w, http.StatusBadRequest, "company.invalid_language", "language must be zh or en")
		return
	case errors.Is(err, errBaseCurrencyLocked):
		writeErr(w, http.StatusConflict, "company.base_currency_locked",
			"the base currency cannot be changed once journal entries have been posted")
		return
	case err == tenancy.ErrInvalidProfile:
		writeErr(w, http.StatusBadRequest, "company.invalid_profile", "company name is required")
		return
	case err == tenancy.ErrInvalidCurrency:
		writeErr(w, http.StatusBadRequest, "company.invalid_currency", "currency codes must be three letters")
		return
	case err == tenancy.ErrInvalidIncorporationDate:
		writeErr(w, http.StatusBadRequest, "company.invalid_incorporation_date", "the incorporation date must be YYYY-MM-DD")
		return
	case err == tenancy.ErrInvalidFiscalYearStart:
		writeErr(w, http.StatusBadRequest, "company.invalid_fiscal_year_start", "fiscal year start must be YYYY-MM-DD")
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// setCompanyFiscalYearStart configures the company's accounting year start
// ("YYYY-MM-DD"); the UI derives the current fiscal
// year from this value. A calendar year is 01-01; non-calendar years use their
// own start (e.g. 04-01).
func (s *Server) setCompanyFiscalYearStart(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body struct {
		Start string `json:"start"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var c tenancy.Company
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var curStart string
		if err := tx.QueryRowContext(req.Context(), `
			SELECT to_char(fiscal_year_start, 'YYYY-MM-DD') FROM tenancy.companies
			WHERE id = $1 FOR UPDATE`, string(companyID)).Scan(&curStart); err != nil {
			return err
		}
		var err error
		if c, err = s.tenancy.SetFiscalYearStart(req.Context(), tx, companyID, body.Start); err != nil {
			return err
		}
		return reshapePeriods(req.Context(), tx, companyID, curStart, c.FiscalYearStart)
	})
	switch {
	case errors.Is(err, errFiscalStartLocked):
		writeFiscalStartLocked(w)
		return
	case err == tenancy.ErrInvalidFiscalYearStart:
		writeErr(w, http.StatusBadRequest, "company.invalid_fiscal_year_start", "fiscal year start must be YYYY-MM-DD")
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// setCompanyLanguage changes the language a browser starts in for this company
// when its user has not chosen one. Everybody's own choice stays in their browser.
func (s *Server) setCompanyLanguage(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body struct {
		Language string `json:"language"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var c tenancy.Company
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		c, err = s.tenancy.SetLanguage(req.Context(), tx, companyID, body.Language)
		return err
	})
	switch {
	case err == tenancy.ErrInvalidLanguage:
		writeErr(w, http.StatusBadRequest, "company.invalid_language", "language must be zh or en")
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) login(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	// Login happens outside a company, so use an empty company id. The session
	// and audit are global; company selection happens afterwards.
	var sess identity.Session
	err := s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
		var err error
		sess, err = s.identity.Login(req.Context(), tx, body.Email, body.Password)
		return err
	})
	switch {
	case errors.Is(err, identity.ErrBadCredentials):
		writeErr(w, http.StatusUnauthorized, "auth.failed", "invalid credentials")
		return
	case err != nil:
		writeAuthErr(w, err)
		return
	}
	// Set the opaque token in an HttpOnly cookie. Secure is only set when the
	// request arrived over HTTPS; on plain HTTP a Secure cookie would be
	// silently dropped by the browser, breaking login for LAN access.
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    sess.Token,
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecure(req),
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"expires": sess.Expires})
}

// isSecure reports whether the request came over TLS (or a trusted proxy set
// X-Forwarded-Proto=https). This keeps the cookie usable over plain HTTP for
// LAN deployments while still being Secure on HTTPS.
func isSecure(req *http.Request) bool {
	if req.TLS != nil {
		return true
	}
	if req.Header.Get("X-Forwarded-Proto") == "https" {
		return true
	}
	return false
}

func (s *Server) logout(w http.ResponseWriter, req *http.Request) {
	token := sessionToken(req)
	_ = s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
		return s.identity.Logout(req.Context(), tx, token)
	})
	http.SetCookie(w, &http.Cookie{Name: "session", Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, req *http.Request) {
	uid, err := s.currentUser(req)
	if err != nil {
		writeAuthErr(w, err)
		return
	}
	// is_sysadmin drives the administration nav in the UI; the e-mail tells
	// people sharing a computer whose name their entries get.
	var u identity.User
	if err := s.db.InTx(req.Context(), "", func(tx platform.Tx) (err error) {
		u, err = s.identity.UserByID(req.Context(), tx, uid)
		return err
	}); err != nil {
		writeAuthErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":     string(uid),
		"email":       u.Email,
		"is_sysadmin": u.IsSysadmin,
	})
}

func (s *Server) myCompanies(w http.ResponseWriter, req *http.Request) {
	uid, err := s.currentUser(req)
	if err != nil {
		writeAuthErr(w, err)
		return
	}
	ctx := platform.ContextWithUserID(req.Context(), uid)
	var companies []tenancy.Company
	err = s.db.InTx(ctx, "", func(tx platform.Tx) error {
		// A sysadmin administers every company, member or not — but the home
		// page has a "My books" tab, so scope=mine narrows the list back to the
		// companies the caller is actually a member of (same as a regular user).
		is, err := s.identity.IsSysadmin(ctx, tx, uid)
		if err != nil {
			return err
		}
		if is && req.URL.Query().Get("scope") != "mine" {
			companies, err = s.tenancy.AllCompanies(ctx, tx)
			return err
		}
		companies, err = s.tenancy.CompaniesForUser(ctx, tx, uid)
		return err
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"companies": companies})
}

func (s *Server) currentUser(req *http.Request) (platform.UserID, error) {
	token := sessionToken(req)
	if token == "" {
		return "", identity.ErrNotFound
	}
	var uid platform.UserID
	err := s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
		var err error
		uid, err = s.identity.Authenticate(req.Context(), tx, token)
		return err
	})
	return uid, err
}

// setupStatus reports whether the instance needs first-run setup.
func (s *Server) setupStatus(w http.ResponseWriter, req *http.Request) {
	needs, err := s.setup.NeedsSetup(req.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"needs_setup": needs})
}

// setupCreate is the only way to create the first account. It is closed
// permanently once a user exists.
func (s *Server) setupCreate(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		CompanyName string `json:"company_name"`
		BaseCurrency string `json:"base_currency"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	admin, err := s.setup.CreateFirstAdmin(req.Context(), body.Email, body.Password, body.CompanyName, body.BaseCurrency)
	if err != nil {
		switch err {
		case setup.ErrAlreadyBootstrapped:
			writeErr(w, http.StatusConflict, "setup.already", "a user already exists")
		case setup.ErrWeakPassword:
			writeErr(w, http.StatusBadRequest, "setup.weak_password", err.Error())
		case setup.ErrBadEmail:
			writeErr(w, http.StatusBadRequest, "setup.bad_email", err.Error())
		default:
			writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		}
		return
	}
	// Automatically sign the new admin in.
	var sess identity.Session
	_ = s.db.InTx(req.Context(), "", func(tx platform.Tx) error {
		var err error
		sess, err = s.identity.Login(req.Context(), tx, body.Email, body.Password)
		return err
	})
	if sess.Token != "" {
		http.SetCookie(w, &http.Cookie{
			Name:     "session",
			Value:    sess.Token,
			Path:     "/",
			HttpOnly: true,
			Secure:   isSecure(req),
			SameSite: http.SameSiteLaxMode,
		})
	}
	writeJSON(w, http.StatusCreated, admin)
}

func sessionToken(req *http.Request) string {
	if c, err := req.Cookie("session"); err == nil {
		return c.Value
	}
	return req.Header.Get("Authorization")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"code": code, "message": msg})
}