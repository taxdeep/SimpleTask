// Package ar exposes the AR module's HTTP routes: invoice and receipt
// posting. Mounted under /api/c/{companyID}/ar.
package ar

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/modules/settle"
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
		r.Post("/receipts", s.postReceipt)
		r.Get("/receipts", s.listReceipts)
		// Allocation (核销): GET /allocations, POST /receipts/{id}/allocations,
		// DELETE /allocations/{id}.
		settle.Mount(r, s.db, Settle, "receipts")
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
}

func (s *Server) listInvoices(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	out := make([]InvoiceListItem, 0)
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		rows, err := tx.QueryContext(req.Context(), `
			SELECT i.id::text, i.invoice_no, COALESCE(i.contact_id::text,''), COALESCE(p.name,''), i.currency,
			       i.issue_date::text, COALESCE(i.due_date::text,''),
			       `+settle.DisplayStatusSQL("i")+`, i.total::text, i.amount_paid::text
			FROM ar.invoices i
			LEFT JOIN parties.parties p ON p.id = i.contact_id
			WHERE i.company_id = $1
			ORDER BY i.issue_date DESC, i.invoice_no DESC`, string(companyID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it InvoiceListItem
			var total, paid string
			if err := rows.Scan(&it.ID, &it.InvoiceNo, &it.ContactID, &it.ContactName, &it.Currency,
				&it.IssueDate, &it.DueDate, &it.Status, &total, &paid); err != nil {
				return err
			}
			it.Total = total
			it.AmountPaid = paid
			it.Balance = balanceOf(total, paid)
			out = append(out, it)
		}
		return rows.Err()
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ar.list_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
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
}

func (s *Server) listReceipts(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	out := make([]ReceiptListItem, 0)
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		rows, err := tx.QueryContext(req.Context(), `
			SELECT p.id::text, p.payment_no, COALESCE(p.contact_id::text,''), COALESCE(pt.name,''), p.currency,
			       p.payment_date::text, p.status, p.amount::text,
			       COALESCE(a.allocated, 0)::text, (p.amount - COALESCE(a.allocated, 0))::text
			FROM ar.payments p
			LEFT JOIN parties.parties pt ON pt.id = p.contact_id
			LEFT JOIN LATERAL (SELECT sum(amount) AS allocated FROM ar.payment_allocations
			                   WHERE payment_id = p.id) a ON true
			WHERE p.company_id = $1
			ORDER BY p.payment_date DESC, p.payment_no DESC`, string(companyID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it ReceiptListItem
			if err := rows.Scan(&it.ID, &it.PaymentNo, &it.ContactID, &it.ContactName, &it.Currency,
				&it.PaymentDate, &it.Status, &it.Amount, &it.Allocated, &it.Unallocated); err != nil {
				return err
			}
			out = append(out, it)
		}
		return rows.Err()
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ar.list_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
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
}

type invoiceJSON struct {
	InvoiceNo string     `json:"invoice_no"`
	ContactID string     `json:"contact_id"`
	Currency  string     `json:"currency"`
	IssueDate string     `json:"issue_date"`
	DueDate   string     `json:"due_date"`
	IdemKey   string     `json:"idempotency_key"`
	Lines     []lineJSON `json:"lines"`
}

func (s *Server) postInvoice(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body invoiceJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	lines := make([]InvoiceLineInput, 0, len(body.Lines))
	for _, l := range body.Lines {
		lines = append(lines, InvoiceLineInput{
			AccountCode: l.AccountCode,
			Description: l.Description,
			Qty:         mustMoney(l.Qty),
			UnitPrice:   mustMoney(l.UnitPrice),
			TaxCodeID:   l.TaxCodeID,
		})
	}
	var out Invoice
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		out, err = s.svc.PostInvoice(req.Context(), tx, InvoiceInput{
			InvoiceNo: body.InvoiceNo,
			ContactID: body.ContactID,
			Currency:  body.Currency,
			IssueDate: platform.Date(body.IssueDate),
			DueDate:   platform.Date(body.DueDate),
			IdemKey:   body.IdemKey,
			Lines:     lines,
		})
		return err
	})
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "ar.post_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

type receiptJSON struct {
	PaymentNo   string `json:"payment_no"`
	ContactID   string `json:"contact_id"`
	Currency    string `json:"currency"`
	PaymentDate string `json:"payment_date"`
	Amount      string `json:"amount"`
	InvoiceID   string `json:"invoice_id"`
	Allocations []struct {
		DocID  string `json:"doc_id"`
		Amount string `json:"amount"`
	} `json:"allocations"`
	IdemKey string `json:"idempotency_key"`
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
	var out Payment
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		out, err = s.svc.RecordReceipt(req.Context(), tx, PaymentInput{
			PaymentNo:   body.PaymentNo,
			ContactID:   body.ContactID,
			Currency:    body.Currency,
			PaymentDate: platform.Date(body.PaymentDate),
			Amount:      mustMoney(body.Amount),
			InvoiceID:   body.InvoiceID,
			Allocations: allocs,
			IdemKey:     body.IdemKey,
		})
		return err
	})
	if err != nil {
		if _, ok := settle.AsError(err); ok {
			status, code, msg := settle.HTTPError(Settle, err)
			writeErr(w, status, code, msg)
			return
		}
		writeErr(w, http.StatusUnprocessableEntity, "ar.receipt_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, out)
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
