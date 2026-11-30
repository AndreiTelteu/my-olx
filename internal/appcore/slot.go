package appcore

import (
	"context"
	"log/slog"
	"sync"
)

// tabSlot is one tab's request slot (ported from the legacy search
// service, stage 4a): every tab owns its own cancellation context, so
// opening a page in one tab never cancels an in-flight request of
// another tab, and closing a tab cancels all of its own work.
type tabSlot struct {
	gen    int
	closed bool
	cancel context.CancelFunc
}

// slotSet owns the per-tab request slots of one fetch service.
type slotSet struct {
	parent context.Context // app-lifetime context; every request derives from it
	cancel context.CancelFunc

	mu    sync.Mutex
	slots map[string]*tabSlot
	// onCloseTab chains additional per-tab releases (e.g. the image
	// slots, wired by the host so one close releases every slot the
	// tab owns).
	onCloseTab func(tabID string)
}

func newSlotSet() *slotSet {
	ctx, cancel := context.WithCancel(context.Background())
	return &slotSet{parent: ctx, cancel: cancel, slots: map[string]*tabSlot{}}
}

// stop cancels all in-flight requests and the app-lifetime context
// (app exit path).
func (s *slotSet) stop() {
	s.mu.Lock()
	for _, sl := range s.slots {
		sl.cancel()
	}
	s.slots = map[string]*tabSlot{}
	s.mu.Unlock()
	s.cancel()
}

// begin cancels the tab's previous request and arms a fresh one. It
// returns the new request context (derived from the app-lifetime
// context) and the delivery generation used by the guard.
func (s *slotSet) begin(tabID string) (context.Context, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl := s.slots[tabID]
	if sl == nil {
		sl = &tabSlot{}
		s.slots[tabID] = sl
	}
	if sl.cancel != nil {
		sl.cancel() // supersede the tab's previous request
	}
	sl.gen++
	ctx, cancel := context.WithCancel(s.parent)
	sl.cancel = cancel
	return ctx, sl.gen
}

// arm begins a slot whose only purpose is delivering a synchronous
// error (the URL-reversal path): a restored tab may reach that path
// before any fetch ever ran (its slot does not exist yet), and a
// dropped delivery would leave the tab loading forever. Same
// generation bookkeeping as begin.
func (s *slotSet) arm(tabID string) int {
	_, gen := s.begin(tabID)
	return gen
}

// CloseTab releases a tab's slot: all in-flight work for the tab is
// cancelled and its deliveries are dropped from then on. The chained
// hook (e.g. image slots) is released through the wired callback.
func (s *slotSet) CloseTab(tabID string) {
	s.mu.Lock()
	sl := s.slots[tabID]
	delete(s.slots, tabID)
	hook := s.onCloseTab
	s.mu.Unlock()
	if sl != nil {
		sl.cancel()
	}
	if hook != nil {
		hook(tabID)
	}
}

// deliverable reports whether a delivery from generation gen of tabID
// may still reach the frontend. Closed tabs and superseded
// generations are dropped here — the second line of defense after
// context cancellation, covering fetches that completed just as the
// tab closed or was superseded.
func (s *slotSet) deliverable(tabID string, gen int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl := s.slots[tabID]
	return sl != nil && !sl.closed && sl.gen == gen
}

// deliver runs one guarded delivery: d runs only when its tab is
// still open and its generation is current.
//
// Port note (legacy internal/app): the legacy queue marshalled the
// check onto the gogpu UI thread. Under Wails there is no UI thread;
// the guard runs here, on the worker goroutine, and the host's sink
// (Wails event emission) is goroutine-safe — so the dropped-supersede
// semantics are preserved inside the core, before anything is emitted
// to the frontend (ADR-012 §5).
func (s *slotSet) deliver(tabID string, gen int, d func()) {
	if !s.deliverable(tabID, gen) {
		slog.Debug("delivery dropped (tab closed or superseded)", "tab", tabID, "gen", gen)
		return
	}
	d()
}

// onCloseTab lets the slot cancellation also release other per-tab
// resources (wired by the host: search slots + image slots close
// together, like the legacy Run wiring).
func (s *slotSet) setOnCloseTab(fn func(tabID string)) {
	s.mu.Lock()
	s.onCloseTab = fn
	s.mu.Unlock()
}
