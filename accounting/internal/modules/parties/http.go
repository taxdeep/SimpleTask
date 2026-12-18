// Package parties exposes the parties module's HTTP routes: customers (AR) and
// vendors (AP). Mounted under /api/c/{companyID}/parties.
package parties

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"simpletask/accounting/internal/engine/platform"
)

// Server holds the parties service and the transaction entry point.
type Server struct {
	svc *Service
	db  *platform.DB
}

// NewServer constructs the parties HTTP server.
func NewServer(svc *Service, db *platform.DB) *Server {
	return &Server{svc: svc, db: db}
}

// Register mounts the parties routes under /api/c/{companyID}/parties.
func (s *Server) Register(r chi.Router) {
	r.Route("/api/c/{companyID}/parties", func(r chi.Router) {
		r.Get("/", s.list)
		r.Post("/", s.create)
		r.Patch("/{partyID}", s.update)
		r.Delete("/{partyID}", s.remove)
	})
}

func (s *Server) list(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	kind := req.URL.Query().Get("kind")
	var out []Party
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = s.svc.List(req.Context(), tx, companyID, kind)
		return e
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"code": "parties.list_failed", "message": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// partyJSON is the wire shape for party create/update bodies.
type partyJSON struct {
	Type     string `json:"type"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Address  string `json:"address"`
	TaxRegNo string `json:"tax_reg_no"`
	Currency string `json:"currency"`
	Notes    string `json:"notes"`
}

func toInput(j partyJSON) PartyInput {
	return PartyInput{
		Type: j.Type, Name: j.Name, Email: j.Email, Phone: j.Phone,
		Address: j.Address, TaxRegNo: j.TaxRegNo, Currency: j.Currency, Notes: j.Notes,
	}
}

func (s *Server) create(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body partyJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code": "bad_request", "message": err.Error(),
		})
		return
	}
	var out Party
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = s.svc.Create(req.Context(), tx, companyID, toInput(body))
		return e
	})
	if err != nil {
		status := http.StatusUnprocessableEntity
		code := "parties.create_failed"
		if err == ErrInvalidType || err.Error() == "parties: name required" {
			status = http.StatusBadRequest
			code = "parties.invalid"
		}
		writeJSON(w, status, map[string]string{"code": code, "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) update(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	partyID := chi.URLParam(req, "partyID")
	var body partyJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code": "bad_request", "message": err.Error(),
		})
		return
	}
	var out Party
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = s.svc.Update(req.Context(), tx, companyID, partyID, toInput(body))
		return e
	})
	if err != nil {
		status := http.StatusNotFound
		if err != ErrNotFound {
			status = http.StatusUnprocessableEntity
		}
		writeJSON(w, status, map[string]string{"code": "parties.update_failed", "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) remove(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	partyID := chi.URLParam(req, "partyID")
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		return s.svc.Deactivate(req.Context(), tx, companyID, partyID)
	})
	if err != nil {
		if err == ErrNotFound {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"code": "parties.not_found", "message": err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"code": "parties.delete_failed", "message": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
