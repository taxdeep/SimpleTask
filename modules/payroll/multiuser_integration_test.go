package payroll_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"citus/core/platform"
	"citus/modules/payroll"
)

var firstHalf = payroll.RunInput{PayFrequency: 26, PeriodStart: "2026-01-01", PeriodEnd: "2026-01-14", PayDate: "2026-01-16"}

func (f *fixture) create(in payroll.RunInput) (r payroll.Run, err error) {
	err = f.tx(func(ctx context.Context, tx platform.Tx) (e error) {
		r, e = f.svc.CreateRun(ctx, tx, in)
		return e
	})
	return r, err
}

func (f *fixture) finalizeWith(id string, opt payroll.FinalizeOptions) (r payroll.Run, err error) {
	err = f.tx(func(ctx context.Context, tx platform.Tx) (e error) {
		r, e = f.svc.FinalizeRun(ctx, tx, id, opt)
		return e
	})
	return r, err
}

func (f *fixture) recalculate(id string) payroll.Run {
	f.t.Helper()
	var r payroll.Run
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) (e error) {
		r, e = f.svc.Recalculate(ctx, tx, id)
		return e
	}))
	return r
}

// TestSecondRunOfAPeriod (WEB-037): the second regular run of a period is
// refused until the user says it is meant; so is finalizing somebody twice.
func TestSecondRunOfAPeriod(t *testing.T) {
	f := newFixture(t)
	f.employee(salaried("E1", "BC", "52000"))
	first, err := f.create(firstHalf)
	f.must(err)

	_, err = f.create(firstHalf)
	f.wantCode(err, "payroll.run.period_exists")
	if ref := err.(*payroll.Error).Ref; ref != first.ID {
		t.Errorf("the error points at %q, want the existing run %s", ref, first.ID)
	}
	overlapping := firstHalf
	overlapping.PeriodStart, overlapping.PeriodEnd = "2026-01-10", "2026-01-23"
	_, err = f.create(overlapping)
	f.wantCode(err, "payroll.run.period_exists")
	next := firstHalf
	next.PeriodStart, next.PeriodEnd, next.PayDate = "2026-01-15", "2026-01-28", "2026-01-30"
	_, err = f.create(next)
	f.must(err)
	bonus := firstHalf
	bonus.Type = "off_cycle"
	_, err = f.create(bonus)
	f.must(err)

	meant := firstHalf
	meant.AllowOverlap = true
	second, err := f.create(meant)
	f.must(err)

	_, err = f.finalize(first.ID)
	f.must(err)
	_, err = f.finalizeWith(second.ID, payroll.FinalizeOptions{})
	f.wantCode(err, "payroll.run.paid_twice")
	if !strings.Contains(err.Error(), "Emp E1") {
		t.Errorf("the message does not say who: %v", err)
	}
	_, err = f.finalizeWith(second.ID, payroll.FinalizeOptions{AllowOverlap: true})
	f.must(err)
}

// TestTwoPeopleCreateTheSameRun: B starts while A's run is not committed yet;
// B waits and is told about A's run.
func TestTwoPeopleCreateTheSameRun(t *testing.T) {
	f := newFixture(t)
	f.employee(salaried("E1", "BC", "52000"))
	var wg sync.WaitGroup
	var errA, errB error
	created, release := make(chan struct{}), make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		errA = f.tx(func(ctx context.Context, tx platform.Tx) error {
			_, err := f.svc.CreateRun(ctx, tx, firstHalf)
			close(created)
			<-release
			return err
		})
	}()
	<-created
	go func() { defer wg.Done(); _, errB = f.create(firstHalf) }()
	time.Sleep(300 * time.Millisecond) // let B reach (and wait at) the lock
	close(release)
	wg.Wait()
	f.must(errA)
	f.wantCode(errB, "payroll.run.period_exists")
}

// TestFinalizeWhatWasReviewed (WEB-038): a run that changed since the user
// looked at it, or that calculates differently now, is not posted.
func TestFinalizeWhatWasReviewed(t *testing.T) {
	f := newFixture(t)
	emp := f.employee(salaried("E1", "BC", "52000"))
	run, err := f.create(firstHalf)
	f.must(err)
	if run.Version == 0 {
		t.Fatal("a run has no version")
	}

	// Somebody else takes the employee off and puts them back.
	f.must(f.tx(func(ctx context.Context, tx platform.Tx) error {
		if err := f.svc.CheckVersion(ctx, tx, run.ID, run.Version); err != nil {
			return err
		}
		_, err := f.svc.SetDeductions(ctx, tx, run.ID, []payroll.LineDeductions{{LineID: run.Lines[0].ID}})
		return err
	}))
	f.wantCode(f.tx(func(ctx context.Context, tx platform.Tx) error {
		return f.svc.CheckVersion(ctx, tx, run.ID, run.Version)
	}), "payroll.run.version_conflict")
	_, err = f.finalizeWith(run.ID, payroll.FinalizeOptions{Version: run.Version})
	f.wantCode(err, "payroll.run.changed")

	// Same version, but the employee's TD1 changed after the review.
	run = f.recalculate(run.ID)
	claim := dec("5000")
	emp.FederalClaim = &claim
	f.update(emp)
	_, err = f.finalizeWith(run.ID, payroll.FinalizeOptions{Version: run.Version})
	f.wantCode(err, "payroll.run.changed")
	if b := f.balance("6100"); !b.IsZero() {
		t.Fatalf("a refused run posted %s of wages", b)
	}

	before := lineFor(run, "E1").Net
	run = f.recalculate(run.ID)
	if !lineFor(run, "E1").Net.LessThan(before) {
		t.Errorf("net %s after a smaller claim, %s before", lineFor(run, "E1").Net, before)
	}
	done, err := f.finalizeWith(run.ID, payroll.FinalizeOptions{Version: run.Version})
	f.must(err)
	if done.Status != "finalized" || !lineFor(done, "E1").Net.Equal(lineFor(run, "E1").Net) {
		t.Errorf("finalized %s with net %s, reviewed %s", done.Status, lineFor(done, "E1").Net, lineFor(run, "E1").Net)
	}
}
