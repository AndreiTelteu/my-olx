package app

import (
	"sync"

	"olxnative/internal/olx/models"
	"olxnative/internal/persistence"
	"olxnative/internal/ui"
)

// tabMirror holds the latest tab snapshot published by the UI thread.
// The save at exit runs after the frame loop is gone, so the UI cannot
// be asked for state then; instead the hub publishes on every change
// (open, close, select, navigation, title, scroll) and this mirror
// keeps the most recent one under a mutex.
type tabMirror struct {
	mu   sync.Mutex
	snap ui.TabsSnapshot
	has  bool
}

func (m *tabMirror) update(s ui.TabsSnapshot) {
	m.mu.Lock()
	m.snap = s
	m.has = true
	m.mu.Unlock()
}

func (m *tabMirror) current() (ui.TabsSnapshot, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snap, m.has
}

// restoreTabs maps the persisted tab list into the UI's restore data.
// Fixed singleton tabs ("favorites"/"account") are not restored here:
// BuildShell always creates them, non-closeable and non-duplicated.
// The persisted active id is resolved: a browsable id is passed
// through; a fixed tab's persisted id maps onto its reserved id.
func restoreTabs(tabs []persistence.TabState, persistedActive string) ([]ui.TabRestore, string) {
	var out []ui.TabRestore
	active := ""
	browsableIDs := map[string]bool{}
	for _, t := range tabs {
		switch t.Kind {
		case "search", "listing":
			browsableIDs[t.ID] = true
			r := ui.TabRestore{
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
		case "favorites", "account":
			if t.ID == persistedActive {
				active = ui.FixedFavoritesID
				if t.Kind == "account" {
					active = ui.FixedAccountID
				}
			}
		}
	}
	if browsableIDs[persistedActive] {
		active = persistedActive
	}
	return out, active
}

// queryFromPersisted maps the schema's QueryState onto the models type
// the UI consumes (persistence stays a leaf package: it must not
// import internal/olx/models).
func queryFromPersisted(q persistence.QueryState) *models.SearchQuery {
	mq, err := models.NewSearchQuery(q.Text, q.CategoryID, q.Page)
	if err != nil {
		// A persisted query is never fabricated; an invalid one (e.g.
		// empty text from a hand-edited document) restores as no query.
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

// persistedFromQuery maps a UI snapshot query onto the schema.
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

// tabStatesFromSnapshot maps the UI's tab mirror onto the schema.
// Browsable tabs carry kind "search"/"listing", their history URLs,
// current index, scroll offset and exact query; the fixed singleton
// tabs carry only their kind and title (they have no OLX history).
func tabStatesFromSnapshot(s ui.TabsSnapshot) []persistence.TabState {
	out := make([]persistence.TabState, 0, len(s.Tabs))
	for _, t := range s.Tabs {
		ts := persistence.TabState{
			ID:    t.ID,
			Kind:  t.Kind,
			Title: t.Title,
		}
		if t.Kind == "search" || t.Kind == "listing" {
			ts.History = t.History
			ts.HistoryIndex = t.HistoryIndex
			ts.Scroll = float64(t.Scroll)
			ts.Query = persistedFromQuery(t.Query)
		}
		out = append(out, ts)
	}
	return out
}
