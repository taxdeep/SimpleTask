// Package gl_http exposes the general-ledger routes: chart of accounts,
// periods, journal entry posting and reversal. Mounted under
// /api/c/{companyID}/gl.
package gl_http

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	glapi "simpletask/accounting/internal/engine/gl/api"
	"simpletask/accounting/internal/engine/platform"
)

// Server holds the gl poster and the transaction entry point.
type Server struct {
	poster glapi.Poster
	db     *platform.DB
}

// NewServer constructs the gl HTTP server.
func NewServer(poster glapi.Poster, db *platform.DB) *Server {
	return &Server{poster: poster, db: db}
}

// Register mounts the gl routes under /api/c/{companyID}/gl.
func (s *Server) Register(r chi.Router) {
	r.Route("/api/c/{companyID}/gl", func(r chi.Router) {
		r.Post("/journal-entries", s.createAndPost)
		r.Post("/journal-entries/{id}/reverse", s.reverse)
	})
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
}

type createReq struct {
	EntryDate      string    `json:"entry_date"`
	EntryType      string    `json:"entry_type"`
	Memo           string    `json:"memo"`
	IdempotencyKey string    `json:"idempotency_key"`
	Lines          []lineReq `json:"lines"`
}

func (s *Server) createAndPost(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))

	var body createReq
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	lines := make([]glapi.Line, 0, len(body.Lines))
	for _, l := range body.Lines {
		lines = append(lines, glapi.Line{
			AccountCode: l.AccountCode,
			Debit:       money(l.Debit),
			Credit:      money(l.Credit),
			BaseDebit:   money(l.BaseDebit),
			BaseCredit:  money(l.BaseCredit),
			Currency:    l.Currency,
			Rate:        money(l.Rate),
			ContactID:   l.ContactID,
			TaxCodeID:   l.TaxCodeID,
		})
	}
	post := glapi.PostRequest{
		IdempotencyKey: body.IdempotencyKey,
		Source:         glapi.SourceRef{Module: "gl", ID: "manual"},
		EntryDate:      platform.Date(body.EntryDate),
		EntryType:      glapi.EntryType(body.EntryType),
		Memo:           body.Memo,
		Lines:          lines,
	}

	// The acting user was put in the context by the company guard
	// (httpx.CompanyGuard) from the session; it is never taken from the client.
	ctx := req.Context()
	var posted glapi.PostedEntry
	err := s.db.InTx(ctx, companyID, func(tx platform.Tx) error {
		var err error
		posted, err = s.poster.Post(ctx, tx, post)
		return err
	})
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "gl.post_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"entry_id": posted.EntryID,
		"entry_no": posted.EntryNo,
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
		posted, err = s.poster.Reverse(ctx, tx, glapi.ReverseRequest{
			IdempotencyKey: body.IdempotencyKey,
			EntryID:        entryID,
			ReverseDate:    platform.Date(body.ReverseDate),
			Reason:         body.Reason,
		})
		return err
	})
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "gl.reverse_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"entry_id": posted.EntryID,
		"entry_no": posted.EntryNo,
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

var _ = context.Background