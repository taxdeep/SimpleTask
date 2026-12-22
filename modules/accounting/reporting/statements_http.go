package reporting

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"citus/core/engineapi"
	glapi "citus/core/gl/api"
	"citus/core/platform"
)

// maxColumns bounds a statement's columns (five years by month is 60).
const maxColumns = 60

// errBadQuery is a client error in the statement parameters.
type errBadQuery string

func (e errBadQuery) Error() string { return string(e) }

func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// parseRanges reads ?range=FROM..TO (repeated; FROM may be empty for "from
// the first entry").
func parseRanges(req *http.Request) ([]glapi.DateRange, error) {
	raw := req.URL.Query()["range"]
	if len(raw) == 0 || len(raw) > maxColumns {
		return nil, errBadQuery("give 1 to 60 range=FROM..TO parameters")
	}
	out := make([]glapi.DateRange, 0, len(raw))
	for _, r := range raw {
		from, to, ok := strings.Cut(r, "..")
		if !ok || !validDate(to) || (from != "" && (!validDate(from) || from > to)) {
			return nil, errBadQuery("bad range " + r + " (want YYYY-MM-DD..YYYY-MM-DD)")
		}
		out = append(out, glapi.DateRange{From: platform.Date(from), To: platform.Date(to)})
	}
	return out, nil
}

// parseAsOf reads ?as_of=DATE (repeated).
func parseAsOf(req *http.Request, max int) ([]platform.Date, error) {
	raw := req.URL.Query()["as_of"]
	if len(raw) == 0 || len(raw) > max {
		return nil, errBadQuery(fmt.Sprintf("give 1 to %d as_of=YYYY-MM-DD parameters", max))
	}
	out := make([]platform.Date, 0, len(raw))
	for _, d := range raw {
		if !validDate(d) {
			return nil, errBadQuery("bad as_of " + d + " (want YYYY-MM-DD)")
		}
		out = append(out, platform.Date(d))
	}
	return out, nil
}

func showZero(req *http.Request) bool { return req.URL.Query().Get("zero") == "1" }

// writeResult writes v, a 400 for a bad query, 404 for an unknown account
// or 500 otherwise.
func writeResult(w http.ResponseWriter, err error, v any) {
	var bad errBadQuery
	switch {
	case errors.As(err, &bad):
		writeErr(w, http.StatusBadRequest, "reporting.bad_query", bad.Error())
	case errors.Is(err, glapi.ErrAccountNotFound):
		writeErr(w, http.StatusNotFound, "reporting.account_not_found", "unknown account")
	default:
		writeJSON(w, err, v)
	}
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "message": msg})
}

// GET /statements/profit-loss?range=FROM..TO[&range=…][&zero=1]
func profitLossHandler(eng engineapi.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		var st Statement
		ranges, err := parseRanges(req)
		if err == nil {
			err = eng.InTx(req.Context(), companyOf(req), func(tx platform.Tx) error {
				accts, err := eng.GL().Reports().Activity(req.Context(), tx, ranges)
				if err != nil {
					return err
				}
				st = ProfitAndLoss(accts, ranges, showZero(req))
				return nil
			})
		}
		writeResult(w, err, st)
	}
}

// GET /statements/balance-sheet?as_of=DATE[&as_of=…][&zero=1]
func balanceSheetHandler(eng engineapi.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		var st Statement
		asOf, err := parseAsOf(req, maxColumns)
		if err == nil {
			err = eng.InTx(req.Context(), companyOf(req), func(tx platform.Tx) error {
				p, err := eng.GL().Reports().Position(req.Context(), tx, asOf)
				if err != nil {
					return err
				}
				st = BalanceSheet(p, asOf, showZero(req))
				return nil
			})
		}
		writeResult(w, err, st)
	}
}

// GET /statements/trial-balance?as_of=DATE[&zero=1]
func trialBalanceHandler(eng engineapi.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		var st Statement
		asOf, err := parseAsOf(req, 1)
		if err == nil {
			err = eng.InTx(req.Context(), companyOf(req), func(tx platform.Tx) error {
				p, err := eng.GL().Reports().Position(req.Context(), tx, asOf)
				if err != nil {
					return err
				}
				st = TrialBalance(p, asOf[0], showZero(req))
				return nil
			})
		}
		writeResult(w, err, st)
	}
}

// GET /accounts/{code}/ledger?from=DATE&to=DATE (from optional)
func ledgerHandler(eng engineapi.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		var l glapi.AccountLedger
		q := req.URL.Query()
		r := glapi.DateRange{From: platform.Date(q.Get("from")), To: platform.Date(q.Get("to"))}
		var err error
		if !validDate(string(r.To)) || (r.From != "" && (!validDate(string(r.From)) || r.From > r.To)) {
			err = errBadQuery("want from=YYYY-MM-DD (optional) and to=YYYY-MM-DD, from <= to")
		} else {
			err = eng.InTx(req.Context(), companyOf(req), func(tx platform.Tx) error {
				var err error
				l, err = eng.GL().Reports().AccountLedger(req.Context(), tx, chi.URLParam(req, "code"), r)
				return err
			})
		}
		if l.Lines == nil {
			l.Lines = []glapi.LedgerLine{}
		}
		writeResult(w, err, l)
	}
}

func companyOf(req *http.Request) platform.CompanyID {
	return platform.CompanyID(chi.URLParam(req, "companyID"))
}
