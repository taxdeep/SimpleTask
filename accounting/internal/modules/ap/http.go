// Package ap exposes the AP module's HTTP routes: bill and payment
// posting. Mounted under /api/c/{companyID}/ap.
package ap

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/modules/settle"
)

// Server holds the AP service and the transaction entry point.
type Server struct {
	svc *Service
	db  *platform.DB
}

// NewServer constructs the AP HTTP server.
func NewServer(svc *Service, db *platform.DB) *Server {
	return &Server{svc: svc, db: db}
}

// Register mounts the AP routes under /api/c/{companyID}/ap.
func (s *Server) Register(r chi.Router) {
	r.Route("/api/c/{companyID}/ap", func(r chi.Router) {
		r.Post("/bills", s.postBill)
		r.Get("/bills", s.listBills)
		r.Post("/payments", s.postPayment)
		r.Get("/payments", s.listPayments)
		// Allocation (核销): GET /allocations, POST /payments/{id}/allocations,
		// DELETE /allocations/{id}.
		settle.Mount(r, s.db, Settle, "payments")
	})
}

// BillListItem is one row of the AP bill list.
type BillListItem struct {
	ID         string `json:"id"`
	BillNo     string `json:"bill_no"`
	VendorID   string `json:"vendor_id"`
	VendorName string `json:"vendor_name"`
	Currency   string `json:"currency"`
	BillDate   string `json:"bill_date"`
	DueDate    string `json:"due_date"`
	Status     string `json:"status"`
	Total      string `json:"total"`
	AmountPaid string `json:"amount_paid"`
	Balance    string `json:"balance"`
}

func (s *Server) listBills(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	out := make([]BillListItem, 0)
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		rows, err := tx.QueryContext(req.Context(), `
			SELECT b.id::text, b.bill_no, COALESCE(b.vendor_id::text,''), COALESCE(p.name,''), b.currency,
			       b.bill_date::text, COALESCE(b.due_date::text,''),
			       `+settle.DisplayStatusSQL("b")+`, b.total::text, b.amount_paid::text
			FROM ap.bills b
			LEFT JOIN parties.parties p ON p.id = b.vendor_id
			WHERE b.company_id = $1
			ORDER BY b.bill_date DESC, b.bill_no DESC`, string(companyID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it BillListItem
			var total, paid string
			if err := rows.Scan(&it.ID, &it.BillNo, &it.VendorID, &it.VendorName, &it.Currency,
				&it.BillDate, &it.DueDate, &it.Status, &total, &paid); err != nil {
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
		writeErr(w, http.StatusInternalServerError, "ap.list_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// PaymentListItem is one row of the AP payment list.
type PaymentListItem struct {
	ID          string `json:"id"`
	PaymentNo   string `json:"payment_no"`
	VendorID    string `json:"vendor_id"`
	VendorName  string `json:"vendor_name"`
	Currency    string `json:"currency"`
	PaymentDate string `json:"payment_date"`
	Status      string `json:"status"`
	Amount      string `json:"amount"`
	// Allocated / Unallocated: how much is applied to bills, and what is
	// left as a vendor prepayment.
	Allocated   string `json:"allocated"`
	Unallocated string `json:"unallocated"`
}

func (s *Server) listPayments(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	out := make([]PaymentListItem, 0)
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		rows, err := tx.QueryContext(req.Context(), `
			SELECT p.id::text, p.payment_no, COALESCE(p.vendor_id::text,''), COALESCE(pt.name,''), p.currency,
			       p.payment_date::text, p.status, p.amount::text,
			       COALESCE(a.allocated, 0)::text, (p.amount - COALESCE(a.allocated, 0))::text
			FROM ap.payments p
			LEFT JOIN parties.parties pt ON pt.id = p.vendor_id
			LEFT JOIN LATERAL (SELECT sum(amount) AS allocated FROM ap.payment_allocations
			                   WHERE payment_id = p.id) a ON true
			WHERE p.company_id = $1
			ORDER BY p.payment_date DESC, p.payment_no DESC`, string(companyID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it PaymentListItem
			if err := rows.Scan(&it.ID, &it.PaymentNo, &it.VendorID, &it.VendorName, &it.Currency,
				&it.PaymentDate, &it.Status, &it.Amount, &it.Allocated, &it.Unallocated); err != nil {
				return err
			}
			out = append(out, it)
		}
		return rows.Err()
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ap.list_failed", err.Error())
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

type billLineJSON struct {
	AccountCode string `json:"account_code"`
	Description string `json:"description"`
	Qty         string `json:"qty"`
	UnitPrice   string `json:"unit_price"`
	TaxCodeID   string `json:"tax_code_id"`
}

type billJSON struct {
	BillNo   string         `json:"bill_no"`
	VendorID string         `json:"vendor_id"`
	Currency string         `json:"currency"`
	BillDate string         `json:"bill_date"`
	DueDate  string         `json:"due_date"`
	IdemKey  string         `json:"idempotency_key"`
	Lines    []billLineJSON `json:"lines"`
}

func (s *Server) postBill(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body billJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	lines := make([]BillLineInput, 0, len(body.Lines))
	for _, l := range body.Lines {
		lines = append(lines, BillLineInput{
			AccountCode: l.AccountCode,
			Description: l.Description,
			Qty:         mustMoney(l.Qty),
			UnitPrice:   mustMoney(l.UnitPrice),
			TaxCodeID:   l.TaxCodeID,
		})
	}
	var out Bill
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		out, err = s.svc.PostBill(req.Context(), tx, BillInput{
			BillNo:   body.BillNo,
			VendorID: body.VendorID,
			Currency: body.Currency,
			BillDate: platform.Date(body.BillDate),
			DueDate:  platform.Date(body.DueDate),
			IdemKey:  body.IdemKey,
			Lines:    lines,
		})
		return err
	})
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "ap.post_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

type paymentJSON struct {
	PaymentNo   string `json:"payment_no"`
	VendorID    string `json:"vendor_id"`
	Currency    string `json:"currency"`
	PaymentDate string `json:"payment_date"`
	Amount      string `json:"amount"`
	BillID      string `json:"bill_id"`
	Allocations []struct {
		DocID  string `json:"doc_id"`
		Amount string `json:"amount"`
	} `json:"allocations"`
	IdemKey string `json:"idempotency_key"`
}

func (s *Server) postPayment(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body paymentJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	allocs := make([]settle.Item, 0, len(body.Allocations))
	for _, a := range body.Allocations {
		m, ok := platform.NewMoneyFromString(a.Amount)
		if !ok {
			writeErr(w, http.StatusUnprocessableEntity, "ap.alloc.bad_amount", "invalid allocation amount "+a.Amount)
			return
		}
		allocs = append(allocs, settle.Item{DocID: a.DocID, Amount: m})
	}
	var out Payment
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		out, err = s.svc.RecordPayment(req.Context(), tx, PaymentInput{
			PaymentNo:   body.PaymentNo,
			VendorID:    body.VendorID,
			Currency:    body.Currency,
			PaymentDate: platform.Date(body.PaymentDate),
			Amount:      mustMoney(body.Amount),
			BillID:      body.BillID,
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
		writeErr(w, http.StatusUnprocessableEntity, "ap.payment_failed", err.Error())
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
