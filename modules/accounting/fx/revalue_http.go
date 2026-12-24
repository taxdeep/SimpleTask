package fx

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
)

// RevaluationServer serves period-end revaluations. Reads are open to every
// member; posting and undoing need an admin, like closing a period
// (core/http guard).
type RevaluationServer struct {
	svc *Revaluer
	db  *platform.DB
}

// NewRevaluationServer constructs the server.
func NewRevaluationServer(svc *Revaluer, db *platform.DB) *RevaluationServer {
	return &RevaluationServer{svc: svc, db: db}
}

// Register mounts the routes under /api/c/{companyID}/fx/revaluations.
func (s *RevaluationServer) Register(r chi.Router) {
	r.Route("/api/c/{companyID}/fx/revaluations", func(r chi.Router) {
		r.Get("/", s.tx(func(req *http.Request, tx platform.Tx) (any, error) {
			return s.svc.List(req.Context(), tx)
		}))
		// ?date=2026-12-31&rate=USD:1.40&rate=EUR:1.50
		r.Get("/preview", s.tx(func(req *http.Request, tx platform.Tx) (any, error) {
			given := map[string]string{}
			for _, v := range req.URL.Query()["rate"] {
				cur, rate, _ := strings.Cut(v, ":")
				given[cur] = rate
			}
			rates, err := parseRates(given)
			if err != nil {
				return nil, err
			}
			return s.svc.Preview(req.Context(), tx, req.URL.Query().Get("date"), rates)
		}))
		r.Get("/check", s.tx(func(req *http.Request, tx platform.Tx) (any, error) {
			return s.svc.CheckDate(req.Context(), tx, req.URL.Query().Get("date"))
		}))
		r.Get("/{id}", s.tx(func(req *http.Request, tx platform.Tx) (any, error) {
			return s.svc.Get(req.Context(), tx, chi.URLParam(req, "id"))
		}))
		r.Post("/", s.post)
		r.Post("/{id}/undo", s.tx(func(req *http.Request, tx platform.Tx) (any, error) {
			return s.svc.Undo(req.Context(), tx, chi.URLParam(req, "id"))
		}))
	})
}

func parseRates(in map[string]string) (map[string]platform.Money, error) {
	out := map[string]platform.Money{}
	for cur, v := range in {
		m, err := bizdoc.ParseRate(v)
		if err != nil {
			return nil, err
		}
		out[strings.ToUpper(strings.TrimSpace(cur))] = m
	}
	return out, nil
}

func (s *RevaluationServer) post(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Date     string            `json:"date"`
		Rates    map[string]string `json:"rates"`
		Exclude  []string          `json:"exclude"`
		Include  []string          `json:"include"`
		Expected platform.Money    `json:"expected"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	s.tx(func(req *http.Request, tx platform.Tx) (any, error) {
		rates, err := parseRates(body.Rates)
		if err != nil {
			return nil, err
		}
		return s.svc.Post(req.Context(), tx, PostInput{Date: body.Date, Rates: rates,
			Exclude: body.Exclude, Include: body.Include, Expected: body.Expected})
	})(w, req)
}

// tx runs fn in a company transaction and writes its result or its refusal.
func (s *RevaluationServer) tx(fn func(*http.Request, platform.Tx) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		var out any
		err := s.db.InTx(req.Context(), companyOf(req), func(tx platform.Tx) (err error) {
			out, err = fn(req, tx)
			return err
		})
		var refused *gl_domain.InputError
		switch {
		case errors.As(err, &refused) && strings.HasSuffix(refused.Code, "not_found"):
			writeErr(w, http.StatusNotFound, refused.Code, refused.Msg)
		case errors.As(err, &refused):
			writeErr(w, http.StatusUnprocessableEntity, refused.Code, refused.Msg)
		case err != nil:
			writeErr(w, http.StatusInternalServerError, "fx.failed", err.Error())
		default:
			writeJSON(w, http.StatusOK, out)
		}
	}
}
