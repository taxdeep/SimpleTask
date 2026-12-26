package tax

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"citus/core/contracts"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
)

// Server exposes tax codes, the tax preview of a document and the returns.
type Server struct {
	codes   CodeAdmin
	calc    contracts.TaxCalculator
	returns *Service
	db      *platform.DB
}

// NewServer constructs the tax HTTP server.
func NewServer(codes CodeAdmin, calc contracts.TaxCalculator, returns *Service, db *platform.DB) *Server {
	return &Server{codes: codes, calc: calc, returns: returns, db: db}
}

// Register mounts the routes under /api/c/{companyID}/tax.
func (s *Server) Register(r chi.Router) {
	r.Route("/api/c/{companyID}/tax", func(r chi.Router) {
		r.Get("/codes", s.listCodes)
		r.Post("/codes", s.createCode)
		r.Put("/codes/{code}", s.updateCode)
		r.Post("/calculate", s.calculate)
		r.Get("/returns", s.listReturns)
		r.Get("/returns/preview", s.previewReturn)
		r.Post("/returns", s.fileReturn)
		r.Delete("/returns/{id}", s.unfileReturn)
		r.Post("/returns/{id}/payment", s.payReturn)
	})
}

func company(req *http.Request) platform.CompanyID {
	return platform.CompanyID(chi.URLParam(req, "companyID"))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error, fallback string) {
	var te *contracts.TaxError
	var ge *gl_domain.InputError
	switch {
	case errors.As(err, &te) && strings.HasSuffix(te.Code, "version_conflict"):
		writeJSON(w, http.StatusConflict, map[string]string{"code": te.Code, "message": te.Msg})
		return
	case errors.As(err, &te):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"code": te.Code, "message": te.Msg})
		return
	case errors.As(err, &ge): // the ledger refused the payment entry (period closed…)
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"code": ge.Code, "message": ge.Msg})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"code": fallback, "message": err.Error()})
}

func badRequest(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"code": "bad_request", "message": err.Error()})
}

// listCodes: the active codes (the document pickers), or every code with
// ?all=1 (the maintenance screen).
func (s *Server) listCodes(w http.ResponseWriter, req *http.Request) {
	var out []TaxCode
	err := s.db.InTx(req.Context(), company(req), func(tx platform.Tx) error {
		var err error
		out, err = s.codes.List(req.Context(), tx, req.URL.Query().Get("all") == "1")
		return err
	})
	if err != nil {
		writeErr(w, err, "tax.list_failed")
		return
	}
	if out == nil {
		out = []TaxCode{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createCode(w http.ResponseWriter, req *http.Request) {
	var in CodeInput
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		badRequest(w, err)
		return
	}
	var out TaxCode
	err := s.db.InTx(req.Context(), company(req), func(tx platform.Tx) error {
		var err error
		out, err = s.codes.Create(req.Context(), tx, in)
		return err
	})
	if err != nil {
		writeErr(w, err, "tax.create_failed")
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) updateCode(w http.ResponseWriter, req *http.Request) {
	var in CodeInput
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		badRequest(w, err)
		return
	}
	var out TaxCode
	err := s.db.InTx(req.Context(), company(req), func(tx platform.Tx) error {
		var err error
		out, err = s.codes.Update(req.Context(), tx, chi.URLParam(req, "code"), in)
		return err
	})
	if err != nil {
		writeErr(w, err, "tax.update_failed")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// calcLine / calcPart / calcTotal are the wire form of POST /tax/calculate.
type calcLine struct {
	Amount  string `json:"amount"`
	TaxCode string `json:"tax_code"`
}

type calcPart struct {
	Code        string         `json:"code"`
	TaxType     string         `json:"tax_type"`
	Amount      platform.Money `json:"amount"`
	Recoverable platform.Money `json:"recoverable"`
}

type calcResult struct {
	Lines    [][]calcPart   `json:"lines"`
	Taxes    []calcPart     `json:"taxes"`
	TaxTotal platform.Money `json:"tax_total"`
}

// calculate previews the tax of a document's lines (before tax, unless inclusive), per
// line and per component, as posting will compute it.
func (s *Server) calculate(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Date  string     `json:"date"`
		Lines []calcLine `json:"lines"`
		// Inclusive says the amounts include their tax.
		Inclusive bool `json:"inclusive"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		badRequest(w, err)
		return
	}
	out := calcResult{Lines: make([][]calcPart, len(body.Lines)), Taxes: []calcPart{}}
	err := s.db.InTx(req.Context(), company(req), func(tx platform.Tx) error {
		byCode := map[string]int{}
		for i, l := range body.Lines {
			out.Lines[i] = []calcPart{}
			amt, ok := platform.NewMoneyFromString(l.Amount)
			if l.TaxCode == "" || !ok || amt.IsZero() {
				continue
			}
			res, err := s.calc.Calculate(req.Context(), tx, contracts.TaxRequest{
				Amount: amt.RoundToMinorUnits(2), TaxCodeID: l.TaxCode, Date: platform.Date(body.Date), Inclusive: body.Inclusive})
			if err != nil {
				return err
			}
			for _, tl := range res.Lines {
				p := calcPart{Code: tl.Code, TaxType: tl.TaxType, Amount: tl.Amount, Recoverable: tl.RecoverableAmount}
				out.Lines[i] = append(out.Lines[i], p)
				j, ok := byCode[tl.Code]
				if !ok {
					j = len(out.Taxes)
					byCode[tl.Code] = j
					out.Taxes = append(out.Taxes, calcPart{Code: tl.Code, TaxType: tl.TaxType})
				}
				out.Taxes[j].Amount = out.Taxes[j].Amount.Add(tl.Amount)
				out.Taxes[j].Recoverable = out.Taxes[j].Recoverable.Add(tl.RecoverableAmount)
				out.TaxTotal = out.TaxTotal.Add(tl.Amount)
			}
		}
		return nil
	})
	if err != nil {
		writeErr(w, err, "tax.calculate_failed")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listReturns(w http.ResponseWriter, req *http.Request) {
	var out []Return
	err := s.db.InTx(req.Context(), company(req), func(tx platform.Tx) error {
		var err error
		out, err = s.returns.List(req.Context(), tx)
		return err
	})
	if err != nil {
		writeErr(w, err, "tax.returns_failed")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func specOf(req *http.Request) ReturnSpec {
	q := req.URL.Query()
	return ReturnSpec{Form: q.Get("form"), Jurisdiction: q.Get("jurisdiction"),
		From: q.Get("period_start"), To: q.Get("period_end")}
}

func (s *Server) previewReturn(w http.ResponseWriter, req *http.Request) {
	var out Return
	err := s.db.InTx(req.Context(), company(req), func(tx platform.Tx) error {
		var err error
		out, err = s.returns.Preview(req.Context(), tx, specOf(req))
		return err
	})
	if err != nil {
		writeErr(w, err, "tax.preview_failed")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) fileReturn(w http.ResponseWriter, req *http.Request) {
	var sp ReturnSpec
	if err := json.NewDecoder(req.Body).Decode(&sp); err != nil {
		badRequest(w, err)
		return
	}
	var out Return
	err := s.db.InTx(req.Context(), company(req), func(tx platform.Tx) error {
		var err error
		out, err = s.returns.File(req.Context(), tx, sp)
		return err
	})
	if err != nil {
		writeErr(w, err, "tax.file_failed")
		return
	}
	out.Lines = nil
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) unfileReturn(w http.ResponseWriter, req *http.Request) {
	err := s.db.InTx(req.Context(), company(req), func(tx platform.Tx) error {
		return s.returns.Unfile(req.Context(), tx, chi.URLParam(req, "id"))
	})
	if err != nil {
		writeErr(w, err, "tax.unfile_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) payReturn(w http.ResponseWriter, req *http.Request) {
	var in PaymentInput
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		badRequest(w, err)
		return
	}
	var out Return
	err := s.db.InTx(req.Context(), company(req), func(tx platform.Tx) error {
		var err error
		out, err = s.returns.Pay(req.Context(), tx, chi.URLParam(req, "id"), in)
		return err
	})
	if err != nil {
		writeErr(w, err, "tax.pay_failed")
		return
	}
	writeJSON(w, http.StatusOK, out)
}
