package payroll

import (
	"slices"
	"testing"
)

func TestCRAHolidays(t *testing.T) {
	// The CRA's published list for 2026, outside Quebec.
	want := []string{"2026-01-01", "2026-04-03", "2026-04-06", "2026-05-18", "2026-07-01", "2026-08-03",
		"2026-09-07", "2026-09-30", "2026-10-12", "2026-11-11", "2026-12-25", "2026-12-26"}
	var got []string
	for d := day(2026, 1, 1); d.Year() == 2026; d = d.AddDate(0, 0, 1) {
		if craHoliday(d) {
			got = append(got, iso(d))
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("holidays = %v, want %v", got, want)
	}
}

func TestRemittancePeriods(t *testing.T) {
	type p struct{ start, end, due string }
	for _, c := range []struct {
		kind  string
		count int
		some  map[int]p
	}{
		{remitRegular, 12, map[int]p{
			0:  {"2026-01-01", "2026-01-31", "2026-02-16"}, // the 15th is a Sunday
			10: {"2026-11-01", "2026-11-30", "2026-12-15"},
			11: {"2026-12-01", "2026-12-31", "2027-01-15"}}},
		{remitQuarterly, 4, map[int]p{
			0: {"2026-01-01", "2026-03-31", "2026-04-15"},
			3: {"2026-10-01", "2026-12-31", "2027-01-15"}}},
		{remitThreshold1, 24, map[int]p{
			22: {"2026-12-01", "2026-12-15", "2026-12-28"}, // the 25th is a Friday, the 26th and 27th a weekend
			23: {"2026-12-16", "2026-12-31", "2027-01-11"}}},
		{remitThreshold2, 48, map[int]p{
			0:  {"2026-01-01", "2026-01-07", "2026-01-12"},
			47: {"2026-12-22", "2026-12-31", "2027-01-06"}}}, // Jan 1 is a holiday, 2–3 a weekend
	} {
		got := remittancePeriods(c.kind, 2026)
		if len(got) != c.count {
			t.Fatalf("%s: %d periods, want %d", c.kind, len(got), c.count)
		}
		for i, w := range c.some {
			if g := (p{got[i].Start, got[i].End, got[i].Due}); g != w {
				t.Errorf("%s period %d = %v, want %v", c.kind, i, g, w)
			}
		}
	}
	if d := t4Due(2026); d != "2027-03-01" { // the 28th is a Sunday
		t.Errorf("t4 due %s", d)
	}
}

func TestPayPeriodSteps(t *testing.T) {
	for _, c := range []struct {
		kind, from string
		back       []string
	}{
		{"W", "2026-03-06", []string{"2026-02-27", "2026-02-20"}},
		{"B", "2026-03-06", []string{"2026-02-20", "2026-02-06"}},
		{"S", "2026-03-31", []string{"2026-03-15", "2026-02-28", "2026-02-15", "2026-01-31"}},
		{"M", "2026-03-31", []string{"2026-02-28", "2026-01-31", "2025-12-31"}},
		{"O", "2026-03-25", []string{"2026-02-25", "2026-01-25"}},
		{"E", "2026-03-25", []string{"2026-03-10", "2026-02-25", "2026-02-10"}},
	} {
		at := mustDate(c.from)
		for _, w := range c.back {
			prev := step(c.kind, at, -1)
			if iso(prev) != w {
				t.Errorf("%s before %s = %s, want %s", c.kind, iso(at), iso(prev), w)
			}
			if fwd := step(c.kind, prev, 1); !fwd.Equal(at) {
				t.Errorf("%s after %s = %s, want %s", c.kind, iso(prev), iso(fwd), iso(at))
			}
			at = prev
		}
	}
	// From known period ends, both ways, and from the calendar.
	for _, c := range []struct {
		kind string
		ends []string
		last string
		want string
	}{
		{"B", []string{"2026-02-20", "2026-03-06"}, "2026-02-23", "2026-03-06"},
		{"B", []string{"2026-02-20", "2026-03-06"}, "2026-02-20", "2026-02-20"},
		{"B", []string{"2026-03-06"}, "2026-03-25", "2026-04-03"},
		{"S", nil, "2026-02-10", "2026-02-15"},
		{"S", nil, "2026-02-16", "2026-02-28"},
		{"W", nil, "2026-03-04", "2026-03-07"},
	} {
		if got := periodEndFor(c.kind, c.ends, c.last); got != c.want {
			t.Errorf("%s %v %s: end %s, want %s", c.kind, c.ends, c.last, got, c.want)
		}
	}
}

func TestLatin(t *testing.T) {
	for s, want := range map[string]bool{"José O'Brien-Lévesque": true, "": true, "王小明": false, "Zoë 李": false} {
		if latin(s) != want {
			t.Errorf("latin(%q) = %v", s, !want)
		}
	}
}
