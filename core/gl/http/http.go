// Package gl_http exposes the general-ledger routes: chart of accounts,
// periods, journal entry posting and reversal. Mounted under
// /api/c/{companyID}/gl.
package gl_http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	gl_service "citus/core/gl/service"
	"citus/core/platform"
)

// ManualPoster is the poster plus the manual-entry path (gl_service.Service).
type ManualPoster interface {
	glapi.Poster
	// PostManual checks the entry type and computes the base amounts of a
	// user-entered journal entry, then posts it.
	PostManual(ctx context.Context, tx platform.Tx, req glapi.PostRequest) (glapi.PostedEntry, error)
	// ReverseManual reverses an entry entered by hand.
	ReverseManual(ctx context.Context, tx platform.Tx, req glapi.ReverseRequest) (glapi.PostedEntry, error)
	// CorrectManual reverses an entry entered by hand and posts its replacement.
	CorrectManual(ctx context.Context, tx platform.Tx, entryID string, reverseDate platform.Date,
		reason string, req glapi.PostRequest) (glapi.PostedEntry, error)
}

// Server holds the gl poster, the journal reader and the transaction entry
// point.
type Server struct {
	poster  ManualPoster
	journal glapi.Journal
	db      *platform.DB
}

// NewServer constructs the gl HTTP server.
func NewServer(poster ManualPoster, journal glapi.Journal, db *platform.DB) *Server {
	return &Server{poster: poster, journal: journal, db: db}
}

// Register mounts the gl routes under /api/c/{companyID}/gl.
func (s *Server) Register(r chi.Router) {
	r.Route("/api/c/{companyID}/gl", func(r chi.Router) {
		r.Get("/journal-entries", s.listEntries)
		r.Get("/journal-entries/next", s.nextEntry)
		r.Get("/journal-entries/{id}", s.entryDetail)
		r.Post("/journal-entries", s.createAndPost)
		r.Post("/journal-entries/{id}/reverse", s.reverse)
		r.Post("/journal-entries/{id}/correct", s.correct)
	})
}

// listEntries lists posted entries, newest first:
//
//	GET /journal-entries?fiscal_year=&from=&to=&account=&q=&type=&source=&limit=&offset=
func (s *Server) listEntries(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	q := req.URL.Query()
	num := func(k string) int { n, _ := strconv.Atoi(q.Get(k)); return n }
	f := glapi.JournalFilter{FiscalYear: num("fiscal_year"), From: q.Get("from"), To: q.Get("to"),
		Account: q.Get("account"), Query: q.Get("q"),
		Type: glapi.EntryType(q.Get("type")), Source: q.Get("source"), Limit: num("limit"), Offset: num("offset")}
	for _, d := range []string{f.From, f.To} {
		if d != "" && !isDate(d) {
			writeErr(w, http.StatusBadRequest, "gl.bad_date", "from / to must be YYYY-MM-DD")
			return
		}
	}
	var page glapi.JournalPage
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		page, err = s.journal.ListEntries(req.Context(), tx, f)
		return err
	})
	if err != nil {
		writeGLErr(w, err, "gl.journal_list_failed")
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// nextEntry previews the number of the next entry: GET /journal-entries/next?date=.
func (s *Server) nextEntry(w http.ResponseWriter, req *http.Request) {
	date := req.URL.Query().Get("date")
	if !isDate(date) {
		writeErr(w, http.StatusBadRequest, "gl.bad_date", "date must be YYYY-MM-DD")
		return
	}
	var n glapi.NextEntry
	err := s.db.InTx(req.Context(), platform.CompanyID(chi.URLParam(req, "companyID")), func(tx platform.Tx) error {
		var err error
		n, err = s.journal.NextEntryPreview(req.Context(), tx, platform.Date(date))
		return err
	})
	if err != nil {
		writeGLErr(w, err, "gl.journal_next_failed")
		return
	}
	writeJSON(w, http.StatusOK, n)
}

// entryDetail returns one posted entry with its lines.
func (s *Server) entryDetail(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var d glapi.JournalEntryDetail
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		d, err = s.journal.EntryDetail(req.Context(), tx, chi.URLParam(req, "id"))
		return err
	})
	if err != nil {
		writeGLErr(w, err, "gl.journal_detail_failed")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// lineReq is the wire form of one journal line. Amounts are strings (ADR D2).
type lineReq struct {
	AccountCode string `json:"account_code"`
	Debit       string `json:"debit"`
	Credit      string `json:"credit"`
	BaseDebit   string `json:"base_debit"`
	BaseCredit  string `json:"base_credit"`
	Currency    string `json:"currency"`
	Rate        string `json:"rate"`
	ContactID   string `json:"contact_id"`
	TaxCodeID   string `json:"tax_code_id"`
	Memo        string `json:"memo"`
}

type createReq struct {
	EntryDate      string    `json:"entry_date"`
	EntryType      string    `json:"entry_type"`
	Memo           string    `json:"memo"`
	IdempotencyKey string    `json:"idempotency_key"`
	Lines          []lineReq `json:"lines"`
}

// request turns the wire form into a manual posting.
func (body createReq) request() glapi.PostRequest {
	lines := make([]glapi.Line, 0, len(body.Lines))
	for _, l := range body.Lines {
		lines = append(lines, glapi.Line{
			AccountCode: l.AccountCode,
			Debit:       money(l.Debit),
			Credit:      money(l.Credit),
			// base_debit / base_credit are ignored: PostManual computes them.
			Currency:  l.Currency,
			Rate:      money(l.Rate),
			ContactID: l.ContactID,
			TaxCodeID: l.TaxCodeID,
			Memo:      l.Memo,
		})
	}
	return glapi.PostRequest{
		IdempotencyKey: body.IdempotencyKey,
		Source:         glapi.SourceRef{Module: "gl", ID: "manual"},
		EntryDate:      platform.Date(body.EntryDate),
		EntryType:      glapi.EntryType(body.EntryType),
		Memo:           body.Memo,
		Lines:          lines,
	}
}

func (s *Server) createAndPost(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))

	var body createReq
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	post := body.request()

	// The acting user was put in the context by the company guard
	// (httpx.CompanyGuard) from the session; it is never taken from the client.
	ctx := req.Context()
	var posted glapi.PostedEntry
	err := s.db.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		posted, err = s.poster.PostManual(ctx, tx, post)
		return err
	})
	if err != nil {
		writeGLErr(w, err, "gl.post_failed")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"entry_id":    posted.EntryID,
		"entry_no":    posted.EntryNo,
		"fiscal_year": posted.FiscalYear,
	})
}

func (s *Server) reverse(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	entryID := chi.URLParam(req, "id")

	var body struct {
		ReverseDate    string `json:"reverse_date"`
		Reason         string `json:"reason"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	// The acting user was put in the context by the company guard
	// (httpx.CompanyGuard) from the session; it is never taken from the client.
	ctx := req.Context()
	var posted glapi.PostedEntry
	err := s.db.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		posted, err = s.poster.ReverseManual(ctx, tx, glapi.ReverseRequest{
			IdempotencyKey: body.IdempotencyKey,
			EntryID:        entryID,
			ReverseDate:    platform.Date(body.ReverseDate),
			Reason:         body.Reason,
		})
		return err
	})
	if err != nil {
		writeGLErr(w, err, "gl.reverse_failed")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"entry_id":    posted.EntryID,
		"entry_no":    posted.EntryNo,
		"fiscal_year": posted.FiscalYear,
	})
}

// correct reverses an entry typed in by hand and posts its replacement in one
// transaction: POST /journal-entries/{id}/correct, the body of a new entry
// plus reverse_date and reason.
func (s *Server) correct(w http.ResponseWriter, req *http.Request) {
	var body struct {
		createReq
		ReverseDate string `json:"reverse_date"`
		Reason      string `json:"reason"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	ctx := req.Context()
	var posted glapi.PostedEntry
	err := s.db.InTx(ctx, platform.CompanyID(chi.URLParam(req, "companyID")), func(tx platform.Tx) error {
		var err error
		posted, err = s.poster.CorrectManual(ctx, tx, chi.URLParam(req, "id"),
			platform.Date(body.ReverseDate), body.Reason, body.request())
		return err
	})
	if err != nil {
		writeGLErr(w, err, "gl.correct_failed")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"entry_id":    posted.EntryID,
		"entry_no":    posted.EntryNo,
		"fiscal_year": posted.FiscalYear,
	})
}

func money(s string) platform.Money {
	if s == "" {
		return platform.ZeroMoney()
	}
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		return platform.ZeroMoney()
	}
	return m
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"code": code, "message": msg})
}

// writeGLErr writes a ledger error: a refusal (gl_domain.InputError) as 422
// with its own code, a missing entry or account as 404, anything else as 422
// under the fallback code with the raw message.
func writeGLErr(w http.ResponseWriter, err error, fallback string) {
	var in *gl_domain.InputError
	switch {
	case errors.As(err, &in) && strings.HasSuffix(in.Code, "version_conflict"):
		writeErr(w, http.StatusConflict, in.Code, in.Msg)
	case errors.As(err, &in):
		writeErr(w, http.StatusUnprocessableEntity, in.Code, in.Msg)
	case errors.Is(err, glapi.ErrEntryNotFound):
		writeErr(w, http.StatusNotFound, "gl.entry_not_found", err.Error())
	case errors.Is(err, gl_service.ErrNotFound):
		writeErr(w, http.StatusNotFound, "gl.not_found", err.Error())
	default:
		writeErr(w, http.StatusUnprocessableEntity, fallback, err.Error())
	}
}

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func isDate(s string) bool { return dateRe.MatchString(s) }
