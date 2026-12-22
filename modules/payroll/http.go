package payroll

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"citus/core/platform"
)

// Server exposes the payroll routes under /api/c/{companyID}/payroll. Every
// payroll route — reads included — needs the admin role (core/http guard):
// pay amounts are confidential.
type Server struct {
	svc *Service
	db  *platform.DB
}

// NewServer constructs the payroll HTTP server.
func NewServer(svc *Service, db *platform.DB) *Server { return &Server{svc: svc, db: db} }

// Register mounts the payroll routes.
func (s *Server) Register(r chi.Router) {
	r.Route("/api/c/{companyID}/payroll", func(r chi.Router) {
		r.Get("/settings", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.GetSettings(q.Context(), tx)
		}))
		r.Put("/settings", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in Settings
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.UpdateSettings(q.Context(), tx, in)
		}))

		r.Get("/employees", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.ListEmployees(q.Context(), tx)
		}))
		r.Post("/employees", s.handle(http.StatusCreated, func(q *http.Request, tx platform.Tx) (any, error) {
			var in Employee
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.CreateEmployee(q.Context(), tx, in)
		}))
		r.Get("/employees/{id}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.GetEmployee(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Put("/employees/{id}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in Employee
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.UpdateEmployee(q.Context(), tx, chi.URLParam(q, "id"), in)
		}))
		// POST, not GET: showing a SIN writes an audit record.
		r.Post("/employees/{id}/sin/reveal", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			sin, err := s.svc.RevealSIN(q.Context(), tx, chi.URLParam(q, "id"))
			return map[string]string{"sin": sin}, err
		}))
		r.Put("/employees/{id}/ytd/{year}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in YTDOpening
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			year, err := strconv.Atoi(chi.URLParam(q, "year"))
			if err != nil {
				return nil, fail("ytd.bad_year", "invalid tax year")
			}
			in.TaxYear = year
			return s.svc.SetYTDOpening(q.Context(), tx, chi.URLParam(q, "id"), in)
		}))

		r.Get("/runs", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.ListRuns(q.Context(), tx)
		}))
		r.Post("/runs", s.handle(http.StatusCreated, func(q *http.Request, tx platform.Tx) (any, error) {
			var in RunInput
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.CreateRun(q.Context(), tx, in)
		}))
		r.Get("/runs/{id}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.GetRun(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Delete("/runs/{id}", s.handle(http.StatusNoContent, func(q *http.Request, tx platform.Tx) (any, error) {
			return nil, s.svc.DeleteRun(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Post("/runs/{id}/lines", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in struct {
				EmployeeID string `json:"employee_id"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.AddEmployee(q.Context(), tx, chi.URLParam(q, "id"), in.EmployeeID)
		}))
		r.Put("/runs/{id}/earnings", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in struct {
				Lines []LineEarnings `json:"lines"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.SetEarnings(q.Context(), tx, chi.URLParam(q, "id"), in.Lines)
		}))
		r.Put("/runs/{id}/deductions", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in struct {
				Lines []LineDeductions `json:"lines"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.SetDeductions(q.Context(), tx, chi.URLParam(q, "id"), in.Lines)
		}))
		r.Put("/runs/{id}/days", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in struct {
				Lines []LineDays `json:"lines"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.SetDays(q.Context(), tx, chi.URLParam(q, "id"), in.Lines)
		}))
		r.Put("/runs/{id}/payments", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in struct {
				Payments []Payment `json:"payments"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.SetPayments(q.Context(), tx, chi.URLParam(q, "id"), in.Payments)
		}))
		r.Get("/runs/{id}/stubs", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.PayStubs(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Delete("/runs/{id}/lines/{lineID}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.RemoveLine(q.Context(), tx, chi.URLParam(q, "id"), chi.URLParam(q, "lineID"))
		}))
		r.Post("/runs/{id}/calculate", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.Recalculate(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Post("/runs/{id}/finalize", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.FinalizeRun(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Post("/runs/{id}/reopen", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.ReopenRun(q.Context(), tx, chi.URLParam(q, "id"))
		}))
	})
}

// badRequest marks a body that is not valid JSON for the expected shape.
type badRequest struct{ err error }

func (b badRequest) Error() string { return b.err.Error() }

func decode(q *http.Request, v any) error {
	if err := json.NewDecoder(q.Body).Decode(v); err != nil {
		return badRequest{err}
	}
	return nil
}

// handle runs fn in a company transaction and writes its result or error.
// A failed call rolls the whole transaction back.
func (s *Server) handle(okStatus int, fn func(q *http.Request, tx platform.Tx) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		companyID := platform.CompanyID(chi.URLParam(q, "companyID"))
		var out any
		err := s.db.InTx(q.Context(), companyID, func(tx platform.Tx) error {
			var e error
			out, e = fn(q, tx)
			return e
		})
		var pe *Error
		var br badRequest
		switch {
		case err == nil:
		case errors.As(err, &br):
			writeJSON(w, http.StatusBadRequest, map[string]string{"code": "bad_request", "message": br.Error()})
			return
		case errors.As(err, &pe):
			status := http.StatusUnprocessableEntity
			switch {
			case strings.HasSuffix(pe.Code, "not_found"):
				status = http.StatusNotFound
			case strings.HasSuffix(pe.Code, "version_conflict"), strings.HasSuffix(pe.Code, "duplicate_number"):
				status = http.StatusConflict
			}
			writeJSON(w, status, map[string]string{"code": pe.Code, "message": pe.Message})
			return
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "payroll.failed", "message": err.Error()})
			return
		}
		// Pay amounts and SINs must not linger in a browser or proxy cache.
		w.Header().Set("Cache-Control", "no-store")
		if okStatus == http.StatusNoContent || out == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, okStatus, out)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
