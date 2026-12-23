package bizdoc

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"citus/core/contracts"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
	"citus/modules/accounting/settle"
)

// HTTPError maps the errors of this package to a status and an error code
// prefixed with the module ("ar" / "ap"). ok is false for any other error,
// which the caller maps itself.
func HTTPError(module string, err error) (status int, code, msg string, ok bool) {
	var qe *QueryError
	var nt *NumberTakenError
	var ie *InputError
	var ce *ConflictError
	var te *contracts.TaxError
	var ge *gl_domain.InputError
	switch {
	case errors.As(err, &ge): // a ledger refusal keeps its own gl.* code
		return http.StatusUnprocessableEntity, ge.Code, ge.Msg, true
	case errors.As(err, &te): // a tax code refused (unknown, inactive, not in effect…)
		return http.StatusUnprocessableEntity, te.Code, te.Msg, true
	case errors.As(err, &ce):
		return http.StatusConflict, ce.Code, ce.Msg, true
	case errors.As(err, &qe):
		return http.StatusBadRequest, module + ".bad_query", qe.Msg, true
	case errors.As(err, &nt):
		return http.StatusConflict, module + ".number_taken", nt.Error(), true
	case errors.As(err, &ie):
		return http.StatusUnprocessableEntity, module + "." + ie.Code, ie.Msg, true
	case errors.Is(err, ErrUnknownType):
		return http.StatusBadRequest, module + ".bad_type", err.Error(), true
	case errors.Is(err, ErrPartyNotFound), errors.Is(err, ErrDocNotFound):
		return http.StatusNotFound, module + ".not_found", err.Error(), true
	}
	return 0, "", "", false
}

// ErrDocNotFound is returned by detail queries for an unknown document id.
var ErrDocNotFound = errors.New("document not found")

// WriteJSON writes v as a JSON response.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteErr writes the standard {code, message} error body.
func WriteErr(w http.ResponseWriter, status int, code, msg string) {
	WriteJSON(w, status, map[string]any{"code": code, "message": msg})
}

// Fail writes err: errors of this package and of settle with their own
// status and code (prefixed with the module), anything else as 500 with
// the fallback code.
func Fail(w http.ResponseWriter, module string, alloc settle.Spec, err error, fallback string) {
	if status, code, msg, ok := HTTPError(module, err); ok {
		WriteErr(w, status, code, msg)
		return
	}
	if _, ok := settle.AsError(err); ok {
		status, code, msg := settle.HTTPError(alloc, err)
		WriteErr(w, status, code, msg)
		return
	}
	WriteErr(w, http.StatusInternalServerError, fallback, err.Error())
}

// ServeList serves a document list. With limit or cursor it answers the
// paged envelope {items, next_cursor, total_count, totals, status_counts};
// without either it keeps the original bare array of every matching row,
// so existing callers are unaffected.
func ServeList[T any](w http.ResponseWriter, req *http.Request, db *platform.DB, module string,
	alloc settle.Spec, spec Spec, scan func(*sql.Rows) (T, error)) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	q, err := ParseQuery(req.URL.Query())
	if err != nil {
		Fail(w, module, alloc, err, module+".list_failed")
		return
	}
	paged := q.Paged
	if !paged {
		q.Limit = 1 << 30
	}
	var page Page[T]
	err = db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		page, e = Run(req.Context(), tx, spec, companyID, q, scan)
		return e
	})
	if err != nil {
		Fail(w, module, alloc, err, module+".list_failed")
		return
	}
	if !paged {
		WriteJSON(w, http.StatusOK, page.Items)
		return
	}
	WriteJSON(w, http.StatusOK, page)
}

// ServeNextNumber previews the next number: GET /next-number?type=&date=
// (the document date; it matters to types numbered by year).
func ServeNextNumber(w http.ResponseWriter, req *http.Request, db *platform.DB, module string,
	alloc settle.Spec, seq Sequences) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	q := req.URL.Query()
	var n NextNumber
	err := db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		n, e = seq.Preview(req.Context(), tx, q.Get("type"), platform.Date(q.Get("date")))
		return e
	})
	if err != nil {
		Fail(w, module, alloc, err, module+".number_failed")
		return
	}
	WriteJSON(w, http.StatusOK, n)
}

// ServeParties serves the line's party list with balances.
func ServeParties(w http.ResponseWriter, req *http.Request, db *platform.DB, module string,
	alloc settle.Spec, spec PartySpec) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var page PartyPage
	err := db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		page, e = ListParties(req.Context(), tx, spec, companyID, req.URL.Query())
		return e
	})
	if err != nil {
		Fail(w, module, alloc, err, module+".list_failed")
		return
	}
	WriteJSON(w, http.StatusOK, page)
}

// ServeSummary serves GET …/{id}/summary?as_of= for a party of the line.
func ServeSummary(w http.ResponseWriter, req *http.Request, db *platform.DB, module string,
	alloc settle.Spec, spec PartySpec) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var out Summary
	err := db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = PartySummary(req.Context(), tx, spec, chi.URLParam(req, "id"), req.URL.Query().Get("as_of"))
		return e
	})
	if err != nil {
		Fail(w, module, alloc, err, module+".read_failed")
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

// ServeDoc serves a document detail: read builds the JSON object.
func ServeDoc(w http.ResponseWriter, req *http.Request, db *platform.DB, module string, alloc settle.Spec,
	read func(ctx context.Context, tx platform.Tx, id string) (map[string]any, error)) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var out map[string]any
	err := db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = read(req.Context(), tx, chi.URLParam(req, "id"))
		return e
	})
	if err != nil {
		Fail(w, module, alloc, err, module+".read_failed")
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

// ServeVoid serves POST …/{id}/void with body {reason}.
func ServeVoid(w http.ResponseWriter, req *http.Request, db *platform.DB, module string, alloc settle.Spec,
	void func(ctx context.Context, tx platform.Tx, id, reason string) error) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		WriteErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	id := chi.URLParam(req, "id")
	err := db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		return void(req.Context(), tx, id, body.Reason)
	})
	if err != nil {
		Fail(w, module, alloc, err, module+".void_failed")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"id": id, "status": "void"})
}

// ServeGL serves GET …/{id}/gl: the document's gl entries.
func ServeGL(w http.ResponseWriter, req *http.Request, db *platform.DB, module string, alloc settle.Spec, table string) {
	ServeDoc(w, req, db, module, alloc, func(ctx context.Context, tx platform.Tx, id string) (map[string]any, error) {
		return GLEntries(ctx, tx, table, id)
	})
}

// ServeSettings serves GET and PUT /settings.
func ServeSettings(w http.ResponseWriter, req *http.Request, db *platform.DB, alloc settle.Spec, s SettingsSpec) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body map[string]json.RawMessage
	if req.Method == http.MethodPut {
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			WriteErr(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
	}
	var out map[string]any
	err := db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		if req.Method == http.MethodPut {
			out, e = PutSettings(req.Context(), tx, s, body)
		} else {
			out, e = GetSettings(req.Context(), tx, s)
		}
		return e
	})
	if err != nil {
		Fail(w, s.Module, alloc, err, s.Module+".settings_failed")
		return
	}
	WriteJSON(w, http.StatusOK, out)
}
