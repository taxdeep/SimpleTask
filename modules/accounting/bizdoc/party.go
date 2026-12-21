package bizdoc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"citus/core/platform"
)

// PartySpec describes one business line's side of the parties: which party
// types it serves and the tables its balances come from. Balances live in
// the AR / AP modules, so the party list with balances and the party
// summary are served from there (core/parties must not depend on modules).
type PartySpec struct {
	Types    []string // party_type values served, e.g. customer, both
	Docs     string   // ar.invoices
	DocParty string   // contact_id
	DocNo    string   // invoice_no
	DocDate  string   // issue_date
	Payments string   // ar.payments
	PayParty string   // contact_id
	Allocs   string   // ar.payment_allocations (payment_id, amount)
	// Credit notes (issue_date, total) and their allocations (credit_id):
	// their unused amount counts as unallocated, like unapplied cash.
	Credits      string // ar.credits
	CreditParty  string // contact_id
	CreditAllocs string // ar.credit_allocations
}

// PartyRow is one row of the party list with balances. Amounts are in the
// party's currency: documents in other currencies are not included.
type PartyRow struct {
	ID               string  `json:"id"`
	Type             string  `json:"type"`
	Name             string  `json:"name"`
	ContactName      string  `json:"contact_name"`
	Email            string  `json:"email"`
	Phone            string  `json:"phone"`
	Currency         string  `json:"currency"`
	IsActive         bool    `json:"is_active"`
	PaymentTermsDays *int    `json:"payment_terms_days"`
	CreditLimit      *string `json:"credit_limit"`
	// Balance = open documents − unallocated payments − unused credit notes
	// (negative = prepaid).
	Balance     string `json:"balance"`
	Overdue     string `json:"overdue"`
	Unallocated string `json:"unallocated"`
}

func (s PartySpec) typeList() string {
	q := make([]string, len(s.Types))
	for i, t := range s.Types {
		q[i] = "'" + t + "'"
	}
	return "(" + strings.Join(q, ",") + ")"
}

// balanceJoin computes, per party p, its open, overdue and unallocated
// amounts as of the SQL date expression asOf.
func (s PartySpec) balanceJoin(asOf string) string {
	return fmt.Sprintf(`
		LEFT JOIN LATERAL (
			SELECT COALESCE(sum(d.total - d.amount_paid), 0) AS open,
			       COALESCE(sum(d.total - d.amount_paid) FILTER (WHERE d.due_date < %[1]s), 0) AS overdue
			FROM %[2]s d
			WHERE d.company_id = p.company_id AND d.%[3]s = p.id AND d.status <> 'void'
			  AND d.currency = p.currency AND d.%[4]s <= %[1]s) b ON true
		LEFT JOIN LATERAL (
			SELECT COALESCE(sum(x.amount - COALESCE(al.amt, 0)), 0) AS unallocated
			FROM %[5]s x
			LEFT JOIN LATERAL (SELECT sum(a.amount) AS amt FROM %[6]s a WHERE a.payment_id = x.id) al ON true
			WHERE x.company_id = p.company_id AND x.%[7]s = p.id AND x.status <> 'void'
			  AND x.currency = p.currency AND x.payment_date <= %[1]s) u ON true
		LEFT JOIN LATERAL (
			SELECT COALESCE(sum(x.total - COALESCE(al.amt, 0)), 0) AS unused
			FROM %[8]s x
			LEFT JOIN LATERAL (SELECT sum(a.amount) AS amt FROM %[9]s a WHERE a.credit_id = x.id) al ON true
			WHERE x.company_id = p.company_id AND x.%[10]s = p.id AND x.status <> 'void'
			  AND x.currency = p.currency AND x.issue_date <= %[1]s) c ON true`,
		asOf, s.Docs, s.DocParty, s.DocDate, s.Payments, s.Allocs, s.PayParty,
		s.Credits, s.CreditAllocs, s.CreditParty)
}

var partyStatus = map[string]string{
	"active":      "p.is_active",
	"inactive":    "NOT p.is_active",
	"has_balance": "p.is_active AND (b.open - (u.unallocated + c.unused)) <> 0",
	"overdue":     "p.is_active AND b.overdue > 0",
}

var partySorts = map[string]string{
	"party":   "lower(p.name)",
	"name":    "lower(p.name)",
	"balance": "(b.open - (u.unallocated + c.unused))",
	"overdue": "b.overdue",
}

// ListParties lists the line's parties with balances (BL-01 §2.8). Status
// values: active (the default when none is given), inactive, has_balance,
// overdue (the last two only count active parties). status_counts.all is
// the number of active parties.
// PartyTotal is one per-currency sum over the filtered parties.
type PartyTotal struct {
	Currency string `json:"currency"`
	Balance  string `json:"balance"`
	Overdue  string `json:"overdue"`
}

// PartyPage is the party list envelope (same shape as Page, own totals).
type PartyPage struct {
	Items        []PartyRow     `json:"items"`
	NextCursor   *string        `json:"next_cursor"`
	TotalCount   int            `json:"total_count"`
	Totals       []PartyTotal   `json:"totals"`
	StatusCounts map[string]int `json:"status_counts"`
}

func ListParties(ctx context.Context, tx platform.Tx, s PartySpec, companyID platform.CompanyID, v url.Values) (PartyPage, error) {
	q, err := ParseQuery(v)
	if err != nil {
		return PartyPage{}, err
	}
	if len(q.Statuses) == 0 {
		q.Statuses = []string{"active"}
	}
	sortKey := q.Sort
	if sortKey == "" {
		sortKey = "party"
	}
	desc := strings.HasPrefix(sortKey, "-")
	sortExpr, ok := partySorts[strings.TrimPrefix(sortKey, "-")]
	if !ok {
		return PartyPage{}, badQuery("unknown sort %q", sortKey)
	}
	dir := " ASC NULLS LAST, p.id ASC"
	if desc {
		dir = " DESC NULLS LAST, p.id DESC"
	}

	base := &where{}
	base.add("p.company_id = ?::uuid", string(companyID))
	base.conds = append(base.conds, "p.party_type IN "+s.typeList())
	if q.Q != "" {
		pat := "%" + escapeLike(q.Q) + "%"
		base.add("(p.name ILIKE ? OR p.email ILIKE ? OR p.phone ILIKE ? OR p.contact_name ILIKE ?)", pat, pat, pat, pat)
	}
	if q.Currency != "" {
		base.add("p.currency = ?", q.Currency)
	}
	w := base.clone()
	var ors []string
	for _, st := range q.Statuses {
		c, ok := partyStatus[st]
		if !ok {
			return PartyPage{}, badQuery("unknown status %q", st)
		}
		ors = append(ors, "("+c+")")
	}
	w.conds = append(w.conds, "("+strings.Join(ors, " OR ")+")")

	from := "parties.parties p" + s.balanceJoin("current_date")
	page := PartyPage{Items: make([]PartyRow, 0), Totals: make([]PartyTotal, 0), StatusCounts: map[string]int{}}
	args := append(append([]any(nil), w.args...), q.Limit+1, q.Offset)
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT p.id::text, p.party_type, p.name, p.contact_name, p.email, p.phone, p.currency, p.is_active,
		       p.payment_terms_days, p.credit_limit::text,
		       (b.open - (u.unallocated + c.unused))::text, b.overdue::text, (u.unallocated + c.unused)::text
		FROM %s WHERE %s ORDER BY %s%s LIMIT $%d OFFSET $%d`,
		from, w.sql(), sortExpr, dir, len(w.args)+1, len(w.args)+2), args...)
	if err != nil {
		return PartyPage{}, fmt.Errorf("bizdoc: party list: %w", err)
	}
	for rows.Next() {
		var r PartyRow
		var terms sql.NullInt64
		var limit sql.NullString
		if err := rows.Scan(&r.ID, &r.Type, &r.Name, &r.ContactName, &r.Email, &r.Phone, &r.Currency, &r.IsActive,
			&terms, &limit, &r.Balance, &r.Overdue, &r.Unallocated); err != nil {
			rows.Close()
			return PartyPage{}, err
		}
		if terms.Valid {
			n := int(terms.Int64)
			r.PaymentTermsDays = &n
		}
		if limit.Valid {
			r.CreditLimit = &limit.String
		}
		page.Items = append(page.Items, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return PartyPage{}, err
	}
	if len(page.Items) > q.Limit {
		page.Items = page.Items[:q.Limit]
		c := encodeCursor(q.Offset + q.Limit)
		page.NextCursor = &c
	}

	rows, err = tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT p.currency, count(*), COALESCE(sum(b.open - (u.unallocated + c.unused)), 0)::text, COALESCE(sum(b.overdue), 0)::text
		FROM %s WHERE %s GROUP BY 1 ORDER BY 1`, from, w.sql()), w.args...)
	if err != nil {
		return PartyPage{}, fmt.Errorf("bizdoc: party totals: %w", err)
	}
	for rows.Next() {
		var t PartyTotal
		var n int
		if err := rows.Scan(&t.Currency, &n, &t.Balance, &t.Overdue); err != nil {
			rows.Close()
			return PartyPage{}, err
		}
		page.TotalCount += n
		page.Totals = append(page.Totals, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return PartyPage{}, err
	}

	var all, inactive, hasBal, overdue int
	if err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT count(*) FILTER (WHERE %s), count(*) FILTER (WHERE %s),
		       count(*) FILTER (WHERE %s), count(*) FILTER (WHERE %s)
		FROM %s WHERE %s`, partyStatus["active"], partyStatus["inactive"], partyStatus["has_balance"],
		partyStatus["overdue"], from, base.sql()), base.args...).Scan(&all, &inactive, &hasBal, &overdue); err != nil {
		return PartyPage{}, fmt.Errorf("bizdoc: party counts: %w", err)
	}
	page.StatusCounts = map[string]int{"all": all, "active": all, "inactive": inactive, "has_balance": hasBal, "overdue": overdue}
	return page, nil
}

// OpenDoc is an unsettled document in a party summary.
type OpenDoc struct {
	ID      string `json:"id"`
	Number  string `json:"number"`
	Date    string `json:"date"`
	DueDate string `json:"due_date"`
	Total   string `json:"total"`
	Balance string `json:"balance"`
	Status  string `json:"status"`
}

// Summary is the party 360 header (BL-01 §2.8), in the party's currency.
type Summary struct {
	PartyID         string    `json:"party_id"`
	Currency        string    `json:"currency"`
	AsOf            string    `json:"as_of"`
	Balance         string    `json:"balance"`
	Overdue         string    `json:"overdue"`
	Unallocated     string    `json:"unallocated"`
	CreditLimit     *string   `json:"credit_limit"`
	AvailableCredit *string   `json:"available_credit"`
	YTDFrom         string    `json:"ytd_from"`
	YTDSales        string    `json:"ytd_sales"`
	LastPaymentDate *string   `json:"last_payment_date"`
	OpenDocs        []OpenDoc `json:"open_docs"`
}

// ErrPartyNotFound is returned when the party does not exist or is not of a
// type this line serves.
var ErrPartyNotFound = errors.New("bizdoc: party not found")

// PartySummary computes the summary of one party as of asOf (YYYY-MM-DD,
// "" = today). Documents and payments dated after asOf are left out;
// allocations are taken as they stand now. ytd_sales sums the line's
// documents (sales for AR, purchases for AP) from the start of the fiscal
// year containing asOf (1 January when no period covers it).
func PartySummary(ctx context.Context, tx platform.Tx, s PartySpec, partyID, asOf string) (Summary, error) {
	if !isUUID(partyID) {
		return Summary{}, ErrPartyNotFound
	}
	if asOf != "" && !dateRe.MatchString(asOf) {
		return Summary{}, badQuery("as_of must be YYYY-MM-DD")
	}
	var out Summary
	var limit, avail, lastPay sql.NullString
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		WITH a AS (SELECT COALESCE(NULLIF($2,'')::date, current_date) AS d)
		SELECT p.id::text, p.currency, (SELECT d FROM a)::text,
		       (b.open - (u.unallocated + c.unused))::text, b.overdue::text, (u.unallocated + c.unused)::text,
		       p.credit_limit::text, (p.credit_limit - (b.open - (u.unallocated + c.unused)))::text
		FROM parties.parties p %s
		WHERE p.id = $1::uuid AND p.company_id = $3::uuid AND p.party_type IN %s`,
		s.balanceJoin("(SELECT d FROM a)"), s.typeList()), partyID, asOf, string(tx.CompanyID())).
		Scan(&out.PartyID, &out.Currency, &out.AsOf, &out.Balance, &out.Overdue, &out.Unallocated, &limit, &avail)
	if errors.Is(err, sql.ErrNoRows) {
		return Summary{}, ErrPartyNotFound
	}
	if err != nil {
		return Summary{}, fmt.Errorf("bizdoc: party summary: %w", err)
	}
	if limit.Valid {
		out.CreditLimit = &limit.String
		out.AvailableCredit = &avail.String
	}

	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(
		         (SELECT min(p2.start_date) FROM gl.periods p2
		          WHERE p2.company_id = $2::uuid AND p2.fiscal_year =
		                (SELECT p1.fiscal_year FROM gl.periods p1
		                 WHERE p1.company_id = $2::uuid AND $1::date BETWEEN p1.start_date AND p1.end_date
		                 LIMIT 1)),
		         date_trunc('year', $1::date)::date)::text`,
		out.AsOf, string(tx.CompanyID())).Scan(&out.YTDFrom); err != nil {
		return Summary{}, fmt.Errorf("bizdoc: fiscal year start: %w", err)
	}
	if err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COALESCE(sum(total), 0)::text FROM %s
		WHERE %s = $1::uuid AND status <> 'void' AND currency = $2 AND %s BETWEEN $3::date AND $4::date`,
		s.Docs, s.DocParty, s.DocDate), partyID, out.Currency, out.YTDFrom, out.AsOf).Scan(&out.YTDSales); err != nil {
		return Summary{}, fmt.Errorf("bizdoc: ytd: %w", err)
	}
	if err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT max(payment_date)::text FROM %s
		WHERE %s = $1::uuid AND status <> 'void' AND payment_date <= $2::date`,
		s.Payments, s.PayParty), partyID, out.AsOf).Scan(&lastPay); err != nil {
		return Summary{}, fmt.Errorf("bizdoc: last payment: %w", err)
	}
	if lastPay.Valid {
		out.LastPaymentDate = &lastPay.String
	}

	out.OpenDocs = make([]OpenDoc, 0)
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT id::text, %[2]s, %[3]s::text, COALESCE(due_date::text, ''), total::text,
		       (total - amount_paid)::text, CASE WHEN amount_paid > 0 THEN 'partial' ELSE status END
		FROM %[1]s
		WHERE %[4]s = $1::uuid AND status <> 'void' AND total > amount_paid AND %[3]s <= $2::date
		ORDER BY due_date ASC NULLS LAST, %[3]s, %[2]s
		LIMIT 5`, s.Docs, s.DocNo, s.DocDate, s.DocParty), partyID, out.AsOf)
	if err != nil {
		return Summary{}, fmt.Errorf("bizdoc: open docs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var d OpenDoc
		if err := rows.Scan(&d.ID, &d.Number, &d.Date, &d.DueDate, &d.Total, &d.Balance, &d.Status); err != nil {
			return Summary{}, err
		}
		out.OpenDocs = append(out.OpenDocs, d)
	}
	return out, rows.Err()
}
