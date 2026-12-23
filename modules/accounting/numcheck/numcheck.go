// Package numcheck is the numbering check: which document, cheque and journal
// entry numbers are missing or void, and which vendor invoices were entered
// twice. It only reads.
package numcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"citus/core/platform"
	"citus/modules/accounting/bizdoc"
	"citus/modules/accounting/settle"
)

// Series is a series of numbers of one kind of document.
type Series struct {
	// Kind is "ar.invoice", …, "cheque" or "journal".
	Kind string `json:"kind"`
	// Account names the bank account of a cheque series.
	Account string `json:"account,omitempty"`
	bizdoc.Series
}

// Bill is a vendor's bill in a Duplicate.
type Bill struct {
	ID       string         `json:"id"`
	Number   string         `json:"number"`
	Date     string         `json:"date"`
	Total    platform.Money `json:"total"`
	Currency string         `json:"currency"`
}

// Duplicate is a vendor invoice number that stands on more than one bill.
type Duplicate struct {
	Vendor    string `json:"vendor"`
	Reference string `json:"reference"`
	Bills     []Bill `json:"bills"`
}

// Report is the whole check.
type Report struct {
	Series     []Series    `json:"series"`
	Duplicates []Duplicate `json:"duplicates"`
}

// Server serves GET /api/c/{companyID}/numbering/check.
type Server struct {
	db     *platform.DB
	groups []bizdoc.NumberGroup
}

// NewServer checks the given groups' documents, cheques and journal entries.
func NewServer(db *platform.DB, groups ...bizdoc.NumberGroup) *Server {
	return &Server{db: db, groups: groups}
}

// Register mounts the route.
func (s *Server) Register(r chi.Router) {
	r.Get("/api/c/{companyID}/numbering/check", func(w http.ResponseWriter, req *http.Request) {
		var out Report
		err := s.db.InTx(req.Context(), platform.CompanyID(chi.URLParam(req, "companyID")), func(tx platform.Tx) (err error) {
			out, err = s.check(req.Context(), tx)
			return err
		})
		if err != nil {
			bizdoc.Fail(w, "numbering", settle.Spec{}, err, "numbering.failed")
			return
		}
		bizdoc.WriteJSON(w, http.StatusOK, out)
	})
}

func (s *Server) check(ctx context.Context, tx platform.Tx) (Report, error) {
	out := Report{Series: []Series{}, Duplicates: []Duplicate{}}
	add := func(kind, account string, series []bizdoc.Series) {
		for _, x := range series {
			out.Series = append(out.Series, Series{Kind: kind, Account: account, Series: x})
		}
	}
	for _, g := range s.groups {
		for _, typ := range g.Seq.Order {
			series, err := g.Seq.Check(ctx, tx, typ)
			if err != nil {
				return out, err
			}
			add(g.Module+"."+typ, "", series)
		}
	}
	co := string(tx.CompanyID())

	// Cheques: a book per bank account. What it goes on from may be the start
	// of a new book, so nothing is missing past the last cheque written.
	var accounts []string
	books := map[string][]bizdoc.NumberedDoc{}
	if err := each(ctx, tx, `
		SELECT a.code || ' ' || a.name, q.id::text, q.number, q.status = 'void'
		FROM bank.cheques q JOIN gl.accounts a ON a.id = q.gl_account_id
		WHERE q.company_id = $1::uuid ORDER BY a.code, q.number_no`, co, func(scan func(...any) error) error {
		var account string
		var d bizdoc.NumberedDoc
		if err := scan(&account, &d.ID, &d.Number, &d.Void); err != nil {
			return err
		}
		if books[account] == nil {
			accounts = append(accounts, account)
		}
		books[account] = append(books[account], d)
		return nil
	}); err != nil {
		return out, err
	}
	for _, a := range accounts {
		add("cheque", a, bizdoc.BuildSeries(books[a], nil))
	}

	// Journal entries: a counter per fiscal year.
	var entries []bizdoc.NumberedDoc
	next := map[string]int64{}
	if err := each(ctx, tx, `SELECT id::text, fiscal_year, entry_no FROM gl.journal_entries WHERE company_id = $1::uuid`,
		co, func(scan func(...any) error) error {
			var id string
			var year, no int
			err := scan(&id, &year, &no)
			entries = append(entries, bizdoc.NumberedDoc{ID: id, Number: fmt.Sprintf("JE-%d-%05d", year, no)})
			return err
		}); err != nil {
		return out, err
	}
	if err := each(ctx, tx, `SELECT fiscal_year, last_entry_no FROM gl.entry_counters WHERE company_id = $1::uuid`,
		co, func(scan func(...any) error) error {
			var year int
			var last int64
			err := scan(&year, &last)
			next[fmt.Sprintf("JE-%d-", year)] = last + 1
			return err
		}); err != nil {
		return out, err
	}
	add("journal", "", bizdoc.BuildSeries(entries, next))

	// Vendor invoice numbers are compared without case, spaces and "#".
	err := each(ctx, tx, `
		SELECT COALESCE(v.name, ''), min(b.vendor_ref),
		       jsonb_agg(jsonb_build_object('id', b.id, 'number', b.bill_no, 'date', b.bill_date,
		           'total', b.total::text, 'currency', b.currency) ORDER BY b.bill_date, b.bill_no)
		FROM ap.bills b LEFT JOIN parties.parties v ON v.id = b.vendor_id
		WHERE b.company_id = $1::uuid AND b.status <> 'void'
		  AND regexp_replace(b.vendor_ref, '[[:space:]#]', '', 'g') <> ''
		GROUP BY b.vendor_id, v.name, upper(regexp_replace(b.vendor_ref, '[[:space:]#]', '', 'g'))
		HAVING count(*) > 1 ORDER BY 1, 2`, co, func(scan func(...any) error) error {
		var d Duplicate
		var bills []byte
		if err := scan(&d.Vendor, &d.Reference, &bills); err != nil {
			return err
		}
		if err := json.Unmarshal(bills, &d.Bills); err != nil {
			return err
		}
		out.Duplicates = append(out.Duplicates, d)
		return nil
	})
	return out, err
}

func each(ctx context.Context, tx platform.Tx, q, company string, row func(scan func(...any) error) error) error {
	rows, err := tx.QueryContext(ctx, q, company)
	if err != nil {
		return fmt.Errorf("numcheck: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := row(rows.Scan); err != nil {
			return fmt.Errorf("numcheck: %w", err)
		}
	}
	return rows.Err()
}
