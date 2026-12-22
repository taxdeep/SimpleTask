package payroll

import (
	"testing"

	"github.com/shopspring/decimal"
)

func dayList(from string, hours ...string) []DayHours {
	var out []DayHours
	for i, h := range hours {
		out = append(out, DayHours{Date: mustDate(from).AddDate(0, 0, i).Format("2006-01-02"), Hours: decimal.RequireFromString(h)})
	}
	return out
}

func TestSplitOvertimeBC(t *testing.T) {
	for _, c := range []struct {
		name          string
		earlier, days []DayHours
		reg, ot, dt   string
	}{
		{"a long day", nil, dayList("2026-01-05", "13.5"), "8", "4", "1.5"},
		{"four tens stay under 40 but not under 8 a day", nil, dayList("2026-01-05", "10", "10", "10", "10"), "32", "8", "0"},
		{"a sixth day", nil, dayList("2026-01-05", "8", "8", "8", "8", "8", "8"), "40", "8", "0"},
		// Daily overtime does not count toward the 40 hours.
		{"both kinds", nil, dayList("2026-01-05", "10", "10", "8", "8", "8", "6"), "40", "10", "0"},
		{"partly over 40", nil, dayList("2026-01-05", "7", "7", "7", "7", "7", "7"), "40", "2", "0"},
		// Saturday the 10th ends a week, Sunday the 11th starts the next.
		{"a new week", nil, dayList("2026-01-08", "8", "8", "8", "8", "8", "8"), "48", "0", "0"},
		{"week begun in the earlier run", dayList("2026-01-11", "8", "9", "8", "8"), dayList("2026-01-15", "8", "13"), "8", "12", "1"},
	} {
		r, o, d := splitOvertimeBC(c.earlier, c.days)
		if !r.Equal(decimal.RequireFromString(c.reg)) || !o.Equal(decimal.RequireFromString(c.ot)) || !d.Equal(decimal.RequireFromString(c.dt)) {
			t.Errorf("%s: %s / %s / %s, want %s / %s / %s", c.name, r, o, d, c.reg, c.ot, c.dt)
		}
	}
}
