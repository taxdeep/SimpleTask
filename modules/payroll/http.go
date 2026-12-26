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

		r.Get("/filing", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.GetFilingDetails(q.Context(), tx)
		}))
		r.Put("/filing", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in FilingDetails
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.SaveFilingDetails(q.Context(), tx, in)
		}))

		r.Get("/remittances/{year}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.ListRemittances(q.Context(), tx, year(q))
		}))
		r.Post("/remittances", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in Remittance
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.AddRemittance(q.Context(), tx, in)
		}))
		r.Delete("/remittances/{id}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.DeleteRemittance(q.Context(), tx, chi.URLParam(q, "id"))
		}))

		r.Get("/t4/{year}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.GetT4(q.Context(), tx, year(q))
		}))
		r.Put("/t4/{year}/adjustments/{employeeID}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in struct {
				Adjustments []T4Adjustment `json:"adjustments"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.SetT4Adjustments(q.Context(), tx, year(q), chi.URLParam(q, "employeeID"), in.Adjustments)
		}))
		r.Get("/t4/{year}/comparison", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.GetT4Comparison(q.Context(), tx, year(q))
		}))
		r.Put("/t4/{year}/comparison", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in T4Comparison
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.SaveT4Comparison(q.Context(), tx, year(q), in)
		}))
		// POST, not GET, for whatever hands out SINs: each writes an audit record.
		r.Post("/t4/{year}/print", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in struct {
				Employees []string `json:"employees"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.PrintT4(q.Context(), tx, year(q), in.Employees)
		}))
		r.Post("/t4/{year}/filings", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in struct {
				Kind string `json:"kind"`
				Note string `json:"note"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.PrepareT4(q.Context(), tx, year(q), in.Kind, in.Note)
		}))
		r.Put("/t4-filings/{id}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in struct {
				FiledOn      string `json:"filed_on"`
				Confirmation string `json:"confirmation"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.MarkT4Filed(q.Context(), tx, chi.URLParam(q, "id"), in.FiledOn, in.Confirmation)
		}))
		r.Delete("/t4-filings/{id}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.DiscardT4(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Post("/t4-filings/{id}/xml", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.T4XML(q.Context(), tx, chi.URLParam(q, "id"))
		}))

		r.Get("/roes", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.ListROEs(q.Context(), tx)
		}))
		r.Post("/roes", s.handle(http.StatusCreated, func(q *http.Request, tx platform.Tx) (any, error) {
			var in ROEInput
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.CreateROE(q.Context(), tx, in)
		}))
		r.Get("/roes/{id}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.GetROE(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Put("/roes/{id}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			var in ROE
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.UpdateROE(q.Context(), tx, chi.URLParam(q, "id"), in)
		}))
		r.Delete("/roes/{id}", s.handle(http.StatusNoContent, func(q *http.Request, tx platform.Tx) (any, error) {
			return nil, s.svc.DeleteROE(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Post("/roes/{id}/amend", s.handle(http.StatusCreated, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.AmendROE(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Post("/roes/{id}/file", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.ROEFile(q.Context(), tx, chi.URLParam(q, "id"))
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
			if err := s.seen(q, tx); err != nil {
				return nil, err
			}
			var in struct {
				EmployeeID string `json:"employee_id"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.AddEmployee(q.Context(), tx, chi.URLParam(q, "id"), in.EmployeeID)
		}))
		r.Put("/runs/{id}/earnings", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			if err := s.seen(q, tx); err != nil {
				return nil, err
			}
			var in struct {
				Lines []LineEarnings `json:"lines"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.SetEarnings(q.Context(), tx, chi.URLParam(q, "id"), in.Lines)
		}))
		r.Put("/runs/{id}/deductions", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			if err := s.seen(q, tx); err != nil {
				return nil, err
			}
			var in struct {
				Lines []LineDeductions `json:"lines"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.SetDeductions(q.Context(), tx, chi.URLParam(q, "id"), in.Lines)
		}))
		r.Put("/runs/{id}/days", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			if err := s.seen(q, tx); err != nil {
				return nil, err
			}
			var in struct {
				Lines []LineDays `json:"lines"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.SetDays(q.Context(), tx, chi.URLParam(q, "id"), in.Lines)
		}))
		r.Put("/runs/{id}/payments", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			if err := s.seen(q, tx); err != nil {
				return nil, err
			}
			var in struct {
				ChequeAccount *string   `json:"cheque_account"`
				Payments      []Payment `json:"payments"`
			}
			if err := decode(q, &in); err != nil {
				return nil, err
			}
			return s.svc.SetPayments(q.Context(), tx, chi.URLParam(q, "id"), in.ChequeAccount, in.Payments)
		}))
		r.Get("/runs/{id}/stubs", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.PayStubs(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Delete("/runs/{id}/lines/{lineID}", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			if err := s.seen(q, tx); err != nil {
				return nil, err
			}
			return s.svc.RemoveLine(q.Context(), tx, chi.URLParam(q, "id"), chi.URLParam(q, "lineID"))
		}))
		r.Post("/runs/{id}/calculate", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			if err := s.seen(q, tx); err != nil {
				return nil, err
			}
			return s.svc.Recalculate(q.Context(), tx, chi.URLParam(q, "id"))
		}))
		r.Post("/runs/{id}/finalize", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.FinalizeRun(q.Context(), tx, chi.URLParam(q, "id"), FinalizeOptions{
				Version: version(q), AllowOverlap: q.URL.Query().Get("allow_overlap") == "true"})
		}))
		r.Post("/runs/{id}/reopen", s.handle(http.StatusOK, func(q *http.Request, tx platform.Tx) (any, error) {
			return s.svc.ReopenRun(q.Context(), tx, chi.URLParam(q, "id"))
		}))
	})
}

// version is the ?version= of a pay run the page was showing; 0 when it did
// not say.
func version(q *http.Request) int64 {
	v, _ := strconv.ParseInt(q.URL.Query().Get("version"), 10, 64)
	return v
}

// seen refuses a change to a pay run that somebody else changed since the page
// loaded it.
func (s *Server) seen(q *http.Request, tx platform.Tx) error {
	return s.svc.CheckVersion(q.Context(), tx, chi.URLParam(q, "id"), version(q))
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
			case strings.HasSuffix(pe.Code, "version_conflict"), pe.Code == "payroll.run.period_exists", strings.HasSuffix(pe.Code, "duplicate_number"):
				status = http.StatusConflict
			}
			body := map[string]string{"code": pe.Code, "message": pe.Message}
			if pe.Ref != "" {
				body["ref"] = pe.Ref
			}
			writeJSON(w, status, body)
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
		if f, ok := out.(Download); ok {
			w.Header().Set("Content-Type", f.Type)
			w.Header().Set("Content-Disposition", `attachment; filename="`+f.Name+`"`)
			w.WriteHeader(okStatus)
			_, _ = w.Write(f.Body)
			return
		}
		writeJSON(w, okStatus, out)
	}
}

// year reads the {year} of the path; a bad one is 0, which no call accepts.
func year(q *http.Request) int {
	y, _ := strconv.Atoi(chi.URLParam(q, "year"))
	return y
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
