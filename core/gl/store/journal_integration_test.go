package gl_store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	glapi "citus/core/gl/api"
	gl_domain "citus/core/gl/domain"
	gl_service "citus/core/gl/service"
	gl_store "citus/core/gl/store"
	"citus/core/platform"
	"citus/core/testdb"
)

func wantCode(t *testing.T, what string, err error, code string) {
	t.Helper()
	var in *gl_domain.InputError
	if !errors.As(err, &in) || in.Code != code {
		t.Fatalf("%s: want %s, got %v", what, code, err)
	}
}

type jeEnv struct {
	t     *testing.T
	pdb   *platform.DB
	store *gl_store.Store
	svc   *gl_service.Service
}

func newJEEnv(t *testing.T) *jeEnv {
	db := testdb.Fresh(t)
	pdb := platform.NewDB(db, platform.DBConfig{MaxRetries: 0})
	seedPeriods(t, pdb, "CAD")
	store := gl_store.New()
	return &jeEnv{t: t, pdb: pdb, store: store, svc: gl_service.NewService(store)}
}

func (e *jeEnv) tx(fn func(tx platform.Tx) error) error {
	return e.pdb.InTx(context.Background(), companyID, fn)
}

func (e *jeEnv) post(req glapi.PostRequest) (glapi.PostedEntry, error) {
	var out glapi.PostedEntry
	err := e.tx(func(tx platform.Tx) error {
		var err error
		out, err = e.svc.Post(context.Background(), tx, req)
		return err
	})
	return out, err
}

func (e *jeEnv) reverseManual(id, date, key string) (glapi.PostedEntry, error) {
	var out glapi.PostedEntry
	err := e.tx(func(tx platform.Tx) error {
		var err error
		out, err = e.svc.ReverseManual(context.Background(), tx, glapi.ReverseRequest{
			EntryID: id, ReverseDate: platform.Date(date), Reason: "test", IdempotencyKey: key})
		return err
	})
	return out, err
}

func manualReq(key, date string, lines ...glapi.Line) glapi.PostRequest {
	return glapi.PostRequest{IdempotencyKey: key, Source: glapi.SourceRef{Module: "gl", ID: "manual"},
		EntryDate: platform.Date(date), EntryType: glapi.EntryNormal, Lines: lines}
}

func (e *jeEnv) period(no int) glapi.PeriodInfo {
	var p glapi.PeriodInfo
	if err := e.tx(func(tx platform.Tx) error {
		list, err := e.store.ListPeriods(context.Background(), tx)
		if err == nil {
			p = list[no-1]
		}
		return err
	}); err != nil {
		e.t.Fatalf("periods: %v", err)
	}
	return p
}

// TestIdempotentReplay: the same request under a used key returns the
// original entry and posts nothing; a different request is refused.
func TestIdempotentReplay(t *testing.T) {
	e := newJEEnv(t)
	req := manualReq("k1", "2026-02-03", cadLine("1000", "10.00", ""), cadLine("4000", "", "10.00"))
	first, err := e.post(req)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	// The same lines in another order are the same request.
	again := manualReq("k1", "2026-02-03", cadLine("4000", "", "10"), cadLine("1000", "10", ""))
	second, err := e.post(again)
	if err != nil || second != first {
		t.Fatalf("replay should return %+v, got %+v / %v", first, second, err)
	}
	if d, _ := accountNet(t, e.pdb, "1000"); money(d).String() != "10" {
		t.Fatalf("replay must not post twice: 1000 debit %s", d)
	}
	_, err = e.post(manualReq("k1", "2026-02-03", cadLine("1000", "11.00", ""), cadLine("4000", "", "11.00")))
	wantCode(t, "different content", err, "gl.idempotency_conflict")

	// Reversal replay.
	r1, err := e.reverseManual(first.EntryID, "2026-02-05", "rk1")
	if err != nil {
		t.Fatalf("reverse: %v", err)
	}
	if r2, err := e.reverseManual(first.EntryID, "2026-02-05", "rk1"); err != nil || r2 != r1 {
		t.Fatalf("reversal replay should return %+v, got %+v / %v", r1, r2, err)
	}
}

// TestReverseManualRules: only hand-entered entries may be reversed by hand,
// once, and not to a date before the entry.
func TestReverseManualRules(t *testing.T) {
	e := newJEEnv(t)
	man, err := e.post(manualReq("m1", "2026-03-10", cadLine("6000", "20.00", ""), cadLine("1000", "", "20.00")))
	if err != nil {
		t.Fatalf("post manual: %v", err)
	}
	mod, err := e.post(glapi.PostRequest{IdempotencyKey: "ar:1", Source: glapi.SourceRef{Module: "ar", ID: "inv-1"},
		EntryDate: "2026-03-10", EntryType: glapi.EntryNormal,
		Lines: []glapi.Line{cadLine("1000", "30.00", ""), cadLine("4000", "", "30.00")}})
	if err != nil {
		t.Fatalf("post module entry: %v", err)
	}

	_, err = e.reverseManual(mod.EntryID, "2026-03-11", "")
	wantCode(t, "module entry", err, "gl.reverse_module_entry")
	_, err = e.reverseManual(man.EntryID, "2026-03-09", "")
	wantCode(t, "before the entry", err, "gl.reverse_before_entry")
	_, err = e.reverseManual("not-a-uuid", "2026-03-11", "")
	if !errors.Is(err, glapi.ErrEntryNotFound) {
		t.Fatalf("bad id: want ErrEntryNotFound, got %v", err)
	}

	rev, err := e.reverseManual(man.EntryID, "2026-03-12", "")
	if err != nil {
		t.Fatalf("reverse manual: %v", err)
	}
	_, err = e.reverseManual(man.EntryID, "2026-03-12", "")
	wantCode(t, "second reversal", err, "gl.already_reversed")
	_, err = e.reverseManual(rev.EntryID, "2026-03-13", "")
	wantCode(t, "reversal of a reversal", err, "gl.reverse_system_entry")

	// A closing entry is the system's own.
	var closing glapi.PostedEntry
	if err := e.tx(func(tx platform.Tx) error {
		var err error
		closing, err = e.svc.MonthlyClose(context.Background(), tx, e.period(3).ID)
		return err
	}); err != nil {
		t.Fatalf("month close: %v", err)
	}
	_, err = e.reverseManual(closing.EntryID, "2026-04-01", "")
	wantCode(t, "closing entry", err, "gl.reverse_system_entry")

	// The journal list shows the links and what may still be reversed.
	var page glapi.JournalPage
	if err := e.tx(func(tx platform.Tx) error {
		var err error
		page, err = e.store.ListEntries(context.Background(), tx, glapi.JournalFilter{FiscalYear: 2026})
		return err
	}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if page.Total != 4 || len(page.Items) != 4 {
		t.Fatalf("want 4 entries, got %d/%d", page.Total, len(page.Items))
	}
	byID := map[string]glapi.JournalEntry{}
	for _, it := range page.Items {
		byID[it.ID] = it
	}
	if m := byID[man.EntryID]; m.ReversedByID != rev.EntryID || m.Reversible || m.Total.String() != "20" {
		t.Fatalf("manual entry listed as %+v", m)
	}
	if r := byID[rev.EntryID]; r.ReversesID != man.EntryID || r.EntryType != glapi.EntryReversal || r.Reversible {
		t.Fatalf("reversal listed as %+v", r)
	}
	if a := byID[mod.EntryID]; a.Reversible || a.SourceModule != "ar" {
		t.Fatalf("module entry listed as %+v", a)
	}
}

// TestJournalListAndDetail: filters and the entry detail.
func TestJournalListAndDetail(t *testing.T) {
	e := newJEEnv(t)
	a, _ := e.post(manualReq("a", "2026-01-05", cadLine("1000", "100.00", ""), cadLine("4000", "", "100.00")))
	req := manualReq("b", "2026-02-05", cadLine("6000", "40.00", ""), cadLine("1000", "", "40.00"))
	req.Memo = "Office rent"
	b, err := e.post(req)
	if err != nil || a.EntryID == "" {
		t.Fatalf("post: %v", err)
	}
	list := func(f glapi.JournalFilter) []string {
		var page glapi.JournalPage
		if err := e.tx(func(tx platform.Tx) error {
			var err error
			page, err = e.store.ListEntries(context.Background(), tx, f)
			return err
		}); err != nil {
			t.Fatalf("list %+v: %v", f, err)
		}
		var ids []string
		for _, it := range page.Items {
			ids = append(ids, it.ID)
		}
		return ids
	}
	if ids := list(glapi.JournalFilter{}); len(ids) != 2 || ids[0] != b.EntryID {
		t.Fatalf("newest first: %v", ids)
	}
	if ids := list(glapi.JournalFilter{Query: "rent"}); len(ids) != 1 || ids[0] != b.EntryID {
		t.Fatalf("memo search: %v", ids)
	}
	if ids := list(glapi.JournalFilter{Account: "4000"}); len(ids) != 1 || ids[0] != a.EntryID {
		t.Fatalf("account filter: %v", ids)
	}
	if ids := list(glapi.JournalFilter{From: "2026-02-01", To: "2026-02-28"}); len(ids) != 1 || ids[0] != b.EntryID {
		t.Fatalf("date filter: %v", ids)
	}
	if ids := list(glapi.JournalFilter{FiscalYear: 2025}); len(ids) != 0 {
		t.Fatalf("year filter: %v", ids)
	}
	if ids := list(glapi.JournalFilter{Query: "1"}); len(ids) != 1 || ids[0] != a.EntryID {
		t.Fatalf("entry number search: %v", ids)
	}

	var d glapi.JournalEntryDetail
	if err := e.tx(func(tx platform.Tx) error {
		var err error
		d, err = e.store.EntryDetail(context.Background(), tx, b.EntryID)
		return err
	}); err != nil {
		t.Fatalf("detail: %v", err)
	}
	if d.Memo != "Office rent" || !d.Reversible || len(d.Lines) != 2 ||
		d.Lines[0].AccountCode != "6000" || d.Lines[0].Debit.String() != "40" ||
		d.Lines[1].AccountCode != "1000" || d.Lines[1].AccountName != "Cash" {
		t.Fatalf("detail: %+v", d)
	}
	if err := e.tx(func(tx platform.Tx) error {
		_, err := e.store.EntryDetail(context.Background(), tx, "00000000-0000-0000-0000-000000000001")
		return err
	}); !errors.Is(err, glapi.ErrEntryNotFound) {
		t.Fatalf("unknown entry: %v", err)
	}
}

// TestMonthlyCloseWaitsForPosting: a month-end close started while a posting
// into the period is uncommitted waits for it and closes its amount too; a
// posting after the close is refused. Before, the close could read the P&L
// without the in-flight posting and lock the period with it unclosed.
func TestMonthlyCloseWaitsForPosting(t *testing.T) {
	e := newJEEnv(t)
	ctx := context.Background()
	p4 := e.period(4)

	posted := make(chan struct{})
	release := make(chan struct{})
	postErr := make(chan error, 1)
	go func() {
		postErr <- e.tx(func(tx platform.Tx) error {
			_, err := e.svc.Post(ctx, tx, manualReq("inflight", "2026-04-15",
				cadLine("1000", "70.00", ""), cadLine("4000", "", "70.00")))
			close(posted)
			<-release
			return err
		})
	}()
	<-posted

	closeErr := make(chan error, 1)
	go func() {
		closeErr <- e.tx(func(tx platform.Tx) error {
			_, err := e.svc.MonthlyClose(ctx, tx, p4.ID)
			return err
		})
	}()
	select {
	case err := <-closeErr:
		t.Fatalf("the close must wait for the uncommitted posting, finished with %v", err)
	case <-time.After(400 * time.Millisecond):
	}
	close(release)
	if err := <-postErr; err != nil {
		t.Fatalf("posting: %v", err)
	}
	if err := <-closeErr; err != nil {
		t.Fatalf("close: %v", err)
	}
	if d, c := accountNet(t, e.pdb, "4000"); d != c {
		t.Fatalf("4000 must be closed out including the in-flight 70: debit=%s credit=%s", d, c)
	}
	_, err := e.post(manualReq("late", "2026-04-20", cadLine("1000", "5.00", ""), cadLine("4000", "", "5.00")))
	wantCode(t, "posting after the close", err, "gl.period_locked")
}

// TestChartSafeguards: what Update and Deactivate refuse.
func TestChartSafeguards(t *testing.T) {
	e := newJEEnv(t)
	ctx := context.Background()
	if _, err := e.post(manualReq("s", "2026-05-01", cadLine("1000", "10.00", ""), cadLine("4000", "", "10.00"))); err != nil {
		t.Fatalf("post: %v", err)
	}
	update := func(code string, in glapi.ChartInput) error {
		return e.tx(func(tx platform.Tx) error {
			_, err := e.store.Update(ctx, tx, code, in)
			return err
		})
	}
	deactivate := func(code string) error {
		return e.tx(func(tx platform.Tx) error { return e.store.Deactivate(ctx, tx, code) })
	}
	create := func(in glapi.ChartInput) (glapi.ChartAccount, error) {
		var a glapi.ChartAccount
		err := e.tx(func(tx platform.Tx) error {
			var err error
			a, err = e.store.Create(ctx, tx, in)
			return err
		})
		return a, err
	}

	wantCode(t, "type of a used account", update("1000", glapi.ChartInput{Name: "Cash", Type: "liability", Currency: "CAD", IsPostable: true}), "gl.account_in_use")
	wantCode(t, "currency of a used account", update("1000", glapi.ChartInput{Name: "Cash", Type: "asset", Currency: "USD", IsPostable: true}), "gl.account_in_use")
	wantCode(t, "unpostable with a balance", update("1000", glapi.ChartInput{Name: "Cash", Type: "asset", Currency: "CAD"}), "gl.account_has_balance")
	if err := update("1000", glapi.ChartInput{Name: "Cash at bank", Type: "asset", Currency: "CAD", IsPostable: true}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	wantCode(t, "closing target type", update("3100", glapi.ChartInput{Name: "CYE", Type: "asset", Currency: "CAD", IsPostable: true}), "gl.account_closing_target")
	wantCode(t, "deactivate a closing target", deactivate("3200"), "gl.account_closing_target")
	wantCode(t, "deactivate with a balance", deactivate("1000"), "gl.account_has_balance")
	if err := deactivate("nope"); !errors.Is(err, gl_store.ErrNotFound) {
		t.Fatalf("unknown account: %v", err)
	}

	// A control account keeps everything but its name.
	if err := e.tx(func(tx platform.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE gl.accounts SET control_module = 'ar' WHERE company_id = $1 AND code = '6000'`, string(companyID))
		return err
	}); err != nil {
		t.Fatalf("mark control: %v", err)
	}
	wantCode(t, "control account type", update("6000", glapi.ChartInput{Name: "AR", Type: "asset", Currency: "CAD", IsPostable: true}), "gl.account_control")
	wantCode(t, "deactivate a control account", deactivate("6000"), "gl.account_control")
	if err := update("6000", glapi.ChartInput{Name: "Receivables", IsPostable: true}); err != nil {
		t.Fatalf("rename a control account (empty type/currency keep theirs): %v", err)
	}

	// An unused account may change freely and be deactivated; a new one
	// takes the base currency and a duplicate code is refused.
	acc, err := create(glapi.ChartInput{Code: "6100", Name: "Travel", Type: "expense", IsPostable: true})
	if err != nil || acc.Currency != "CAD" {
		t.Fatalf("create: %+v %v", acc, err)
	}
	_, err = create(glapi.ChartInput{Code: "6100", Name: "Again", Type: "expense"})
	wantCode(t, "duplicate code", err, "gl.account_exists")
	_, err = create(glapi.ChartInput{Code: "6200", Name: "Bad", Type: "stuff"})
	wantCode(t, "bad type", err, "gl.bad_account_type")
	if err := update("6100", glapi.ChartInput{Name: "Travel", Type: "asset", Currency: "USD", IsPostable: true}); err != nil {
		t.Fatalf("change an unused account: %v", err)
	}
	if err := deactivate("6100"); err != nil {
		t.Fatalf("deactivate an unused account: %v", err)
	}
	// A posting to an inactive account is refused with a code.
	_, err = e.post(manualReq("x", "2026-05-02", cadLine("6100", "1.00", ""), cadLine("1000", "", "1.00")))
	wantCode(t, "inactive account", err, "gl.account_not_found")
}
