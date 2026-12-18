package tax

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"simpletask/accounting/internal/engine/platform"
)

// CodeListItem is one tax code as returned to the UI.
type CodeListItem struct {
	Code                string `json:"code"`
	Name                string `json:"name"`
	TaxType             string `json:"tax_type"`
	Jurisdiction        string `json:"jurisdiction"`
	Rate                string `json:"rate"`
	RecoverablePct      string `json:"recoverable_pct"`
	CreditableMechanism string `json:"creditable_mechanism"`
	ReportingForm       string `json:"reporting_form"`
}

// Register mounts the tax module's HTTP routes. The database handle is passed
// in at assembly time because the tax package does not own a *platform.DB.
func Register(r chi.Router, db *platform.DB) {
	r.Route("/api/c/{companyID}/tax", func(r chi.Router) {
		r.Get("/codes", func(w http.ResponseWriter, req *http.Request) {
			companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
			out := make([]CodeListItem, 0)
			err := db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
				rows, err := tx.QueryContext(req.Context(), `
					SELECT code, name, tax_type, jurisdiction, rate::text,
					       recoverable_pct::text, creditable_mechanism, reporting_form
					FROM tax.codes
					WHERE company_id = $1 AND is_active = TRUE
					ORDER BY tax_type, code`, string(companyID))
				if err != nil {
					return err
				}
				defer rows.Close()
				for rows.Next() {
					var it CodeListItem
					if err := rows.Scan(&it.Code, &it.Name, &it.TaxType, &it.Jurisdiction,
						&it.Rate, &it.RecoverablePct, &it.CreditableMechanism,
						&it.ReportingForm); err != nil {
						return err
					}
					out = append(out, it)
				}
				return rows.Err()
			})
			w.Header().Set("Content-Type", "application/json")
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"code": "tax.list_failed", "message": err.Error(),
				})
				return
			}
			_ = json.NewEncoder(w).Encode(out)
		})
	})
}