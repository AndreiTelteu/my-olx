package client

// Deterministic tests for the pacer's serialized reservation of request
// start times (stage-3 review bug fix). The clock and the sleeper are
// seams: no wall-clock sleeping happens; waits are resolved manually,
// so the tests prove exact start spacing and cancellation behavior.

import (
	"context"
	"errors"
	"sort"
	"sync"
	"testing"
	"time"
)

// fakeSleeper records every wait target and parks the caller until the
// test resolves it, so goroutine scheduling cannot introduce flakiness.
type fakeSleeper struct {
	mu      sync.Mutex
	targets []time.Time
	done    chan struct{} // closed to release all waiters
	err     error         // returned to waiters (nil = success)
	// canceled is closed to release waiters with ctx error.
	canceled map[int]chan struct{}
}

func newFakeSleeper() *fakeSleeper {
	return &fakeSleeper{done: make(chan struct{}), canceled: map[int]chan struct{}{}}
}

func (f *fakeSleeper) sleep(ctx context.Context, until time.Time) error {
	f.mu.Lock()
	idx := len(f.targets)
	f.targets = append(f.targets, until)
	ch := make(chan struct{})
	f.canceled[idx] = ch
	f.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-f.done:
		return f.err
	case <-ch:
		return context.Canceled
	}
}

func (f *fakeSleeper) release() { close(f.done) }
func (f *fakeSleeper) cancel(idx int) {
	f.mu.Lock()
	ch := f.canceled[idx]
	f.mu.Unlock()
	close(ch)
}

func (f *fakeSleeper) snapshot() []time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]time.Time, len(f.targets))
	copy(out, f.targets)
	return out
}

// frozenClock is a manual clock the test advances explicitly.
type frozenClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *frozenClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}
func (c *frozenClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// TestPacerSerializesSimultaneousStarts proves the review-bug fix: N
// concurrent pace/reserve calls made at the same instant get start
// times spaced exactly gap apart — none of them may proceed together.
func TestPacerSerializesSimultaneousStarts(t *testing.T) {
	const gap = time.Second
	const n = 6
	t0 := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	clock := &frozenClock{t: t0}
	sp := newFakeSleeper()
	p := newPacer(gap, clock.now)
	p.sleep = sp.sleep

	starts := make([]time.Time, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st, err := p.reserve(context.Background())
			if err != nil {
				t.Errorf("reserve %d: %v", i, err)
				return
			}
			starts[i] = st
		}(i)
	}
	// Wait for the exact expected state — all n reservations made —
	// instead of racing goroutine scheduling. The first caller's slot
	// is `now` (no wait), so exactly n-1 waits must be recorded, each
	// target exactly one gap apart: the proof that no two callers
	// share a start time. (The waiters are parked in the fake sleeper,
	// so this is fully deterministic.)
	deadline := time.Now().Add(2 * time.Second)
	var targets []time.Time
	for {
		targets = sp.snapshot()
		if len(targets) == n-1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("recorded %d waits after deadline, want %d", len(targets), n-1)
		}
		time.Sleep(time.Millisecond)
	}
	// The recorded order is arrival order; the proof is the exact
	// multiset of start times, spaced one gap apart.
	sorted := append([]time.Time(nil), targets...)
	sort.Slice(sorted, func(i, k int) bool { return sorted[i].Before(sorted[k]) })
	want := []time.Time{
		t0.Add(gap), t0.Add(2 * gap), t0.Add(3 * gap), t0.Add(4 * gap), t0.Add(5 * gap),
	}
	for i, tg := range sorted {
		if !tg.Equal(want[i]) {
			t.Fatalf("wait target %d = %v, want %v", i, tg, want[i])
		}
	}

	// Advance the clock past every reserved slot and release the
	// sleepers; every caller must return with its distinct slot.
	clock.advance(5 * gap)
	sp.release()
	wg.Wait()
	seen := map[time.Time]bool{}
	for i, st := range starts {
		if st.IsZero() {
			t.Fatalf("caller %d did not record its start time", i)
		}
		if seen[st] {
			t.Fatalf("duplicate start time %v across simultaneous callers", st)
		}
		seen[st] = true
		if st.Before(t0) || st.After(t0.Add((n-1)*gap)) {
			t.Fatalf("start %v outside reserved range", st)
		}
	}
}

// TestPacerCancelTailSlotReclaimed proves a canceled reservation never
// creates a permanent throughput blockage: when the newest slot is
// canceled, it is reclaimed so the next caller starts one gap earlier.
func TestPacerCancelTailSlotReclaimed(t *testing.T) {
	const gap = time.Second
	t0 := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	clock := &frozenClock{t: t0}
	sp := newFakeSleeper()
	p := newPacer(gap, clock.now)
	p.sleep = sp.sleep

	// First reservation starts immediately (start == t0).
	if _, err := p.reserve(context.Background()); err != nil {
		t.Fatalf("first reserve: %v", err)
	}

	// Second reservation must wait for t0+gap; cancel it mid-wait.
	ctx2, cancel2 := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err := p.reserve(ctx2)
		var c *Canceled
		if !errors.As(err, &c) {
			t.Errorf("second reserve: want Canceled, got %v", err)
		}
	}()
	// Wait until the second caller is parked, then cancel it.
	for len(sp.snapshot()) < 1 {
		time.Sleep(time.Millisecond)
	}
	sp.cancel(0)
	wg.Wait()
	cancel2()

	// The tail slot was the canceled one: the next reservation must
	// reclaim it (t0+gap), not be pushed to t0+2gap.
	clock.advance(gap)
	st, err := p.reserve(context.Background())
	if err != nil {
		t.Fatalf("third reserve: %v", err)
	}
	if !st.Equal(t0.Add(gap)) {
		t.Fatalf("reclaimed slot = %v, want %v", st, t0.Add(gap))
	}
}

// TestPacerCancelMiddleSlotKeepsLaterReservations proves cancellation
// never rewinds slots already claimed by later in-flight callers.
func TestPacerCancelMiddleSlotKeepsLaterReservations(t *testing.T) {
	const gap = time.Second
	t0 := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	clock := &frozenClock{t: t0}
	sp := newFakeSleeper()
	p := newPacer(gap, clock.now)
	p.sleep = sp.sleep

	// Slot A: t0 (no wait). Slot B: t0+gap (waiting). Slot C: t0+2gap.
	if _, err := p.reserve(context.Background()); err != nil {
		t.Fatalf("slot A: %v", err)
	}
	ctxB, cancelB := context.WithCancel(context.Background())
	doneB := make(chan error, 1)
	go func() { _, err := p.reserve(ctxB); doneB <- err }()
	for len(sp.snapshot()) < 1 {
		time.Sleep(time.Millisecond)
	}
	go func() {
		_, err := p.reserve(context.Background())
		if err != nil {
			t.Errorf("slot C: %v", err)
		}
	}()
	for len(sp.snapshot()) < 2 {
		time.Sleep(time.Millisecond)
	}

	// Cancel the middle reservation; its slot is burned (a later
	// caller already reserved t0+2gap), but throughput continues.
	sp.cancel(0)
	if err := <-doneB; err == nil {
		t.Fatal("slot B: want Canceled, got nil")
	}
	cancelB()

	// The next reservation continues after C, never earlier, so no
	// caller can start out of order.
	clock.advance(2 * gap)
	sp.release()
	st, err := p.reserve(context.Background())
	if err != nil {
		t.Fatalf("slot D: %v", err)
	}
	if want := t0.Add(3 * gap); !st.Equal(want) {
		t.Fatalf("slot D = %v, want %v", st, want)
	}
}
