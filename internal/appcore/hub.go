package appcore

// The tab model and its operations, ported from the legacy tabHub:
// open/close/select, the browser close-selection rule, close-others,
// cycle, and the fixed singleton Favorites/Account tabs (non-closeable,
// always last). Every mutation is serialized by the hub's mutex (there
// is no UI thread under Wails — ADR-012 §5), and every change is
// published through the EventSink and the persistence mirror.

import (
	"sync"
	"sync/atomic"

	"myolx/internal/olx/models"
)

// EventSink receives the core's published state. The host implements
// it (Wails events in production, a collector in tests); it must be
// goroutine-safe and must never call back into the hub synchronously.
type EventSink interface {
	// StripChanged carries the full tab strip snapshot.
	StripChanged(snap TabsSnapshot)
	// PageChanged carries one tab's page state.
	PageChanged(p PageState)
}

// pageItem is one open tab. The fixed singleton tabs (favorites,
// account) have page == nil and render honest placeholders in the
// frontend; every other tab owns a pageTab with its own navigation
// history.
type pageItem struct {
	id    string
	fixed bool
	page  *pageTab // nil for fixed tabs
}

// hub owns the tab strip state: the open tabs, the active tab, the
// published page states and the workspace mirror.
//
// Singleton decision (from the legacy ARCHITECTURE.md, preserved): the
// favorites and account screens are fixed, non-closeable singleton
// tabs at the end of the strip. They are account-scoped screens with
// no OLX navigation history; one instance keeps their load state
// honest and the features permanently reachable. Browsable tabs
// ("search"/"listing") are freely openable and closeable, like a
// browser's tabs.
type Hub struct {
	fetch  tabFetch
	memory pageMemoryWiring
	sink   EventSink
	// trace records plain user actions for the crash report; may be
	// nil (tests).
	trace ActionTracer
	// detailSink, when set, receives every delivered listing detail
	// (the history service snapshots the favorited ones). Must be
	// goroutine-safe and non-blocking; never calls back into the hub.
	// Stored atomically: emitDetail runs while the hub lock is held
	// (inside deliverListing), so it must never lock the hub again —
	// a sync.Mutex is not reentrant.
	detailSink atomic.Pointer[func(models.ListingDetail)]

	mu    sync.Mutex
	items []*pageItem
	sel   int
	// dirty accumulates the tab ids whose page state must be emitted
	// after the current mutation completes.
	dirty map[string]bool

	// mirror keeps the latest published snapshot for the save at exit
	// (the host's shutdown hook reads it; if nothing was ever
	// published, the host keeps the loaded document as-is).
	mirror     TabsSnapshot
	mirrorHas  bool
	mirrorLock sync.Mutex
}

// ActionTracer records the last user-visible actions for the crash
// report (internal/crash). Nil means no tracing. Implementations must
// be goroutine-safe (legacy internal/ui contract, verbatim).
type ActionTracer interface {
	Note(action string)
}

// NewHub builds the core. fetch and sink are required; memory is
// optional (nil remembers nothing across restarts).
func NewHub(fetch tabFetch, memory pageMemoryWiring, sink EventSink) *Hub {
	return &Hub{
		fetch:  fetch,
		memory: memory,
		sink:   sink,
		sel:    -1,
		dirty:  map[string]bool{},
	}
}

// SetTrace wires the crash trace (nil-safe).
func (h *Hub) SetTrace(t ActionTracer) {
	h.mu.Lock()
	h.trace = t
	h.mu.Unlock()
}

// SetDetailSink wires the listener for delivered listing details
// (nil-safe). It never touches the hub lock on the emit path.
func (h *Hub) SetDetailSink(fn func(models.ListingDetail)) {
	if fn == nil {
		h.detailSink.Store(nil)
		return
	}
	h.detailSink.Store(&fn)
}

// emitDetail hands one delivered detail to the sink. Called with the
// hub lock held (from deliverListing), so it must not lock anything
// the sink path takes back — the sink itself must be non-blocking
// (SnapshotDetail dispatches its own goroutine).
func (h *Hub) emitDetail(d models.ListingDetail) {
	if fn := h.detailSink.Load(); fn != nil {
		(*fn)(d)
	}
}

// publishOut is one publication cycle: the strip snapshot plus the
// page states of the tabs marked dirty during the mutation.
type publishOut struct {
	snap  TabsSnapshot
	pages []PageState
}

// apply runs fn under the hub lock and publishes the affected state
// afterwards (worker-goroutine delivery entry point).
func (h *Hub) apply(fn func()) {
	h.mu.Lock()
	fn()
	out := h.publishLocked()
	h.mu.Unlock()
	h.emit(out)
}

// markDirty records a page whose state changed (page.go callbacks).
func (h *Hub) markDirty(tabID string) {
	h.dirty[tabID] = true
}

// Setup builds the initial tab set: the restored browsable tabs, then
// the fixed singleton tabs, and selects the persisted active tab (or
// the first tab). With no restored browsable tabs a fresh search tab
// is created so the app never starts with an empty strip.
//
// It returns the full hydrate payload (strip + page states) so the
// frontend's first binding call sees a complete picture even though
// the publication events of setup raced the webview's subscription.
func (h *Hub) Setup(restore []TabRestore, activeID string) SetupPayload {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range restore {
		switch r.Kind {
		case KindSearch, KindListing:
			h.items = append(h.items, h.newRestoredItem(r))
		case KindFavorites, KindAccount:
			// The fixed tabs are always appended below; they are
			// non-closeable singletons, so restored copies of them
			// would only duplicate.
		}
	}
	if len(h.items) == 0 {
		id := NewTabID()
		h.items = append(h.items, &pageItem{id: id, page: h.newPage(id)})
	}
	// The fixed singleton tabs are always present and always last:
	// favorites and account stay reachable no matter what the user
	// closed (the features survive any tab manipulation).
	h.items = append(h.items, &pageItem{id: FixedFavoritesID, fixed: true})
	h.items = append(h.items, &pageItem{id: FixedAccountID, fixed: true})

	h.restoreActive(activeID)
	if h.sel >= len(h.items) {
		h.sel = 0
	}
	for _, it := range h.items {
		if it.page != nil {
			h.dirty[it.id] = true
		}
	}
	out := h.publishLocked()
	// Setup returns everything the frontend needs; the events are the
	// incremental stream from here on.
	pages := map[string]*PageState{}
	for i := range out.pages {
		pages[out.pages[i].TabID] = &out.pages[i]
	}
	return SetupPayload{Tabs: out.snap.Tabs, ActiveID: out.snap.ActiveID, Pages: pages}
}

// ActivateInitial runs the pending restore of the initially active
// tab (restored tabs fetch politely on first activation; never N
// fetches at launch). Called once by the frontend after hydration.
func (h *Hub) ActivateInitial() {
	h.apply(func() {
		if h.sel >= 0 && h.sel < len(h.items) {
			if v := h.items[h.sel].page; v != nil {
				v.activate()
			}
		}
	})
}

// newPage creates a pageTab wired into the hub's delivery path.
func (h *Hub) newPage(tabID string) *pageTab {
	return &pageTab{tabID: tabID, fetch: h.fetch, memory: h.memory, hub: h, histIdx: -1}
}

// newRestoredItem creates a browsable tab from persisted state: the
// full history stack is rebuilt from the URLs and the current page is
// re-fetched on first activation.
func (h *Hub) newRestoredItem(r TabRestore) *pageItem {
	id := r.ID
	if id == "" {
		id = NewTabID()
	}
	pv := h.newPage(id)
	pv.stageRestore(r.Kind, r.Query, r.History, r.HistoryIndex, r.Scroll, r.Title)
	return &pageItem{id: id, page: pv}
}

// findLocked returns the item with the given id, or nil.
func (h *Hub) findLocked(id string) *pageItem {
	for _, it := range h.items {
		if it.id == id {
			return it
		}
	}
	return nil
}

// indexOfLocked returns the position of id, or -1.
func (h *Hub) indexOfLocked(id string) int {
	for i, it := range h.items {
		if it.id == id {
			return i
		}
	}
	return -1
}

// --- public tab operations (goroutine-safe) ---

// OpenSearchTab opens a fresh search tab; focus selects it.
func (h *Hub) OpenSearchTab() {
	h.apply(func() {
		h.noteLocked("new search tab")
		id := NewTabID()
		item := &pageItem{id: id, page: h.newPage(id)}
		h.insertLocked(item)
		h.selectLocked(h.indexOfLocked(id))
	})
}

// OpenListingTab opens a listing in a new tab; focus selects it
// (foreground) or leaves the current selection (background). Used by
// the result-card gestures.
func (h *Hub) OpenListingTab(l models.ListingSummary, focus bool) {
	h.apply(func() {
		if focus {
			h.noteLocked("open listing in new tab (foreground)")
		} else {
			h.noteLocked("open listing in new tab (background)")
		}
		id := NewTabID()
		item := &pageItem{id: id, page: h.newPage(id)}
		h.insertLocked(item)
		item.page.openListing(l)
		if focus {
			h.selectLocked(h.indexOfLocked(id))
		}
	})
}

// CloseTab removes the tab with the given id and releases its fetch
// slot (all in-flight work for it is cancelled and its deliveries
// dropped).
func (h *Hub) CloseTab(id string) {
	h.apply(func() {
		i := h.indexOfLocked(id)
		if i < 0 {
			return
		}
		h.closeLocked(i)
	})
}

// CloseSelected closes the active tab (Ctrl+W). The fixed singleton
// tabs are never closed.
func (h *Hub) CloseSelected() {
	h.apply(func() {
		if h.sel >= 0 && h.sel < len(h.items) {
			h.closeLocked(h.sel)
		}
	})
}

// CloseOthers closes every browsable tab except id's tab.
func (h *Hub) CloseOthers(id string) {
	h.apply(func() {
		keep := h.findLocked(id)
		if keep == nil {
			return
		}
		h.noteLocked("close other tabs (keep " + keep.id + ")")
		var kept []*pageItem
		for _, it := range h.items {
			if it == keep || it.fixed {
				kept = append(kept, it)
				continue
			}
			h.fetch.CloseTab(it.id)
		}
		h.items = kept
		h.sel = h.indexOfLocked(keep.id)
		if h.sel < 0 {
			h.sel = 0
		}
	})
}

// SelectTab selects the tab with the given id and runs its pending
// restore.
func (h *Hub) SelectTab(id string) {
	h.apply(func() {
		i := h.indexOfLocked(id)
		if i < 0 || i == h.sel {
			return
		}
		h.noteLocked("select tab " + id)
		h.selectLocked(i)
	})
}

// ReorderTab moves a browsable tab before beforeID. An empty beforeID
// moves it to the end of the browsable tabs; fixed tabs stay last and
// cannot be moved.
func (h *Hub) ReorderTab(id string, beforeID string) {
	h.apply(func() {
		i := h.indexOfLocked(id)
		if i < 0 || h.items[i].fixed {
			return
		}

		activeID := h.activeIDLocked()
		item := h.items[i]
		h.items = append(h.items[:i], h.items[i+1:]...)

		fixedStart := len(h.items)
		for j, it := range h.items {
			if it.fixed {
				fixedStart = j
				break
			}
		}

		insertAt := fixedStart
		if beforeID != "" {
			for j, it := range h.items {
				if it.id == beforeID {
					if !it.fixed {
						insertAt = j
					}
					break
				}
			}
		}
		if insertAt < 0 {
			insertAt = 0
		}
		if insertAt > fixedStart {
			insertAt = fixedStart
		}

		h.items = append(h.items, nil)
		copy(h.items[insertAt+1:], h.items[insertAt:])
		h.items[insertAt] = item

		h.sel = h.indexOfLocked(activeID)
		if h.sel < 0 {
			h.sel = 0
		}
		h.noteLocked("reorder tab " + id)
	})
}

// CycleTab moves the selection delta tabs with wrap-around
// (Ctrl+Tab / Ctrl+Shift+Tab; the ADR-007 framework limitation is
// retired — the webview supports it).
func (h *Hub) CycleTab(delta int) {
	h.apply(func() {
		n := len(h.items)
		if n == 0 {
			return
		}
		next := ((h.sel+delta)%n + n) % n
		h.selectLocked(next)
	})
}

// Back/Forward move the tab through its own history.
func (h *Hub) Back(tabID string) {
	h.apply(func() {
		if v := h.pageLocked(tabID); v != nil {
			v.goBack()
		}
	})
}

func (h *Hub) Forward(tabID string) {
	h.apply(func() {
		if v := h.pageLocked(tabID); v != nil {
			v.goForward()
		}
	})
}

// Retry asks again for the tab's current page after a failure.
func (h *Hub) Retry(tabID string) {
	h.apply(func() {
		if v := h.pageLocked(tabID); v != nil {
			v.retry()
		}
	})
}

// Refresh fetches the tab's current page again (cache first) without
// taking it off screen — a tab selection re-shows, this re-arms it.
func (h *Hub) Refresh(tabID string) {
	h.apply(func() {
		if v := h.pageLocked(tabID); v != nil {
			v.show()
		}
	})
}

// StartSearch launches one search for the tab from the typed text
// (the current category/filter context is preserved). A pasted OLX ad
// link is not a search: it opens the ad's detail page in a new tab
// (foreground), like the result-card "open in new tab" gesture.
func (h *Hub) StartSearch(tabID string, text string) {
	h.apply(func() {
		if u := listingURLFromText(text); u != "" {
			h.noteLocked("open pasted ad link in a new tab")
			id := NewTabID()
			item := &pageItem{id: id, page: h.newPage(id)}
			h.insertLocked(item)
			item.page.openListing(models.ListingSummary{URL: u, ID: listingIDFromURL(u)})
			h.selectLocked(h.indexOfLocked(id))
			return
		}
		if v := h.pageLocked(tabID); v != nil {
			v.startSearch(text)
		}
	})
}

// GotoPage navigates the tab to one result page (a history entry).
func (h *Hub) GotoPage(tabID string, page int) {
	h.apply(func() {
		if v := h.pageLocked(tabID); v != nil {
			v.gotoPage(page)
		}
	})
}

// OpenListing navigates the tab to a listing detail page (card click
// in this tab).
func (h *Hub) OpenListing(tabID string, l models.ListingSummary) {
	h.apply(func() {
		if v := h.pageLocked(tabID); v != nil {
			v.openListing(l)
		}
	})
}

// SetCategory switches the tab to the given category slug chain.
func (h *Hub) SetCategory(tabID string, categoryID string) {
	h.apply(func() {
		if v := h.pageLocked(tabID); v != nil {
			v.setCategory(categoryID)
		}
	})
}

// ApplyFilter applies the typed price range as a new search.
func (h *Hub) ApplyFilter(tabID string, from, to string) {
	h.apply(func() {
		if v := h.pageLocked(tabID); v != nil {
			v.applyPriceFilter(from, to)
		}
	})
}

// SetSort switches the tab to one olx.ro "Sortează după" choice
// ("relevance:desc", "created_at:desc", "filter_float_price:asc",
// "filter_float_price:desc" — verified live on 2026-12-02).
func (h *Hub) SetSort(tabID string, sort string) {
	h.apply(func() {
		if v := h.pageLocked(tabID); v != nil {
			v.setSort(sort)
		}
	})
}

// SetScroll stores the tab's live scroll offset. It updates the
// persistence mirror only: the frontend owns its own scroll position,
// so no echo event is emitted (SetScroll can arrive at a high rate).
func (h *Hub) SetScroll(tabID string, scroll float32) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if v := h.pageLocked(tabID); v != nil {
		v.setScroll(scroll)
		h.mirrorLocked()
	}
}

// pageLocked returns the tab's page state, or nil for the fixed tabs
// (back/forward act only on browsable tabs).
func (h *Hub) pageLocked(tabID string) *pageTab {
	if it := h.findLocked(tabID); it != nil {
		return it.page
	}
	return nil
}

// --- internal mutation helpers (lock held) ---

// insertLocked places a new browsable tab before the fixed tabs.
func (h *Hub) insertLocked(item *pageItem) {
	at := len(h.items)
	for i, it := range h.items {
		if it.fixed {
			at = i
			break
		}
	}
	h.items = append(h.items[:at], append([]*pageItem{item}, h.items[at:]...)...)
	if h.sel >= at {
		h.sel++
	}
}

// closeLocked removes the tab at index i and releases its fetch slot.
func (h *Hub) closeLocked(i int) {
	if i < 0 || i >= len(h.items) {
		return
	}
	item := h.items[i]
	if item.fixed {
		return // the singleton screens are not closeable
	}
	h.noteLocked("close tab " + item.id)
	h.fetch.CloseTab(item.id)
	h.items = append(h.items[:i], h.items[i+1:]...)
	delete(h.dirty, item.id)

	// Selection follows the browser rule: closing a tab before the
	// selected one shifts the selection; closing the active tab
	// activates the tab at the same position (both clamped).
	closedSelected := i == h.sel
	if i < h.sel {
		h.sel--
	}
	if h.sel >= len(h.items) {
		h.sel = len(h.items) - 1
	}
	if h.sel < 0 {
		h.sel = 0
	}
	// The tab that takes the closed one's place is now being looked at.
	if closedSelected {
		if v := h.activePageLocked(); v != nil {
			v.show()
		}
	}
}

// selectLocked selects the tab at index i and runs its pending
// restore.
func (h *Hub) selectLocked(i int) {
	if i < 0 || i >= len(h.items) || i == h.sel {
		return
	}
	h.sel = i
	if v := h.items[i].page; v != nil {
		v.show()
	}
}

// restoreActive selects the tab that was active when the workspace
// was saved (lock held; called by Setup).
func (h *Hub) restoreActive(id string) {
	for i, it := range h.items {
		if it.id == id {
			h.sel = i
			return
		}
	}
}

func (h *Hub) activePageLocked() *pageTab {
	if h.sel >= 0 && h.sel < len(h.items) {
		return h.items[h.sel].page
	}
	return nil
}

// noteLocked records one plain action for the crash trace. The trace
// rule (ADR-008 continuation): plain actions only — never fetched
// page URLs, never credentials.
func (h *Hub) noteLocked(action string) {
	if h.trace != nil {
		h.trace.Note(action)
	}
}
