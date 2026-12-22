package fx

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"citus/core/platform"
)

// Server serves the exchange-rate page: the rates stored so far. It only reads,
// which is open to every member.
type Server struct{ db *platform.DB }

// NewServer constructs the fx HTTP server.
func NewServer(db *platform.DB) *Server { return &Server{db: db} }

// Register mounts the routes under /api/c/{companyID}/fx.
func (s *Server) Register(r chi.Router) {
	r.Get("/api/c/{companyID}/fx/status", s.status)
	r.Get("/api/c/{companyID}/fx/rates", s.rates)
}

// CurrencyStatus is the newest stored rate of an enabled currency; Rate is
// empty when there is none yet, Previous is the one before it.
type CurrencyStatus struct {
	Currency string `json:"currency"`
	Rate     string `json:"rate"`
	Date     string `json:"date"`
	Source   string `json:"source"`
	Previous string `json:"previous"`
}

// Status lists the enabled currencies and where their rates come from.
type Status struct {
	Base       string           `json:"base"`
	Source     string           `json:"source"`
	Currencies []CurrencyStatus `json:"currencies"`
}

func readStatus(ctx context.Context, tx platform.Tx) (Status, error) {
	out := Status{Currencies: []CurrencyStatus{}}
	var allowed string
	if err := tx.QueryRowContext(ctx, `SELECT base_currency, allowed_currencies FROM tenancy.companies WHERE id = $1`,
		string(tx.CompanyID())).Scan(&out.Base, &allowed); err != nil {
		return out, err
	}
	out.Source = MainSource(out.Base)
	for _, c := range strings.Split(allowed, ",") {
		if c = strings.TrimSpace(c); c == "" || c == out.Base {
			continue
		}
		list, err := effective(ctx, tx, out.Base, c, "0001-01-01", "9999-12-31", 2)
		if err != nil {
			return out, err
		}
		cs := CurrencyStatus{Currency: c}
		if len(list) > 0 {
			cs.Rate, cs.Date, cs.Source = list[0].Rate, list[0].Date, list[0].Source
		}
		if len(list) > 1 {
			cs.Previous = list[1].Rate
		}
		out.Currencies = append(out.Currencies, cs)
	}
	return out, nil
}

// DayRate is the rate in force for one day.
type DayRate struct {
	Date       string    `json:"date"`
	Rate       string    `json:"rate"`
	Source     string    `json:"source"`
	RecordedAt time.Time `json:"recorded_at"`
}

// effective lists the rate in force per day, newest first: the last one
// recorded for the day, the one a document would use.
func effective(ctx context.Context, tx platform.Tx, base, cur, from, to string, limit int) ([]DayRate, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT ON (effective_date) effective_date::text, trim_scale(rate)::text, source, recorded_at
		FROM currency.rates
		WHERE company_id = $1 AND foreign_cur = $2 AND base_cur = $3 AND rate_type = 'closing'
		  AND effective_date BETWEEN $4::date AND $5::date
		ORDER BY effective_date DESC, recorded_at DESC LIMIT $6`,
		string(tx.CompanyID()), cur, base, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DayRate{}
	for rows.Next() {
		var d DayRate
		if err := rows.Scan(&d.Date, &d.Rate, &d.Source, &d.RecordedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Server) status(w http.ResponseWriter, req *http.Request) {
	var out Status
	err := s.db.InTx(req.Context(), companyOf(req), func(tx platform.Tx) (err error) {
		out, err = readStatus(req.Context(), tx)
		return err
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "reading the exchange rates failed")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// rates lists one currency's daily rates: ?currency=USD&from=&to=.
func (s *Server) rates(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	cur, from, to := strings.ToUpper(strings.TrimSpace(q.Get("currency"))), q.Get("from"), q.Get("to")
	if len(cur) != 3 {
		writeErr(w, http.StatusBadRequest, "currency.bad_currency", "currency must be an ISO 4217 code")
		return
	}
	for _, d := range []string{from, to} {
		if _, err := time.Parse("2006-01-02", d); err != nil {
			writeErr(w, http.StatusBadRequest, "currency.bad_date", "from and to must be YYYY-MM-DD")
			return
		}
	}
	var out []DayRate
	err := s.db.InTx(req.Context(), companyOf(req), func(tx platform.Tx) error {
		var base string
		err := tx.QueryRowContext(req.Context(), `SELECT base_currency FROM tenancy.companies WHERE id = $1`,
			string(tx.CompanyID())).Scan(&base)
		if err != nil {
			return err
		}
		out, err = effective(req.Context(), tx, base, cur, from, to, 1000)
		return err
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "reading the exchange rates failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rates": out})
}

func companyOf(req *http.Request) platform.CompanyID {
	return platform.CompanyID(chi.URLParam(req, "companyID"))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"code": code, "message": msg})
}
