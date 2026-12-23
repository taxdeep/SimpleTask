package bizdoc

import (
	"fmt"
	"testing"
)

func TestBuildSeries(t *testing.T) {
	docs := func(numbers ...string) (out []NumberedDoc) {
		for _, n := range numbers {
			d := NumberedDoc{ID: n, Number: n}
			if n[len(n)-1] == '*' {
				d.Number, d.Void = n[:len(n)-1], true
			}
			out = append(out, d)
		}
		return
	}
	show := func(ss []Series) (out string) {
		for _, s := range ss {
			out += fmt.Sprintf("[%s %s..%s n%d miss%d", s.Lead, s.First, s.Last, s.Count, s.Missing)
			for _, g := range s.Gaps {
				out += fmt.Sprintf(" %s-%s", g.From, g.To)
			}
			for _, v := range s.Voids {
				out += " void " + v.Number
			}
			for _, a := range s.Ahead {
				out += " ahead " + a.Number
			}
			out += "]"
		}
		return
	}
	for _, c := range []struct {
		name string
		docs []NumberedDoc
		next map[string]int64
		want string
	}{
		{"none", nil, map[string]int64{"A-": 5}, ""},
		{"in order", docs("A-002", "A-001"), map[string]int64{"A-": 3}, "[A- A-001..A-002 n2 miss0]"},
		{"a void is no gap", docs("A-1", "A-2*", "A-4"), map[string]int64{"A-": 5}, "[A- A-1..A-4 n3 miss1 A-3-A-3 void A-2]"},
		{"missing at the end", docs("A-07", "A-08"), map[string]int64{"A-": 12}, "[A- A-07..A-08 n2 miss3 A-09-A-11]"},
		{"typed ahead", docs("A-01", "A-02", "A-900"), map[string]int64{"A-": 3}, "[A- A-01..A-900 n3 miss0 ahead A-900]"},
		{"all ahead", docs("A-900"), map[string]int64{"A-": 1}, "[A- A-900..A-900 n1 miss0 ahead A-900]"},
		{"same number, two widths", docs("A-1", "A-001", "A-3"), nil, "[A- A-001..A-3 n3 miss1 A-2-A-2]"},
		{"not padded", docs("7", "8*", "11"), nil, "[ 7..11 n3 miss2 9-10 void 8]"},
		{"by year and old prefix", docs("I-2025-9", "I-2026-1", "I-2026-3", "7", "9", "none", "1234567890123456"),
			map[string]int64{"I-2026-": 4}, "[ 7..9 n2 miss1 8-8][I-2025- I-2025-9..I-2025-9 n1 miss0][I-2026- I-2026-1..I-2026-3 n2 miss1 I-2026-2-I-2026-2]"},
	} {
		if got := show(BuildSeries(c.docs, c.next)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	var many []NumberedDoc
	for i := 1; i < 400; i += 2 {
		many = append(many, NumberedDoc{Number: fmt.Sprintf("A-%d", i), Void: true})
	}
	if s := BuildSeries(many, nil)[0]; len(s.Gaps) != maxListed || s.Missing != 199 || len(s.Voids) != maxListed || s.VoidCount != 200 {
		t.Errorf("long lists: %d gaps, %d missing, %d voids of %d", len(s.Gaps), s.Missing, len(s.Voids), s.VoidCount)
	}
}
