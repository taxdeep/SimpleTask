package bizdoc

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"citus/core/audit"
	"citus/core/platform"
	"citus/modules/accounting/settle"
)

// NumberGroup is one module's sequences on the numbering page.
type NumberGroup struct {
	Module string
	Seq    Sequences
}

// NumberingServer serves the numbering of every document type of a company
// in one place: GET and PUT /api/c/{companyID}/numbering.
type NumberingServer struct {
	db     *platform.DB
	audit  *audit.Service
	groups []NumberGroup
}

// NewNumberingServer serves the groups in the given order.
func NewNumberingServer(db *platform.DB, a *audit.Service, groups ...NumberGroup) *NumberingServer {
	return &NumberingServer{db: db, audit: a, groups: groups}
}

// Register mounts the numbering routes.
func (s *NumberingServer) Register(r chi.Router) {
	r.Get("/api/c/{companyID}/numbering", s.serve)
	r.Put("/api/c/{companyID}/numbering", s.serve)
}

// NumberingRow is one document type on the numbering page.
type NumberingRow struct {
	Module string `json:"module"`
	Type   string `json:"type"`
	Prefix string `json:"prefix"`
	Yearly bool   `json:"yearly"`
	Digits int    `json:"digits"`
	// Next is the next running number when the type is not numbered by year,
	// NextYearly this calendar year's when it is.
	Next       int64 `json:"next"`
	NextYearly int64 `json:"next_yearly"`
	// Number is the next number in full, under the current settings.
	Number string `json:"number"`
}

// NumberingChange is a type's new settings. Next is only sent when the user
// changed it, so saving a page that was open for a while does not turn the
// counter back; it belongs to this calendar year when Yearly is on.
type NumberingChange struct {
	Module string `json:"module"`
	Type   string `json:"type"`
	Prefix string `json:"prefix"`
	Yearly bool   `json:"yearly"`
	Digits int    `json:"digits"`
	Next   *int64 `json:"next"`
	// Was is what the page showed before the change; it is refused when
	// somebody else changed the settings since. Omitted does not check.
	Was *NumberingWas `json:"was"`
}

// NumberingWas is a type's settings as a page showed them. The next number is
// not part of it: every document moves it on.
type NumberingWas struct {
	Prefix string `json:"prefix"`
	Yearly bool   `json:"yearly"`
	Digits int    `json:"digits"`
}

type numberingBody struct {
	Year  int            `json:"year"`
	Items []NumberingRow `json:"items"`
}

func (s *NumberingServer) serve(w http.ResponseWriter, req *http.Request) {
	var in struct {
		Items []NumberingChange `json:"items"`
	}
	if req.Method == http.MethodPut {
		if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
			WriteErr(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
	}
	ctx := req.Context()
	out := numberingBody{Year: time.Now().Year()}
	err := s.db.InTx(ctx, platform.CompanyID(chi.URLParam(req, "companyID")), func(tx platform.Tx) error {
		out.Items = []NumberingRow{}
		for _, c := range in.Items {
			if err := s.change(ctx, tx, c, out.Year); err != nil {
				return err
			}
		}
		for _, g := range s.groups {
			for _, typ := range g.Seq.Order {
				row, err := g.row(ctx, tx, typ, out.Year)
				if err != nil {
					return err
				}
				out.Items = append(out.Items, row)
			}
		}
		return nil
	})
	if err != nil {
		Fail(w, "numbering", settle.Spec{}, err, "numbering.failed")
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

// row reads a type's settings with the next number of both ways of counting.
func (g NumberGroup) row(ctx context.Context, tx platform.Tx, typ string, year int) (NumberingRow, error) {
	r, t, err := g.Seq.load(ctx, tx, typ, year, false)
	if err != nil {
		return NumberingRow{}, err
	}
	out := NumberingRow{Module: g.Module, Type: typ, Prefix: r.prefix, Yearly: r.yearly, Digits: r.digits}
	for _, yearly := range []bool{false, true} {
		v := r
		if v.yearly = yearly; yearly != r.yearly {
			if yearly {
				v.next, err = g.Seq.yearNext(ctx, tx, typ, t, v)
			} else {
				v.next, err = g.Seq.typeNext(ctx, tx, typ, t, v)
			}
			if err != nil {
				return NumberingRow{}, err
			}
		}
		if v.next, err = g.Seq.firstFree(ctx, tx, v, t); err != nil {
			return NumberingRow{}, err
		}
		if yearly {
			out.NextYearly = v.next
		} else {
			out.Next = v.next
		}
		if yearly == r.yearly {
			out.Number = v.format(v.next)
		}
	}
	return out, nil
}

// typeNext is the type's own counter, whether or not it is in use, or where
// it would start.
func (s Sequences) typeNext(ctx context.Context, tx platform.Tx, docType string, t SeqType, r seqRow) (int64, error) {
	var n int64
	err := tx.QueryRowContext(ctx, fmt.Sprintf(
		`SELECT next_no FROM %s WHERE company_id = $1::uuid AND doc_type = $2`, s.Table),
		string(tx.CompanyID()), docType).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return s.after(ctx, tx, t, r.prefix)
	}
	if err != nil {
		return 0, fmt.Errorf("bizdoc: read sequence: %w", err)
	}
	return n, nil
}

var prefixRe = regexp.MustCompile(`^[\p{L}\p{N}\-/_.]*$`)

func refuse(code, format string, a ...any) error {
	return &InputError{Code: code, Msg: fmt.Sprintf(format, a...)}
}

// change saves one type's settings if they differ, and records who did it.
// Numbers already given out stay as they are.
func (s *NumberingServer) change(ctx context.Context, tx platform.Tx, c NumberingChange, year int) error {
	name := c.Module + "." + c.Type
	var seq *Sequences
	for i := range s.groups {
		if s.groups[i].Module == c.Module {
			seq = &s.groups[i].Seq
		}
	}
	if seq == nil {
		return ErrUnknownType
	}
	c.Prefix = strings.TrimSpace(c.Prefix)
	switch {
	case utf8.RuneCountInString(c.Prefix) > 20:
		return refuse("bad_prefix", "%s: the prefix is longer than 20 characters", name)
	case !prefixRe.MatchString(c.Prefix):
		return refuse("bad_prefix", "%s: a prefix has letters, digits and - / _ . only", name)
	case strings.TrimRight(c.Prefix, "0123456789") != c.Prefix:
		return refuse("bad_prefix", "%s: a prefix cannot end in a digit; it would run into the number", name)
	case c.Digits < 1 || c.Digits > 12:
		return refuse("bad_digits", "%s: digits must be 1-12", name)
	case c.Next != nil && (*c.Next < 1 || *c.Next > maxNumber):
		return refuse("bad_next", "%s: the next number must be 1 or more", name)
	}
	old, t, err := seq.load(ctx, tx, c.Type, year, true)
	if err != nil {
		return err
	}
	if w := c.Was; w != nil && *w != (NumberingWas{Prefix: old.prefix, Yearly: old.yearly, Digits: old.digits}) {
		return &ConflictError{Code: "numbering.version_conflict", Msg: name + ": the numbering was changed by someone else; reload it"}
	}
	now := seqRow{prefix: c.Prefix, digits: c.Digits, yearly: c.Yearly, year: year}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
		UPDATE %s SET prefix = $3, digits = $4, yearly = $5 WHERE company_id = $1::uuid AND doc_type = $2`, seq.Table),
		string(tx.CompanyID()), c.Type, now.prefix, now.digits, now.yearly); err != nil {
		return fmt.Errorf("bizdoc: save sequence: %w", err)
	}
	if now.yearly {
		now.next, err = seq.yearNext(ctx, tx, c.Type, t, now)
	} else {
		now.next, err = seq.typeNext(ctx, tx, c.Type, t, now)
	}
	if err != nil {
		return err
	}
	if c.Next != nil && *c.Next != now.next {
		used, err := seq.used(ctx, tx, t, now.format(*c.Next))
		if err != nil {
			return err
		}
		if used {
			return &NumberTakenError{Number: now.format(*c.Next)}
		}
		now.next = *c.Next
		if err := seq.setNext(ctx, tx, c.Type, now, now.next); err != nil {
			return err
		}
	}
	if now == old {
		return nil
	}
	return s.audit.Record(ctx, tx, audit.Entry{Action: "numbering.change", Entity: "numbering", EntityID: name,
		Before: old.record(), After: now.record()})
}

// record is a sequence's settings for the audit log.
func (r seqRow) record() map[string]any {
	m := map[string]any{"prefix": r.prefix, "digits": r.digits, "yearly": r.yearly, "next": r.next}
	if r.yearly {
		m["year"] = r.year
	}
	return m
}
