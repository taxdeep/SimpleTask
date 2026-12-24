package cheques

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"citus/core/audit"
	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/settle"
)

// Book is an account cheques can be drawn on, with its next number.
type Book struct {
	Account  string `json:"account"` // GL code
	Name     string `json:"name"`
	Currency string `json:"currency"`
	IsActive bool   `json:"is_active"`
	// Next is the next number in full ("000356"); "" until the account's
	// first cheque.
	Next  string `json:"next"`
	Used  int    `json:"used"`
	Voids int    `json:"voids"`
}

// Cheque is one line of an account's register.
type Cheque struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Date   string `json:"date"`
	Source string `json:"source"`
	// DocID is the payment, bank transaction or pay run; EntryID the entry
	// that takes the cheque out of the account, if there is one.
	DocID   string `json:"doc_id"`
	EntryID string `json:"entry_id"`
	Payee   string `json:"payee"`
	// Amount is "" for a spoiled cheque, and for a pay cheque: what people
	// are paid is not shown here.
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
	Memo     string `json:"memo"`
	Status   string `json:"status"` // issued | void
	Cleared  bool   `json:"cleared"`
}

// Page is part of a register, highest number first.
type Page struct {
	Items []Cheque `json:"items"`
	Total int      `json:"total"`
}

// Service serves the register and the cheque books.
type Service struct{ audit *audit.Service }

// NewService constructs the service.
func NewService(a *audit.Service) *Service { return &Service{audit: a} }

// Books lists the bank accounts and any other account cheques were drawn on.
func (s *Service) Books(ctx context.Context, tx platform.Tx) ([]Book, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.id::text, a.code, a.name, a.currency, a.is_active, COALESCE(b.next_no, 0), COALESCE(b.digits, 1),
		       COALESCE(c.used, 0), COALESCE(c.voids, 0)
		FROM gl.accounts a
		LEFT JOIN bank.accounts ba ON ba.gl_account_id = a.id
		LEFT JOIN bank.cheque_books b ON b.company_id = a.company_id AND b.gl_account_id = a.id
		LEFT JOIN (SELECT gl_account_id, count(*) AS used, count(*) FILTER (WHERE status = 'void') AS voids
		           FROM bank.cheques WHERE company_id = $1 GROUP BY 1) c ON c.gl_account_id = a.id
		WHERE a.company_id = $1 AND (ba.kind = 'bank' OR b.gl_account_id IS NOT NULL)
		ORDER BY a.is_active DESC, a.code`, string(tx.CompanyID()))
	if err != nil {
		return nil, fmt.Errorf("cheques: list books: %w", err)
	}
	defer rows.Close()
	type rec struct {
		id     string
		next   int64
		digits int
	}
	out, recs := []Book{}, []rec{}
	for rows.Next() {
		var b Book
		var r rec
		if err := rows.Scan(&r.id, &b.Account, &b.Name, &b.Currency, &b.IsActive, &r.next, &r.digits, &b.Used, &b.Voids); err != nil {
			return nil, err
		}
		out, recs = append(out, b), append(recs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i, r := range recs {
		if r.next == 0 {
			continue
		}
		n, err := firstFree(ctx, tx, r.id, r.next)
		if err != nil {
			return nil, err
		}
		out[i].Next = format(n, r.digits)
	}
	return out, nil
}

// SetNext sets the next number of an account, for a new book of cheques.
func (s *Service) SetNext(ctx context.Context, tx platform.Tx, code, number string) ([]Book, error) {
	accountID, err := account(ctx, tx, code)
	if err != nil {
		return nil, err
	}
	number, no, err := parse(number)
	if err != nil {
		return nil, err
	}
	old, digits, err := lockBook(ctx, tx, accountID)
	if err != nil {
		return nil, err
	}
	r, err := byNumber(ctx, tx, accountID, no)
	if err != nil {
		return nil, err
	}
	if r != nil {
		return nil, taken(r)
	}
	if err := setBook(ctx, tx, accountID, no, len(number)); err != nil {
		return nil, err
	}
	if before := format(old, digits); before != number {
		if err := s.audit.Record(ctx, tx, audit.Entry{Action: "cheque.set_next", Entity: "cheque_book", EntityID: code,
			Before: map[string]any{"next": before}, After: map[string]any{"next": number}}); err != nil {
			return nil, err
		}
	}
	return s.Books(ctx, tx)
}

// Filter narrows a register.
type Filter struct {
	Query         string // part of the number, the payee or the memo, or the amount
	Status        string // "" | issued | void
	Limit, Offset int
}

// Register lists the cheques of an account, highest number first.
func (s *Service) Register(ctx context.Context, tx platform.Tx, code string, f Filter) (Page, error) {
	p := Page{Items: []Cheque{}}
	rows, err := tx.QueryContext(ctx, `
		SELECT c.id::text, c.number, c.cheque_date::text, c.source, COALESCE(c.doc_id::text, ''),
		       COALESCE(c.gl_entry_id::text, ''), c.payee,
		       CASE WHEN c.source = 'payroll' THEN '' ELSE COALESCE(c.amount::text, '') END,
		       c.currency, c.memo, c.status,
		       EXISTS (SELECT 1 FROM bank.cleared_lines cl
		               JOIN bank.reconciliations r ON r.id = cl.reconciliation_id AND r.status = 'completed'
		               JOIN gl.journal_lines l ON l.id = cl.journal_line_id
		               WHERE l.entry_id = c.gl_entry_id AND l.account_id = c.gl_account_id),
		       count(*) OVER ()
		FROM bank.cheques c JOIN gl.accounts a ON a.id = c.gl_account_id
		WHERE c.company_id = $1 AND a.code = $2
		  AND ($3 = '' OR c.status = $3)
		  AND ($4 = '' OR strpos(c.number, $4) > 0 OR strpos(lower(c.payee), lower($4)) > 0
		       OR strpos(lower(c.memo), lower($4)) > 0
		       OR (c.source <> 'payroll' AND c.amount = NULLIF($7, '')::numeric))
		ORDER BY c.number_no DESC LIMIT $5 OFFSET $6`,
		string(tx.CompanyID()), code, f.Status, strings.TrimSpace(f.Query), f.Limit, f.Offset,
		platform.SearchAmount(f.Query))
	if err != nil {
		return p, fmt.Errorf("cheques: register: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c Cheque
		if err := rows.Scan(&c.ID, &c.Number, &c.Date, &c.Source, &c.DocID, &c.EntryID, &c.Payee, &c.Amount,
			&c.Currency, &c.Memo, &c.Status, &c.Cleared, &p.Total); err != nil {
			return p, err
		}
		p.Items = append(p.Items, c)
	}
	return p, rows.Err()
}

// Spoil records a cheque form that was never used: damaged, lost or voided
// by hand. Its number cannot be used any more.
func (s *Service) Spoil(ctx context.Context, tx platform.Tx, code, number, date, memo string) error {
	number, no, err := parse(number)
	if err != nil {
		return err
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return refuse("bad_date", "enter the date as YYYY-MM-DD")
	}
	accountID, err := account(ctx, tx, code)
	if err != nil {
		return err
	}
	next, _, err := lockBook(ctx, tx, accountID)
	if err != nil {
		return err
	}
	r, err := byNumber(ctx, tx, accountID, no)
	if err != nil {
		return err
	}
	if r != nil {
		return taken(r)
	}
	if _, err := insert(ctx, tx, Doc{Source: SourceSpoiled}, accountID, number, no, "void",
		Issue{Date: date, Memo: strings.TrimSpace(memo)}, Item{}); err != nil {
		return err
	}
	if no >= next {
		return setBook(ctx, tx, accountID, no+1, len(number))
	}
	return nil
}

// Release removes a void cheque from the register, so that its number can be
// used again: for a number that was mistyped and never was on paper.
func (s *Service) Release(ctx context.Context, tx platform.Tx, id string) error {
	var r row
	err := r.scan(tx.QueryRowContext(ctx, `SELECT `+rowCols+` FROM bank.cheques
		WHERE company_id = $1 AND id::text = $2 FOR UPDATE`, string(tx.CompanyID()), id))
	if errors.Is(err, sql.ErrNoRows) {
		return refuse("not_found", "cheque not found")
	}
	if err != nil {
		return fmt.Errorf("cheques: read: %w", err)
	}
	if r.status != "void" {
		return refuse("not_void", "cheque %s is not void; void the payment it belongs to first", r.number)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM bank.cheques WHERE id = $1::uuid`, r.id); err != nil {
		return fmt.Errorf("cheques: release: %w", err)
	}
	return s.audit.Record(ctx, tx, audit.Entry{Action: "cheque.release", Entity: "cheque", EntityID: r.id,
		Before: map[string]any{"account_id": r.accountID, "number": r.number, "date": r.date,
			"source": r.source, "doc_id": r.docID}})
}

// Server exposes the register under /api/c/{companyID}/cheques.
type Server struct {
	svc *Service
	db  *platform.DB
}

// NewServer constructs the HTTP server.
func NewServer(svc *Service, db *platform.DB) *Server { return &Server{svc: svc, db: db} }

// Register mounts the routes. Setting the next number and releasing one are
// for administrators (core/http guard).
func (s *Server) Register(r chi.Router) {
	r.Get("/api/c/{companyID}/cheques/books", s.handle(func(q *http.Request, tx platform.Tx) (any, error) {
		return s.svc.Books(q.Context(), tx)
	}))
	r.Put("/api/c/{companyID}/cheques/books/{account}", s.handle(func(q *http.Request, tx platform.Tx) (any, error) {
		var in struct {
			Next string `json:"next"`
		}
		if err := decode(q, &in); err != nil {
			return nil, err
		}
		return s.svc.SetNext(q.Context(), tx, chi.URLParam(q, "account"), in.Next)
	}))
	r.Get("/api/c/{companyID}/cheques/print", s.handle(func(q *http.Request, tx platform.Tx) (any, error) {
		v := q.URL.Query()
		return s.svc.Print(q.Context(), tx, Doc{Source: v.Get("source"), ID: v.Get("doc")})
	}))
	r.Get("/api/c/{companyID}/cheques", s.handle(func(q *http.Request, tx platform.Tx) (any, error) {
		v := q.URL.Query()
		f := Filter{Query: v.Get("q"), Status: v.Get("status")}
		f.Limit, _ = strconv.Atoi(v.Get("limit"))
		if f.Limit < 1 || f.Limit > 500 {
			f.Limit = 100
		}
		if f.Offset, _ = strconv.Atoi(v.Get("offset")); f.Offset < 0 {
			f.Offset = 0
		}
		return s.svc.Register(q.Context(), tx, v.Get("account"), f)
	}))
	r.Post("/api/c/{companyID}/cheques/spoiled", s.handle(func(q *http.Request, tx platform.Tx) (any, error) {
		var in struct {
			Account string `json:"account"`
			Number  string `json:"number"`
			Date    string `json:"date"`
			Memo    string `json:"memo"`
		}
		if err := decode(q, &in); err != nil {
			return nil, err
		}
		return nil, s.svc.Spoil(q.Context(), tx, in.Account, in.Number, in.Date, in.Memo)
	}))
	r.Delete("/api/c/{companyID}/cheques/{id}", s.handle(func(q *http.Request, tx platform.Tx) (any, error) {
		return nil, s.svc.Release(q.Context(), tx, chi.URLParam(q, "id"))
	}))
}

type badRequest struct{ error }

func decode(q *http.Request, into any) error {
	if err := json.NewDecoder(q.Body).Decode(into); err != nil {
		return badRequest{err}
	}
	return nil
}

func (s *Server) handle(fn func(q *http.Request, tx platform.Tx) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		var out any
		err := s.db.InTx(q.Context(), platform.CompanyID(chi.URLParam(q, "companyID")), func(tx platform.Tx) error {
			var e error
			out, e = fn(q, tx)
			return e
		})
		var br badRequest
		switch {
		case errors.As(err, &br):
			bizdoc.WriteErr(w, http.StatusBadRequest, "bad_request", br.Error())
		case err != nil:
			bizdoc.Fail(w, "cheque", settle.Spec{}, err, "cheque.failed")
		case out == nil:
			w.WriteHeader(http.StatusNoContent)
		default:
			bizdoc.WriteJSON(w, http.StatusOK, out)
		}
	}
}
