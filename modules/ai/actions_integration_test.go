package ai_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"citus/core/contracts"
	"citus/core/platform"
	"citus/modules/ai"
)

// TestActions: a lookup cannot write, a draft runs with the user's rights,
// what posts waits for a person, and the record of it all stays as it was.
func TestActions(t *testing.T) {
	p := newProvider(t)
	f := setup(t, newCipher(t), ai.ServerModel{})
	f.models(p)
	var user string
	if err := f.pool.QueryRow(`SELECT id::text FROM identity.users`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	as := func(roles ...string) context.Context {
		return platform.ContextAsPerson(platform.ContextWithUserID(context.Background(), platform.UserID(user)), roles...)
	}
	type input struct {
		Name string `json:"name"`
	}
	var keys []string
	rename := func(ctx context.Context, tx platform.Tx, r contracts.AIRun) (out contracts.AIOutcome, err error) {
		var x input
		if err := r.Decode(&x); err != nil {
			return out, err
		}
		keys = append(keys, r.Key)
		if x.Name == "" {
			return out, errors.New("no name")
		}
		_, err = tx.ExecContext(ctx, `UPDATE ai.companies SET monthly_tokens = monthly_tokens + 1`)
		return contracts.AIOutcome{Answer: x.Name, Kind: "thing", ID: "7", Number: "T-7"}, err
	}
	act := func(id string, level contracts.AILevel, role string) contracts.AIAction {
		return contracts.AIAction{ID: id, Level: level, Role: role, About: "x", Input: `{"type":"object"}`, Run: rename}
	}
	f.svc.Offer(act("look", contracts.AIRead, "viewer"), act("note", contracts.AIDraft, "accountant"),
		act("post", contracts.AIPost, "accountant"), act("pay", contracts.AIPost, "admin"))
	for name, a := range map[string]contracts.AIAction{"twice": act("look", contracts.AIRead, "viewer"), "no role": act("new", contracts.AIRead, ""), "no level": act("new", "", "viewer")} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: offered", name)
				}
			}()
			f.svc.Offer(a)
		}()
	}
	if got := f.svc.Tools(contracts.AIRead, contracts.AIDraft); len(got) != 2 {
		t.Fatalf("tools: %+v", got)
	}

	call := func(ctx context.Context, action string, in any) (contracts.AIOutcome, string, string) {
		out, id, err := f.svc.Call(ctx, f.cid, contracts.AIProposal{Action: action, Purpose: "reports.explain", Model: "good", Summary: action, Input: in})
		return out, id, codeOf(err)
	}
	changes := func() (n int64) {
		t.Helper()
		var o ai.Overview
		f.must("GET", f.company(), nil, &o)
		return o.MonthlyTokens - 100000
	}
	acc := as("viewer", "accountant")
	_, _, code := call(acc, "look", input{"a"})
	want(t, "AI is off", code, "ai.off")
	f.must("PUT", f.company(), in{"enabled": true, "monthly_tokens": 100000, "features_off": []string{"reports"}}, nil)
	_, _, code = call(acc, "look", input{"a"})
	want(t, "the feature is off", code, "ai.feature_off")
	f.must("PUT", f.company(), in{"enabled": true, "monthly_tokens": 100000}, nil)
	if _, _, code = call(acc, "look", input{"a"}); !strings.Contains(code, "read-only") {
		t.Fatalf("a lookup wrote: %q", code)
	}
	_, _, code = call(as("viewer"), "note", input{"a"})
	want(t, "more than the user may", code, "ai.not_allowed")
	_, _, code = call(context.Background(), "look", input{"a"})
	want(t, "for nobody", code, "ai.not_allowed")
	if _, _, code = call(acc, "note", in{"name": "a", "sql": "x"}); !strings.Contains(code, "sql") {
		t.Fatalf("unknown field: %q", code)
	}
	_, _, code = call(acc, "nope", input{"a"})
	want(t, "unknown action", code, "ai.no_action")
	want(t, "nothing changed", fmt.Sprint(changes()), "0")
	out, _, code := call(acc, "note", input{"a"})
	want(t, "draft", fmt.Sprint(out.Answer, code, changes()), "a1")

	// Posting: the call only leaves a proposal.
	keys = nil
	out, id, code := call(acc, "post", input{"b"})
	want(t, "proposal", fmt.Sprint(out.Number, code, changes(), len(keys)), "1 0")
	approve := func(ctx context.Context, id string, in any) string {
		return codeOf(f.db.InTx(ctx, f.cid, func(tx platform.Tx) error {
			_, err := f.svc.Approve(ctx, tx, id, in)
			return err
		}))
	}
	want(t, "by a model", approve(platform.ContextAsAI(acc), id, input{"b"}), "ai.needs_person")
	want(t, "by a job", approve(platform.ContextWithUserID(context.Background(), platform.UserID(user)), id, input{"b"}), "ai.needs_person")
	want(t, "without a user", approve(platform.ContextAsPerson(context.Background(), "accountant"), id, input{"b"}), "ai.needs_person")
	want(t, "by a viewer", approve(as("viewer"), id, input{"b"}), "ai.not_allowed")
	want(t, "unknown", approve(acc, "x", input{"b"}), "ai.not_found")
	want(t, "refused by the service", approve(acc, id, input{""}), "no name")
	f.svc.Failed(acc, f.cid, id, errors.New("no name"))
	want(t, "approved with a change", approve(acc, id, input{"c"}), "")
	want(t, "twice", approve(acc, id, input{"c"}), "ai.decided")
	want(t, "ran once", fmt.Sprint(changes(), slices.Compact(keys)), "2 [ai:"+id+"]")

	// Taken back; a proposal nobody wants; one only admins see.
	closing := func(id string) {
		t.Helper()
		if err := f.db.InTx(acc, f.cid, func(tx platform.Tx) error { return f.svc.Close(acc, tx, id, "enough") }); err != nil {
			t.Fatal(err)
		}
	}
	closing(id)
	closing(id)
	want(t, "after it was taken back", approve(acc, id, input{"c"}), "ai.decided")
	_, id2, _ := call(acc, "post", input{"d"})
	closing(id2)
	want(t, "after it was closed", approve(acc, id2, input{"d"}), "ai.decided")
	adm := as("viewer", "accountant", "admin")
	_, pay, code := call(adm, "pay", input{"e"})
	want(t, "pay", code, "")
	want(t, "pay by an accountant", approve(acc, pay, input{"e"}), "ai.not_allowed")

	list := func(ctx context.Context) string {
		t.Helper()
		var rows []string
		if err := f.db.InTx(ctx, f.cid, func(tx platform.Tx) error {
			got, err := f.svc.Records(ctx, tx, 0)
			for _, r := range got {
				rows = append([]string{fmt.Sprintf("%s %s %s %s>%s", r.Action, r.Status, r.MadeNo, r.Input, r.Approved)}, rows...)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return strings.Join(rows, "\n")
	}
	record := `look failed  {"name": "a"}>null
look failed  {"name": "a"}>null
look failed  {"name": "a"}>null
note failed  {"name": "a"}>null
look failed  {"name": "a"}>null
note failed  {"sql": "x", "name": "a"}>null
note done T-7 {"name": "a"}>null
post undone T-7 {"name": "b"}>{"name": "c"}
post closed  {"name": "d"}>null`
	want(t, "record", list(acc), record)
	want(t, "record for admins", list(adm), record+"\npay proposed  {\"name\": \"e\"}>null")

	for _, q := range []string{`DELETE FROM ai.actions`, `UPDATE ai.actions SET summary = 'x'`, `UPDATE ai.actions SET model = 'x'`,
		`UPDATE ai.actions SET approved = '{}' WHERE approved IS NOT NULL`, `UPDATE ai.actions SET status = 'proposed' WHERE status = 'undone'`} {
		if err := f.db.InTx(adm, f.cid, func(tx platform.Tx) error { _, err := tx.ExecContext(adm, q); return err }); err == nil {
			t.Errorf("possible: %s", q)
		}
	}
	// Each step is in the company's audit log too.
	var steps string
	if err := f.db.InTx(adm, f.cid, func(tx platform.Tx) error {
		return tx.QueryRowContext(adm, `SELECT string_agg(DISTINCT substr(action, 11), ' ' ORDER BY substr(action, 11)) FROM platform.audit_log WHERE action LIKE 'ai.action.%'`).Scan(&steps)
	}); err != nil {
		t.Fatal(err)
	}
	want(t, "audit log", steps, "approve close fail propose run undo")
}
