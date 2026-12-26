// Package ar exposes the AR module's HTTP routes: invoice and receipt
// posting. Mounted under /api/c/{companyID}/ar.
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

// Server holds the AR service and the transaction entry point.
type Server struct {
	svc *Service
	db  *platform.DB
}

// NewServer constructs the AR HTTP server.
func NewServer(svc *Service, db *platform.DB) *Server {
	return &Server{svc: svc, db: db}
}

// Register mounts the AR routes under /api/c/{companyID}/ar.
func (s *Server) Register(r chi.Router) {
	r.Route("/api/c/{companyID}/ar", func(r chi.Router) {
		r.Post("/invoices", s.postInvoice)
		r.Get("/invoices", s.listInvoices)
		r.Get("/invoices/{id}", s.getInvoice)
		r.Post("/receipts", s.postReceipt)
		r.Get("/receipts", s.listReceipts)
		r.Get("/receipts/{id}", s.getReceipt)
		r.Get("/next-number", s.nextNumber)
		r.Get("/customers", s.listCustomers)
		r.Get("/customers/{id}/summary", s.customerSummary)
		r.Get("/statements", s.listStatements)
		r.Get("/statements/{id}", s.getStatement)
		r.Post("/credits", s.postCredit)
		r.Get("/credits", s.listCredits)
		r.Get("/credits/{id}", s.getCredit)
		// Void (BL-01 §2.5) and the gl entries of a document (§2.10).
		r.Post("/invoices/{id}/void", s.voidHandler(s.svc.VoidInvoice))
		r.Post("/receipts/{id}/void", s.voidHandler(s.svc.VoidReceipt))
		r.Post("/credits/{id}/void", s.voidHandler(s.svc.VoidCredit))
		r.Get("/invoices/{id}/gl", s.glHandler("ar.invoices"))
		r.Get("/receipts/{id}/gl", s.glHandler("ar.payments"))
		r.Get("/credits/{id}/gl", s.glHandler("ar.credits"))
		r.Get("/settings", s.settings)
		r.Put("/settings", s.settings)
		// Allocation (核销): GET /allocations?payment_id|credit_id|doc_id,
		// POST /receipts/{id}/allocations, POST /credits/{id}/allocations,
		// DELETE /allocations/{id}.
		settle.Mount(r, s.db, s.svc.eng.GL().Poster(), Settle, "receipts", creditSource)
	})
}

// InvoiceListItem is one row of the AR invoice list.
type InvoiceListItem struct {
	ID          string `json:"id"`
	InvoiceNo   string `json:"invoice_no"`
	ContactID   string `json:"contact_id"`
	ContactName string `json:"contact_name"`
	Currency    string `json:"currency"`
	IssueDate   string `json:"issue_date"`
	DueDate     string `json:"due_date"`
	Status      string `json:"status"`
	Total       string `json:"total"`
	AmountPaid  string `json:"amount_paid"`
	Balance     string `json:"balance"`
	Reference   string `json:"reference"`
	Memo        string `json:"memo"`
}

// invoiceList is the AR invoice list (BL-01 §2.1).
var invoiceList = bizdoc.Spec{
	From: "ar.invoices d LEFT JOIN parties.parties p ON p.id = d.contact_id",
	Select: `d.id::text, d.invoice_no, COALESCE(d.contact_id::text,''), COALESCE(p.name,''), d.currency,
	         d.issue_date::text, COALESCE(d.due_date::text,''), ` + settle.DisplayStatusSQL("d") + `,
	         d.total::text, d.amount_paid::text, d.reference, d.memo`,
	ID: "d.invoice_no", Date: "d.issue_date", Due: "d.due_date", Party: "d.contact_id", Currency: "d.currency",
	Total: "d.total", Balance: "(d.total - d.amount_paid)", Status: settle.DisplayStatusSQL("d"),
	Search: []string{"d.invoice_no", "p.name", "d.memo", "d.reference"},
	Sorts: map[string]string{"date": "d.issue_date", "number": "d.invoice_no", "due": "d.due_date",
		"total": "d.total", "balance": "(d.total - d.amount_paid)", "party": "lower(p.name)"},
	SortDef:   "-date",
	Statuses:  []string{"posted", "partial", "paid", "void"},
	Derived:   map[string]string{"overdue": "d.status <> 'void' AND d.due_date < current_date AND d.total > d.amount_paid"},
	VoidValue: "void",
}

func scanInvoice(rows *sql.Rows) (InvoiceListItem, error) {
	var it InvoiceListItem
	err := rows.Scan(&it.ID, &it.InvoiceNo, &it.ContactID, &it.ContactName, &it.Currency,
		&it.IssueDate, &it.DueDate, &it.Status, &it.Total, &it.AmountPaid, &it.Reference, &it.Memo)
	it.Balance = balanceOf(it.Total, it.AmountPaid)
	return it, err
}

// ReceiptListItem is one row of the AR receipt list.
type ReceiptListItem struct {
	ID          string `json:"id"`
	PaymentNo   string `json:"payment_no"`
	ContactID   string `json:"contact_id"`
	ContactName string `json:"contact_name"`
	Currency    string `json:"currency"`
	PaymentDate string `json:"payment_date"`
	Status      string `json:"status"`
	Amount      string `json:"amount"`
	// Allocated / Unallocated: how much is applied to invoices, and what is
	// left as unapplied cash (customer credit).
	Allocated   string `json:"allocated"`
	Unallocated string `json:"unallocated"`
	AccountCode string `json:"account_code"`
	Reference   string `json:"reference"`
	Method      string `json:"method"`
	Memo        string `json:"memo"`
}

// receiptList is the AR receipt list (BL-01 §2.1). Its balance is the
// unallocated amount.
var receiptList = bizdoc.Spec{
	From: `ar.payments d LEFT JOIN parties.parties p ON p.id = d.contact_id
	       LEFT JOIN LATERAL (SELECT COALESCE(sum(amount), 0) AS amt FROM ar.payment_allocations
	                          WHERE payment_id = d.id) al ON true`,
	Select: `d.id::text, d.payment_no, COALESCE(d.contact_id::text,''), COALESCE(p.name,''), d.currency,
	         d.payment_date::text, d.status, d.amount::text, al.amt::text, (d.amount - al.amt)::text,
	         d.account_code, d.reference, d.method, d.memo`,
	ID: "d.payment_no", Date: "d.payment_date", Party: "d.contact_id", Currency: "d.currency",
	Total: "d.amount", Balance: "(d.amount - al.amt)", Status: "d.status",
	Search: []string{"d.payment_no", "p.name", "d.memo", "d.reference"},
	Sorts: map[string]string{"date": "d.payment_date", "number": "d.payment_no", "total": "d.amount",
		"balance": "(d.amount - al.amt)", "party": "lower(p.name)"},
	SortDef:  "-date",
	Statuses: []string{"posted", "void"},
	Derived: map[string]string{
		"unallocated": "d.status <> 'void' AND d.amount > al.amt",
		"allocated":   "d.status <> 'void' AND d.amount = al.amt",
	},
	VoidValue: "void",
}

func scanReceipt(rows *sql.Rows) (ReceiptListItem, error) {
	var it ReceiptListItem
	err := rows.Scan(&it.ID, &it.PaymentNo, &it.ContactID, &it.ContactName, &it.Currency,
		&it.PaymentDate, &it.Status, &it.Amount, &it.Allocated, &it.Unallocated,
		&it.AccountCode, &it.Reference, &it.Method, &it.Memo)
	return it, err
}

func (s *Server) listInvoices(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeList(w, req, s.db, "ar", Settle, invoiceList, scanInvoice)
}

func (s *Server) listReceipts(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeList(w, req, s.db, "ar", Settle, receiptList, scanReceipt)
}

// invoiceDetail is the AR invoice for the detail view (BL-01 §2.2).
var invoiceDetail = bizdoc.DocSpec{
	Docs: "ar.invoices", Lines: "ar.invoice_lines", LineFK: "invoice_id", Taxes: "ar.invoice_taxes",
	NumberCol: "invoice_no", PartyCol: "contact_id", DateCol: "issue_date", RefCol: "reference",
	NumberKey: "invoice_no", PartyKey: "contact_id", PartyName: "contact_name", DateKey: "issue_date", RefKey: "reference",
}

func (s *Server) getInvoice(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeDoc(w, req, s.db, "ar", Settle, func(ctx context.Context, tx platform.Tx, id string) (map[string]any, error) {
		out, err := bizdoc.DocDetail(ctx, tx, invoiceDetail, settle.DisplayStatusSQL("d"), id)
		if err != nil {
			return nil, err
		}
		out["allocations"], err = settle.ListForDoc(ctx, tx, allocSources, id)
		return out, err
	})
}

var receiptDetail = bizdoc.PaymentSpec{
	Payments: "ar.payments", Allocs: "ar.payment_allocations", PartyCol: "contact_id",
	PartyKey: "contact_id", PartyName: "contact_name",
}

func (s *Server) getReceipt(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeDoc(w, req, s.db, "ar", Settle, func(ctx context.Context, tx platform.Tx, id string) (map[string]any, error) {
		out, err := bizdoc.PaymentDetail(ctx, tx, receiptDetail, id)
		if err != nil {
			return nil, err
		}
		out["allocations"], err = settle.List(ctx, tx, Settle, id, "")
		return out, err
	})
}

func (s *Server) nextNumber(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeNextNumber(w, req, s.db, "ar", Settle, Numbers)
}

// customers is AR's side of the parties (BL-01 §2.8).
var customers = bizdoc.PartySpec{
	Types: []string{"customer", "both"},
	Docs:  "ar.invoices", DocParty: "contact_id", DocNo: "invoice_no", DocDate: "issue_date",
	Payments: "ar.payments", PayParty: "contact_id", Allocs: "ar.payment_allocations",
	Credits: "ar.credits", CreditParty: "contact_id", CreditAllocs: "ar.credit_allocations",
}

// listCustomers: GET /customers — customers with balance and overdue.
func (s *Server) listCustomers(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeParties(w, req, s.db, "ar", Settle, customers)
}

// customerSummary: GET /customers/{id}/summary?as_of=.
func (s *Server) customerSummary(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeSummary(w, req, s.db, "ar", Settle, customers)
}

func balanceOf(total, paid string) string {
	t, ok1 := platform.NewMoneyFromString(total)
	p, ok2 := platform.NewMoneyFromString(paid)
	if !ok1 || !ok2 {
		return total
	}
	return t.Sub(p).String()
}

type lineJSON struct {
	AccountCode string `json:"account_code"`
	Description string `json:"description"`
	Qty         string `json:"qty"`
	UnitPrice   string `json:"unit_price"`
	TaxCodeID   string `json:"tax_code_id"`
	// SourceLineID is the converted-from document line (optional).
	SourceLineID string `json:"source_line_id"`
}

type invoiceJSON struct {
	InvoiceNo         string     `json:"invoice_no"`
	ContinueNumbering bool       `json:"continue_numbering"`
	ContactID         string     `json:"contact_id"`
	Currency          string     `json:"currency"`
	IssueDate         string     `json:"issue_date"`
	DueDate           string     `json:"due_date"`
	IdemKey           string     `json:"idempotency_key"`
	Lines             []lineJSON `json:"lines"`
	// Optional (BL-01 §2.1); old callers omit them.
	Reference  string `json:"reference"`
	Memo       string `json:"memo"`
	SourceType string `json:"source_type"`
	SourceID   string `json:"source_id"`
	// ExchangeRate is the rate of a foreign document; "" is the day's own.
	ExchangeRate string `json:"exchange_rate"`
}

func (s *Server) postInvoice(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body invoiceJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	lines, err := lineInputs(body.Lines)
	if err != nil {
		bizdoc.Fail(w, "ar", Settle, err, "ar.post_failed")
		return
	}
	rate, err := bizdoc.ParseRate(body.ExchangeRate)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "gl.bad_rate", err.Error())
		return
	}
	var out Invoice
	err = s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		out, err = s.svc.PostInvoice(req.Context(), tx, InvoiceInput{
			InvoiceNo:         body.InvoiceNo,
			ContinueNumbering: body.ContinueNumbering,
			ContactID:         body.ContactID,
			Currency:          body.Currency,
			IssueDate:         platform.Date(body.IssueDate),
			DueDate:           platform.Date(body.DueDate),
			IdemKey:           body.IdemKey,
			Lines:             lines,

			Rate:       rate,
			Reference:  body.Reference,
			Memo:       body.Memo,
			SourceType: body.SourceType,
			SourceID:   body.SourceID,
		})
		return err
	})
	if err != nil {
		if status, code, msg, ok := bizdoc.HTTPError("ar", err); ok {
			writeErr(w, status, code, msg)
			return
		}
		writeErr(w, http.StatusUnprocessableEntity, "ar.post_failed", err.Error())
		return
	}
	writeJSON(w, created(out.Replayed), out)
}

type receiptJSON struct {
	PaymentNo         string `json:"payment_no"`
	ContinueNumbering bool   `json:"continue_numbering"`
	ContactID         string `json:"contact_id"`
	Currency          string `json:"currency"`
	PaymentDate       string `json:"payment_date"`
	Amount            string `json:"amount"`
	InvoiceID         string `json:"invoice_id"`
	Allocations       []struct {
		DocID  string `json:"doc_id"`
		Amount string `json:"amount"`
	} `json:"allocations"`
	IdemKey string `json:"idempotency_key"`
	// CreditApplications apply credit notes to invoices in the same
	// transaction (BL-01 §2.9); with amount 0 nothing else happens.
	CreditApplications []struct {
		CreditID string `json:"credit_id"`
		DocID    string `json:"doc_id"`
		Amount   string `json:"amount"`
		// What the credit had left when the user looked; optional.
		Expected string `json:"expected_unallocated"`
	} `json:"credit_applications"`
	// Optional (BL-01 §2.9): account_code defaults to the settings' bank account (1000).
	AccountCode string `json:"account_code"`
	Reference   string `json:"reference"`
	Method      string `json:"method"`
	Memo        string `json:"memo"`
	// ExchangeRate is the rate of a foreign document; "" is the day's own.
	ExchangeRate string `json:"exchange_rate"`
}

func (s *Server) postReceipt(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body receiptJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	allocs := make([]settle.Item, 0, len(body.Allocations))
	for _, a := range body.Allocations {
		m, ok := platform.NewMoneyFromString(a.Amount)
		if !ok {
			writeErr(w, http.StatusUnprocessableEntity, "ar.alloc.bad_amount", "invalid allocation amount "+a.Amount)
			return
		}
		allocs = append(allocs, settle.Item{DocID: a.DocID, Amount: m})
	}
	apps := make([]CreditApplication, 0, len(body.CreditApplications))
	for _, a := range body.CreditApplications {
		m, ok := platform.NewMoneyFromString(a.Amount)
		if !ok {
			writeErr(w, http.StatusUnprocessableEntity, "ar.alloc.bad_amount", "invalid credit application amount "+a.Amount)
			return
		}
		expected, ok := settle.Expected(a.Expected)
		if !ok {
			writeErr(w, http.StatusUnprocessableEntity, "ar.alloc.bad_amount", "invalid expected amount "+a.Expected)
			return
		}
		apps = append(apps, CreditApplication{CreditID: a.CreditID, DocID: a.DocID, Amount: m, Expected: expected})
	}
	if body.Amount == "" && len(apps) > 0 {
		body.Amount = "0"
	}
	rate, err := bizdoc.ParseRate(body.ExchangeRate)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "gl.bad_rate", err.Error())
		return
	}
	var out Payment
	err = s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		out, err = s.svc.RecordReceipt(req.Context(), tx, PaymentInput{
			PaymentNo:         body.PaymentNo,
			ContinueNumbering: body.ContinueNumbering,
			ContactID:         body.ContactID,
			Currency:          body.Currency,
			PaymentDate:       platform.Date(body.PaymentDate),
			Amount:            mustMoney(body.Amount),
			InvoiceID:         body.InvoiceID,
			Allocations:       allocs,
			IdemKey:           body.IdemKey,
			AccountCode:       body.AccountCode,
			Reference:         body.Reference,
			Method:            body.Method,
			Rate:              rate,
			Memo:              body.Memo,

			CreditApplications: apps,
		})
		return err
	})
	if err != nil {
		if status, code, msg, ok := bizdoc.HTTPError("ar", err); ok {
			writeErr(w, status, code, msg)
			return
		}
		if _, ok := settle.AsError(err); ok {
			status, code, msg := settle.HTTPError(Settle, err)
			writeErr(w, status, code, msg)
			return
		}
		writeErr(w, http.StatusUnprocessableEntity, "ar.receipt_failed", err.Error())
		return
	}
	writeJSON(w, created(out.Replayed), out)
}

// lineInputs decodes document lines; a quantity or price that is not a number
// is refused.
func lineInputs(in []lineJSON) ([]InvoiceLineInput, error) {
	out := make([]InvoiceLineInput, len(in))
	for i, l := range in {
		qty, err := bizdoc.LineNumber(i+1, l.Qty)
		if err != nil {
			return nil, err
		}
		price, err := bizdoc.LineNumber(i+1, l.UnitPrice)
		if err != nil {
			return nil, err
		}
		out[i] = InvoiceLineInput{AccountCode: l.AccountCode, Description: l.Description, Qty: qty, UnitPrice: price,
			TaxCodeID: l.TaxCodeID, SourceLineID: l.SourceLineID}
	}
	return out, nil
}

// created is 201, or 200 for a document an earlier request already made.
func created(replayed bool) int {
	if replayed {
		return http.StatusOK
	}
	return http.StatusCreated
}

func mustMoney(s string) platform.Money {
	m, ok := platform.NewMoneyFromString(s)
	if !ok {
		return platform.ZeroMoney()
	}
	return m
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"code": code, "message": msg})
}
