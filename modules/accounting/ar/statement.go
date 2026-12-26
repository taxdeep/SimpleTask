package ar

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/settle"
)

// Customer statements (BL-01 §2.13). Everything is worked out as of the
// statement's last day: a payment dated later neither shows nor settles
// anything yet, so a past month's statement comes out the same whenever it is
// made. Each currency is a section of its own.

// StatementLine is one document, payment or credit note of the period.
type StatementLine struct {
	Kind      string         `json:"kind"` // invoice | credit | payment
	Number    string         `json:"number"`
	Date      string         `json:"date"`
	DueDate   string         `json:"due_date"` // invoices only
	Reference string         `json:"reference"`
	Debit     platform.Money `json:"debit"`
	Credit    platform.Money `json:"credit"`
	Balance   platform.Money `json:"balance"` // after this line
}

// StatementItem is what is still open on the last day. Payments and credit
// notes not applied by then are negative.
type StatementItem struct {
	Kind        string         `json:"kind"`
	Number      string         `json:"number"`
	Date        string         `json:"date"`
	DueDate     string         `json:"due_date"`
	Reference   string         `json:"reference"`
	Total       platform.Money `json:"total"`
	Settled     platform.Money `json:"settled"`
	Balance     platform.Money `json:"balance"`
	DaysOverdue int            `json:"days_overdue"` // 0 = not due
}

// StatementAging splits the closing balance by days past due.
type StatementAging struct {
	Current   platform.Money `json:"current"`
	D1To30    platform.Money `json:"d1_30"`
	D31To60   platform.Money `json:"d31_60"`
	D61To90   platform.Money `json:"d61_90"`
	D90Plus   platform.Money `json:"d90_plus"`
	Unapplied platform.Money `json:"unapplied"` // ≤ 0
}

// StatementSection is a statement in one currency:
// opening + debit − credit = closing = the sum of the open items.
type StatementSection struct {
	Currency string          `json:"currency"`
	Opening  platform.Money  `json:"opening_balance"`
	Debit    platform.Money  `json:"debit"`
	Credit   platform.Money  `json:"credit"`
	Closing  platform.Money  `json:"closing_balance"`
	Lines    []StatementLine `json:"lines"`
	Open     []StatementItem `json:"open_items"`
	Aging    StatementAging  `json:"aging"`
}

// StatementParty is who the statement is for.
type StatementParty struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ContactName string `json:"contact_name"`
	Address     string `json:"address"`
}

// CustomerStatement is one customer's statement. Sections has at least one.
type CustomerStatement struct {
	Party    StatementParty     `json:"party"`
	From     string             `json:"from"`
	To       string             `json:"to"`
	Sections []StatementSection `json:"sections"`
}

// StatementBalance is a customer that owes, or is owed, something on a day.
type StatementBalance struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Balances []CurrencyBalance `json:"balances"`
}

// CurrencyBalance is an amount in one currency.
type CurrencyBalance struct {
	Currency string         `json:"currency"`
	Balance  platform.Money `json:"balance"`
}

// statementDocs: what the customer was invoiced ($2 = the last day), and what
// was settled between documents that both exist by then.
const statementDocs = `
	SELECT 0 AS ord, 'invoice' AS kind, i.invoice_no AS number, i.issue_date AS day, i.due_date, i.currency, i.reference, i.total,
	       COALESCE((SELECT sum(a.amount) FROM ar.payment_allocations a JOIN ar.payments p ON p.id = a.payment_id
	                 WHERE a.invoice_id = i.id AND p.status <> 'void' AND p.payment_date <= $2::date), 0)
	     + COALESCE((SELECT sum(a.amount) FROM ar.credit_allocations a JOIN ar.credits c ON c.id = a.credit_id
	                 WHERE a.invoice_id = i.id AND c.status <> 'void' AND c.issue_date <= $2::date), 0) AS settled
	FROM ar.invoices i
	WHERE i.company_id = $3::uuid AND i.contact_id = $1::uuid AND i.status <> 'void' AND i.issue_date <= $2::date
	UNION ALL
	SELECT 1, 'credit', c.credit_no, c.issue_date, NULL, c.currency, c.reference, c.total,
	       COALESCE((SELECT sum(a.amount) FROM ar.credit_allocations a JOIN ar.invoices i ON i.id = a.invoice_id
	                 WHERE a.credit_id = c.id AND i.status <> 'void' AND i.issue_date <= $2::date), 0)
	FROM ar.credits c
	WHERE c.company_id = $3::uuid AND c.contact_id = $1::uuid AND c.status <> 'void' AND c.issue_date <= $2::date
	UNION ALL
	SELECT 2, 'payment', p.payment_no, p.payment_date, NULL, p.currency, p.reference, p.amount,
	       COALESCE((SELECT sum(a.amount) FROM ar.payment_allocations a JOIN ar.invoices i ON i.id = a.invoice_id
	                 WHERE a.payment_id = p.id AND i.status <> 'void' AND i.issue_date <= $2::date), 0)
	FROM ar.payments p
	WHERE p.company_id = $3::uuid AND p.contact_id = $1::uuid AND p.status <> 'void' AND p.payment_date <= $2::date`

func badDate(name string) error {
	return &bizdoc.QueryError{Msg: name + " must be a date, YYYY-MM-DD"}
}

func isDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// Statement builds the statement of one customer from the first to the last
// day, both included. Inactive customers have one too.
func Statement(ctx context.Context, tx platform.Tx, partyID, from, to string) (CustomerStatement, error) {
	out := CustomerStatement{From: from, To: to}
	switch {
	case !settle.IsUUID(partyID):
		return out, bizdoc.ErrPartyNotFound
	case !isDate(from):
		return out, badDate("from")
	case !isDate(to):
		return out, badDate("to")
	case from > to:
		return out, &bizdoc.QueryError{Msg: "from is after to"}
	}
	var own string
	err := tx.QueryRowContext(ctx, `
		SELECT id::text, name, contact_name, address, currency FROM parties.parties
		WHERE id = $1::uuid AND company_id = $2::uuid AND party_type IN ('customer', 'both')`,
		partyID, string(tx.CompanyID())).
		Scan(&out.Party.ID, &out.Party.Name, &out.Party.ContactName, &out.Party.Address, &own)
	if errors.Is(err, sql.ErrNoRows) {
		return out, bizdoc.ErrPartyNotFound
	}
	if err != nil {
		return out, fmt.Errorf("ar: statement customer: %w", err)
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT d.kind, d.number, d.day::text, COALESCE(d.due_date::text, ''), d.currency, d.reference,
		       d.total::text, d.settled::text, d.day < $4::date, GREATEST(0, $2::date - COALESCE(d.due_date, $2::date))
		FROM (`+statementDocs+`) d
		ORDER BY d.day, d.ord, d.number`, partyID, to, string(tx.CompanyID()), from)
	if err != nil {
		return out, fmt.Errorf("ar: statement: %w", err)
	}
	defer rows.Close()
	sections := map[string]*StatementSection{}
	var order []string
	section := func(cur string) *StatementSection {
		s := sections[cur]
		if s == nil {
			s = &StatementSection{Currency: cur, Lines: []StatementLine{}, Open: []StatementItem{}}
			sections[cur] = s
			order = append(order, cur)
		}
		return s
	}
	section(own) // the customer's own currency comes first
	for rows.Next() {
		var d StatementItem
		var cur, total, settled string
		var before bool
		if err := rows.Scan(&d.Kind, &d.Number, &d.Date, &d.DueDate, &cur, &d.Reference, &total, &settled, &before, &d.DaysOverdue); err != nil {
			return out, err
		}
		var ok1, ok2 bool
		d.Total, ok1 = platform.NewMoneyFromString(total)
		d.Settled, ok2 = platform.NewMoneyFromString(settled)
		if !ok1 || !ok2 {
			return out, fmt.Errorf("ar: statement: bad amount on %s", d.Number)
		}
		s := section(cur)
		l := StatementLine{Kind: d.Kind, Number: d.Number, Date: d.Date, DueDate: d.DueDate, Reference: d.Reference}
		if d.Kind == "invoice" {
			l.Debit = d.Total
		} else {
			l.Credit = d.Total
			d.Total, d.Settled = negate(d.Total), negate(d.Settled)
		}
		s.Closing = s.Closing.Add(d.Total)
		if before {
			s.Opening = s.Closing
		} else {
			s.Debit, s.Credit = s.Debit.Add(l.Debit), s.Credit.Add(l.Credit)
			l.Balance = s.Closing
			s.Lines = append(s.Lines, l)
		}
		if d.Balance = d.Total.Sub(d.Settled); !d.Balance.IsZero() {
			s.Open = append(s.Open, d)
			b := s.Aging.bucket(d)
			*b = b.Add(d.Balance)
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	for _, cur := range order {
		s := sections[cur]
		// Nothing in this currency; one section is always there.
		if s.Opening.IsZero() && s.Closing.IsZero() && len(s.Lines) == 0 && len(s.Open) == 0 && len(order) > 1 {
			continue
		}
		out.Sections = append(out.Sections, *s)
	}
	if len(out.Sections) == 0 {
		out.Sections = []StatementSection{*sections[own]}
	}
	return out, nil
}

func negate(m platform.Money) platform.Money { return platform.ZeroMoney().Sub(m) }

func (a *StatementAging) bucket(d StatementItem) *platform.Money {
	switch {
	case d.Kind != "invoice":
		return &a.Unapplied
	case d.DaysOverdue == 0:
		return &a.Current
	case d.DaysOverdue <= 30:
		return &a.D1To30
	case d.DaysOverdue <= 60:
		return &a.D31To60
	case d.DaysOverdue <= 90:
		return &a.D61To90
	}
	return &a.D90Plus
}

// StatementBalances lists the customers with a balance on a day, by name.
func StatementBalances(ctx context.Context, tx platform.Tx, to string) ([]StatementBalance, error) {
	if !isDate(to) {
		return nil, badDate("to")
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT p.id::text, p.name, m.currency, sum(m.amount)::text
		FROM (
			SELECT contact_id, currency, total AS amount FROM ar.invoices
			WHERE company_id = $2::uuid AND status <> 'void' AND issue_date <= $1::date
			UNION ALL
			SELECT contact_id, currency, -total FROM ar.credits
			WHERE company_id = $2::uuid AND status <> 'void' AND issue_date <= $1::date
			UNION ALL
			SELECT contact_id, currency, -amount FROM ar.payments
			WHERE company_id = $2::uuid AND status <> 'void' AND payment_date <= $1::date
		) m JOIN parties.parties p ON p.id = m.contact_id AND p.company_id = $2::uuid
		WHERE p.party_type IN ('customer', 'both')
		GROUP BY p.id, p.name, m.currency HAVING sum(m.amount) <> 0
		ORDER BY lower(p.name), p.id, m.currency`, to, string(tx.CompanyID()))
	if err != nil {
		return nil, fmt.Errorf("ar: statement balances: %w", err)
	}
	defer rows.Close()
	out := []StatementBalance{}
	for rows.Next() {
		var id, name, cur, amount string
		if err := rows.Scan(&id, &name, &cur, &amount); err != nil {
			return nil, err
		}
		m, ok := platform.NewMoneyFromString(amount)
		if !ok {
			return nil, fmt.Errorf("ar: statement balances: bad amount for %s", id)
		}
		if n := len(out); n == 0 || out[n-1].ID != id {
			out = append(out, StatementBalance{ID: id, Name: name})
		}
		last := &out[len(out)-1]
		last.Balances = append(last.Balances, CurrencyBalance{Currency: cur, Balance: m})
	}
	return out, rows.Err()
}

// listStatements: GET /statements?to= — the customers with a balance that day.
func (s *Server) listStatements(w http.ResponseWriter, req *http.Request) {
	serveRead(s, w, req, func(tx platform.Tx) ([]StatementBalance, error) {
		return StatementBalances(req.Context(), tx, req.URL.Query().Get("to"))
	})
}

// getStatement: GET /statements/{id}?from=&to=.
func (s *Server) getStatement(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	serveRead(s, w, req, func(tx platform.Tx) (CustomerStatement, error) {
		return Statement(req.Context(), tx, chi.URLParam(req, "id"), q.Get("from"), q.Get("to"))
	})
}

func serveRead[T any](s *Server, w http.ResponseWriter, req *http.Request, read func(tx platform.Tx) (T, error)) {
	var out T
	err := s.db.InTx(req.Context(), platform.CompanyID(chi.URLParam(req, "companyID")), func(tx platform.Tx) error {
		var e error
		out, e = read(tx)
		return e
	})
	if err != nil {
		bizdoc.Fail(w, "ar", Settle, err, "ar.read_failed")
		return
	}
	bizdoc.WriteJSON(w, http.StatusOK, out)
}
