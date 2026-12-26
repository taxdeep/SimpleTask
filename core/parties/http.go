// Package parties exposes the parties module's HTTP routes: customers (AR) and
// vendors (AP). Mounted under /api/c/{companyID}/parties.
package parties

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"citus/core/platform"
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
		r.Get("/{partyID}", s.get)
		r.Patch("/{partyID}", s.update)
		r.Delete("/{partyID}", s.remove)
		r.Post("/{partyID}/activate", s.activate)
	})
}

// list: GET /?kind=. With limit or cursor it answers the paged envelope
// {items, next_cursor, total_count, status_counts} and accepts q, status
// (active | inactive | all) and sort (name | -name); without either it
// keeps the original bare array of active parties.
func (s *Server) list(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	v := req.URL.Query()
	kind := v.Get("kind")
	if v.Get("limit") != "" || v.Get("cursor") != "" {
		o := ListOptions{Kind: kind, Q: v.Get("q"), Status: v.Get("status"), Sort: v.Get("sort")}
		if l := v.Get("limit"); l != "" {
			n, err := strconv.Atoi(l)
			if err != nil || n < 1 {
				writeErrBody(w, http.StatusBadRequest, "parties.bad_query", "limit must be a positive integer")
				return
			}
			o.Limit = min(n, 500)
		}
		if c := v.Get("cursor"); c != "" {
			off, ok := DecodeCursor(c)
			if !ok {
				writeErrBody(w, http.StatusBadRequest, "parties.bad_query", "invalid cursor")
				return
			}
			o.Offset = off
		}
		var page Page
		err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
			var e error
			page, e = s.svc.ListPage(req.Context(), tx, companyID, o)
			return e
		})
		var ie *InvalidError
		if errors.As(err, &ie) {
			writeErrBody(w, http.StatusBadRequest, "parties.bad_query", ie.Msg)
			return
		}
		if err != nil {
			writeErrBody(w, http.StatusInternalServerError, "parties.list_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, page)
		return
	}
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

// partyJSON is the wire shape for party create/update bodies. The business
// line fields are optional: omitted = unchanged (update) / default (create).
type partyJSON struct {
	Type     string `json:"type"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Address  string `json:"address"`
	TaxRegNo string `json:"tax_reg_no"`
	Currency string `json:"currency"`
	Notes    string `json:"notes"`

	ContactName      Field[string]      `json:"contact_name"`
	PaymentTermsDays Field[int]         `json:"payment_terms_days"`
	CreditLimit      Field[json.Number] `json:"credit_limit"`
	ShippingAddress  Field[string]      `json:"shipping_address"`
	DefaultAccount   Field[string]      `json:"default_account"`
	DefaultTaxCode   Field[string]      `json:"default_tax_code"`

	Version int64 `json:"version"`
}

func toInput(j partyJSON) PartyInput {
	return PartyInput{
		Type: j.Type, Name: j.Name, Email: j.Email, Phone: j.Phone,
		Address: j.Address, TaxRegNo: j.TaxRegNo, Currency: j.Currency, Notes: j.Notes,
		ContactName: j.ContactName, PaymentTermsDays: j.PaymentTermsDays, CreditLimit: j.CreditLimit,
		ShippingAddress: j.ShippingAddress, DefaultAccount: j.DefaultAccount, DefaultTaxCode: j.DefaultTaxCode,
		Version: j.Version,
	}
}

// get: GET /{partyID} — one party, active or not.
func (s *Server) get(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var out Party
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = s.svc.Get(req.Context(), tx, companyID, chi.URLParam(req, "partyID"))
		return e
	})
	if err == ErrNotFound {
		writeErrBody(w, http.StatusNotFound, "parties.not_found", err.Error())
		return
	}
	if err != nil {
		writeErrBody(w, http.StatusInternalServerError, "parties.read_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// activate: POST /{partyID}/activate — re-activate a deactivated party.
func (s *Server) activate(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var out Party
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = s.svc.Activate(req.Context(), tx, companyID, chi.URLParam(req, "partyID"))
		return e
	})
	switch {
	case err == ErrNotFound:
		writeErrBody(w, http.StatusNotFound, "parties.not_found", err.Error())
	case err == ErrNameConflict:
		writeErrBody(w, http.StatusConflict, "parties.name_conflict", err.Error())
	case err != nil:
		writeErrBody(w, http.StatusInternalServerError, "parties.activate_failed", err.Error())
	default:
		writeJSON(w, http.StatusOK, out)
	}
}

func writeErrBody(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"code": code, "message": msg})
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
		var ie *InvalidError
		if err == ErrInvalidType || err.Error() == "parties: name required" || errors.As(err, &ie) {
			status = http.StatusBadRequest
			code = "parties.invalid"
		} else if err == ErrNameConflict {
			status, code = http.StatusConflict, "parties.name_conflict"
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
		code := "parties.update_failed"
		var ie *InvalidError
		if errors.As(err, &ie) {
			status, code = http.StatusBadRequest, "parties.invalid"
		} else if err == ErrNameConflict {
			status, code = http.StatusConflict, "parties.name_conflict"
		} else if err == ErrVersionConflict {
			status, code = http.StatusConflict, "parties.version_conflict"
		} else if err != ErrNotFound {
			status = http.StatusUnprocessableEntity
		}
		writeJSON(w, status, map[string]string{"code": code, "message": err.Error()})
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
