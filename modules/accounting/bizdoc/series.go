package bizdoc

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"citus/core/platform"
)

// NumberedDoc is a document in the numbering check.
type NumberedDoc struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Void   bool   `json:"-"`
}

// Gap is a run of numbers no document has.
type Gap struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Count int64  `json:"count"`
}

// Series is every number with the same text before the running number, e.g.
// INV-2026-. A type has more than one when it is numbered by year, or its
// prefix was changed, or numbers were typed in by hand.
type Series struct {
	Lead  string `json:"lead"`
	First string `json:"first"`
	Last  string `json:"last"`
	Count int    `json:"count"`
	// Missing counts the numbers between the first and the last that no
	// document has; Gaps are the first maxListed runs of them.
	Missing int64 `json:"missing"`
	Gaps    []Gap `json:"gaps"`
	// Void documents keep their number: they are no gap. The first maxListed.
	VoidCount int           `json:"void_count"`
	Voids     []NumberedDoc `json:"voids"`
	// Ahead are numbers typed in past the counter, which has yet to get there.
	AheadCount int           `json:"ahead_count"`
	Ahead      []NumberedDoc `json:"ahead"`
}

const maxListed = 50

// SplitNumber parts a number into what comes before its last digits and the
// running number; ok is false when it does not end in 1-15 digits.
func SplitNumber(number string) (lead string, n int64, digits int, ok bool) {
	lead = strings.TrimRight(number, "0123456789")
	run := number[len(lead):]
	if run == "" || len(run) > 15 {
		return "", 0, 0, false
	}
	n, err := strconv.ParseInt(run, 10, 64)
	return lead, n, len(run), err == nil
}

// BuildSeries sorts documents into series and finds what is missing. next
// has the counters by lead: the numbers below a counter were all given out,
// those from it on were typed in by hand. A series without a counter ends
// at its largest number.
func BuildSeries(docs []NumberedDoc, next map[string]int64) []Series {
	type item struct {
		NumberedDoc
		n      int64
		digits int
	}
	byLead := map[string][]item{}
	for _, d := range docs {
		if lead, n, digits, ok := SplitNumber(d.Number); ok {
			byLead[lead] = append(byLead[lead], item{d, n, digits})
		}
	}
	out := make([]Series, 0, len(byLead))
	for lead, items := range byLead {
		sort.Slice(items, func(i, j int) bool {
			if items[i].n != items[j].n {
				return items[i].n < items[j].n
			}
			return items[i].Number < items[j].Number
		})
		s := Series{Lead: lead, First: items[0].Number, Last: items[len(items)-1].Number, Count: len(items),
			Gaps: []Gap{}, Voids: []NumberedDoc{}, Ahead: []NumberedDoc{}}
		counter, counted := next[lead]
		// gap records from..to as missing, written as wide as the shorter of its neighbours.
		gap := func(from, to int64, digits int) {
			if from > to {
				return
			}
			s.Missing += to - from + 1
			if len(s.Gaps) < maxListed {
				write := func(n int64) string { return fmt.Sprintf("%s%0*d", lead, digits, n) }
				s.Gaps = append(s.Gaps, Gap{From: write(from), To: write(to), Count: to - from + 1})
			}
		}
		prev, digits := items[0].n-1, items[0].digits
		for _, it := range items {
			if it.Void {
				if s.VoidCount++; len(s.Voids) < maxListed {
					s.Voids = append(s.Voids, it.NumberedDoc)
				}
			}
			if counted && it.n >= counter {
				if s.AheadCount++; len(s.Ahead) < maxListed {
					s.Ahead = append(s.Ahead, it.NumberedDoc)
				}
				continue
			}
			gap(prev+1, it.n-1, min(digits, it.digits))
			prev, digits = it.n, it.digits
		}
		if counted && s.AheadCount < s.Count {
			gap(prev+1, counter-1, digits)
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Lead < out[j].Lead })
	return out
}

// Check reads every number of a type and returns its series.
func (s Sequences) Check(ctx context.Context, tx platform.Tx, docType string) ([]Series, error) {
	t, ok := s.Types[docType]
	if !ok {
		return nil, ErrUnknownType
	}
	where := ""
	if t.Where != "" {
		where = " AND " + t.Where
	}
	var docs []NumberedDoc
	err := scanAll(ctx, tx, fmt.Sprintf(`SELECT id::text, %[1]s, status = 'void' FROM %[2]s
		WHERE company_id = $1::uuid AND %[1]s <> ''%[3]s`, t.NumberCol, t.Docs, where),
		[]any{string(tx.CompanyID())}, func(scan func(...any) error) error {
			var d NumberedDoc
			err := scan(&d.ID, &d.Number, &d.Void)
			docs = append(docs, d)
			return err
		})
	if err != nil {
		return nil, err
	}
	next := map[string]int64{}
	err = scanAll(ctx, tx, fmt.Sprintf(`
		SELECT prefix, next_no FROM %[1]s WHERE company_id = $1::uuid AND doc_type = $2
		UNION ALL
		SELECT s.prefix || y.year || '-', y.next_no FROM %[2]s y
		JOIN %[1]s s ON s.company_id = y.company_id AND s.doc_type = y.doc_type
		WHERE y.company_id = $1::uuid AND y.doc_type = $2`, s.Table, s.Years),
		[]any{string(tx.CompanyID()), docType}, func(scan func(...any) error) error {
			var lead string
			var n int64
			err := scan(&lead, &n)
			next[lead] = n
			return err
		})
	if err != nil {
		return nil, err
	}
	return BuildSeries(docs, next), nil
}

func scanAll(ctx context.Context, tx platform.Tx, q string, args []any, row func(scan func(...any) error) error) error {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("bizdoc: check numbers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := row(rows.Scan); err != nil {
			return fmt.Errorf("bizdoc: check numbers: %w", err)
		}
	}
	return rows.Err()
}
