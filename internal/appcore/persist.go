package appcore

// The publication path (strip + page events + workspace mirror) and
// the persistence mapping between the tab mirror and the workspace
// schema. Ported from the legacy tabHub publish, tabMirror and the
// tabs.go mapping helpers.

import (
	"olxnative/internal/olx/models"
	"olxnative/internal/persistence"
)

// publishLocked mirrors the tab state for persistence and collects the
// page states of the dirty tabs (hub lock held). The mirror is kept
// under its own lock so the host's shutdown hook can read it while a
// fetch delivery is being applied.
func (h *Hub) publishLocked() publishOut {
	snap := TabsSnapshot{ActiveID: h.activeIDLocked()}
	for _, it := range h.items {
		ts := TabSnapshot{ID: it.id, Closeable: !it.fixed}
		if it.fixed {
			ts.Kind = it.kind()
			ts.Title = fixedTabTitle(it.kind())
		} else {
			v := it.page
			ts.Kind = v.kind()
			ts.Title = stripLabel(v.title())
			ts.Busy = v.busy()
			ts.Query = v.snapshotQuery()
			ts.Scroll = v.snapshotScroll()
			for _, d := range v.history {
				if d.url == "" {
					continue // search page whose URL is not known yet
				}
				ts.History = append(ts.History, d.url)
			}
			// The persisted index counts entries in the full in-memory
			// history; the URL-less entry can only be the trailing
			// (current) search entry, whose canonical URL arrives with
			// the delivery. Emitting an index equal to len(History) is
			// the honest "current page is beyond the URL list" marker;
			// restore appends that page as a new entry.
			ts.HistoryIndex = v.histIdx
			if ts.HistoryIndex < 0 {
				ts.HistoryIndex = 0
			}
		}
		snap.Tabs = append(snap.Tabs, ts)
	}
	h.storeMirror(snap)
	out := publishOut{snap: snap}
	for _, it := range h.items {
		if it.page != nil && h.dirty[it.id] {
			out.pages = append(out.pages, it.page.pageState())
		}
	}
	h.dirty = map[string]bool{}
	return out
}

// emit delivers one publication cycle to the sink (hub lock NOT held:
// the sink must never call back into the hub synchronously).
func (h *Hub) emit(out publishOut) {
	if h.sink == nil {
		return
	}
	h.sink.StripChanged(out.snap)
	for _, p := range out.pages {
		h.sink.PageChanged(p)
	}
}

// allPagesLocked builds the full page-state map for the hydrate
// payload.
func (h *Hub) allPagesLocked() map[string]*PageState {
	pages := map[string]*PageState{}
	for _, it := range h.items {
		if it.page != nil {
			ps := it.page.pageState()
			pages[it.id] = &ps
		}
	}
	return pages
}

// activeIDLocked returns the selected tab's id ("" when none).
func (h *Hub) activeIDLocked() string {
	if h.sel >= 0 && h.sel < len(h.items) {
		return h.items[h.sel].id
	}
	return ""
}

// mirrorLocked refreshes the stored mirror without emitting events
// (used by SetScroll, which may arrive at a high rate).
func (h *Hub) mirrorLocked() {
	snap := TabsSnapshot{ActiveID: h.activeIDLocked()}
	for _, it := range h.items {
		ts := TabSnapshot{ID: it.id, Closeable: !it.fixed}
		if it.fixed {
			ts.Kind = it.kind()
			ts.Title = fixedTabTitle(it.kind())
		} else {
			v := it.page
			ts.Kind = v.kind()
			ts.Title = stripLabel(v.title())
			ts.Query = v.snapshotQuery()
			ts.Scroll = v.snapshotScroll()
			for _, d := range v.history {
				if d.url == "" {
					continue
				}
				ts.History = append(ts.History, d.url)
			}
			ts.HistoryIndex = v.histIdx
			if ts.HistoryIndex < 0 {
				ts.HistoryIndex = 0
			}
		}
		snap.Tabs = append(snap.Tabs, ts)
	}
	h.storeMirror(snap)
}

// storeMirror keeps the latest snapshot for the save at exit.
func (h *Hub) storeMirror(snap TabsSnapshot) {
	h.mirrorLock.Lock()
	h.mirror = snap
	h.mirrorHas = true
	h.mirrorLock.Unlock()
}

// Mirror returns the latest published snapshot and whether anything
// was ever published. The save at exit uses it when present; a
// frontend that failed to publish (crash before first publication)
// keeps the loaded document as-is — same fallback as the legacy app.
func (h *Hub) Mirror() (TabsSnapshot, bool) {
	h.mirrorLock.Lock()
	defer h.mirrorLock.Unlock()
	return h.mirror, h.mirrorHas
}

// itemKind is the schema kind of a fixed tab.
func (it *pageItem) kind() string {
	if it.id == FixedFavoritesID {
		return KindFavorites
	}
	return KindAccount
}

// fixedTabTitle is the honest static title of the singleton tabs.
func fixedTabTitle(kind string) string {
	if kind == KindFavorites {
		return "Favorite"
	}
	return "Cont"
}

// --- persistence mapping (ported from internal/app/tabs.go) ---

// restoreTabs maps the persisted tab list into the hub's restore data.
// Fixed singleton tabs ("favorites"/"account") are not restored here:
// Setup always creates them, non-closeable and non-duplicated.
// The persisted active id is resolved: a browsable id is passed
// through; a fixed tab's persisted id maps onto its reserved id.
func RestoreTabs(tabs []persistence.TabState, persistedActive string) ([]TabRestore, string) {
	var out []TabRestore
	active := ""
	browsableIDs := map[string]bool{}
	for _, t := range tabs {
		switch t.Kind {
		case KindSearch, KindListing:
			browsableIDs[t.ID] = true
			r := TabRestore{
				ID:           t.ID,
				Kind:         t.Kind,
				Title:        t.Title,
				History:      t.History,
				HistoryIndex: t.HistoryIndex,
				Scroll:       float32(t.Scroll),
			}
			if t.Query != nil {
				r.Query = queryFromPersisted(*t.Query)
			}
			out = append(out, r)
		case KindFavorites, KindAccount:
			if t.ID == persistedActive {
				active = FixedFavoritesID
				if t.Kind == KindAccount {
					active = FixedAccountID
				}
			}
		}
	}
	if browsableIDs[persistedActive] {
		active = persistedActive
	}
	return out, active
}

// queryFromPersisted maps the schema's QueryState onto the models
// type the core consumes (persistence stays a leaf package: it must
// not import internal/olx/models).
func queryFromPersisted(q persistence.QueryState) *models.SearchQuery {
	mq, err := models.NewSearchQuery(q.Text, q.CategoryID, q.Page)
	if err != nil {
		return nil
	}
	if len(q.Filters) > 0 {
		mq.Filters = make(map[string][]string, len(q.Filters))
		for k, v := range q.Filters {
			mq.Filters[k] = append([]string(nil), v...)
		}
	}
	return &mq
}

// persistedFromQuery maps a snapshot query onto the schema.
func persistedFromQuery(q *models.SearchQuery) *persistence.QueryState {
	if q == nil {
		return nil
	}
	pq := persistence.QueryState{
		Text:       q.Text,
		CategoryID: q.CategoryID,
		Page:       q.Page,
	}
	if len(q.Filters) > 0 {
		pq.Filters = make(map[string][]string, len(q.Filters))
		for k, v := range q.Filters {
			pq.Filters[k] = append([]string(nil), v...)
		}
	}
	return &pq
}

// tabStatesFromSnapshot maps the hub's mirror onto the schema.
// Browsable tabs carry kind "search"/"listing", their history URLs,
// current index, scroll offset and exact query; the fixed singleton
// tabs carry only their kind and title (they have no OLX history).
func TabStatesFromSnapshot(s TabsSnapshot) []persistence.TabState {
	out := make([]persistence.TabState, 0, len(s.Tabs))
	for _, t := range s.Tabs {
		ts := persistence.TabState{
			ID:    t.ID,
			Kind:  t.Kind,
			Title: t.Title,
		}
		if t.Kind == KindSearch || t.Kind == KindListing {
			ts.History = t.History
			ts.HistoryIndex = t.HistoryIndex
			ts.Scroll = float64(t.Scroll)
			ts.Query = persistedFromQuery(t.Query)
		}
		out = append(out, ts)
	}
	return out
}
