// Package bank exposes the bank module's HTTP routes: accounts and
// transactions. Mounted under /api/c/{companyID}/bank.
package bank

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"citus/core/contracts"
	gl_domain "citus/core/gl/domain"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/purchase"
)

// Server holds the bank service and the transaction entry point.
type Server struct {
	svc *Service
	db  *platform.DB
}

// NewServer constructs the bank HTTP server.
func NewServer(svc *Service, db *platform.DB) *Server {
	return &Server{svc: svc, db: db}
}

// Register mounts the bank routes under /api/c/{companyID}/bank.
func (s *Server) Register(r chi.Router) {
	r.Route("/api/c/{companyID}/bank", func(r chi.Router) {
		r.Get("/accounts", s.listAccounts) // ?all=1 includes inactive accounts
		r.Post("/accounts", s.createAccount)
		r.Put("/accounts/{accountID}", s.updateAccount)
		r.Post("/accounts/{accountID}/deactivate", s.deactivateAccount)
		r.Post("/accounts/{accountID}/activate", s.reactivateAccount)
		r.Get("/accounts/{accountID}/register", s.register)
		r.Get("/accounts/{accountID}/transactions", s.listTransactions)
		r.Post("/transactions", s.postTransaction)
		r.Post("/transactions/{txID}/void", s.voidTransaction)
		r.Post("/cheques", s.writeCheque)
		r.Get("/cheques/{txID}", s.getCheque)
		r.Get("/cheques/{txID}/gl", s.chequeEntries)
		r.Get("/transfers", s.listTransfers)
		r.Post("/transfers", s.postTransfer)
		r.Get("/undeposited", s.listUndeposited)
		r.Post("/deposits", s.postDeposit)

		// Reconciliation (银行对账).
		r.Get("/accounts/{accountID}/reconciliations", s.listReconciliations)
		r.Post("/accounts/{accountID}/reconciliations", s.startReconciliation)
		r.Get("/reconciliations/{recID}", s.reconciliationReport)
		r.Patch("/reconciliations/{recID}", s.updateStatement)
		r.Post("/reconciliations/{recID}/clear", s.setCleared)
		r.Post("/reconciliations/{recID}/complete", s.completeReconciliation)
		r.Post("/reconciliations/{recID}/reopen", s.reopenReconciliation)
		r.Delete("/reconciliations/{recID}", s.discardReconciliation)
	})
}

// recTx runs fn in a company transaction and writes its result (or error).
func (s *Server) recTx(w http.ResponseWriter, req *http.Request, okStatus int, fn func(tx platform.Tx) (any, error)) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var out any
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = fn(tx)
		return e
	})
	if err != nil {
		writeBankErr(w, err)
		return
	}
	if out == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, done(okStatus, out), out)
}

// writeBankErr writes a coded error: a rule violation (reconciliation, bank,
// gl or tax) is 422 with its own code (404 for a missing record); anything
// else is a 500.
func writeBankErr(w http.ResponseWriter, err error) {
	var re *RecError
	var ie *gl_domain.InputError
	var te *contracts.TaxError
	switch {
	case errors.As(err, &re) && strings.HasSuffix(re.Code, "not_found"):
		writeJSON(w, http.StatusNotFound, map[string]string{"code": re.Code, "message": re.Message})
	case errors.As(err, &re):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"code": re.Code, "message": re.Message})
	case errors.As(err, &ie) && strings.HasSuffix(ie.Code, "not_found"):
		writeJSON(w, http.StatusNotFound, map[string]string{"code": ie.Code, "message": err.Error()})
	case errors.As(err, &ie) && strings.HasSuffix(ie.Code, "version_conflict"):
		writeJSON(w, http.StatusConflict, map[string]string{"code": ie.Code, "message": err.Error()})
	case errors.As(err, &ie):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"code": ie.Code, "message": err.Error()})
	case errors.As(err, &te):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"code": te.Code, "message": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "bank.failed", "message": err.Error()})
	}
}

func (s *Server) updateAccount(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Name          string `json:"name"`
		AccountNumber string `json:"account_number"`
		CreditLimit   string `json:"credit_limit"`
		StatementDay  int    `json:"statement_day"`
		Version       int64  `json:"version"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "bad_request", "message": err.Error()})
		return
	}
	limit, ok := money(body.CreditLimit)
	if !ok {
		badRequest(w, "credit_limit: not an amount")
		return
	}
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.UpdateAccount(req.Context(), tx, chi.URLParam(req, "accountID"),
			AccountUpdate{Name: body.Name, AccountNumber: body.AccountNumber,
				CreditLimit: limit, StatementDay: body.StatementDay, Version: body.Version})
	})
}

func (s *Server) deactivateAccount(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.DeactivateAccount(req.Context(), tx, chi.URLParam(req, "accountID"))
	})
}

func (s *Server) reactivateAccount(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.ReactivateAccount(req.Context(), tx, chi.URLParam(req, "accountID"))
	})
}

func (s *Server) register(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.Register(req.Context(), tx, chi.URLParam(req, "accountID"))
	})
}

func (s *Server) voidTransaction(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.VoidTransaction(req.Context(), tx, chi.URLParam(req, "txID"))
	})
}

type statementJSON struct {
	StatementDate        string `json:"statement_date"`
	StatementBalance     string `json:"statement_balance"`
	ServiceCharge        string `json:"service_charge"`
	ServiceChargeAccount string `json:"service_charge_account"`
	InterestEarned       string `json:"interest_earned"`
	InterestAccount      string `json:"interest_account"`
}

func decodeStatement(w http.ResponseWriter, req *http.Request) (string, platform.Money, Adjustments, bool) {
	var body statementJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "bad_request", "message": err.Error()})
		return "", platform.Money{}, Adjustments{}, false
	}
	bal, ok := platform.NewMoneyFromString(strings.TrimSpace(body.StatementBalance))
	if !ok {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"code": "bank.recon.bad_balance", "message": "invalid statement balance"})
		return "", platform.Money{}, Adjustments{}, false
	}
	adj := Adjustments{
		ServiceChargeAccount: strings.TrimSpace(body.ServiceChargeAccount),
		InterestAccount:      strings.TrimSpace(body.InterestAccount),
	}
	// A malformed amount is an error, never silently zero.
	for _, f := range []struct {
		in  string
		out *platform.Money
	}{{body.ServiceCharge, &adj.ServiceCharge}, {body.InterestEarned, &adj.InterestEarned}} {
		if s := strings.TrimSpace(f.in); s != "" {
			m, ok := platform.NewMoneyFromString(s)
			if !ok {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
					"code": "bank.recon.bad_adjustment", "message": "invalid service charge or interest amount"})
				return "", platform.Money{}, Adjustments{}, false
			}
			*f.out = m
		}
	}
	return body.StatementDate, bal, adj, true
}

func (s *Server) listReconciliations(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.ListReconciliations(req.Context(), tx, chi.URLParam(req, "accountID"))
	})
}

func (s *Server) startReconciliation(w http.ResponseWriter, req *http.Request) {
	date, bal, adj, ok := decodeStatement(w, req)
	if !ok {
		return
	}
	s.recTx(w, req, http.StatusCreated, func(tx platform.Tx) (any, error) {
		return s.svc.StartReconciliation(req.Context(), tx, chi.URLParam(req, "accountID"), date, bal, adj)
	})
}

func (s *Server) updateStatement(w http.ResponseWriter, req *http.Request) {
	date, bal, adj, ok := decodeStatement(w, req)
	if !ok {
		return
	}
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.UpdateStatement(req.Context(), tx, chi.URLParam(req, "recID"), date, bal, adj)
	})
}

func (s *Server) reconciliationReport(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.ReconciliationReport(req.Context(), tx, chi.URLParam(req, "recID"))
	})
}

func (s *Server) setCleared(w http.ResponseWriter, req *http.Request) {
	var body struct {
		LineIDs []string `json:"line_ids"`
		Cleared bool     `json:"cleared"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "bad_request", "message": err.Error()})
		return
	}
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.SetCleared(req.Context(), tx, chi.URLParam(req, "recID"), body.LineIDs, body.Cleared)
	})
}

func (s *Server) completeReconciliation(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.CompleteReconciliation(req.Context(), tx, chi.URLParam(req, "recID"))
	})
}

func (s *Server) reopenReconciliation(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.ReopenReconciliation(req.Context(), tx, chi.URLParam(req, "recID"))
	})
}

func (s *Server) discardReconciliation(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusNoContent, func(tx platform.Tx) (any, error) {
		return nil, s.svc.DiscardReconciliation(req.Context(), tx, chi.URLParam(req, "recID"))
	})
}

// accountJSON is the wire shape for a bank account.
type accountJSON struct {
	Name           string `json:"name"`
	AccountNumber  string `json:"account_number"`
	Currency       string `json:"currency"`
	OpeningBalance string `json:"opening_balance"` // signed: a card owing 500 opens at -500
	OpeningDate    string `json:"opening_date"`    // optional; defaults to the fiscal year start
	Kind           string `json:"kind"`            // bank (default) | credit_card
	CreditLimit    string `json:"credit_limit"`
	StatementDay   int    `json:"statement_day"`
}

func (s *Server) listAccounts(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var out []Account
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = s.svc.ListAccounts(req.Context(), tx, companyID, req.URL.Query().Get("all") == "1")
		return e
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"code": "bank.list_failed", "message": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createAccount(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body accountJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code": "bad_request", "message": err.Error(),
		})
		return
	}
	ob, ok := money(body.OpeningBalance)
	if !ok {
		badRequest(w, "opening_balance: not an amount")
		return
	}
	limit, ok := money(body.CreditLimit)
	if !ok {
		badRequest(w, "credit_limit: not an amount")
		return
	}
	var out Account
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = s.svc.CreateAccount(req.Context(), tx, AccountInput{
			Name: body.Name, AccountNumber: body.AccountNumber,
			Currency: body.Currency, OpeningBalance: ob, OpeningDate: strings.TrimSpace(body.OpeningDate),
			Kind: strings.TrimSpace(body.Kind), CreditLimit: limit, StatementDay: body.StatementDay,
		})
		return e
	})
	if err != nil {
		writeBankErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) listTransactions(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	accountID := chi.URLParam(req, "accountID")
	var out []Transaction
	err := s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = s.svc.ListTransactions(req.Context(), tx, companyID, accountID)
		return e
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"code": "bank.list_tx_failed", "message": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// txJSON is the wire shape for a bank transaction.
type txJSON struct {
	AccountID      string `json:"account_id"`
	Date           string `json:"date"`
	Description    string `json:"description"`
	Amount         string `json:"amount"`          // signed: + deposit, - withdrawal
	CounterAccount string `json:"counter_account"` // optional GL code for other side
	TaxCode        string `json:"tax_code"`        // optional; the amount includes the tax
	IdemKey        string `json:"idempotency_key"`
	Reference      string `json:"reference"`
	ChequeNo       string `json:"cheque_no"` // withdrawals only
	// Lines split the transaction (B10); amounts signed like Amount.
	Lines []struct {
		Account string `json:"account"`
		Amount  string `json:"amount"`
		TaxCode string `json:"tax_code"`
		Memo    string `json:"memo"`
	} `json:"lines"`
	// ExchangeRate is the rate on a foreign account; "" is the day's own.
	ExchangeRate string `json:"exchange_rate"`
}

// money parses an optional wire amount: "" is zero.
func money(s string) (platform.Money, bool) {
	if strings.TrimSpace(s) == "" {
		return platform.ZeroMoney(), true
	}
	return platform.NewMoneyFromString(strings.TrimSpace(s))
}

func badRequest(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"code": "bad_request", "message": msg})
}

func (s *Server) postTransaction(w http.ResponseWriter, req *http.Request) {
	companyID := platform.CompanyID(chi.URLParam(req, "companyID"))
	var body txJSON
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"code": "bad_request", "message": err.Error(),
		})
		return
	}
	amt, ok := money(body.Amount)
	if !ok {
		badRequest(w, "invalid amount")
		return
	}
	rate, err := bizdoc.ParseRate(body.ExchangeRate)
	if err != nil {
		writeBankErr(w, err)
		return
	}
	var lines []SplitLine
	for i, l := range body.Lines {
		a, ok := money(l.Amount)
		if !ok {
			badRequest(w, fmt.Sprintf("line %d: invalid amount", i+1))
			return
		}
		lines = append(lines, SplitLine{Account: l.Account, Amount: a, TaxCode: l.TaxCode, Memo: l.Memo})
	}
	var out Transaction
	err = s.db.InTx(req.Context(), companyID, func(tx platform.Tx) error {
		var e error
		out, e = s.svc.PostTransaction(req.Context(), tx, TransactionInput{
			AccountID: body.AccountID, Date: platform.Date(body.Date),
			Description: body.Description, Amount: amt,
			CounterAccount: body.CounterAccount, TaxCode: body.TaxCode, IdemKey: body.IdemKey,
			Lines: lines, Reference: body.Reference, ChequeNo: body.ChequeNo, Rate: rate,
		})
		return e
	})
	if err != nil {
		writeBankErr(w, err)
		return
	}
	writeJSON(w, done(http.StatusCreated, out), out)
}

// done is the status of a request that worked: 200 when what it asked for was
// already there from an earlier one.
func done(status int, out any) int {
	if r, ok := out.(interface{ again() bool }); ok && r.again() {
		return http.StatusOK
	}
	return status
}

func (s *Server) writeCheque(w http.ResponseWriter, req *http.Request) {
	var body struct {
		AccountID   string `json:"account_id"`
		Date        string `json:"date"`
		PayeeID     string `json:"payee_id"`
		Payee       string `json:"payee"`
		ChequeNo    string `json:"cheque_no"`
		Memo        string `json:"memo"`
		TaxIncluded bool   `json:"tax_included"`
		Lines       []struct {
			Account     string `json:"account_code"`
			Description string `json:"description"`
			Amount      string `json:"amount"`
			TaxCode     string `json:"tax_code"`
		} `json:"lines"`
		TaxOverrides []struct {
			Code   string `json:"code"`
			Amount string `json:"amount"`
		} `json:"tax_overrides"`
		ExchangeRate string `json:"exchange_rate"`
		IdemKey      string `json:"idempotency_key"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		badRequest(w, err.Error())
		return
	}
	rate, err := bizdoc.ParseRate(body.ExchangeRate)
	if err != nil {
		writeBankErr(w, err)
		return
	}
	in := ChequeInput{Rate: rate, AccountID: body.AccountID, Date: platform.Date(body.Date), PayeeID: body.PayeeID, Payee: body.Payee,
		Number: body.ChequeNo, Memo: body.Memo, TaxIncluded: body.TaxIncluded, IdemKey: body.IdemKey}
	for i, l := range body.Lines {
		a, ok := money(l.Amount)
		if !ok {
			badRequest(w, fmt.Sprintf("line %d: invalid amount", i+1))
			return
		}
		in.Lines = append(in.Lines, ChequeLine{Account: l.Account, Description: l.Description, Amount: a, TaxCode: l.TaxCode})
	}
	for _, o := range body.TaxOverrides {
		a, ok := platform.NewMoneyFromString(strings.TrimSpace(o.Amount))
		if !ok {
			badRequest(w, "tax amount "+o.Amount+" is not a number")
			return
		}
		in.Overrides = append(in.Overrides, purchase.TaxOverride{Code: strings.TrimSpace(o.Code), Amount: a.RoundToMinorUnits(2)})
	}
	s.recTx(w, req, http.StatusCreated, func(tx platform.Tx) (any, error) {
		return s.svc.WriteCheque(req.Context(), tx, in)
	})
}

func (s *Server) getCheque(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.Cheque(req.Context(), tx, chi.URLParam(req, "txID"))
	})
}

// chequeEntries is the journal entry of a cheque, and its reversal once void.
func (s *Server) chequeEntries(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		out, err := bizdoc.GLEntries(req.Context(), tx, "bank.transactions", chi.URLParam(req, "txID"))
		if errors.Is(err, bizdoc.ErrDocNotFound) {
			return nil, refuse("cheque_not_found", "cheque not found")
		}
		return out, err
	})
}

func (s *Server) postTransfer(w http.ResponseWriter, req *http.Request) {
	var body struct {
		FromAccountID string `json:"from_account_id"`
		ToAccountID   string `json:"to_account_id"`
		Date          string `json:"date"`
		Amount        string `json:"amount"`
		ToAmount      string `json:"to_amount"`
		Description   string `json:"description"`
		Reference     string `json:"reference"`
		IdemKey       string `json:"idempotency_key"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		badRequest(w, err.Error())
		return
	}
	amt, ok1 := money(body.Amount)
	toAmt, ok2 := money(body.ToAmount)
	if !ok1 || !ok2 {
		badRequest(w, "invalid amount")
		return
	}
	s.recTx(w, req, http.StatusCreated, func(tx platform.Tx) (any, error) {
		return s.svc.Transfer(req.Context(), tx, TransferInput{
			FromAccountID: body.FromAccountID, ToAccountID: body.ToAccountID,
			Date: platform.Date(body.Date), Amount: amt, ToAmount: toAmt,
			Description: body.Description, Reference: body.Reference, IdemKey: body.IdemKey,
		})
	})
}

func (s *Server) listTransfers(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.ListTransfers(req.Context(), tx)
	})
}

func (s *Server) listUndeposited(w http.ResponseWriter, req *http.Request) {
	s.recTx(w, req, http.StatusOK, func(tx platform.Tx) (any, error) {
		return s.svc.Undeposited(req.Context(), tx)
	})
}

func (s *Server) postDeposit(w http.ResponseWriter, req *http.Request) {
	var body struct {
		AccountID   string   `json:"account_id"`
		Date        string   `json:"date"`
		LineIDs     []string `json:"line_ids"`
		Description string   `json:"description"`
		Reference   string   `json:"reference"`
		IdemKey     string   `json:"idempotency_key"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		badRequest(w, err.Error())
		return
	}
	s.recTx(w, req, http.StatusCreated, func(tx platform.Tx) (any, error) {
		return s.svc.Deposit(req.Context(), tx, DepositInput{
			AccountID: body.AccountID, Date: platform.Date(body.Date), LineIDs: body.LineIDs,
			Description: body.Description, Reference: body.Reference, IdemKey: body.IdemKey,
		})
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
