package settle

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// Source is one kind of allocating document mounted by Mount.
type Source struct {
	Spec  Spec
	Path  string // collection path, e.g. receipts, credits
	Param string // its id query parameter on GET /allocations, e.g. credit_id
}

// Mount adds the allocation routes to a module's route group
// (/api/c/{companyID}/ar or /ap):
//
//	GET    /allocations?payment_id=…  or  ?doc_id=…  (or ?credit_id=… with more)
//	POST   /{paymentsPath}/{id}/allocations   {"allocations":[{"doc_id","amount"}],"expected_unallocated":"…"}
//	DELETE /allocations/{allocationID}
//
// more adds other allocating documents (credit notes) to the same routes:
// their own POST path, their GET parameter, and in doc_id / DELETE lookups.
// Writes need the accountant role (the company guard's default for writes).
func Mount(r chi.Router, db *platform.DB, gl glapi.Poster, s Spec, paymentsPath string, more ...Source) {
	sources := append([]Source{{Spec: s, Path: paymentsPath, Param: "payment_id"}}, more...)

	r.Get("/allocations", func(w http.ResponseWriter, req *http.Request) {
		cid := platform.CompanyID(chi.URLParam(req, "companyID"))
		q := req.URL.Query()
		out := make([]Allocation, 0)
		err := db.InTx(req.Context(), cid, func(tx platform.Tx) error {
			for _, src := range sources {
				if id := q.Get(src.Param); id != "" {
					l, err := List(req.Context(), tx, src.Spec, id, "")
					out = append(out, l...)
					return err
				}
			}
			var err error
			out, err = ListForDoc(req.Context(), tx, sources, q.Get("doc_id"))
			return err
		})
		if err != nil {
			writeErr(w, s, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})

	for _, src := range sources {
		src := src
		r.Post("/"+src.Path+"/{paymentID}/allocations", func(w http.ResponseWriter, req *http.Request) {
			cid := platform.CompanyID(chi.URLParam(req, "companyID"))
			pid := chi.URLParam(req, "paymentID")
			var body struct {
				Allocations []struct {
					DocID  string `json:"doc_id"`
					Amount string `json:"amount"`
				} `json:"allocations"`
				// What was left to allocate when the user looked; optional.
				Expected string `json:"expected_unallocated"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"code": "bad_request", "message": err.Error()})
				return
			}
			items := make([]Item, 0, len(body.Allocations))
			for _, a := range body.Allocations {
				m, ok := platform.NewMoneyFromString(strings.TrimSpace(a.Amount))
				if !ok {
					writeErr(w, src.Spec, fail("bad_amount", "invalid amount %q", a.Amount))
					return
				}
				items = append(items, Item{DocID: a.DocID, Amount: m})
			}
			expected, ok := Expected(body.Expected)
			if !ok {
				writeErr(w, src.Spec, fail("bad_amount", "invalid amount %q", body.Expected))
				return
			}
			var out []Allocation
			err := db.InTx(req.Context(), cid, func(tx platform.Tx) error {
				if err := AllocateExpecting(req.Context(), tx, gl, src.Spec, pid, items, expected); err != nil {
					return err
				}
				var err error
				out, err = List(req.Context(), tx, src.Spec, pid, "")
				return err
			})
			if err != nil {
				writeErr(w, src.Spec, err)
				return
			}
			writeJSON(w, http.StatusOK, out)
		})
	}

	r.Delete("/allocations/{allocationID}", func(w http.ResponseWriter, req *http.Request) {
		cid := platform.CompanyID(chi.URLParam(req, "companyID"))
		aid := chi.URLParam(req, "allocationID")
		err := db.InTx(req.Context(), cid, func(tx platform.Tx) error {
			var err error
			for _, src := range sources {
				// An allocation id lives in exactly one table; a miss is a
				// plain not_found that leaves the transaction usable.
				if err = Unallocate(req.Context(), tx, gl, src.Spec, aid); err == nil {
					return nil
				}
				if e, ok := AsError(err); !ok || e.Code != "alloc.not_found" {
					return err
				}
			}
			return err
		})
		if err != nil {
			writeErr(w, s, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// Expected decodes an optional expected_unallocated: nil when absent.
func Expected(s string) (*platform.Money, bool) {
	if s = strings.TrimSpace(s); s == "" {
		return nil, true
	}
	m, ok := platform.NewMoneyFromString(s)
	return &m, ok
}

// ListForDoc returns every allocation to a document from all sources
// (receipts and credit notes), oldest first.
func ListForDoc(ctx context.Context, tx platform.Tx, sources []Source, docID string) ([]Allocation, error) {
	out := make([]Allocation, 0)
	for _, src := range sources {
		l, err := List(ctx, tx, src.Spec, "", docID)
		if err != nil {
			return nil, err
		}
		out = append(out, l...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt < out[j].CreatedAt })
	return out, nil
}

// HTTPError maps an error from this package (or any other) to a status and
// a module-prefixed code, for handlers that call Allocate themselves.
func HTTPError(s Spec, err error) (int, string, string) {
	if e, ok := AsError(err); ok {
		status := http.StatusUnprocessableEntity
		if strings.HasSuffix(e.Code, "not_found") {
			status = http.StatusNotFound
		} else if e.Code == "alloc.changed" {
			status = http.StatusConflict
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
