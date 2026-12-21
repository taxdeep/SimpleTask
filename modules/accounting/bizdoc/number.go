package bizdoc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"citus/core/platform"
)

// DefaultDigits is the zero-padded width of a new sequence.
const DefaultDigits = 6

// SeqType is one numbered document type of a module.
type SeqType struct {
	Prefix    string // default prefix, e.g. "INV-"
	Docs      string // the documents table, e.g. ar.invoices
	NumberCol string // its number column, e.g. invoice_no
}

// Sequences is a module's number sequences, stored in Table with columns
// (company_id, doc_type, prefix, digits, next_no).
type Sequences struct {
	Table string
	Types map[string]SeqType
	Order []string // the types in settings-page order
}

// ErrUnknownType is returned for a document type the module does not number.
var ErrUnknownType = errors.New("bizdoc: unknown document type")

type seqRow struct {
	prefix string
	digits int
	next   int64
}

func (r seqRow) format(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) < r.digits {
		s = strings.Repeat("0", r.digits-len(s)) + s
	}
	return r.prefix + s
}

// initial is the row a type starts with: the default prefix and width, and
// the next number after the largest "prefix + digits" number already used
// (so turning numbering on for a company with history does not collide).
func (s Sequences) initial(ctx context.Context, tx platform.Tx, t SeqType) (seqRow, error) {
	r := seqRow{prefix: t.Prefix, digits: DefaultDigits, next: 1}
	var maxNo sql.NullInt64
	err := tx.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT max(substr(%[1]s, length($2) + 1)::bigint)
		FROM %[2]s
		WHERE company_id = $1::uuid AND left(%[1]s, length($2)) = $2
		  AND substr(%[1]s, length($2) + 1) ~ '^[0-9]{1,18}$'`, t.NumberCol, t.Docs),
		string(tx.CompanyID()), t.Prefix).Scan(&maxNo)
	if err != nil {
		return seqRow{}, fmt.Errorf("bizdoc: initial number: %w", err)
	}
	if maxNo.Valid {
		r.next = maxNo.Int64 + 1
	}
	return r, nil
}

// load reads the stored row. Without lock a missing row reads as the
// initial one; with lock (posting) the missing row is created first and the
// row stays locked until the transaction ends.
func (s Sequences) load(ctx context.Context, tx platform.Tx, docType string, lock bool) (seqRow, SeqType, error) {
	t, ok := s.Types[docType]
	if !ok {
		return seqRow{}, SeqType{}, ErrUnknownType
	}
	q := fmt.Sprintf(`SELECT prefix, digits, next_no FROM %s WHERE company_id = $1::uuid AND doc_type = $2`, s.Table)
	if lock {
		q += " FOR UPDATE"
	}
	read := func() (seqRow, error) {
		var r seqRow
		err := tx.QueryRowContext(ctx, q, string(tx.CompanyID()), docType).Scan(&r.prefix, &r.digits, &r.next)
		return r, err
	}
	r, err := read()
	if errors.Is(err, sql.ErrNoRows) {
		if r, err = s.initial(ctx, tx, t); err != nil || !lock {
			return r, t, err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
			INSERT INTO %s (company_id, doc_type, prefix, digits, next_no)
			VALUES ($1::uuid, $2, $3, $4, $5) ON CONFLICT DO NOTHING`, s.Table),
			string(tx.CompanyID()), docType, r.prefix, r.digits, r.next); err != nil {
			return seqRow{}, t, fmt.Errorf("bizdoc: create sequence: %w", err)
		}
		r, err = read()
	}
	if err != nil {
		return seqRow{}, t, fmt.Errorf("bizdoc: read sequence: %w", err)
	}
	return r, t, nil
}

// firstFree is the first number >= r.next not already used by a document
// (a hand-typed number may have taken it).
func (s Sequences) firstFree(ctx context.Context, tx platform.Tx, r seqRow, t SeqType) (int64, error) {
	n := r.next
	for i := 0; i < 1000; i++ {
		var used bool
		if err := tx.QueryRowContext(ctx, fmt.Sprintf(
			`SELECT EXISTS (SELECT 1 FROM %s WHERE company_id = $1::uuid AND %s = $2)`, t.Docs, t.NumberCol),
			string(tx.CompanyID()), r.format(n)).Scan(&used); err != nil {
			return 0, fmt.Errorf("bizdoc: check number: %w", err)
		}
		if !used {
			return n, nil
		}
		n++
	}
	return n, nil
}

// Preview returns the number the next document of the type will get. It
// reserves nothing: two users may see the same preview, and the second to
// post it gets the documents table's unique-constraint error.
func (s Sequences) Preview(ctx context.Context, tx platform.Tx, docType string) (string, error) {
	r, t, err := s.load(ctx, tx, docType, false)
	if err != nil {
		return "", err
	}
	n, err := s.firstFree(ctx, tx, r, t)
	if err != nil {
		return "", err
	}
	return r.format(n), nil
}

// Consume is called in the posting transaction with the number being used.
// If number is the sequence's current number it advances the sequence; a
// hand-typed number leaves the sequence alone. An empty number is replaced
// with the current number (and the sequence advances).
func (s Sequences) Consume(ctx context.Context, tx platform.Tx, docType, number string) (string, error) {
	r, t, err := s.load(ctx, tx, docType, true)
	if err != nil {
		return "", err
	}
	n, err := s.firstFree(ctx, tx, r, t)
	if err != nil {
		return "", err
	}
	cur := r.format(n)
	if number == "" {
		number = cur
	}
	if number == cur {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(
			`UPDATE %s SET next_no = $3 WHERE company_id = $1::uuid AND doc_type = $2`, s.Table),
			string(tx.CompanyID()), docType, n+1); err != nil {
			return "", fmt.Errorf("bizdoc: advance sequence: %w", err)
		}
	}
	return number, nil
}

// Taken reports whether number is already used by a document of the type.
func (s Sequences) Taken(ctx context.Context, tx platform.Tx, docType, number string) (bool, error) {
	t, ok := s.Types[docType]
	if !ok {
		return false, ErrUnknownType
	}
	var used bool
	err := tx.QueryRowContext(ctx, fmt.Sprintf(
		`SELECT EXISTS (SELECT 1 FROM %s WHERE company_id = $1::uuid AND %s = $2)`, t.Docs, t.NumberCol),
		string(tx.CompanyID()), number).Scan(&used)
	return used, err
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

// set stores a sequence's prefix, width and next number (settings page).
func (s Sequences) set(ctx context.Context, tx platform.Tx, n Numbering) error {
	_, err := tx.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO %s (company_id, doc_type, prefix, digits, next_no) VALUES ($1::uuid, $2, $3, $4, $5)
		ON CONFLICT (company_id, doc_type) DO UPDATE
		SET prefix = EXCLUDED.prefix, digits = EXCLUDED.digits, next_no = EXCLUDED.next_no`, s.Table),
		string(tx.CompanyID()), n.Type, n.Prefix, n.Digits, n.Next)
	if err != nil {
		return fmt.Errorf("bizdoc: save sequence: %w", err)
	}
	return nil
}
