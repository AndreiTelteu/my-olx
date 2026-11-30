package client

import (
	"context"
	"sync"
	"time"
)

// paceSlice bounds how long one sleep step inside the pacer may last,
// so a test-provided clock advancing during the wait is observed and
// cancellation stays responsive.
const paceSlice = 250 * time.Millisecond

// sleepFn waits until the absolute deadline `until`, returning
// non-nil when ctx is canceled first. The pacer only ever sleeps
// outside its mutex, so cancellation is the sleeper's responsibility.
type sleepFn func(ctx context.Context, until time.Time) error

// realSleep is the production sleeper: short slices recomputed against
// the (possibly frozen/advanced) clock, always checking ctx first.
func realSleep(ctx context.Context, until time.Time, now func() time.Time) error {
	for {
		d := until.Sub(now())
		if d <= 0 {
			return nil
		}
		if d > paceSlice {
			d = paceSlice
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
		}
	}
}

// pacer serializes request start times with a minimum gap between
// consecutive sends.
//
// Bug fix (stage 3 review): the previous implementation checked
// lastSend under the mutex but then set lastSend only after the wait
// finished, so N concurrent callers all observed a zero/expired
// lastSend and proceeded simultaneously. The reservation now happens
// atomically under the mutex: each caller claims a distinct start
// time, spaced at least gap apart, and waits (outside the lock) until
// its own slot. Cancellation of a reservation never rewinds the slots
// of later reservations; the caller's own slot is reclaimed only when
// it was the newest one, so a canceled call can never block throughput
// permanently.
type pacer struct {
	gap time.Duration
	now func() time.Time
	// sleep is a seam for deterministic tests; production uses realSleep.
	sleep sleepFn

	mu   sync.Mutex
	next time.Time // earliest start time not yet reserved
}

func newPacer(gap time.Duration, now func() time.Time) *pacer {
	if now == nil {
		now = time.Now
	}
	return &pacer{gap: gap, now: now, sleep: realSleepPaced(now)}
}

func realSleepPaced(now func() time.Time) sleepFn {
	return func(ctx context.Context, until time.Time) error {
		return realSleep(ctx, until, now)
	}
}

// reserve claims this call's start time and waits until it. On
// success the returned time is the reserved (and waited-for) start;
// on ctx cancellation the reservation is released as described above
// and a *Canceled is returned.
func (p *pacer) reserve(ctx context.Context) (time.Time, error) {
	p.mu.Lock()
	start := p.next
	now := p.now()
	if start.Before(now) {
		start = now
	}
	p.next = start.Add(p.gap)
	p.mu.Unlock()

	if wait := start.Sub(p.now()); wait > 0 {
		if err := p.sleep(ctx, start); err != nil {
			p.release(start)
			return start, &Canceled{Err: err}
		}
	}
	return start, nil
}

// release reclaims the caller's slot when its reservation was the
// newest one, so a canceled call leaves no throughput hole. Slots of
// earlier reservations (possibly claimed by other in-flight callers)
// are never touched.
func (p *pacer) release(start time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.next.Equal(start.Add(p.gap)) {
		p.next = start
	}
}
