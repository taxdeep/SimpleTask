package bizdoc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"citus/core/platform"
)

// DefaultDigits is the zero-padded width of a new sequence whose type sets none.
const DefaultDigits = 6

// SeqType is one numbered document type of a module.
type SeqType struct {
	Prefix    string // default prefix, e.g. "INV-"
	Docs      string // the documents table, e.g. ar.invoices
	NumberCol string // its number column, e.g. invoice_no
	Digits    int    // default width; 0 = DefaultDigits
	Yearly    bool   // numbered by year unless the settings say otherwise
	// Where narrows Docs to this type when the table holds several, e.g.
	// kind = 'deposit'. Numbers are unique in the whole table either way.
	Where string
}

func (t SeqType) digits() int {
	if t.Digits > 0 {
		return t.Digits
	}
	return DefaultDigits
}

// Sequences is a module's number sequences. Table has the columns
// (company_id, doc_type, prefix, digits, next_no, yearly); a yearly type
// counts in Years (company_id, doc_type, year, next_no) instead of next_no.
type Sequences struct {
	Table string
	Years string
	Types map[string]SeqType
	Order []string // the types in settings-page order
}

// ErrUnknownType is returned for a document type the module does not number.
var ErrUnknownType = errors.New("bizdoc: unknown document type")

// maxNumber is the largest running number a sequence can hold: 15 digits,
// which a browser still handles exactly.
const maxNumber = 999_999_999_999_999

// seqRow is a sequence as it numbers the documents of one year; next is that
// year's counter when the type is numbered by year.
type seqRow struct {
	prefix string
	digits int
	yearly bool
	year   int
	next   int64
}

// lead is everything before the running number.
func (r seqRow) lead() string {
	if r.yearly {
		return fmt.Sprintf("%s%04d-", r.prefix, r.year)
	}
	return r.prefix
}

func (r seqRow) format(n int64) string {
	return fmt.Sprintf("%s%0*d", r.lead(), r.digits, n)
}

// running is the running number in a hand-typed number of this sequence
// ("INV-0120" and "INV-120" both give 120); ok is false for any other text.
func (r seqRow) running(number string) (n int64, ok bool) {
	rest, ok := strings.CutPrefix(number, r.lead())
	if !ok || rest == "" || strings.Trim(rest, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(rest, 10, 64)
	return n, err == nil && n < maxNumber
}

// yearOf is the calendar year of a document date (YYYY-MM-DD).
func yearOf(date platform.Date) (int, error) {
	d, err := time.Parse("2006-01-02", string(date))
	if err != nil || d.Year() < 1000 {
		return 0, &InputError{Code: "bad_date", Msg: fmt.Sprintf("%q is not a date", string(date))}
	}
	return d.Year(), nil
}

// after is the number following the largest "lead + digits" number already
// used, so a sequence that starts on a company with history does not collide.
func (s Sequences) after(ctx context.Context, tx platform.Tx, t SeqType, lead string) (int64, error) {
	var maxNo sql.NullInt64
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT max(substr(%[1]s, length($2) + 1)::bigint)
		FROM %[2]s
		WHERE company_id = $1::uuid AND left(%[1]s, length($2)) = $2
		  AND substr(%[1]s, length($2) + 1) ~ '^[0-9]{1,18}$'`, t.NumberCol, t.Docs),
		string(tx.CompanyID()), lead).Scan(&maxNo)
	if err != nil {
		return 0, fmt.Errorf("bizdoc: initial number: %w", err)
	}
	return maxNo.Int64 + 1, nil
}

// load reads a type's sequence for the documents of a year. Without lock a
// missing row reads as the one it would start with; with lock (posting,
// settings) it is created first, and the type stays locked until the
// transaction ends, all its years included.
func (s Sequences) load(ctx context.Context, tx platform.Tx, docType string, year int, lock bool) (seqRow, SeqType, error) {
	t, ok := s.Types[docType]
	if !ok {
		return seqRow{}, SeqType{}, ErrUnknownType
	}
	fail := func(err error) (seqRow, SeqType, error) {
		return seqRow{}, t, fmt.Errorf("bizdoc: read sequence: %w", err)
	}
	co := string(tx.CompanyID())
	q := fmt.Sprintf(`SELECT prefix, digits, yearly, next_no FROM %s WHERE company_id = $1::uuid AND doc_type = $2`, s.Table)
	if lock {
		q += " FOR UPDATE"
	}
	read := func() (seqRow, error) {
		r := seqRow{year: year}
		err := tx.QueryRowContext(ctx, q, co, docType).Scan(&r.prefix, &r.digits, &r.yearly, &r.next)
		return r, err
	}
	r, err := read()
	if errors.Is(err, sql.ErrNoRows) {
		r = seqRow{prefix: t.Prefix, digits: t.digits(), yearly: t.Yearly, year: year}
		if !lock {
			r.next, err = s.after(ctx, tx, t, r.lead())
			return r, t, err
		}
		if r.next, err = s.after(ctx, tx, t, r.prefix); err != nil {
			return r, t, err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
			INSERT INTO %s (company_id, doc_type, prefix, digits, next_no, yearly)
			VALUES ($1::uuid, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING`, s.Table),
			co, docType, r.prefix, r.digits, r.next, r.yearly); err != nil {
			return seqRow{}, t, fmt.Errorf("bizdoc: create sequence: %w", err)
		}
		r, err = read()
	}
	if err != nil {
		return fail(err)
	}
	if r.yearly {
		if r.next, err = s.yearNext(ctx, tx, docType, t, r); err != nil {
			return fail(err)
		}
	}
	return r, t, nil
}

// yearNext is the counter of r's year, or where that year would start.
func (s Sequences) yearNext(ctx context.Context, tx platform.Tx, docType string, t SeqType, r seqRow) (int64, error) {
	var n int64
	err := tx.QueryRowContext(ctx, fmt.Sprintf(
		`SELECT next_no FROM %s WHERE company_id = $1::uuid AND doc_type = $2 AND year = $3`, s.Years),
		string(tx.CompanyID()), docType, r.year).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return s.after(ctx, tx, t, r.lead())
	}
	return n, err
}

// setNext stores the counter r counts in: its year's, or the type's.
func (s Sequences) setNext(ctx context.Context, tx platform.Tx, docType string, r seqRow, next int64) error {
	q := fmt.Sprintf(`UPDATE %s SET next_no = $3 WHERE company_id = $1::uuid AND doc_type = $2`, s.Table)
	args := []any{string(tx.CompanyID()), docType, next}
	if r.yearly {
		q = fmt.Sprintf(`INSERT INTO %s (company_id, doc_type, next_no, year) VALUES ($1::uuid, $2, $3, $4)
			ON CONFLICT (company_id, doc_type, year) DO UPDATE SET next_no = EXCLUDED.next_no`, s.Years)
		args = append(args, r.year)
	}
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("bizdoc: advance sequence: %w", err)
	}
	return nil
}

// firstFree is the first number >= r.next not already used by a document
// (a hand-typed number may have taken it).
func (s Sequences) firstFree(ctx context.Context, tx platform.Tx, r seqRow, t SeqType) (int64, error) {
	n := r.next
	for i := 0; i < 1000; i++ {
		used, err := s.used(ctx, tx, t, r.format(n))
		if err != nil {
			return 0, err
		}
		if !used {
			return n, nil
		}
		n++
	}
	return n, nil
}

func (s Sequences) used(ctx context.Context, tx platform.Tx, t SeqType, number string) (bool, error) {
	var used bool
	err := tx.QueryRowContext(ctx, fmt.Sprintf(
		`SELECT EXISTS (SELECT 1 FROM %s WHERE company_id = $1::uuid AND %s = $2)`, t.Docs, t.NumberCol),
		string(tx.CompanyID()), number).Scan(&used)
	if err != nil {
		return false, fmt.Errorf("bizdoc: check number: %w", err)
	}
	return used, nil
}

// NextNumber is the number the next document will get, and its parts, by
// which a form can tell that a typed number skips ahead.
type NextNumber struct {
	Number string `json:"number"`
	Lead   string `json:"lead"` // everything before the running number
	Next   int64  `json:"next"`
	Digits int    `json:"digits"`
}

// Preview returns the number the next document of the type with that date
// ("" = today) will get. It reserves nothing: two users may see the same
// preview, and the second to post it gets the documents table's
// unique-constraint error.
func (s Sequences) Preview(ctx context.Context, tx platform.Tx, docType string, date platform.Date) (NextNumber, error) {
	year := time.Now().Year()
	if date != "" {
		var err error
		if year, err = yearOf(date); err != nil {
			return NextNumber{}, err
		}
	}
	r, t, err := s.load(ctx, tx, docType, year, false)
	if err != nil {
		return NextNumber{}, err
	}
	n, err := s.firstFree(ctx, tx, r, t)
	if err != nil {
		return NextNumber{}, err
	}
	return NextNumber{Number: r.format(n), Lead: r.lead(), Next: n, Digits: r.digits}, nil
}

// Use is the number a document is posted with.
type Use struct {
	Number string        // "" = the sequence's next number
	Date   platform.Date // the document's date, for types numbered by year
	// Continue makes the sequence go on from a hand-typed number that is
	// ahead of it; otherwise a hand-typed number leaves the sequence alone.
	Continue bool
}

// Consume is called in the posting transaction with the number being used
// and returns the document's number. The sequence advances when that is its
// next number, or on Continue.
func (s Sequences) Consume(ctx context.Context, tx platform.Tx, docType string, u Use) (string, error) {
	year, dateErr := yearOf(u.Date)
	r, t, err := s.load(ctx, tx, docType, year, true)
	if err != nil {
		return "", err
	}
	if r.yearly && dateErr != nil {
		return "", dateErr
	}
	n, err := s.firstFree(ctx, tx, r, t)
	if err != nil {
		return "", err
	}
	cur := r.format(n)
	if u.Number == "" || u.Number == cur {
		return cur, s.setNext(ctx, tx, docType, r, n+1)
	}
	if u.Continue {
		if typed, ok := r.running(u.Number); ok && typed >= n {
			return u.Number, s.setNext(ctx, tx, docType, r, typed+1)
		}
	}
	return u.Number, nil
}

// Take is Consume for a new document: a number already used is refused.
func (s Sequences) Take(ctx context.Context, tx platform.Tx, docType string, u Use) (string, error) {
	no, err := s.Consume(ctx, tx, docType, u)
	if err != nil {
		return "", err
	}
	if taken, err := s.Taken(ctx, tx, docType, no); err != nil {
		return "", err
	} else if taken {
		return "", &NumberTakenError{Number: no}
	}
	return no, nil
}

// Taken reports whether number is already used by a document of the type.
func (s Sequences) Taken(ctx context.Context, tx platform.Tx, docType, number string) (bool, error) {
	t, ok := s.Types[docType]
	if !ok {
		return false, ErrUnknownType
	}
	return s.used(ctx, tx, t, number)
}

// IsUniqueViolation reports whether err is a PostgreSQL unique-constraint
// violation (optionally of the named constraint).
func IsUniqueViolation(err error, constraint string) bool {
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.Code != "23505" {
		return false
	}
	return constraint == "" || pe.ConstraintName == constraint
}

// NumberTakenError is returned when a document number is already in use.
type NumberTakenError struct{ Number string }

func (e *NumberTakenError) Error() string { return "number " + e.Number + " is already used" }
