package gl_store_test

import (
	"context"
	"errors"
	"testing"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
	"citus/core/testdb"
)

// TestCorrectManualEntry: correcting an entry reverses it and posts the
// replacement together, linked both ways; line memos, contacts and the typed
// line order are kept, and a refused replacement leaves the original alone.
func TestCorrectManualEntry(t *testing.T) {
	db := testdb.Fresh(t)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	ctx := context.Background()
	seedPeriods(t, pdb, "CAD")
	store := gl_store.New()
	svc := gl_service.NewService(store)
	in := func(fn func(tx platform.Tx) error) error { return pdb.InTx(ctx, companyID, fn) }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var contact string
	must(in(func(tx platform.Tx) error {
		return tx.QueryRowContext(ctx, `INSERT INTO parties.parties (company_id, party_type, name)
			VALUES ($1, 'vendor', 'Landlord') RETURNING id::text`, string(companyID)).Scan(&contact)
	}))
	credit, debit := cadLine("4000", "", "100.00"), cadLine("1000", "100.00", "")
	credit.Memo, debit.Memo, debit.ContactID = " rent credit ", "rent debit", contact
	req := func(key string, lines ...glapi.Line) glapi.PostRequest {
		return glapi.PostRequest{IdempotencyKey: key, Source: glapi.SourceRef{Module: "gl", ID: "manual"},
			EntryDate: "2026-03-10", EntryType: glapi.EntryNormal, Memo: "Rent", Lines: lines}
	}
	var orig, fixed glapi.PostedEntry
	var next glapi.NextEntry
	must(in(func(tx platform.Tx) (err error) {
		if next, err = store.NextEntryPreview(ctx, tx, "2026-03-10"); err != nil {
			return err
		}
		orig, err = svc.PostManual(ctx, tx, req("a", credit, debit))
		return err
	}))
	if next.EntryNo != 1 || next.FiscalYear != 2026 || orig.EntryNo != "1" {
		t.Fatalf("next = %+v, posted no %s", next, orig.EntryNo)
	}
	detail := func(id string) (d glapi.JournalEntryDetail) {
		t.Helper()
		must(in(func(tx platform.Tx) (err error) { d, err = store.EntryDetail(ctx, tx, id); return err }))
		return d
	}
	d := detail(orig.EntryID)
	if d.LineMemo != "rent credit" || d.Lines[0].AccountCode != "4000" || d.Lines[0].Memo != "rent credit" || d.Lines[1].ContactID != contact {
		t.Fatalf("lines not kept as typed: %+v", d.Lines)
	}

	// A refused replacement (unbalanced; unknown contact) rolls the reversal back.
	stranger := cadLine("1000", "120.00", "")
	stranger.ContactID = "00000000-0000-0000-0000-0000000000aa"
	for code, lines := range map[string][]glapi.Line{
		"gl.unbalanced":        {cadLine("4000", "", "100.00"), cadLine("1000", "120.00", "")},
		"gl.contact_not_found": {cadLine("4000", "", "120.00"), stranger},
	} {
		err := in(func(tx platform.Tx) error {
			_, err := svc.CorrectManual(ctx, tx, orig.EntryID, "2026-03-10", "x", req("bad:"+code, lines...))
			return err
		})
		var ie *gl_domain.InputError
		if !errors.As(err, &ie) || ie.Code != code {
			t.Fatalf("want %s, got %v", code, err)
		}
	}
	if d := detail(orig.EntryID); d.ReversedByID != "" || !d.Reversible {
		t.Fatalf("a refused correction must leave the entry alone: %+v", d.JournalEntry)
	}

	correct := func() (p glapi.PostedEntry, err error) {
		err = in(func(tx platform.Tx) (err error) {
			p, err = svc.CorrectManual(ctx, tx, orig.EntryID, "2026-03-10", "Wrong amount",
				req("fix", cadLine("4000", "", "120.00"), cadLine("1000", "120.00", "")))
			return err
		})
		return p, err
	}
	fixed, err := correct()
	must(err)
	if again, err := correct(); err != nil || again != fixed {
		t.Fatalf("replay = %+v, %v; want %+v", again, err, fixed)
	}
	d = detail(orig.EntryID)
	if d.CorrectedByID != fixed.EntryID || d.ReversedByID == "" || d.Reversible {
		t.Fatalf("original not linked: %+v", d.JournalEntry)
	}
	if rev := detail(d.ReversedByID); rev.Lines[0].AccountCode != "4000" || rev.Lines[0].Memo != "rent credit" || rev.Lines[1].ContactID != contact {
		t.Fatalf("reversal lines: %+v", rev.Lines)
	}
	if n := detail(fixed.EntryID); n.CorrectsID != orig.EntryID || n.CorrectsNo != 1 || !n.Reversible {
		t.Fatalf("replacement not linked: %+v", n.JournalEntry)
	}
	if dr, cr := accountNet(t, pdb, "1000"); money(dr).Sub(money(cr)).Cmp(money("120")) != 0 {
		t.Fatalf("1000 net = %s - %s, want 120", dr, cr)
	}

	count := func(f glapi.JournalFilter) (n int) {
		t.Helper()
		must(in(func(tx platform.Tx) error { p, err := store.ListEntries(ctx, tx, f); n = p.Total; return err }))
		return n
	}
	for _, c := range []struct {
		f    glapi.JournalFilter
		want int
	}{
		{glapi.JournalFilter{Source: "manual"}, 3}, {glapi.JournalFilter{Source: "ar"}, 0},
		{glapi.JournalFilter{Source: "close"}, 0}, {glapi.JournalFilter{Type: glapi.EntryReversal}, 1},
		{glapi.JournalFilter{Query: "rent debit"}, 2},
	} {
		if n := count(c.f); n != c.want {
			t.Errorf("list %+v = %d, want %d", c.f, n, c.want)
		}
	}
}
