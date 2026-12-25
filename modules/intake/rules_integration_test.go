package intake_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	glapi "citus/core/gl/api"
	"citus/core/platform"
	"citus/modules/accounting/bank"
	"citus/modules/intake"
)

const head = "Date,Description,Withdrawals,Deposits,Balance\n"

func (f *fixture) memory(what string, fn func(ctx context.Context, tx platform.Tx) (*intake.Memory, error)) string {
	f.t.Helper()
	var m *intake.Memory
	f.tx(func(tx platform.Tx) (err error) {
		m, err = fn(context.Background(), tx)
		if err != nil {
			err = fmt.Errorf("%s: %w", what, err)
		}
		return err
	})
	var b strings.Builder
	for _, r := range m.Rules {
		fmt.Fprintf(&b, "%s %s %s%s %d %s %v\n", r.Merchant, r.Direction, r.AccountCode, r.TaxCode, r.Uses, r.Source, r.Usable)
	}
	for _, n := range m.Names {
		fmt.Fprintf(&b, "%s = %s\n", n.Alias, n.Merchant)
	}
	return b.String()
}

func (f *fixture) booked(day, text, amount string, against ...string) {
	f.t.Helper()
	f.n++
	in := bank.TransactionInput{Date: platform.Date(day), Description: text, IdemKey: fmt.Sprint("hand", f.n)}
	in.AccountID = against[0]
	if len(against) == 2 {
		in.Amount, in.CounterAccount = m(amount), against[1]
	} else {
		in.Lines = []bank.SplitLine{{Account: against[1], Amount: m(amount)}, {Account: against[2], Amount: m("-1")}}
	}
	f.tx(func(tx platform.Tx) error { _, err := f.bank.PostTransaction(context.Background(), tx, in); return err })
}

// TestMerchants: what is remembered can be changed, merged and forgotten, and
// the next statement follows it.
func TestMerchants(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	chq := f.account("Chequing", "", "", "2000")
	r := f.upload("a.csv", chq, []byte(head+"2026-10-02,AMZN MKTP CA*1X2,20.00,,1980.00\n2026-10-03,AMAZON.CA PRIME,10.00,,1970.00\n2026-10-04,AMAZON.CA PRIME,,3.00,1973.00\n2026-10-05,SHELL 0012,50.00,,1923.00\n"))
	for i, code := range []string{"6000", "4000", "4000", "6000"} {
		f.edit(r.Lines[i].ID, intake.Edit{AccountCode: ptr(code)})
	}
	r = f.get(r.ID)
	if out := f.post(r, ticked(r)...); out.Done != 4 {
		t.Fatalf("post: %+v", out)
	}
	list := func(ctx context.Context, tx platform.Tx) (*intake.Memory, error) { return f.svc.Memory(ctx, tx) }
	want(t, "learned", f.memory("list", list), `
AMAZON.CA PRIME out 4000 1 approved true
AMAZON.CA PRIME in 4000 1 approved true
AMZN MKTP CA out 6000 1 approved true
SHELL out 6000 1 approved true`)

	// Merged: the rule of the other one stays, what it lacks comes along.
	want(t, "merged", f.memory("merge", func(ctx context.Context, tx platform.Tx) (*intake.Memory, error) {
		return f.svc.Merge(ctx, tx, "AMAZON.CA PRIME", "AMZN MKTP CA")
	}), `
AMZN MKTP CA out 6000 2 approved true
AMZN MKTP CA in 4000 1 approved true
SHELL out 6000 1 approved true
AMAZON.CA PRIME = AMZN MKTP CA`)
	for _, x := range [][2]string{{"SHELL", "SHELL"}, {"SHELL", "NOBODY"}, {"AMAZON.CA PRIME", "SHELL"}} {
		wantCode(t, "merge "+x[0], f.try(func(tx platform.Tx) error { _, err := f.svc.Merge(ctx, tx, x[0], x[1]); return err }), "not_found")
	}
	want(t, "merged again", f.memory("merge", func(ctx context.Context, tx platform.Tx) (*intake.Memory, error) {
		return f.svc.Merge(ctx, tx, "AMZN MKTP CA", "SHELL")
	}), `
SHELL out 6000 3 approved true
SHELL in 4000 1 approved true
AMAZON.CA PRIME = SHELL
AMZN MKTP CA = SHELL`)

	// Changed by hand; what cannot be booked is refused.
	change := func(in intake.RuleInput) error {
		return f.try(func(tx platform.Tx) error { _, err := f.svc.SaveRule(ctx, tx, in); return err })
	}
	wantCode(t, "account", change(intake.RuleInput{Merchant: "SHELL", Direction: "out", AccountCode: "2100"}), "no_account")
	wantCode(t, "tax", change(intake.RuleInput{Merchant: "SHELL", Direction: "out", AccountCode: "4000", TaxCode: "NOPE"}), "bad_tax")
	wantCode(t, "merchant", change(intake.RuleInput{Merchant: "NOBODY", Direction: "out", AccountCode: "4000"}), "not_found")
	if err := change(intake.RuleInput{Merchant: "SHELL", Direction: "out", AccountCode: "4000"}); err != nil {
		t.Fatal(err)
	}

	// A name follows the rules of its merchant, and teaches it.
	next := []byte(head + "2026-11-02,AMAZON.CA PRIME,10.00,,1913.00\n2026-11-03,AMZN MKTP CA*9,,8.00,1921.00\n2026-11-04,SHELL 0044,30.00,,1891.00\n")
	r = f.upload("b.csv", chq, next)
	want(t, "follows", view(r), `
review csv []
[x] 2026-11-02 -10.00 AMAZON.CA PRIME: pending entry 4000 []
[x] 2026-11-03 8.00 AMZN MKTP CA*9: pending entry 4000 []
[x] 2026-11-04 -30.00 SHELL 0044: pending entry 4000 []`)
	f.edit(r.Lines[0].ID, intake.Edit{AccountCode: ptr("6000")})
	if out := f.post(r, r.Lines[0].ID); out.Done != 1 || out.Review.Lines[2].AccountCode != "6000" {
		t.Fatalf("taught by a name: %+v", out)
	}
	want(t, "split", f.memory("split", func(ctx context.Context, tx platform.Tx) (*intake.Memory, error) {
		return f.svc.SplitName(ctx, tx, "AMAZON.CA PRIME")
	}), `
SHELL out 6000 4 approved true
SHELL in 4000 1 approved true
AMZN MKTP CA = SHELL`)

	// An account that is closed is not proposed.
	f.tx(func(tx platform.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE gl.accounts SET is_active = false WHERE code = '4000'`)
		return err
	})
	if l := f.refresh(r.ID).Lines[1]; l.AccountCode != "" || l.Ticked {
		t.Fatalf("closed account proposed: %+v", l)
	}
	forget := func(way string) func(context.Context, platform.Tx) (*intake.Memory, error) {
		return func(ctx context.Context, tx platform.Tx) (*intake.Memory, error) {
			return f.svc.DeleteRule(ctx, tx, "SHELL", way)
		}
	}
	want(t, "forgot spending", f.memory("delete", forget("out")), "SHELL in 4000 1 approved false\nAMZN MKTP CA = SHELL")
	want(t, "forgot all", f.memory("delete", forget("in")), "")

	// Another company sees nothing of it.
	other := platform.CompanyID("00000000-0000-4000-8000-000000000001")
	if err := f.db.InTx(ctx, other, func(tx platform.Tx) error {
		m, err := f.svc.Memory(ctx, tx)
		if err == nil && len(m.Rules)+len(m.Names) != 0 {
			t.Errorf("another company: %+v", m)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// TestFromTheBooks: what was booked by hand makes candidates; only what a
// person agrees to is remembered.
func TestFromTheBooks(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	chq := f.account("Chequing", "", "", "2000")
	f.booked("2026-09-01", "Tim Hortons coffee", "-5", chq, "4000")
	f.booked("2026-09-08", "Tim Hortons coffee", "-6", chq, "6000")
	f.booked("2026-09-15", "Tim Hortons coffee", "-7", chq, "6000")
	f.booked("2026-09-20", "Two accounts", "-7", chq, "6000", "4000")
	f.booked("2026-10-05", "office internet", "-80", chq, "6000")
	f.booked("2026-10-06", "Transfer to savings", "-80", chq, "6000")
	f.tx(func(tx platform.Tx) error {
		for i, source := range []glapi.SourceRef{{Module: "gl", ID: "manual"}, {Module: "ar", ID: "x"}} {
			if _, err := f.eng.GL().Poster().Post(ctx, tx, glapi.PostRequest{IdempotencyKey: fmt.Sprint("je", i), Source: source, EntryDate: "2026-10-07",
				EntryType: glapi.EntryNormal, Memo: fmt.Sprintf("Interest earned %s", source.Module), Lines: []glapi.Line{
					{AccountCode: f.glCode(tx, chq), Debit: m("2"), BaseDebit: m("2"), Currency: "CAD", Rate: m("1")},
					{AccountCode: "4000", Credit: m("2"), BaseCredit: m("2"), Currency: "CAD", Rate: m("1")}}}); err != nil {
				return err
			}
		}
		return nil
	})
	voided := bank.TransactionInput{AccountID: chq, Date: "2026-10-09", Description: "Mistake Ltd", Amount: m("-1"), CounterAccount: "6000", IdemKey: "v"}
	f.tx(func(tx platform.Tx) error {
		p, err := f.bank.PostTransaction(ctx, tx, voided)
		if err == nil {
			_, err = f.bank.VoidTransaction(ctx, tx, p.ID)
		}
		return err
	})
	cands := func() string {
		var b strings.Builder
		f.tx(func(tx platform.Tx) error {
			list, err := f.svc.Candidates(ctx, tx)
			for _, c := range list {
				fmt.Fprintf(&b, "%s %s %s%s %d/%d %s %v\n", c.Merchant, c.Direction, c.AccountCode, c.TaxCode, c.Count, c.Total, c.Last, c.Printed)
			}
			return err
		})
		return b.String()
	}
	want(t, "candidates", cands(), `
TIM HORTONS COFFEE out 6000 2/3 2026-09-15 false
INTEREST EARNED GL in 4000 1/1 2026-10-07 false
OFFICE INTERNET out 6000 1/1 2026-10-05 false`)

	// A statement tells what the bank calls it; what smart entry posts is
	// remembered already.
	r := f.upload("oct.csv", chq, []byte(head+"2026-10-06,SHAW CABLE #22,80.00,,1900.00\n2026-10-20,STAPLES STORE 88,12.00,,1888.00\n"))
	if r.Lines[0].Status != "existing" {
		t.Fatalf("not matched: %s", view(r))
	}
	r = f.edit(r.Lines[1].ID, intake.Edit{AccountCode: ptr("6000")})
	f.post(r, r.Lines[1].ID)
	want(t, "with a statement", cands(), `
TIM HORTONS COFFEE out 6000 2/3 2026-09-15 false
INTEREST EARNED GL in 4000 1/1 2026-10-07 false
OFFICE INTERNET out 6000 1/1 2026-10-05 false
SHAW CABLE out 6000 1/1 2026-10-06 true`)

	adopt := func(list ...intake.RuleInput) (added int, err error) {
		err = f.try(func(tx platform.Tx) (err error) { added, _, err = f.svc.Adopt(ctx, tx, list); return err })
		return added, err
	}
	_, err := adopt()
	wantCode(t, "nothing", err, "nothing_chosen")
	_, err = adopt(intake.RuleInput{Merchant: "TRANSFER", Direction: "out", AccountCode: "6000"})
	wantCode(t, "nobody", err, "bad_merchant")
	n, err := adopt(
		intake.RuleInput{Merchant: "Tim Hortons #1", From: "TIM HORTONS COFFEE", Direction: "out", AccountCode: "6000"},
		intake.RuleInput{Merchant: "staples store", From: "OFFICE INTERNET", Direction: "out", AccountCode: "4000"})
	if err != nil || n != 1 {
		t.Fatalf("adopt: %d %v", n, err)
	}
	want(t, "adopted", f.memory("list", func(ctx context.Context, tx platform.Tx) (*intake.Memory, error) { return f.svc.Memory(ctx, tx) }), `
STAPLES STORE out 6000 1 approved true
TIM HORTONS out 6000 0 books true
OFFICE INTERNET = STAPLES STORE
TIM HORTONS COFFEE = TIM HORTONS`)
	want(t, "left", cands(), "INTEREST EARNED GL in 4000 1/1 2026-10-07 false\nSHAW CABLE out 6000 1/1 2026-10-06 true")
	if l := f.upload("nov.csv", chq, []byte(head+"2026-11-06,TIM HORTONS #7,4.00,,1884.00\n")).Lines[0]; l.AccountCode != "6000" || l.SuggestedBy != "rule" || !l.Ticked {
		t.Fatalf("not followed: %+v", l)
	}
}

func (f *fixture) glCode(tx platform.Tx, account string) string {
	a, err := f.bank.AccountByID(context.Background(), tx, account)
	if err != nil {
		f.t.Error(err)
	}
	return a.GLCode
}

// TestPastForModel: the model is told what the company did with others.
func TestPastForModel(t *testing.T) {
	mod := newModel(t, func(int, string) (int, string) { return 200, `{"lines":[{"n":1,"account":"6000","confidence":0.95}]}` })
	f := setup(t, mod)
	chq := f.account("Chequing", "", "", "2000")
	r := f.upload("a.csv", chq, []byte(head+"2026-10-02,BLUE BOTTLE KITSILANO,20.00,,1980.00\n"))
	if q := mod.questions(); len(q) != 1 || strings.Contains(q[0], "Booked before") {
		t.Fatalf("first question: %q", q)
	}
	f.post(r, r.Lines[0].ID)
	f.upload("b.csv", chq, []byte(head+"2026-11-02,BLUE BOTTLE GASTOWN,20.00,,1960.00\n2026-11-03,BLUE BOTTLE KITSILANO,20.00,,1940.00\n"))
	q := mod.questions()
	if len(q) != 2 || !strings.Contains(q[1], `BLUE BOTTLE KITSILANO | out | 6000 | `) || strings.Contains(q[1], "2026-11-03") {
		t.Fatalf("second question: %q", q[1:])
	}
}
