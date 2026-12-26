// Package ap exposes the AP module's HTTP routes: bill and payment
// posting. Mounted under /api/c/{companyID}/ap.
package ap

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"citus/core/contracts"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/settle"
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
		r.Get("/bills/{id}", s.getBill)
		r.Post("/payments", s.postPayment)
		r.Get("/payments", s.listPayments)
		r.Get("/payments/{id}", s.getPayment)
		r.Get("/next-number", s.nextNumber)
		r.Get("/vendors", s.listVendors)
		r.Get("/vendors/{id}/summary", s.vendorSummary)
		r.Post("/credits", s.postCredit)
		r.Get("/credits", s.listCredits)
		r.Get("/credits/{id}", s.getCredit)
		// Void (BL-01 §2.5) and the gl entries of a document (§2.10).
		r.Post("/bills/{id}/void", s.voidHandler(s.svc.VoidBill))
		r.Post("/payments/{id}/void", s.voidHandler(s.svc.VoidPayment))
		r.Post("/credits/{id}/void", s.voidHandler(s.svc.VoidCredit))
		r.Get("/bills/{id}/gl", s.glHandler("ap.bills"))
		r.Get("/payments/{id}/gl", s.glHandler("ap.payments"))
		r.Get("/credits/{id}/gl", s.glHandler("ap.credits"))
		r.Get("/settings", s.settings)
		r.Put("/settings", s.settings)
		// Allocation (核销): GET /allocations?payment_id|credit_id|doc_id,
		// POST /payments/{id}/allocations, POST /credits/{id}/allocations,
		// DELETE /allocations/{id}.
		settle.Mount(r, s.db, s.svc.eng.GL().Poster(), Settle, "payments", creditSource)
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
	VendorRef  string `json:"vendor_ref"`
	Memo       string `json:"memo"`
}

// billList is the AP bill list (BL-01 §2.1).
var billList = bizdoc.Spec{
	From: "ap.bills d LEFT JOIN parties.parties p ON p.id = d.vendor_id",
	Select: `d.id::text, d.bill_no, COALESCE(d.vendor_id::text,''), COALESCE(p.name,''), d.currency,
	         d.bill_date::text, COALESCE(d.due_date::text,''), ` + settle.DisplayStatusSQL("d") + `,
	         d.total::text, d.amount_paid::text, d.vendor_ref, d.memo`,
	ID: "d.bill_no", Date: "d.bill_date", Due: "d.due_date", Party: "d.vendor_id", Currency: "d.currency",
	Total: "d.total", Balance: "(d.total - d.amount_paid)", Status: settle.DisplayStatusSQL("d"),
	Search: []string{"d.bill_no", "p.name", "d.memo", "d.vendor_ref"},
	Sorts: map[string]string{"date": "d.bill_date", "number": "d.bill_no", "due": "d.due_date",
		"total": "d.total", "balance": "(d.total - d.amount_paid)", "party": "lower(p.name)"},
	SortDef:   "-date",
	Statuses:  []string{"posted", "partial", "paid", "void"},
	Derived:   map[string]string{"overdue": "d.status <> 'void' AND d.due_date < current_date AND d.total > d.amount_paid"},
	VoidValue: "void",
}

func scanBill(rows *sql.Rows) (BillListItem, error) {
	var it BillListItem
	err := rows.Scan(&it.ID, &it.BillNo, &it.VendorID, &it.VendorName, &it.Currency,
		&it.BillDate, &it.DueDate, &it.Status, &it.Total, &it.AmountPaid, &it.VendorRef, &it.Memo)
	it.Balance = balanceOf(it.Total, it.AmountPaid)
	return it, err
}

func (s *Server) listBills(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeList(w, req, s.db, "ap", Settle, billList, scanBill)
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
	AccountCode string `json:"account_code"`
	Reference   string `json:"reference"`
	Method      string `json:"method"`
	Memo        string `json:"memo"`
}

// paymentList is the AP payment list (BL-01 §2.1). Its balance is the
// unallocated amount.
var paymentList = bizdoc.Spec{
	From: `ap.payments d LEFT JOIN parties.parties p ON p.id = d.vendor_id
	       LEFT JOIN LATERAL (SELECT COALESCE(sum(amount), 0) AS amt FROM ap.payment_allocations
	                          WHERE payment_id = d.id) al ON true`,
	Select: `d.id::text, d.payment_no, COALESCE(d.vendor_id::text,''), COALESCE(p.name,''), d.currency,
	         d.payment_date::text, d.status, d.amount::text, al.amt::text, (d.amount - al.amt)::text,
	         d.account_code, d.reference, d.method, d.memo`,
	ID: "d.payment_no", Date: "d.payment_date", Party: "d.vendor_id", Currency: "d.currency",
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

func scanPayment(rows *sql.Rows) (PaymentListItem, error) {
	var it PaymentListItem
	err := rows.Scan(&it.ID, &it.PaymentNo, &it.VendorID, &it.VendorName, &it.Currency,
		&it.PaymentDate, &it.Status, &it.Amount, &it.Allocated, &it.Unallocated,
		&it.AccountCode, &it.Reference, &it.Method, &it.Memo)
	return it, err
}

func (s *Server) listPayments(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeList(w, req, s.db, "ap", Settle, paymentList, scanPayment)
}

// billDetail is the AP bill for the detail view (BL-01 §2.2).
var billDetail = bizdoc.DocSpec{
	Docs: "ap.bills", Lines: "ap.bill_lines", LineFK: "bill_id", Taxes: "ap.bill_taxes",
	NumberCol: "bill_no", PartyCol: "vendor_id", DateCol: "bill_date", RefCol: "vendor_ref",
	NumberKey: "bill_no", PartyKey: "vendor_id", PartyName: "vendor_name", DateKey: "bill_date", RefKey: "vendor_ref",
	Recoverable: true,
}

func (s *Server) getBill(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeDoc(w, req, s.db, "ap", Settle, func(ctx context.Context, tx platform.Tx, id string) (map[string]any, error) {
		out, err := bizdoc.DocDetail(ctx, tx, billDetail, settle.DisplayStatusSQL("d"), id)
		if err != nil {
			return nil, err
		}
		out["allocations"], err = settle.ListForDoc(ctx, tx, allocSources, id)
		return out, err
	})
}

var paymentDetail = bizdoc.PaymentSpec{
	Payments: "ap.payments", Allocs: "ap.payment_allocations", PartyCol: "vendor_id",
	PartyKey: "vendor_id", PartyName: "vendor_name",
}

func (s *Server) getPayment(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeDoc(w, req, s.db, "ap", Settle, func(ctx context.Context, tx platform.Tx, id string) (map[string]any, error) {
		out, err := bizdoc.PaymentDetail(ctx, tx, paymentDetail, id)
		if err != nil {
			return nil, err
		}
		out["allocations"], err = settle.List(ctx, tx, Settle, id, "")
		return out, err
	})
}

func (s *Server) nextNumber(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeNextNumber(w, req, s.db, "ap", Settle, Numbers)
}

// vendors is AP's side of the parties (BL-01 §2.8).
var vendors = bizdoc.PartySpec{
	Types: []string{"vendor", "both"},
	Docs:  "ap.bills", DocParty: "vendor_id", DocNo: "bill_no", DocDate: "bill_date",
	Payments: "ap.payments", PayParty: "vendor_id", Allocs: "ap.payment_allocations",
	Credits: "ap.credits", CreditParty: "vendor_id", CreditAllocs: "ap.credit_allocations",
}

// listVendors: GET /vendors — vendors with balance and overdue.
func (s *Server) listVendors(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeParties(w, req, s.db, "ap", Settle, vendors)
}

// vendorSummary: GET /vendors/{id}/summary?as_of=.
func (s *Server) vendorSummary(w http.ResponseWriter, req *http.Request) {
	bizdoc.ServeSummary(w, req, s.db, "ap", Settle, vendors)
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
	// SourceLineID is the converted-from document line (optional).
	SourceLineID string `json:"source_line_id"`
}

type billJSON struct {
	BillNo            string         `json:"bill_no"`
	ContinueNumbering bool           `json:"continue_numbering"`
	VendorID          string         `json:"vendor_id"`
	Currency          string         `json:"currency"`
	BillDate          string         `json:"bill_date"`
	DueDate           string         `json:"due_date"`
	IdemKey           string         `json:"idempotency_key"`
	Lines             []billLineJSON `json:"lines"`
	// Optional (BL-01 §2.1); old callers omit them.
	VendorRef  string `json:"vendor_ref"`
	Memo       string `json:"memo"`
	SourceType string `json:"source_type"`
	SourceID   string `json:"source_id"`
	// TaxOverrides: the vendor invoice's tax per component, where it differs.
	TaxOverrides []taxOverrideJSON `json:"tax_overrides"`
	// ExchangeRate is the rate of a foreign document; "" is the day's own.
	ExchangeRate string `json:"exchange_rate"`
}

type taxOverrideJSON struct {
	Code   string `json:"code"`
	Amount string `json:"amount"`
}

// overrides decodes tax overrides; an amount that is not a number is refused.
func overrides(in []taxOverrideJSON) ([]TaxOverride, error) {
	out := make([]TaxOverride, 0, len(in))
	for _, o := range in {
		m, ok := platform.NewMoneyFromString(strings.TrimSpace(o.Amount))
		if !ok {
			return nil, &contracts.TaxError{Code: "tax.bad_override", Msg: "ap: tax amount " + o.Amount + " is not a number"}
		}
		out = append(out, TaxOverride{Code: strings.TrimSpace(o.Code), Amount: m.RoundToMinorUnits(2)})
	}
	return out, nil
}

func (s *Server) postBill(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body billJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	lines, err := lineInputs(body.Lines)
	if err != nil {
		bizdoc.Fail(w, "ap", Settle, err, "ap.post_failed")
		return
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
	var out Bill
	err = s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var err error
		out, err = s.svc.PostBill(req.Context(), tx, BillInput{
			TaxOverrides:      ovr,
			BillNo:            body.BillNo,
			ContinueNumbering: body.ContinueNumbering,
			VendorID:          body.VendorID,
			Currency:          body.Currency,
			BillDate:          platform.Date(body.BillDate),
			DueDate:           platform.Date(body.DueDate),
			IdemKey:           body.IdemKey,
			Lines:             lines,

			Rate:       rate,
			VendorRef:  body.VendorRef,
			Memo:       body.Memo,
			SourceType: body.SourceType,
			SourceID:   body.SourceID,
		})
		return err
	})
	if err != nil {
		if status, code, msg, ok := bizdoc.HTTPError("ap", err); ok {
			writeErr(w, status, code, msg)
			return
		}
		writeErr(w, http.StatusUnprocessableEntity, "ap.post_failed", err.Error())
		return
	}
	writeJSON(w, created(out.Replayed), out)
}

type paymentJSON struct {
	PaymentNo         string `json:"payment_no"`
	ContinueNumbering bool   `json:"continue_numbering"`
	VendorID          string `json:"vendor_id"`
	Currency          string `json:"currency"`
	PaymentDate       string `json:"payment_date"`
	Amount            string `json:"amount"`
	BillID            string `json:"bill_id"`
	Allocations       []struct {
		DocID  string `json:"doc_id"`
		Amount string `json:"amount"`
	} `json:"allocations"`
	IdemKey string `json:"idempotency_key"`
	// CreditApplications apply vendor credits to bills in the same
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
	apps := make([]CreditApplication, 0, len(body.CreditApplications))
	for _, a := range body.CreditApplications {
		m, ok := platform.NewMoneyFromString(a.Amount)
		if !ok {
			writeErr(w, http.StatusUnprocessableEntity, "ap.alloc.bad_amount", "invalid credit application amount "+a.Amount)
			return
		}
		expected, ok := settle.Expected(a.Expected)
		if !ok {
			writeErr(w, http.StatusUnprocessableEntity, "ap.alloc.bad_amount", "invalid expected amount "+a.Expected)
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
		out, err = s.svc.RecordPayment(req.Context(), tx, PaymentInput{
			PaymentNo:         body.PaymentNo,
			ContinueNumbering: body.ContinueNumbering,
			VendorID:          body.VendorID,
			Currency:          body.Currency,
			PaymentDate:       platform.Date(body.PaymentDate),
			Amount:            mustMoney(body.Amount),
			BillID:            body.BillID,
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
		if status, code, msg, ok := bizdoc.HTTPError("ap", err); ok {
			writeErr(w, status, code, msg)
			return
		}
		if _, ok := settle.AsError(err); ok {
			status, code, msg := settle.HTTPError(Settle, err)
			writeErr(w, status, code, msg)
			return
		}
		writeErr(w, http.StatusUnprocessableEntity, "ap.payment_failed", err.Error())
		return
	}
	writeJSON(w, created(out.Replayed), out)
}

// lineInputs decodes document lines; a quantity or price that is not a number
// is refused.
func lineInputs(in []billLineJSON) ([]BillLineInput, error) {
	out := make([]BillLineInput, len(in))
	for i, l := range in {
		qty, err := bizdoc.LineNumber(i+1, l.Qty)
		if err != nil {
			return nil, err
		}
		price, err := bizdoc.LineNumber(i+1, l.UnitPrice)
		if err != nil {
			return nil, err
		}
		out[i] = BillLineInput{AccountCode: l.AccountCode, Description: l.Description, Qty: qty, UnitPrice: price,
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
