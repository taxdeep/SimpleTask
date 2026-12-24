package ap

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/settle"
)

// creditSource mounts vendor-credit allocations next to payment ones.
var creditSource = settle.Source{Spec: CreditSettle, Path: "credits", Param: "credit_id"}

// allocSources are everything that can be allocated to a bill.
var allocSources = []settle.Source{{Spec: Settle, Path: "payments", Param: "payment_id"}, creditSource}

// CreditListItem is one row of the vendor credit list.
type CreditListItem struct {
	ID           string `json:"id"`
	CreditNo     string `json:"credit_no"`
	VendorID     string `json:"vendor_id"`
	VendorName   string `json:"vendor_name"`
	Currency     string `json:"currency"`
	IssueDate    string `json:"issue_date"`
	Status       string `json:"status"`
	Total        string `json:"total"`
	Allocated    string `json:"allocated"`
	Unallocated  string `json:"unallocated"`
	VendorRef    string `json:"vendor_ref"`
	Memo         string `json:"memo"`
	SourceID     string `json:"source_id"`
	SourceNumber string `json:"source_number"`
}

// creditList is the vendor credit list; its balance is the unused amount.
var creditList = bizdoc.Spec{
	From: `ap.credits d LEFT JOIN parties.parties p ON p.id = d.vendor_id
	       LEFT JOIN ap.bills src ON src.id = d.source_id
	       LEFT JOIN LATERAL (SELECT COALESCE(sum(amount), 0) AS amt FROM ap.credit_allocations
	                          WHERE credit_id = d.id) al ON true`,
	Select: `d.id::text, d.credit_no, COALESCE(d.vendor_id::text,''), COALESCE(p.name,''), d.currency,
	         d.issue_date::text, d.status, d.total::text, al.amt::text, (d.total - al.amt)::text,
	         d.vendor_ref, d.memo, COALESCE(d.source_id::text,''), COALESCE(src.bill_no,'')`,
	ID: "d.credit_no", Date: "d.issue_date", Party: "d.vendor_id", Currency: "d.currency",
	Total: "d.total", Balance: "(d.total - al.amt)", Status: "d.status",
	Search: []string{"d.credit_no", "p.name", "d.memo", "d.vendor_ref", "src.bill_no"},
	Sorts: map[string]string{"date": "d.issue_date", "number": "d.credit_no", "total": "d.total",
		"balance": "(d.total - al.amt)", "party": "lower(p.name)"},
	SortDef:  "-date",
	Statuses: []string{"posted", "void"},
	Derived: map[string]string{
		"unallocated": "d.status <> 'void' AND d.total > al.amt",
		"allocated":   "d.status <> 'void' AND d.total = al.amt",
	},
	VoidValue: "void",
}

func scanCredit(rows *sql.Rows) (CreditListItem, error) {
	var it CreditListItem
	err := rows.Scan(&it.ID, &it.CreditNo, &it.VendorID, &it.VendorName, &it.Currency, &it.IssueDate,
		&it.Status, &it.Total, &it.Allocated, &it.Unallocated, &it.VendorRef, &it.Memo,
		&it.SourceID, &it.SourceNumber)
	return it, err
}

func (s *Server) listCredits(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeList(w, req, s.db, "ap", Settle, creditList, scanCredit)
}

// creditDetail is the vendor credit for the detail view: like a bill,
// with no due date and "paid" = allocated.
var creditDetail = bizdoc.DocSpec{
	Docs: "ap.credits", Lines: "ap.credit_lines", LineFK: "credit_id", Taxes: "ap.credit_taxes",
	NumberCol: "credit_no", PartyCol: "vendor_id", DateCol: "issue_date", RefCol: "vendor_ref",
	NumberKey: "credit_no", PartyKey: "vendor_id", PartyName: "vendor_name", DateKey: "issue_date", RefKey: "vendor_ref",
	Recoverable: true,
	DueSQL:      "NULL::date",
	PaidSQL:     "(SELECT COALESCE(sum(amount), 0) FROM ap.credit_allocations WHERE credit_id = d.id)",
	SourceDocs:  map[string][2]string{"bill": {"ap.bills", "bill_no"}},
}

func (s *Server) getCredit(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeDoc(w, req, s.db, "ap", Settle, func(ctx context.Context, tx platform.Tx, id string) (map[string]any, error) {
		out, err := bizdoc.DocDetail(ctx, tx, creditDetail, "d.status", id)
		if err != nil {
			return nil, err
		}
		creditFields(out)
		out["allocations"], err = settle.List(ctx, tx, CreditSettle, id, "")
		return out, err
	})
}

// creditFields renames the bill-shaped amounts of a vendor credit detail:
// allocated / unallocated (unused) and source_id / source_number.
func creditFields(out map[string]any) {
	out["allocated"], out["unallocated"] = out["amount_paid"], out["balance"]
	delete(out, "amount_paid")
	delete(out, "balance")
	delete(out, "due_date")
	delete(out, "overdue")
	out["source_id"], out["source_number"] = "", ""
	if src, ok := out["source"].(*bizdoc.SourceRef); ok && src != nil {
		out["source_id"], out["source_number"] = src.ID, src.Number
	}
}

type creditJSON struct {
	CreditNo          string         `json:"credit_no"`
	ContinueNumbering bool           `json:"continue_numbering"`
	VendorID          string         `json:"vendor_id"`
	Currency          string         `json:"currency"`
	IssueDate         string         `json:"issue_date"`
	IdemKey           string         `json:"idempotency_key"`
	VendorRef         string         `json:"vendor_ref"`
	Memo              string         `json:"memo"`
	SourceID          string         `json:"source_id"`
	Lines             []billLineJSON `json:"lines"`
	// TaxOverrides: the credit note's tax per component, where it differs.
	TaxOverrides []taxOverrideJSON `json:"tax_overrides"`
	// ExchangeRate is the rate of a foreign document; "" is the day's own.
	ExchangeRate string `json:"exchange_rate"`
}

func (s *Server) postCredit(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body creditJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	lines := make([]BillLineInput, 0, len(body.Lines))
	for _, l := range body.Lines {
		lines = append(lines, BillLineInput{AccountCode: l.AccountCode, Description: l.Description,
			Qty: mustMoney(l.Qty), UnitPrice: mustMoney(l.UnitPrice), TaxCodeID: l.TaxCodeID,
			SourceLineID: l.SourceLineID})
	}
	ovr, err := overrides(body.TaxOverrides)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "tax.bad_override", err.Error())
		return
	}
	rate, err := bizdoc.ParseRate(body.ExchangeRate)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "gl.bad_rate", err.Error())
		return
	}
	var out Credit
	err = s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = s.svc.PostCredit(req.Context(), tx, CreditInput{
			TaxOverrides: ovr,
			CreditNo:     body.CreditNo, ContinueNumbering: body.ContinueNumbering, VendorID: body.VendorID, Currency: body.Currency,
			IssueDate: platform.Date(body.IssueDate), IdemKey: body.IdemKey, Lines: lines,
			VendorRef: body.VendorRef, Memo: body.Memo, SourceID: body.SourceID, Rate: rate,
		})
		return e
	})
	if err != nil {
		if status, code, msg, ok := bizdoc.HTTPError("ap", err); ok {
			writeErr(w, status, code, msg)
			return
		}
		if _, ok := settle.AsError(err); ok {
			status, code, msg := settle.HTTPError(CreditSettle, err)
			writeErr(w, status, code, msg)
			return
		}
		writeErr(w, http.StatusUnprocessableEntity, "ap.post_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) voidHandler(void func(context.Context, platform.Tx, string, string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		bizdoc.ServeVoid(w, req, s.db, "ap", Settle, void)
	}
}

func (s *Server) glHandler(table string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		bizdoc.ServeGL(w, req, s.db, "ap", Settle, table)
	}
}

func (s *Server) settings(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeSettings(w, req, s.db, Settle, Settings)
}
