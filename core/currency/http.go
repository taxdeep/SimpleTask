package currency

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"citus/core/platform"
)

// Server exposes the read-only rate lookup a form uses to prefill an
// exchange rate: GET /api/c/{companyID}/currency/rate?currency=USD&date=.
type Server struct {
	svc *Service
	db  *platform.DB
}

// NewServer constructs the currency HTTP server.
func NewServer(svc *Service, db *platform.DB) *Server {
	return &Server{svc: svc, db: db}
}

// Register mounts the currency routes under /api/c/{companyID}/currency.
func (s *Server) Register(r chi.Router) {
	r.Get("/api/c/{companyID}/currency/rate", s.rate)
}

// rate returns the rate a document dated `date` would use for `currency`:
// the previous day's close, fetched from the rate source when missing (the
// same rule as ConvertToBase). The base currency itself has rate 1.
func (s *Server) rate(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	q := req.URL.Query()
	cur := strings.ToUpper(strings.TrimSpace(q.Get("currency")))
	date := q.Get("date")
	if len(cur) != 3 {
		writeErr(w, http.StatusBadRequest, "currency.bad_currency", "currency must be an ISO 4217 code")
		return
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		writeErr(w, http.StatusBadRequest, "currency.bad_date", "date must be YYYY-MM-DD")
		return
	}
	var base string
	var rate platform.Money
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		if base, err = s.svc.store.BaseCurrency(req.Context(), tx); err != nil {
			return err
		}
		_, rate, err = s.svc.ConvertToBase(req.Context(), tx, cur, platform.ZeroMoney(), platform.Date(date))
		return err
	})
	switch {
	case errors.Is(err, platform.ErrRateMissing):
		writeErr(w, http.StatusNotFound, "currency.rate_missing", err.Error())
		return
	case err != nil:
		writeErr(w, http.StatusUnprocessableEntity, "currency.rate_unavailable", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"currency": cur, "base": base, "date": date, "rate": rate.String()})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"code": code, "message": msg})
}
