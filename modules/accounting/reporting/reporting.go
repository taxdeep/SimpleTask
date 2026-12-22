// Package reporting is the first functional module. It exists to verify that
// the engine's interfaces are sufficient (ADR 8). It reads GL data through the
// gl engine's ReportQuery interface and never touches gl tables directly.
package reporting

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"citus/core/engineapi"
	glapi "citus/core/gl/api"
	"citus/core/platform"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Module returns the reporting functional module.
func Module() engineapi.Module { return reportingModule{} }

type reportingModule struct{}

func (reportingModule) Name() string { return "reporting" }

func (reportingModule) Migrations() fs.FS { return migrationsFS }

func (reportingModule) Permissions() []platform.Permission {
	return []platform.Permission{
		{Key: "reporting.trial_balance.read", Description: "Read trial balance"},
		{Key: "reporting.balance_sheet.read", Description: "Read balance sheet"},
		{Key: "reporting.income_statement.read", Description: "Read income statement"},
		{Key: "reporting.account_detail.read", Description: "Read account detail"},
	}
}

func (m reportingModule) Register(reg engineapi.Registrar) error {
	// Routes are mounted by cmd/citus via reporting.Mount so the mount path is
	// explicit and reviewable. The module contract's Register stays minimal.
	return nil
}

// Service is a thin read-only service pulling data through the gl engine.
type Service struct {
	eng engineapi.Engine
}

// NewService constructs the reporting service.
func NewService(eng engineapi.Engine) *Service { return &Service{eng: eng} }

// TrialBalance returns the pre-closing trial balance of a fiscal year.
func (s *Service) TrialBalance(ctx context.Context, tx platform.Tx, fiscalYear int) ([]glapi.BalanceRow, error) {
	return s.eng.GL().Reports().TrialBalance(ctx, tx, fiscalYear)
}

// AccountDetail returns an account's per-period activity.
func (s *Service) AccountDetail(ctx context.Context, tx platform.Tx, code string) (glapi.AccountDetail, error) {
	return s.eng.GL().Reports().AccountPeriods(ctx, tx, code)
}

// Mount registers the reporting HTTP routes under /api/c/{companyID}/reporting.
func Mount(r chi.Router, eng engineapi.Engine) {
	r.Route("/api/c/{companyID}/reporting", func(r chi.Router) {
		r.Get("/trial-balance", yearReport(eng, glapi.ReportQuery.TrialBalance))
		r.Get("/balance-sheet", yearReport(eng, glapi.ReportQuery.BalanceSheet))
		r.Get("/income-statement", yearReport(eng, glapi.ReportQuery.IncomeStatement))
		r.Get("/accounts/{code}/detail", accountDetailHandler(eng))
		// v0.17: date-range statements and the account ledger.
		r.Get("/statements/profit-loss", profitLossHandler(eng))
		r.Get("/statements/balance-sheet", balanceSheetHandler(eng))
		r.Get("/statements/trial-balance", trialBalanceHandler(eng))
		r.Get("/accounts/{code}/ledger", ledgerHandler(eng))
	})
}

type yearQuery func(glapi.ReportQuery, context.Context, platform.Tx, int) ([]glapi.BalanceRow, error)

// yearReport serves a fiscal-year report (?fiscal_year=YYYY, default: the
// fiscal year containing today).
func yearReport(eng engineapi.Engine, q yearQuery) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
		var rows []glapi.BalanceRow
		err := eng.InTx(req.Context(), companyID, func(tx platform.Tx) error {
			year, err := parseYear(req, tx, eng.GL().Reports())
			if err != nil {
				return err
			}
			rows, err = q(eng.GL().Reports(), req.Context(), tx, year)
			return err
		})
		if rows == nil {
			rows = []glapi.BalanceRow{}
		}
		writeJSON(w, err, rows)
	}
}

func accountDetailHandler(eng engineapi.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
		code := chi.URLParam(req, "code")
		var d glapi.AccountDetail
		err := eng.InTx(req.Context(), companyID, func(tx platform.Tx) error {
			var err error
			d, err = eng.GL().Reports().AccountPeriods(req.Context(), tx, code)
			return err
		})
		if errors.Is(err, glapi.ErrAccountNotFound) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": "reporting.account_not_found", "message": "unknown account " + code})
			return
		}
		if d.Periods == nil {
			d.Periods = []glapi.AccountPeriodRow{}
		}
		writeJSON(w, err, d)
	}
}

// parseYear reads the fiscal_year query parameter, defaulting to the fiscal
// year of the period containing today (not the calendar year, which is wrong
// for a non-calendar fiscal year in its first months).
func parseYear(req *http.Request, tx platform.Tx, rq glapi.ReportQuery) (int, error) {
	if y := req.URL.Query().Get("fiscal_year"); y != "" {
		if n, err := strconv.Atoi(y); err == nil && n > 0 {
			return n, nil
		}
	}
	return rq.CurrentFiscalYear(req.Context(), tx)
}

func writeJSON(w http.ResponseWriter, err error, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "reporting.failed", "message": err.Error()})
		return
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}
