// Chart of accounts HTTP routes. Mounted under /api/c/{companyID}/gl/accounts.
package gl_http

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// ChartServer exposes the read/write chart of accounts.
type ChartServer struct {
	chart glapi.Chart
	db    *platform.DB
}

// NewChartServer constructs the chart server.
func NewChartServer(chart glapi.Chart, db *platform.DB) *ChartServer {
	return &ChartServer{chart: chart, db: db}
}

// Register mounts the chart routes under /api/c/{companyID}/gl/accounts.
func (s *ChartServer) Register(r chi.Router) {
	r.Route("/api/c/{companyID}/gl/accounts", func(r chi.Router) {
		r.Get("/", s.list)
		r.Post("/", s.create)
		r.Put("/{code}", s.update)
		r.Delete("/{code}", s.deactivate)
		r.Post("/{code}/activate", s.reactivate)
	})
	// System account roles; changing one is admin-only, like every chart
	// write (core/http/guard.go).
	r.Get("/api/c/{companyID}/gl/account-roles", s.roles)
	r.Put("/api/c/{companyID}/gl/account-roles/{role}", s.setRole)
}

func (s *ChartServer) reactivate(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	code := chi.URLParam(req, "code")
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		return s.chart.Reactivate(req.Context(), tx, code)
	})
	if err != nil {
		writeGLErr(w, err, "gl.chart_reactivate_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "code": code})
}

func (s *ChartServer) roles(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var out []glapi.RoleAssignment
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		out, err = s.chart.Roles(req.Context(), tx)
		return err
	})
	if err != nil {
		writeGLErr(w, err, "gl.roles_failed")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *ChartServer) setRole(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	role := glapi.Role(chi.URLParam(req, "role"))
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		return s.chart.SetRole(req.Context(), tx, role, body.Code)
	})
	if err != nil {
		writeGLErr(w, err, "gl.role_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "role": string(role), "code": body.Code})
}

func (s *ChartServer) list(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var out []glapi.ChartAccount
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		out, err = s.chart.List(req.Context(), tx)
		return err
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gl.chart_list_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *ChartServer) create(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var in glapi.ChartInput
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var acc glapi.ChartAccount
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		acc, err = s.chart.Create(req.Context(), tx, in)
		return err
	})
	if err != nil {
		writeGLErr(w, err, "gl.chart_create_failed")
		return
	}
	writeJSON(w, http.StatusCreated, acc)
}

func (s *ChartServer) update(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	code := chi.URLParam(req, "code")
	var in glapi.ChartInput
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var acc glapi.ChartAccount
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		acc, err = s.chart.Update(req.Context(), tx, code, in)
		return err
	})
	if err != nil {
		writeGLErr(w, err, "gl.chart_update_failed")
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (s *ChartServer) deactivate(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	code := chi.URLParam(req, "code")
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		return s.chart.Deactivate(req.Context(), tx, code)
	})
	if err != nil {
		writeGLErr(w, err, "gl.chart_deactivate_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "code": code})
}
