// Package bizdoc holds the pieces the AR and AP business lines share for their
// document lists and document numbers: list filtering / sorting / paging with
// per-currency totals and status counts, and the per-type number sequences.
// It knows nothing about a particular module: each list or sequence is
// described by a spec built from the module's own table and column names.
package bizdoc

import (
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"citus/core/platform"
)

// Limits on the page size.
const (
	DefaultLimit = 100
	MaxLimit     = 500
)

// Query is a parsed list request (BL-01 §2.1).
type Query struct {
	Q        string
	Statuses []string
	From     string // document date, inclusive
	To       string
	DueFrom  string // due date, inclusive
	DueTo    string
	Party    string
	Currency string
	Sort     string // key from Spec.Sorts, optional leading '-'
	Offset   int
	Limit    int
	// Paged is true when the caller asked for the paged envelope (it sent
	// limit or cursor). Without it the handlers keep the legacy bare array.
	Paged bool
}

// QueryError is a malformed list parameter; handlers answer it with 400.
type QueryError struct{ Msg string }

func (e *QueryError) Error() string { return e.Msg }

func badQuery(format string, a ...any) error { return &QueryError{Msg: fmt.Sprintf(format, a...)} }

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// ParseQuery reads the list parameters. Unknown sort keys and statuses are
// checked later against the spec, in Run.
func ParseQuery(v url.Values) (Query, error) {
	q := Query{
		Q:        strings.TrimSpace(v.Get("q")),
		From:     v.Get("from"),
		To:       v.Get("to"),
		DueFrom:  v.Get("due_from"),
		DueTo:    v.Get("due_to"),
		Party:    v.Get("party"),
		Currency: strings.ToUpper(strings.TrimSpace(v.Get("currency"))),
		Sort:     v.Get("sort"),
		Limit:    DefaultLimit,
	}
	for _, s := range strings.Split(v.Get("status"), ",") {
		if s = strings.TrimSpace(s); s != "" && s != "all" {
			q.Statuses = append(q.Statuses, s)
		}
	}
	for name, d := range map[string]string{"from": q.From, "to": q.To, "due_from": q.DueFrom, "due_to": q.DueTo} {
		if d != "" && !dateRe.MatchString(d) {
			return Query{}, badQuery("%s must be YYYY-MM-DD", name)
		}
	}
	if q.Party != "" && !isUUID(q.Party) {
		return Query{}, badQuery("party must be a UUID")
	}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return Query{}, badQuery("limit must be a positive integer")
		}
		if n > MaxLimit {
			n = MaxLimit
		}
		q.Limit = n
		q.Paged = true
	}
	if c := v.Get("cursor"); c != "" {
		off, err := decodeCursor(c)
		if err != nil {
			return Query{}, badQuery("invalid cursor")
		}
		q.Offset = off
		q.Paged = true
	}
	return q, nil
}

// The cursor is opaque to clients; it carries the offset of the next page.
func encodeCursor(off int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o:" + strconv.Itoa(off)))
}

func decodeCursor(c string) (int, error) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil || !strings.HasPrefix(string(b), "o:") {
		return 0, fmt.Errorf("bad cursor")
	}
	n, err := strconv.Atoi(string(b[2:]))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("bad cursor")
	}
	return n, nil
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isUUID(s string) bool { return uuidRe.MatchString(s) }

// Spec describes one document list. All fields are SQL fragments written by
// the owning module (never user input). The document row alias is "d".
type Spec struct {
	From      string   // FROM clause with joins, e.g. "ar.invoices d LEFT JOIN parties.parties p ON …"
	Select    string   // columns for the item rows, scanned by the caller
	ID        string   // unique row id expression, the sort tie-breaker
	Date      string   // document date
	Due       string   // due date, "" when the document has none
	Party     string   // party id column
	Currency  string   // currency column
	Total     string   // amount summed into totals[].total
	Balance   string   // amount summed into totals[].balance
	Status    string   // display status expression
	Search    []string // text expressions matched by q (ILIKE); q also finds Total when it is an amount
	Sorts     map[string]string
	SortDef   string            // default sort key, e.g. "-date"
	Statuses  []string          // display statuses always present in status_counts
	Derived   map[string]string // derived status -> boolean condition
	VoidValue string            // stored status excluded from totals, usually "void"
}

// Total is one per-currency sum over the whole filtered result.
type Total struct {
	Currency string `json:"currency"`
	Total    string `json:"total"`
	Balance  string `json:"balance"`
}

// Page is the paged list envelope.
type Page[T any] struct {
	Items        []T            `json:"items"`
	NextCursor   *string        `json:"next_cursor"`
	TotalCount   int            `json:"total_count"`
	Totals       []Total        `json:"totals"`
	StatusCounts map[string]int `json:"status_counts"`
}

type where struct {
	conds []string
	args  []any
}

// add appends a condition whose placeholders are written as ? and numbered
// here. Conditions are module-written SQL; only args carry user input.
func (w *where) add(cond string, args ...any) {
	for _, a := range args {
		w.args = append(w.args, a)
		cond = strings.Replace(cond, "?", "$"+strconv.Itoa(len(w.args)), 1)
	}
	w.conds = append(w.conds, cond)
}

func (w *where) sql() string {
	if len(w.conds) == 0 {
		return "TRUE"
	}
	return strings.Join(w.conds, " AND ")
}

func (w *where) clone() *where {
	return &where{conds: append([]string(nil), w.conds...), args: append([]any(nil), w.args...)}
}

// escapeLike escapes the LIKE metacharacters of a user search string.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// filter builds the WHERE clause for q without the status filter; the
// company id is always $1. Derived-status conditions carry no placeholders.
func (s Spec) filter(companyID platform.CompanyID, q Query) *where {
	w := &where{}
	w.add("d.company_id = ?::uuid", string(companyID))
	if q.Q != "" && len(s.Search) > 0 {
		parts := make([]string, len(s.Search))
		for i, e := range s.Search {
			parts[i] = "COALESCE(" + e + ",'') ILIKE ?"
		}
		pat := "%" + escapeLike(q.Q) + "%"
		args := make([]any, len(parts))
		for i := range args {
			args[i] = pat
		}
		// An amount also finds the documents of exactly that total.
		if amount := platform.SearchAmount(q.Q); amount != "" {
			parts = append(parts, s.Total+" = ?::numeric")
			args = append(args, amount)
		}
		w.add("("+strings.Join(parts, " OR ")+")", args...)
	}
	if q.From != "" {
		w.add(s.Date+" >= ?::date", q.From)
	}
	if q.To != "" {
		w.add(s.Date+" <= ?::date", q.To)
	}
	if s.Due != "" {
		if q.DueFrom != "" {
			w.add(s.Due+" >= ?::date", q.DueFrom)
		}
		if q.DueTo != "" {
			w.add(s.Due+" <= ?::date", q.DueTo)
		}
	}
	if q.Party != "" {
		w.add(s.Party+" = ?::uuid", q.Party)
	}
	if q.Currency != "" {
		w.add(s.Currency+" = ?", q.Currency)
	}
	return w
}

func (s Spec) statusCond(w *where, statuses []string) error {
	if len(statuses) == 0 {
		return nil
	}
	known := map[string]bool{}
	for _, st := range s.Statuses {
		known[st] = true
	}
	var ors []string
	var plain []any
	for _, st := range statuses {
		if c, ok := s.Derived[st]; ok {
			ors = append(ors, "("+c+")")
			continue
		}
		if !known[st] {
			return badQuery("unknown status %q", st)
		}
		plain = append(plain, st)
	}
	if len(plain) > 0 {
		ph := make([]string, len(plain))
		for i, p := range plain {
			w.args = append(w.args, p)
			ph[i] = "$" + strconv.Itoa(len(w.args))
		}
		ors = append(ors, "("+s.Status+") IN ("+strings.Join(ph, ",")+")")
	}
	w.conds = append(w.conds, "("+strings.Join(ors, " OR ")+")")
	return nil
}

func (s Spec) orderBy(key string) (string, error) {
	if key == "" {
		key = s.SortDef
	}
	desc := strings.HasPrefix(key, "-")
	expr, ok := s.Sorts[strings.TrimPrefix(key, "-")]
	if !ok {
		return "", badQuery("unknown sort %q", key)
	}
	dir := " ASC NULLS LAST"
	if desc {
		dir = " DESC NULLS LAST"
	}
	tie := " ASC"
	if desc {
		tie = " DESC"
	}
	return expr + dir + ", " + s.ID + tie, nil
}

// Run executes the list: items (scanned by scan, one call per row), the
// total count, per-currency totals (void excluded) and status counts (same
// filter without the status parameter, derived statuses included, "all" =
// every document).
func Run[T any](ctx context.Context, tx platform.Tx, s Spec, companyID platform.CompanyID, q Query,
	scan func(*sql.Rows) (T, error)) (Page[T], error) {
	order, err := s.orderBy(q.Sort)
	if err != nil {
		return Page[T]{}, err
	}
	base := s.filter(companyID, q)
	w := base.clone()
	if err := s.statusCond(w, q.Statuses); err != nil {
		return Page[T]{}, err
	}

	page := Page[T]{Items: make([]T, 0), Totals: make([]Total, 0), StatusCounts: map[string]int{}}

	// Items: one extra row tells whether a next page exists.
	args := append(append([]any(nil), w.args...), q.Limit+1, q.Offset)
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`,
		s.Select, s.From, w.sql(), order, len(w.args)+1, len(w.args)+2), args...)
	if err != nil {
		return Page[T]{}, fmt.Errorf("bizdoc: list: %w", err)
	}
	for rows.Next() {
		it, err := scan(rows)
		if err != nil {
			rows.Close()
			return Page[T]{}, err
		}
		page.Items = append(page.Items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Page[T]{}, err
	}
	if len(page.Items) > q.Limit {
		page.Items = page.Items[:q.Limit]
		c := encodeCursor(q.Offset + q.Limit)
		page.NextCursor = &c
	}

	// Count and per-currency totals of the filtered result.
	rows, err = tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT %s, count(*),
		       COALESCE(sum(%s) FILTER (WHERE d.status <> '%s'), 0)::text,
		       COALESCE(sum(%s) FILTER (WHERE d.status <> '%s'), 0)::text,
		       count(*) FILTER (WHERE d.status <> '%s')
		FROM %s WHERE %s GROUP BY 1 ORDER BY 1`,
		s.Currency, s.Total, s.VoidValue, s.Balance, s.VoidValue, s.VoidValue, s.From, w.sql()), w.args...)
	if err != nil {
		return Page[T]{}, fmt.Errorf("bizdoc: totals: %w", err)
	}
	for rows.Next() {
		var t Total
		var n, live int
		if err := rows.Scan(&t.Currency, &n, &t.Total, &t.Balance, &live); err != nil {
			rows.Close()
			return Page[T]{}, err
		}
		page.TotalCount += n
		if live > 0 {
			page.Totals = append(page.Totals, t)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Page[T]{}, err
	}

	// Status counts, ignoring the status parameter.
	for _, st := range s.Statuses {
		page.StatusCounts[st] = 0
	}
	rows, err = tx.QueryContext(ctx, fmt.Sprintf(`SELECT %s, count(*) FROM %s WHERE %s GROUP BY 1`,
		s.Status, s.From, base.sql()), base.args...)
	if err != nil {
		return Page[T]{}, fmt.Errorf("bizdoc: status counts: %w", err)
	}
	all := 0
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			rows.Close()
			return Page[T]{}, err
		}
		page.StatusCounts[st] = n
		all += n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Page[T]{}, err
	}
	page.StatusCounts["all"] = all
	if len(s.Derived) > 0 {
		keys := make([]string, 0, len(s.Derived))
		for k := range s.Derived {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		cols := make([]string, len(keys))
		for i, k := range keys {
			cols[i] = "count(*) FILTER (WHERE " + s.Derived[k] + ")"
		}
		dst := make([]any, len(keys))
		vals := make([]int, len(keys))
		for i := range vals {
			dst[i] = &vals[i]
		}
		if err := tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE %s`,
			strings.Join(cols, ", "), s.From, base.sql()), base.args...).Scan(dst...); err != nil {
			return Page[T]{}, fmt.Errorf("bizdoc: derived counts: %w", err)
		}
		for i, k := range keys {
			page.StatusCounts[k] = vals[i]
		}
	}
	return page, nil
}
