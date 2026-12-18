package provision_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/engine/provision"
	"simpletask/accounting/internal/engine/setup"
	"simpletask/accounting/internal/engine/testdb"
)

func date(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestFiscalYearContaining(t *testing.T) {
	cases := []struct {
		day        string
		month      time.Month
		startDay   int
		want       int
	}{
		{"2026-12-31", time.January, 1, 2026},
		{"2027-01-01", time.January, 1, 2027},
		{"2026-12-16", time.April, 1, 2026}, // FY2026 = 2026-04-01..2027-03-31
		{"2026-02-15", time.April, 1, 2025},
		{"2026-04-01", time.April, 1, 2026}, // boundary day belongs to the new year
		{"2026-03-31", time.April, 1, 2025},
		{"2026-01-30", time.January, 31, 2025},
	}
	for _, c := range cases {
		if got := provision.FiscalYearContaining(date(c.day), c.month, c.startDay); got != c.want {
			t.Errorf("FiscalYearContaining(%s, %d-%d) = %d, want %d", c.day, c.month, c.startDay, got, c.want)
		}
	}
}

type period struct {
	fy, no     int
	start, end string
}

func periods(t *testing.T, db *platform.DB, cid string) []period {
	t.Helper()
	var out []period
	err := db.InTx(context.Background(), platform.CompanyID(cid), func(tx platform.Tx) error {
		rows, err := tx.QueryContext(context.Background(), `
			SELECT fiscal_year, period_no, start_date::text, end_date::text
			FROM gl.periods WHERE company_id = $1 ORDER BY start_date`, cid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p period
			if err := rows.Scan(&p.fy, &p.no, &p.start, &p.end); err != nil {
				return err
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatalf("list periods: %v", err)
	}
	return out
}

// assertContiguous checks there are no gaps or overlaps between periods.
func assertContiguous(t *testing.T, ps []period) {
	t.Helper()
	for i := 1; i < len(ps); i++ {
		prevEnd := date(ps[i-1].end)
		if got := date(ps[i].start); !got.Equal(prevEnd.AddDate(0, 0, 1)) {
			t.Errorf("gap/overlap: %+v then %+v", ps[i-1], ps[i])
		}
	}
}

// newCompany inserts a bare company (no periods yet) with the given fiscal
// year start, in the org created by setup.
func newCompany(t *testing.T, db *platform.DB, orgID, fyStart string) string {
	t.Helper()
	var id string
	err := db.InTx(context.Background(), "", func(tx platform.Tx) error {
		return tx.QueryRowContext(context.Background(), `
			INSERT INTO tenancy.companies (org_id, name, fiscal_year_start)
			VALUES ($1, 'FY test', $2::date) RETURNING id::text`, orgID, fyStart).Scan(&id)
	})
	if err != nil {
		t.Fatalf("insert company: %v", err)
	}
	return id
}

func ensure(t *testing.T, db *platform.DB, cid string, now time.Time) error {
	t.Helper()
	return db.InTx(context.Background(), platform.CompanyID(cid), func(tx platform.Tx) error {
		return provision.EnsurePeriods(context.Background(), tx, cid, now)
	})
}

func TestPeriodsAcrossYearBoundary(t *testing.T) {
	pool := testdb.Fresh(t)
	db := platform.NewDB(pool, platform.DBConfig{})
	ctx := context.Background()

	adm, err := setup.NewService(pool).CreateFirstAdmin(ctx, "owner@example.com", "correct-horse-battery-9", "Books", "CAD")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	t.Run("calendar year: next year exists ahead of the boundary", func(t *testing.T) {
		cid := newCompany(t, db, adm.OrgID, "2026-01-01")
		// It is mid-December: both 2026 and 2027 must exist, so an entry dated
		// 2027-01-01 can post without a restart.
		if err := ensure(t, db, cid, date("2026-12-18")); err != nil {
			t.Fatalf("ensure: %v", err)
		}
		ps := periods(t, db, cid)
		if len(ps) != 24 {
			t.Fatalf("got %d periods, want 24: %+v", len(ps), ps)
		}
		if ps[12] != (period{2027, 1, "2027-01-01", "2027-01-31"}) {
			t.Errorf("first 2027 period = %+v", ps[12])
		}
		assertContiguous(t, ps)

		// Idempotent, and rolling "now" into the new year adds 2028.
		if err := ensure(t, db, cid, date("2026-12-18")); err != nil {
			t.Fatalf("re-ensure: %v", err)
		}
		if err := ensure(t, db, cid, date("2027-01-02")); err != nil {
			t.Fatalf("ensure 2027: %v", err)
		}
		ps = periods(t, db, cid)
		if len(ps) != 36 || ps[35].end != "2028-12-31" {
			t.Fatalf("after rollover: %d periods, last %+v", len(ps), ps[len(ps)-1])
		}
		assertContiguous(t, ps)
	})

	t.Run("fiscal year starting April 1 follows fiscal_year_start", func(t *testing.T) {
		cid := newCompany(t, db, adm.OrgID, "2020-04-01") // the seed year is irrelevant
		if err := ensure(t, db, cid, date("2026-12-18")); err != nil {
			t.Fatalf("ensure: %v", err)
		}
		ps := periods(t, db, cid)
		want := map[int]period{
			0:  {2026, 1, "2026-04-01", "2026-04-30"},
			11: {2026, 12, "2027-03-01", "2027-03-31"},
			12: {2027, 1, "2027-04-01", "2027-04-30"},
			23: {2027, 12, "2028-03-01", "2028-03-31"},
		}
		if len(ps) != 24 {
			t.Fatalf("got %d periods", len(ps))
		}
		for i, w := range want {
			if ps[i] != w {
				t.Errorf("period[%d] = %+v, want %+v", i, ps[i], w)
			}
		}
		assertContiguous(t, ps)
	})

	t.Run("start on the 31st clamps per month without drifting", func(t *testing.T) {
		cid := newCompany(t, db, adm.OrgID, "2026-01-31")
		if err := db.InTx(ctx, platform.CompanyID(cid), func(tx platform.Tx) error {
			_, err := provision.EnsureFiscalYear(ctx, tx, cid, 2026)
			return err
		}); err != nil {
			t.Fatalf("ensure: %v", err)
		}
		ps := periods(t, db, cid)
		if ps[0] != (period{2026, 1, "2026-01-31", "2026-02-27"}) ||
			ps[1].start != "2026-02-28" || ps[2].start != "2026-03-31" ||
			ps[11].end != "2027-01-30" {
			t.Errorf("unexpected periods: %+v", ps)
		}
		assertContiguous(t, ps)
	})

	t.Run("opening a past year for back-dated entries", func(t *testing.T) {
		cid := newCompany(t, db, adm.OrgID, "2026-01-01")
		if err := ensure(t, db, cid, date("2026-12-18")); err != nil {
			t.Fatalf("ensure: %v", err)
		}
		var n int
		if err := db.InTx(ctx, platform.CompanyID(cid), func(tx platform.Tx) error {
			var err error
			n, err = provision.EnsureFiscalYear(ctx, tx, cid, 2025)
			return err
		}); err != nil || n != 12 {
			t.Fatalf("open 2025: created %d, err %v", n, err)
		}
		assertContiguous(t, periods(t, db, cid))
	})

	t.Run("changed fiscal start that would overlap is refused, nothing inserted", func(t *testing.T) {
		cid := newCompany(t, db, adm.OrgID, "2026-01-01")
		if err := ensure(t, db, cid, date("2026-12-18")); err != nil {
			t.Fatalf("ensure: %v", err)
		}
		if err := db.InTx(ctx, "", func(tx platform.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE tenancy.companies SET fiscal_year_start='2026-04-01' WHERE id=$1`, cid)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		err := db.InTx(ctx, platform.CompanyID(cid), func(tx platform.Tx) error {
			_, err := provision.EnsureFiscalYear(ctx, tx, cid, 2027) // 2027-04 .. 2028-03 overlaps calendar 2027
			return err
		})
		if !errors.Is(err, provision.ErrPeriodOverlap) {
			t.Fatalf("err = %v, want ErrPeriodOverlap", err)
		}
		if got := len(periods(t, db, cid)); got != 24 {
			t.Errorf("periods changed on refusal: %d", got)
		}
	})

	t.Run("out-of-range year", func(t *testing.T) {
		cid := newCompany(t, db, adm.OrgID, "2026-01-01")
		err := db.InTx(ctx, platform.CompanyID(cid), func(tx platform.Tx) error {
			_, err := provision.EnsureFiscalYear(ctx, tx, cid, 0)
			return err
		})
		if !errors.Is(err, provision.ErrBadFiscalYear) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("setup provisions current and next year", func(t *testing.T) {
		ps := periods(t, db, adm.CompanyID)
		if len(ps) != 24 {
			t.Fatalf("setup created %d periods, want 24", len(ps))
		}
	})
}
