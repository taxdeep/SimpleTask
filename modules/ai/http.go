package ai

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"citus/core/contracts"
	"citus/core/platform"
)

// Server serves the module: providers, models and choices to system
// administrators, the switch, limit and usage to a company.
type Server struct {
	svc *Service
	db  *platform.DB
	// sysadmin lets only system administrators through (core/http).
	sysadmin func(http.Handler) http.Handler
}

// NewServer constructs the server.
func NewServer(svc *Service, db *platform.DB, sysadmin func(http.Handler) http.Handler) *Server {
	return &Server{svc: svc, db: db, sysadmin: sysadmin}
}

// Register mounts the routes. Company routes are read by members and written
// by admins (core/http guard).
func (s *Server) Register(r chi.Router) {
	svc := s.svc
	r.Get("/api/c/{companyID}/ai", func(w http.ResponseWriter, req *http.Request) {
		s.inTx(w, req, companyOf(req), func(tx platform.Tx) (any, error) { return svc.Overview(req.Context(), tx) })
	})
	r.Put("/api/c/{companyID}/ai", func(w http.ResponseWriter, req *http.Request) {
		var in Settings
		if body(w, req, &in) {
			s.inTx(w, req, companyOf(req), func(tx platform.Tx) (any, error) { return svc.SaveSettings(req.Context(), tx, in) })
		}
	})

	r.Get("/api/c/{companyID}/ai/actions", func(w http.ResponseWriter, req *http.Request) {
		before, _ := strconv.ParseInt(req.URL.Query().Get("before"), 10, 64)
		s.inTx(w, req, companyOf(req), func(tx platform.Tx) (any, error) { return svc.Records(req.Context(), tx, before) })
	})

	r.Route("/api/admin/ai", func(r chi.Router) {
		r.Use(s.sysadmin)
		// Every change answers with the whole page.
		change := func(w http.ResponseWriter, req *http.Request, fn func(tx platform.Tx) error) {
			s.inTx(w, req, "", func(tx platform.Tx) (any, error) {
				if err := fn(tx); err != nil {
					return nil, err
				}
				return svc.Config(req.Context(), tx)
			})
		}
		r.Get("/", func(w http.ResponseWriter, req *http.Request) {
			change(w, req, func(platform.Tx) error { return nil })
		})
		r.Get("/usage", func(w http.ResponseWriter, req *http.Request) {
			out, err := svc.UsageOfAll(req.Context())
			write(w, out, err)
		})
		saveProvider := func(w http.ResponseWriter, req *http.Request) {
			var in ProviderInput
			if id, ok := idOf(w, req); ok && body(w, req, &in) {
				change(w, req, func(tx platform.Tx) error {
					_, err := svc.SaveProvider(req.Context(), tx, id, in)
					return err
				})
			}
		}
		r.Post("/providers", saveProvider)
		r.Put("/providers/{id}", saveProvider)
		r.Delete("/providers/{id}", func(w http.ResponseWriter, req *http.Request) {
			if id, ok := idOf(w, req); ok {
				change(w, req, func(tx platform.Tx) error { return svc.DeleteProvider(req.Context(), tx, id) })
			}
		})
		r.Get("/providers/{id}/models", func(w http.ResponseWriter, req *http.Request) {
			if id, ok := idOf(w, req); ok {
				out, err := svc.Offered(req.Context(), id)
				write(w, out, err)
			}
		})
		saveModel := func(w http.ResponseWriter, req *http.Request) {
			var in ModelInput
			id, ok := idOf(w, req)
			if !ok || !body(w, req, &in) {
				return
			}
			if id == "" && !isUUID(in.ProviderID) {
				write(w, nil, refuse("not_found", "provider not found"))
				return
			}
			change(w, req, func(tx platform.Tx) error {
				_, err := svc.SaveModel(req.Context(), tx, id, in)
				return err
			})
		}
		r.Post("/models", saveModel)
		r.Put("/models/{id}", saveModel)
		r.Delete("/models/{id}", func(w http.ResponseWriter, req *http.Request) {
			if id, ok := idOf(w, req); ok {
				change(w, req, func(tx platform.Tx) error { return svc.DeleteModel(req.Context(), tx, id) })
			}
		})
		test := func(w http.ResponseWriter, req *http.Request) {
			if id, ok := idOf(w, req); ok {
				out, err := svc.Test(req.Context(), id)
				write(w, out, err)
			}
		}
		r.Post("/test", test) // the server's own model
		r.Post("/models/{id}/test", test)
		r.Put("/purposes", func(w http.ResponseWriter, req *http.Request) {
			var in []Choice
			if body(w, req, &in) {
				change(w, req, func(tx platform.Tx) error { return svc.Choose(req.Context(), tx, in) })
			}
		})
	})
}

func companyOf(req *http.Request) platform.CompanyID {
	return platform.CompanyID(chi.URLParam(req, "companyID"))
}

// idOf is the id of the route, "" for a route without one.
func idOf(w http.ResponseWriter, req *http.Request) (string, bool) {
	id := chi.URLParam(req, "id")
	if id != "" && !isUUID(id) {
		write(w, nil, refuse("not_found", "not found"))
		return "", false
	}
	return id, true
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
			return false
		}
	}
	return true
}

func body(w http.ResponseWriter, req *http.Request, v any) bool {
	if err := json.NewDecoder(io.LimitReader(req.Body, 1<<20)).Decode(v); err != nil {
		write(w, nil, refuse("bad_request", "the request cannot be read"))
		return false
	}
	return true
}

func (s *Server) inTx(w http.ResponseWriter, req *http.Request, c platform.CompanyID, fn func(platform.Tx) (any, error)) {
	var out any
	err := s.db.InTx(req.Context(), c, func(tx platform.Tx) (err error) {
		out, err = fn(tx)
		return err
	})
	write(w, out, err)
}

func write(w http.ResponseWriter, out any, err error) {
	status := http.StatusOK
	if err != nil {
		status = http.StatusUnprocessableEntity
		var e *contracts.AIError
		if !errors.As(err, &e) {
			log.Printf("ai: %v", err)
			e, status = &contracts.AIError{Code: "internal", Msg: "internal error"}, http.StatusInternalServerError
		}
		switch e.Code {
		case "ai.not_found":
			status = http.StatusNotFound
		case "ai.bad_request":
			status = http.StatusBadRequest
		}
		out = map[string]string{"code": e.Code, "message": e.Msg}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(out)
}
