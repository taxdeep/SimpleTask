package ar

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

// creditSource mounts credit-note allocations next to receipt ones.
var creditSource = settle.Source{Spec: CreditSettle, Path: "credits", Param: "credit_id"}

// allocSources are everything that can be allocated to an invoice.
var allocSources = []settle.Source{{Spec: Settle, Path: "receipts", Param: "payment_id"}, creditSource}

// CreditListItem is one row of the credit note list.
type CreditListItem struct {
	ID           string `json:"id"`
	CreditNo     string `json:"credit_no"`
	ContactID    string `json:"contact_id"`
	ContactName  string `json:"contact_name"`
	Currency     string `json:"currency"`
	IssueDate    string `json:"issue_date"`
	Status       string `json:"status"`
	Total        string `json:"total"`
	Allocated    string `json:"allocated"`
	Unallocated  string `json:"unallocated"`
	Reference    string `json:"reference"`
	Memo         string `json:"memo"`
	SourceID     string `json:"source_id"`
	SourceNumber string `json:"source_number"`
}

// creditList is the credit note list; its balance is the unused amount.
var creditList = bizdoc.Spec{
	From: `ar.credits d LEFT JOIN parties.parties p ON p.id = d.contact_id
	       LEFT JOIN ar.invoices src ON src.id = d.source_id
	       LEFT JOIN LATERAL (SELECT COALESCE(sum(amount), 0) AS amt FROM ar.credit_allocations
	                          WHERE credit_id = d.id) al ON true`,
	Select: `d.id::text, d.credit_no, COALESCE(d.contact_id::text,''), COALESCE(p.name,''), d.currency,
	         d.issue_date::text, d.status, d.total::text, al.amt::text, (d.total - al.amt)::text,
	         d.reference, d.memo, COALESCE(d.source_id::text,''), COALESCE(src.invoice_no,'')`,
	ID: "d.credit_no", Date: "d.issue_date", Party: "d.contact_id", Currency: "d.currency",
	Total: "d.total", Balance: "(d.total - al.amt)", Status: "d.status",
	Search: []string{"d.credit_no", "p.name", "d.memo", "d.reference", "src.invoice_no"},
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
	err := rows.Scan(&it.ID, &it.CreditNo, &it.ContactID, &it.ContactName, &it.Currency, &it.IssueDate,
		&it.Status, &it.Total, &it.Allocated, &it.Unallocated, &it.Reference, &it.Memo,
		&it.SourceID, &it.SourceNumber)
	return it, err
}

func (s *Server) listCredits(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeList(w, req, s.db, "ar", Settle, creditList, scanCredit)
}

// creditDetail is the credit note for the detail view: like an invoice,
// with no due date and "paid" = allocated.
var creditDetail = bizdoc.DocSpec{
	Docs: "ar.credits", Lines: "ar.credit_lines", LineFK: "credit_id", Taxes: "ar.credit_taxes",
	NumberCol: "credit_no", PartyCol: "contact_id", DateCol: "issue_date", RefCol: "reference",
	NumberKey: "credit_no", PartyKey: "contact_id", PartyName: "contact_name", DateKey: "issue_date", RefKey: "reference",
	DueSQL:     "NULL::date",
	PaidSQL:    "(SELECT COALESCE(sum(amount), 0) FROM ar.credit_allocations WHERE credit_id = d.id)",
	SourceDocs: map[string][2]string{"invoice": {"ar.invoices", "invoice_no"}},
}

func (s *Server) getCredit(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeDoc(w, req, s.db, "ar", Settle, func(ctx context.Context, tx platform.Tx, id string) (map[string]any, error) {
		out, err := bizdoc.DocDetail(ctx, tx, creditDetail, "d.status", id)
		if err != nil {
			return nil, err
		}
		creditFields(out)
		out["allocations"], err = settle.List(ctx, tx, CreditSettle, id, "")
		return out, err
	})
}

// creditFields renames the invoice-shaped amounts of a credit note detail:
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
	CreditNo          string     `json:"credit_no"`
	ContinueNumbering bool       `json:"continue_numbering"`
	ContactID         string     `json:"contact_id"`
	Currency          string     `json:"currency"`
	IssueDate         string     `json:"issue_date"`
	IdemKey           string     `json:"idempotency_key"`
	Reference         string     `json:"reference"`
	Memo              string     `json:"memo"`
	SourceID          string     `json:"source_id"`
	Lines             []lineJSON `json:"lines"`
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
	lines := make([]InvoiceLineInput, 0, len(body.Lines))
	for _, l := range body.Lines {
		lines = append(lines, InvoiceLineInput{AccountCode: l.AccountCode, Description: l.Description,
			Qty: mustMoney(l.Qty), UnitPrice: mustMoney(l.UnitPrice), TaxCodeID: l.TaxCodeID,
			SourceLineID: l.SourceLineID})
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
			CreditNo: body.CreditNo, ContinueNumbering: body.ContinueNumbering, ContactID: body.ContactID, Currency: body.Currency,
			IssueDate: platform.Date(body.IssueDate), IdemKey: body.IdemKey, Lines: lines,
			Reference: body.Reference, Memo: body.Memo, SourceID: body.SourceID, Rate: rate,
		})
		return e
	})
	if err != nil {
		if status, code, msg, ok := bizdoc.HTTPError("ar", err); ok {
			writeErr(w, status, code, msg)
			return
		}
		if _, ok := settle.AsError(err); ok {
			status, code, msg := settle.HTTPError(CreditSettle, err)
			writeErr(w, status, code, msg)
			return
		}
		writeErr(w, http.StatusUnprocessableEntity, "ar.post_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) voidHandler(void func(context.Context, platform.Tx, string, string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		bizdoc.ServeVoid(w, req, s.db, "ar", Settle, void)
	}
}

func (s *Server) glHandler(table string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		bizdoc.ServeGL(w, req, s.db, "ar", Settle, table)
	}
}

func (s *Server) settings(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeSettings(w, req, s.db, Settle, Settings)
}
