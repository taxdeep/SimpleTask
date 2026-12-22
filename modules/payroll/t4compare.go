package payroll

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"citus/core/platform"
)

// T4Comparison is what another payroll system reports for a year, to check
// this one against. An amount that was not typed in is absent, which is not
// the same as zero. The screen works out the differences.
type T4Comparison struct {
	Year    int                `json:"year"`
	Source  string             `json:"source"`  // the other system's name
	Summary T4Boxes            `json:"summary"` // by line of the T4 Summary
	Slips   []T4ComparisonSlip `json:"slips"`
	Version int64              `json:"version"` // 0 = never saved
}

// T4Boxes are amounts by box, code or line number.
type T4Boxes map[string]decimal.Decimal

// T4ComparisonSlip is one slip of the other system.
type T4ComparisonSlip struct {
	EmployeeID string  `json:"employee_id"`
	Province   string  `json:"province"`
	Name       string  `json:"name"` // kept for when there is no such slip here any more
	Boxes      T4Boxes `json:"boxes"`
}

const defaultSource = "PAYEVO"

var (
	t4SummaryLines = []string{"88", "14", "16", "16A", "27", "27A", "18", "19", "20", "22", "52", "80", "82"}
	t4SlipBoxes    = []string{"14", "16", "16A", "18", "20", "22", "24", "26", "44", "46", "52"}
)

// GetT4Comparison returns the other system's figures for a year.
func (s *Service) GetT4Comparison(ctx context.Context, tx platform.Tx, year int) (T4Comparison, error) {
	out := T4Comparison{Year: year, Source: defaultSource, Summary: T4Boxes{}, Slips: []T4ComparisonSlip{}}
	if err := checkYear(year); err != nil {
		return out, err
	}
	var data []byte
	var version int64
	err := tx.QueryRowContext(ctx, `SELECT data, version FROM payroll.t4_comparisons
		WHERE company_id = $1 AND tax_year = $2`, string(tx.CompanyID()), year).Scan(&data, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	if err != nil {
		return out, fmt.Errorf("payroll: read t4 comparison: %w", err)
	}
	out.Year, out.Version = year, version
	return out, nil
}

// SaveT4Comparison replaces the other system's figures for a year (optimistic
// lock on Version).
func (s *Service) SaveT4Comparison(ctx context.Context, tx platform.Tx, year int, in T4Comparison) (T4Comparison, error) {
	if err := checkYear(year); err != nil {
		return in, err
	}
	in.Source = clip(strings.Join(strings.Fields(in.Source), " "), 40)
	if in.Source == "" {
		in.Source = defaultSource
	}
	if in.Summary == nil {
		in.Summary = T4Boxes{}
	}
	if err := in.Summary.check(t4SummaryLines); err != nil {
		return in, err
	}
	boxes := slices.Clone(t4SlipBoxes)
	for _, c := range t4Codes {
		boxes = append(boxes, c.code)
	}
	seen := map[string]bool{}
	kept := []T4ComparisonSlip{}
	for _, x := range in.Slips {
		if len(x.Boxes) == 0 {
			continue
		}
		x.Name = clip(strings.TrimSpace(x.Name), 100)
		key := x.EmployeeID + "/" + x.Province
		switch {
		case !slices.Contains(CanadianRegions, x.Province):
			return in, fail("filing.bad_region", "the province must be a two-letter code such as BC")
		case seen[key]:
			return in, fail("t4.duplicate_slip", "a slip is listed twice")
		}
		seen[key] = true
		if _, err := s.GetEmployee(ctx, tx, x.EmployeeID); err != nil {
			return in, err
		}
		if err := x.Boxes.check(boxes); err != nil {
			return in, err
		}
		kept = append(kept, x)
	}
	in.Slips = kept
	data, err := json.Marshal(struct {
		Source  string             `json:"source"`
		Summary T4Boxes            `json:"summary"`
		Slips   []T4ComparisonSlip `json:"slips"`
	}{in.Source, in.Summary, in.Slips})
	if err != nil {
		return in, fmt.Errorf("payroll: t4 comparison: %w", err)
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO payroll.t4_comparisons (company_id, tax_year, data, updated_by)
		VALUES ($1, $2, $3, NULLIF($4, '')::uuid)
		ON CONFLICT (company_id, tax_year) DO UPDATE SET data = EXCLUDED.data,
			updated_by = EXCLUDED.updated_by, updated_at = now(), version = payroll.t4_comparisons.version + 1
		WHERE payroll.t4_comparisons.version = $5`,
		string(tx.CompanyID()), year, string(data), string(tx.UserID()), in.Version)
	if err != nil {
		return in, fmt.Errorf("payroll: save t4 comparison: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return in, fail("t4.version_conflict", "the figures were changed by someone else; reload and try again")
	}
	return s.GetT4Comparison(ctx, tx, year)
}

func (b T4Boxes) check(known []string) error {
	for box, v := range b {
		switch {
		case !slices.Contains(known, box):
			return fail("t4.bad_box", "unknown box %q", box)
		case !validMoney(v.Abs()), box == "88" && (v.IsNegative() || !v.IsInteger()):
			return fail("t4.bad_amount", "amounts take at most two decimals")
		}
	}
	return nil
}
