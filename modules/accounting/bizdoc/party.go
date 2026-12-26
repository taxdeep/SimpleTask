package bizdoc

import (
	"context"
	"database/sql"
	"encoding/json"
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
// party's currency; what it has in other currencies is in Others.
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
	Address          string  `json:"address"`
	ShippingAddress  string  `json:"shipping_address"`
	TaxRegNo         string  `json:"tax_reg_no"`
	Notes            string  `json:"notes"`
	// Balance = open documents − unallocated payments − unused credit notes
	// (negative = prepaid).
	Balance     string `json:"balance"`
	Overdue     string `json:"overdue"`
	Unallocated string `json:"unallocated"`
	// Others: the balances in currencies other than the party's.
	Others json.RawMessage `json:"others"`
}

func (s PartySpec) typeList() string {
	q := make([]string, len(s.Types))
	for i, t := range s.Types {
		q[i] = "'" + t + "'"
	}
	return "(" + strings.Join(q, ",") + ")"
}

// balanceJoin computes, per party p, as of the SQL date expression asOf, its
// balance, overdue and unallocated amounts in its own currency, and what it
// has in any other currency (others, a JSON array of PartyTotal). Balance =
// open documents − unallocated payments − unused credit notes.
func (s PartySpec) balanceJoin(asOf string) string {
	return fmt.Sprintf(`
		LEFT JOIN LATERAL (
			SELECT COALESCE(sum(c.balance) FILTER (WHERE c.currency = p.currency), 0) AS balance,
			       COALESCE(sum(c.overdue) FILTER (WHERE c.currency = p.currency), 0) AS overdue,
			       COALESCE(sum(c.unallocated) FILTER (WHERE c.currency = p.currency), 0) AS unallocated,
			       COALESCE(json_agg(json_build_object('currency', c.currency, 'balance', c.balance::text, 'overdue', c.overdue::text)
			                ORDER BY c.currency) FILTER (WHERE c.currency <> p.currency AND (c.balance <> 0 OR c.overdue <> 0)), '[]') AS others,
			       COALESCE(bool_or(c.balance <> 0), false) AS has_balance,
			       COALESCE(bool_or(c.overdue > 0), false) AS has_overdue
			FROM (
				SELECT m.currency, sum(m.open - m.unused) AS balance, sum(m.overdue) AS overdue, sum(m.unused) AS unallocated
				FROM (
					SELECT d.currency, d.total - d.amount_paid AS open,
					       CASE WHEN d.due_date < %[1]s THEN d.total - d.amount_paid ELSE 0 END AS overdue, 0 AS unused
					FROM %[2]s d
					WHERE d.company_id = p.company_id AND d.%[3]s = p.id AND d.status <> 'void' AND d.%[4]s <= %[1]s
					UNION ALL
					SELECT x.currency, 0, 0, x.amount - COALESCE((SELECT sum(a.amount) FROM %[6]s a WHERE a.payment_id = x.id), 0)
					FROM %[5]s x
					WHERE x.company_id = p.company_id AND x.%[7]s = p.id AND x.status <> 'void' AND x.payment_date <= %[1]s
					UNION ALL
					SELECT x.currency, 0, 0, x.total - COALESCE((SELECT sum(a.amount) FROM %[9]s a WHERE a.credit_id = x.id), 0)
					FROM %[8]s x
					WHERE x.company_id = p.company_id AND x.%[10]s = p.id AND x.status <> 'void' AND x.issue_date <= %[1]s
				) m GROUP BY m.currency
			) c
		) b ON true`,
		asOf, s.Docs, s.DocParty, s.DocDate, s.Payments, s.Allocs, s.PayParty,
		s.Credits, s.CreditAllocs, s.CreditParty)
}

var partyStatus = map[string]string{
	"active":      "p.is_active",
	"inactive":    "NOT p.is_active",
	"has_balance": "p.is_active AND b.has_balance",
	"overdue":     "p.is_active AND b.has_overdue",
}

var partySorts = map[string]string{
	"party":   "lower(p.name)",
	"name":    "lower(p.name)",
	"balance": "b.balance",
	"overdue": "b.overdue",
}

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

// ListParties lists the line's parties with balances (BL-01 §2.8). Status
// values: active (the default when none is given), inactive, has_balance,
// overdue (the last two only count active parties, and any currency).
// status_counts.all is the number of active parties.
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
		base.add("concat_ws(E'\\n', p.name, p.contact_name, p.email, p.phone, p.tax_reg_no, p.address, p.shipping_address, p.notes) ILIKE ?", pat)
	}
	if q.Currency != "" {
		// Its own currency, or one it has a balance in.
		base.add("? IN (SELECT p.currency UNION ALL SELECT o->>'currency' FROM json_array_elements(b.others) o)", q.Currency)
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
		       p.payment_terms_days, p.credit_limit::text, p.address, p.shipping_address, p.tax_reg_no, p.notes,
		       b.balance::text, b.overdue::text, b.unallocated::text, b.others
		FROM %s WHERE %s ORDER BY %s%s LIMIT $%d OFFSET $%d`,
		from, w.sql(), sortExpr, dir, len(w.args)+1, len(w.args)+2), args...)
	if err != nil {
		return PartyPage{}, fmt.Errorf("bizdoc: party list: %w", err)
	}
	for rows.Next() {
		var r PartyRow
		var terms sql.NullInt64
		var limit sql.NullString
		var others []byte
		if err := rows.Scan(&r.ID, &r.Type, &r.Name, &r.ContactName, &r.Email, &r.Phone, &r.Currency, &r.IsActive,
			&terms, &limit, &r.Address, &r.ShippingAddress, &r.TaxRegNo, &r.Notes, &r.Balance, &r.Overdue, &r.Unallocated, &others); err != nil {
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
		r.Others = others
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
		SELECT x.currency, count(*) FILTER (WHERE x.own), sum(x.balance)::text, sum(x.overdue)::text
		FROM %s CROSS JOIN LATERAL (
			SELECT p.currency, b.balance, b.overdue, true AS own
			UNION ALL
			SELECT o.currency, o.balance, o.overdue, false
			FROM json_to_recordset(b.others) AS o(currency text, balance numeric, overdue numeric)
		) x
		WHERE %s GROUP BY 1 ORDER BY 1`, from, w.sql()), w.args...)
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
	// Others: the balances in currencies other than the party's.
	Others json.RawMessage `json:"others"`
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
	var others []byte
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		WITH a AS (SELECT COALESCE(NULLIF($2,'')::date, current_date) AS d)
		SELECT p.id::text, p.currency, (SELECT d FROM a)::text,
		       b.balance::text, b.overdue::text, b.unallocated::text,
		       p.credit_limit::text, (p.credit_limit - b.balance)::text, b.others
		FROM parties.parties p %s
		WHERE p.id = $1::uuid AND p.company_id = $3::uuid AND p.party_type IN %s`,
		s.balanceJoin("(SELECT d FROM a)"), s.typeList()), partyID, asOf, string(tx.CompanyID())).
		Scan(&out.PartyID, &out.Currency, &out.AsOf, &out.Balance, &out.Overdue, &out.Unallocated, &limit, &avail, &others)
	if errors.Is(err, sql.ErrNoRows) {
		return Summary{}, ErrPartyNotFound
	}
	if err != nil {
		return Summary{}, fmt.Errorf("bizdoc: party summary: %w", err)
	}
	out.Others = others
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
