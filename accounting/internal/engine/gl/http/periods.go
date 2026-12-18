// Period management HTTP routes: list periods, advance status, year-end close.
// Mounted under /api/c/{companyID}/gl/periods.
package gl_http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	glapi "simpletask/accounting/internal/engine/gl/api"
	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/engine/provision"
)

// PeriodServer exposes the read/write period surface and year-end close.
type PeriodServer struct {
	periods glapi.PeriodManager
	closer  glapi.YearEndCloser
	monthly glapi.MonthlyCloser
	db      *platform.DB
}

// NewPeriodServer constructs the period server.
func NewPeriodServer(periods glapi.PeriodManager, closer glapi.YearEndCloser, monthly glapi.MonthlyCloser, db *platform.DB) *PeriodServer {
	return &PeriodServer{periods: periods, closer: closer, monthly: monthly, db: db}
}

// Register mounts the period routes under /api/c/{companyID}/gl/periods.
func (s *PeriodServer) Register(r chi.Router) {
	r.Route("/api/c/{companyID}/gl/periods", func(r chi.Router) {
		r.Get("/", s.list)
		r.Put("/{periodID}/status", s.setStatus)
		r.Post("/{periodID}/month-end-close", s.monthEndClose)
		r.Post("/year-end-close", s.yearEndClose)
		r.Post("/fiscal-years", s.openFiscalYear)
	})
}

// openFiscalYear creates the twelve open periods of a fiscal year, e.g. a past
// year for back-dated entries or opening balances. The current and next year
// are created automatically; this is for anything else. Idempotent.
//
//	POST /api/c/{companyID}/gl/periods/fiscal-years  {"fiscal_year": 2025}
//	→ 200 {"fiscal_year": 2025, "created": 12}
func (s *PeriodServer) openFiscalYear(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body struct {
		FiscalYear int `json:"fiscal_year"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var created int
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		created, err = provision.EnsureFiscalYear(req.Context(), tx, string(companyID), body.FiscalYear)
		return err
	})
	switch {
	case errors.Is(err, provision.ErrBadFiscalYear):
		writeErr(w, http.StatusBadRequest, "gl.bad_fiscal_year", "fiscal_year must be between 1900 and 9998")
	case errors.Is(err, provision.ErrPeriodOverlap):
		writeErr(w, http.StatusConflict, "gl.period_overlap", err.Error())
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "gl.open_year_failed", err.Error())
	default:
		writeJSON(w, http.StatusOK, map[string]any{"fiscal_year": body.FiscalYear, "created": created})
	}
}

func (s *PeriodServer) list(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var out []glapi.PeriodInfo
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		out, err = s.periods.ListPeriods(req.Context(), tx)
		return err
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gl.period_list_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *PeriodServer) setStatus(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	periodID := chi.URLParam(req, "periodID")
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		return s.periods.SetPeriodStatus(req.Context(), tx, periodID, glapi.PeriodStatus(body.Status))
	})
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "gl.period_status_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// monthEndClose runs the month-end close for one period: zero its income and
// expense into retained earnings, post a closing entry, and lock the period.
func (s *PeriodServer) monthEndClose(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	periodID := chi.URLParam(req, "periodID")
	var posted glapi.PostedEntry
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		posted, err = s.monthly.MonthlyClose(req.Context(), tx, periodID)
		return err
	})
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "gl.month_end_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"period_id": periodID,
		"entry_id":  posted.EntryID,
		"entry_no":  posted.EntryNo,
	})
}

func (s *PeriodServer) yearEndClose(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	year, err := strconv.Atoi(req.URL.Query().Get("fiscal_year"))
	if err != nil || year <= 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "fiscal_year is required")
		return
	}
	var posted glapi.PostedEntry
	err = s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		posted, err = s.closer.YearEndClose(req.Context(), tx, year)
		return err
	})
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "gl.year_end_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"entry_id": posted.EntryID,
		"entry_no": posted.EntryNo,
	})
}
