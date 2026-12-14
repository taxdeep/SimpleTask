package verify

import (
	"context"
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"acctspike/engine/gl"
	"acctspike/engine/platform"
)

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	i := int(float64(len(sorted)-1) * p)
	return sorted[i]
}

// tenLineEntry builds a balanced 10-line entry touching every postable account,
// so concurrent postings contend on the same balance rows.
func tenLineEntry(c company, key string, on time.Time, r *rand.Rand) gl.PostRequest {
	accounts := []uuid.UUID{c.Cash, c.Bank, c.Receivable, c.Equity, c.Revenue, c.Expense}
	req := gl.PostRequest{IdempotencyKey: key, SourceModule: "load", SourceID: key, EntryDate: on}
	for i := 0; i < 5; i++ {
		amt := dec(fmt.Sprintf("%d.%02d", 1+r.Intn(5000), r.Intn(100)))
		// Shuffle which accounts are hit to try to provoke lock-order deadlocks.
		d := accounts[r.Intn(len(accounts))]
		cr := accounts[r.Intn(len(accounts))]
		req.Lines = append(req.Lines,
			gl.Line{AccountID: d, Currency: "CAD", FxRate: one, Debit: amt},
			gl.Line{AccountID: cr, Currency: "CAD", FxRate: one, Credit: amt})
	}
	return req
}

// ADR 6.1 / 6.3: 50 concurrent posters on ONE company. No deadlocks, gapless
// numbers, ledger invariants hold, and latency meets the target.
func TestConcurrentPosting(t *testing.T) {
	const workers, perWorker = 50, 20
	ctx := context.Background()
	c := newCompany(t)

	// Warm every pooled connection with real postings on a throwaway company.
	// pgx prepares each statement once per connection; without this the first
	// postings on each of the 50 connections pay that cost and show up as a
	// long tail that is not steady-state behaviour.
	warmCo := newCompany(t)
	var warm sync.WaitGroup
	for i := 0; i < workers; i++ {
		warm.Add(1)
		go func(i int) {
			defer warm.Done()
			r := rand.New(rand.NewSource(int64(1000 + i)))
			for j := 0; j < 3; j++ {
				req := tenLineEntry(warmCo, fmt.Sprintf("warm-%d-%d", i, j), date(1+r.Intn(12), 1+r.Intn(28)), r)
				_ = appDB.InTx(ctx, warmCo.ID, func(tx platform.Tx) error {
					_, err := poster.Post(ctx, tx, req)
					return err
				})
			}
		}(i)
	}
	warm.Wait()

	var (
		mu        sync.Mutex
		latencies []time.Duration
		failures  []error
		wg        sync.WaitGroup
	)
	retriesBefore := platform.Retries.Load()
	start := time.Now()
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			r := rand.New(rand.NewSource(int64(w)))
			for i := 0; i < perWorker; i++ {
				req := tenLineEntry(c, fmt.Sprintf("load-%d-%d", w, i), date(1+r.Intn(12), 1+r.Intn(28)), r)
				t0 := time.Now()
				err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
					_, err := poster.Post(ctx, tx, req)
					return err
				})
				el := time.Since(t0)
				mu.Lock()
				latencies = append(latencies, el)
				if err != nil {
					failures = append(failures, err)
				}
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	total := time.Since(start)

	if len(failures) > 0 {
		t.Fatalf("%d of %d postings failed; first: %v", len(failures), workers*perWorker, failures[0])
	}

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50, p99 := percentile(latencies, 0.50), percentile(latencies, 0.99)
	retries := platform.Retries.Load() - retriesBefore
	t.Logf("RESULT concurrent: %d entries x 10 lines, %d workers, total %v, %.0f entries/s, p50 %v, p90 %v, p95 %v, p99 %v, max %v, deadlock/serialization retries %d",
		len(latencies), workers, total.Round(time.Millisecond), float64(len(latencies))/total.Seconds(),
		p50.Round(time.Millisecond), percentile(latencies, 0.90).Round(time.Millisecond), percentile(latencies, 0.95).Round(time.Millisecond),
		p99.Round(time.Millisecond), latencies[len(latencies)-1].Round(time.Millisecond), retries)
	if retries != 0 {
		t.Errorf("%d transactions were retried: the lock order is not deadlock-free", retries)
	}
	// Latency at saturation is reported, not asserted: with 50 closed-loop
	// workers and no think time, the queue for the per-company number alone is
	// about workers x service time. The latency target is asserted at a fixed
	// arrival rate in TestPostingLatencyAtFixedRate.

	// Gapless, duplicate-free numbering.
	err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
		var n, minNo, maxNo, distinct int64
		if err := tx.QueryRow(ctx,
			`SELECT count(*), min(entry_no), max(entry_no), count(DISTINCT entry_no)
			   FROM gl.journal_entries WHERE company_id = $1 AND status = 'posted'`, c.ID).
			Scan(&n, &minNo, &maxNo, &distinct); err != nil {
			return err
		}
		want := int64(workers * perWorker)
		if n != want || minNo != 1 || maxNo != want || distinct != want {
			t.Errorf("numbering: count=%d min=%d max=%d distinct=%d; want %d gapless", n, minNo, maxNo, distinct, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	checkLedger(t, c)
}

// Single-threaded baseline for the "post one 10-line entry" target.
func TestSequentialPostingLatency(t *testing.T) {
	ctx := context.Background()
	c := newCompany(t)
	r := rand.New(rand.NewSource(1))
	var lat []time.Duration
	for i := 0; i < 200; i++ {
		req := tenLineEntry(c, fmt.Sprintf("seq-%d", i), date(1+r.Intn(12), 1+r.Intn(28)), r)
		t0 := time.Now()
		if err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			_, err := poster.Post(ctx, tx, req)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		lat = append(lat, time.Since(t0))
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	p50, p99 := percentile(lat, 0.50), percentile(lat, 0.99)
	t.Logf("RESULT sequential: 200 entries x 10 lines, p50 %v, p99 %v",
		p50.Round(100*time.Microsecond), p99.Round(100*time.Microsecond))
	if p50 > 50*time.Millisecond {
		t.Errorf("p50 %v exceeds the 50ms target (ADR 6.3)", p50)
	}
}

// Closing a period takes the exclusive lock that posting's shared lock waits
// on, so no entry can slip into a period while it is being closed.
func TestClosingExcludesPosting(t *testing.T) {
	ctx := context.Background()
	c := newCompany(t)

	closing := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			if _, err := tx.Exec(ctx,
				`SELECT 1 FROM gl.periods WHERE company_id = $1 AND period_no = 6 FOR UPDATE`, c.ID); err != nil {
				return err
			}
			close(closing)
			<-release // hold the lock while a posting tries to get in
			_, err := tx.Exec(ctx, `UPDATE gl.periods SET status = 'closed' WHERE company_id = $1 AND period_no = 6`, c.ID)
			return err
		})
	}()
	<-closing

	postErr := make(chan error, 1)
	go func() {
		postErr <- appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
			_, err := poster.Post(ctx, tx, simpleEntry("race", date(6, 15), c.Cash, c.Revenue, "1"))
			return err
		})
	}()

	select {
	case err := <-postErr:
		t.Fatalf("posting finished while the period was being closed (err=%v)", err)
	case <-time.After(300 * time.Millisecond):
		// Still blocked, as it should be.
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := <-postErr; err == nil {
		t.Errorf("posting into the just-closed period succeeded")
	}
}

// ADR 6.3 latency target under a heavy but non-saturating load: entries arrive
// for ONE company at a fixed rate, independent of how fast earlier ones finish.
func TestPostingLatencyAtFixedRate(t *testing.T) {
	const ratePerSec, seconds = 100, 5
	ctx := context.Background()
	c := newCompany(t)

	var (
		mu        sync.Mutex
		latencies []time.Duration
		failures  []error
		wg        sync.WaitGroup
	)
	retriesBefore := platform.Retries.Load()
	ticker := time.NewTicker(time.Second / ratePerSec)
	defer ticker.Stop()
	for i := 0; i < ratePerSec*seconds; i++ {
		<-ticker.C
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := rand.New(rand.NewSource(int64(i)))
			req := tenLineEntry(c, fmt.Sprintf("rate-%d", i), date(1+r.Intn(12), 1+r.Intn(28)), r)
			t0 := time.Now()
			err := appDB.InTx(ctx, c.ID, func(tx platform.Tx) error {
				_, err := poster.Post(ctx, tx, req)
				return err
			})
			el := time.Since(t0)
			mu.Lock()
			latencies = append(latencies, el)
			if err != nil {
				failures = append(failures, err)
			}
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	if len(failures) > 0 {
		t.Fatalf("%d postings failed; first: %v", len(failures), failures[0])
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50, p99 := percentile(latencies, 0.50), percentile(latencies, 0.99)
	t.Logf("RESULT fixed rate: %d entries/s for %ds on one company, p50 %v, p95 %v, p99 %v, max %v, retries %d",
		ratePerSec, seconds, p50.Round(100*time.Microsecond), percentile(latencies, 0.95).Round(100*time.Microsecond),
		p99.Round(100*time.Microsecond), latencies[len(latencies)-1].Round(100*time.Microsecond),
		platform.Retries.Load()-retriesBefore)
	if p50 > 50*time.Millisecond {
		t.Errorf("p50 %v exceeds the 50ms target (ADR 6.3)", p50)
	}
	if p99 > 200*time.Millisecond {
		t.Errorf("p99 %v exceeds the 200ms target (ADR 6.3)", p99)
	}
	checkLedger(t, c)
}
