package settle

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"simpletask/accounting/internal/engine/platform"
)

// Mount adds the allocation routes to a module's route group
// (/api/c/{companyID}/ar or /ap):
//
//	GET    /allocations?payment_id=…  or  ?doc_id=…
//	POST   /{paymentsPath}/{id}/allocations   {"allocations":[{"doc_id","amount"}]}
//	DELETE /allocations/{allocationID}
//
// Writes need the accountant role (the company guard's default for writes).
func Mount(r chi.Router, db *platform.DB, s Spec, paymentsPath string) {
	r.Get("/allocations", func(w http.ResponseWriter, req *http.Request) {
		cid := platform.CompanyID(chi.URLParam(req, "companyID"))
		q := req.URL.Query()
		var out []Allocation
		err := db.InTx(req.Context(), cid, func(tx platform.Tx) error {
			var err error
			out, err = List(req.Context(), tx, s, q.Get("payment_id"), q.Get("doc_id"))
			return err
		})
		if err != nil {
			writeErr(w, s, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})

	r.Post("/"+paymentsPath+"/{paymentID}/allocations", func(w http.ResponseWriter, req *http.Request) {
		cid := platform.CompanyID(chi.URLParam(req, "companyID"))
		pid := chi.URLParam(req, "paymentID")
		var body struct {
			Allocations []struct {
				DocID  string `json:"doc_id"`
				Amount string `json:"amount"`
			} `json:"allocations"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"code": "bad_request", "message": err.Error()})
			return
		}
		items := make([]Item, 0, len(body.Allocations))
		for _, a := range body.Allocations {
			m, ok := platform.NewMoneyFromString(strings.TrimSpace(a.Amount))
			if !ok {
				writeErr(w, s, fail("bad_amount", "invalid amount %q", a.Amount))
				return
			}
			items = append(items, Item{DocID: a.DocID, Amount: m})
		}
		var out []Allocation
		err := db.InTx(req.Context(), cid, func(tx platform.Tx) error {
			if err := Allocate(req.Context(), tx, s, pid, items); err != nil {
				return err
			}
			var err error
			out, err = List(req.Context(), tx, s, pid, "")
			return err
		})
		if err != nil {
			writeErr(w, s, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})

	r.Delete("/allocations/{allocationID}", func(w http.ResponseWriter, req *http.Request) {
		cid := platform.CompanyID(chi.URLParam(req, "companyID"))
		aid := chi.URLParam(req, "allocationID")
		err := db.InTx(req.Context(), cid, func(tx platform.Tx) error {
			return Unallocate(req.Context(), tx, s, aid)
		})
		if err != nil {
			writeErr(w, s, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// HTTPError maps an error from this package (or any other) to a status and
// a module-prefixed code, for handlers that call Allocate themselves.
func HTTPError(s Spec, err error) (int, string, string) {
	if e, ok := AsError(err); ok {
		status := http.StatusUnprocessableEntity
		if strings.HasSuffix(e.Code, "not_found") {
			status = http.StatusNotFound
		}
		return status, s.Module + "." + e.Code, e.Message
	}
	return http.StatusInternalServerError, s.Module + ".alloc.failed", err.Error()
}

func writeErr(w http.ResponseWriter, s Spec, err error) {
	status, code, msg := HTTPError(s, err)
	writeJSON(w, status, map[string]string{"code": code, "message": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
