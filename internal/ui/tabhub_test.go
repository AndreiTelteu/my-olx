package ui

import (
	"strings"
	"testing"

	"olxnative/internal/olx/models"
)

// snapshots collects everything a hub publishes.
type snapCollector struct {
	snaps []TabsSnapshot
}

func (c *snapCollector) onTabs(s TabsSnapshot) { c.snaps = append(c.snaps, s) }

func newTestHub(t *testing.T, restore []TabRestore, active string) (*tabHub, *fakeTabWiring, *snapCollector) {
	t.Helper()
	w := &fakeTabWiring{}
	col := &snapCollector{}
	th := DefaultTheme()
	hub := newTabHub(th, BuildInfo{Version: "t", Stage: "4a", DataDir: "d"},
		Wiring{Tabs: w, Favorites: &fakeFavoritesWiring{}}, col.onTabs)
	hub.setup(restore, active)
	return hub, w, col
}

// TestHubSetupCreatesFixedTabs pins the singleton decision: every
// workspace has the favorites and account tabs, non-closeable and
// last, and a fresh launch gets one browsable search tab.
func TestHubSetupCreatesFixedTabs(t *testing.T) {
	hub, _, _ := newTestHub(t, nil, "")
	if len(hub.items) != 3 {
		t.Fatalf("items = %d, want 3 (fresh search + favorites + account)", len(hub.items))
	}
	last1, last2 := hub.items[len(hub.items)-2], hub.items[len(hub.items)-1]
	if !last1.fixed || !last2.fixed {
		t.Error("the singleton tabs must be fixed")
	}
	if last1.id != FixedFavoritesID || last2.id != FixedAccountID {
		t.Errorf("fixed ids wrong: %q, %q", last1.id, last2.id)
	}
	if hub.items[0].fixed {
		t.Error("the fresh tab must be browsable")
	}
}

// TestHubCloseTab pins close semantics: fixed tabs refuse, the active
// selection shifts like a browser, and the wiring slot is released.
func TestHubCloseTab(t *testing.T) {
	hub, w, _ := newTestHub(t, nil, "")
	// items: [fresh search, favorites, account]
	hub.openNewSearchTab(false) // -> [s0, s1, fav, acc]
	if len(hub.items) != 4 || hub.items[1].fixed || !hub.items[2].fixed {
		t.Fatalf("new tabs must be inserted before the fixed ones: %d items", len(hub.items))
	}
	hub.selectItem(1)
	hub.closeTab(0) // close a non-active browsable tab
	if len(hub.items) != 3 || len(w.closedTabs) != 1 {
		t.Fatalf("tab not closed / slot not released: %+v", w.closedTabs)
	}
	if hub.selected != 0 {
		t.Errorf("closing a tab before the selection must shift it down: %d", hub.selected)
	}

	hub.closeTab(0) // close the active tab (items now [s1, fav, acc] -> closes s1)
	if hub.selected != 0 {
		t.Errorf("closing the active tab selects the same position: %d", hub.selected)
	}

	fixedIdx := len(hub.items) - 1
	hub.closeTab(fixedIdx)
	if len(hub.items) != 2 {
		t.Errorf("fixed tabs must refuse to close: %d items", len(hub.items))
	}
}

// TestHubCloseOthers pins "închide celelalte file": the clicked tab
// and both fixed tabs survive; every other wiring slot is released.
func TestHubCloseOthers(t *testing.T) {
	hub, w, _ := newTestHub(t, nil, "")
	for i := 0; i < 3; i++ {
		hub.openNewSearchTab(false)
	}
	hub.selectItem(2)
	hub.closeOthers(2)
	if len(hub.items) != 3 {
		t.Fatalf("items = %d, want 3 (kept + 2 fixed)", len(hub.items))
	}
	if len(w.closedTabs) != 3 {
		t.Errorf("closed slots = %d, want 3", len(w.closedTabs))
	}
	if hub.selected != 0 || hub.items[0] != hub.items[hub.selected] {
		t.Errorf("selection after closeOthers = %d", hub.selected)
	}
}

// TestHubOpenListingNewTab pins the gesture path: foreground selects
// the new tab, background leaves the selection alone.
func TestHubOpenListingNewTab(t *testing.T) {
	hub, w, _ := newTestHub(t, nil, "")
	l := models.ListingSummary{ID: "IDa1b2c", URL: "https://www.olx.ro/d/oferta/x-IDa1b2c.html", Title: "X"}

	hub.openListingNewTab(l, false)
	if len(hub.items) != 4 {
		t.Fatalf("background open must add a tab: %d", len(hub.items))
	}
	if hub.selected != 0 {
		t.Errorf("background open must not change selection: %d", hub.selected)
	}
	if len(w.urls) != 1 || w.urls[0] != l.URL {
		t.Fatalf("new tab must fetch the listing: %v", w.urls)
	}

	hub.openListingNewTab(l, true)
	if hub.selected != 2 || hub.items[hub.selected].fixed {
		t.Errorf("foreground open must select the new tab: %d", hub.selected)
	}
}

// TestHubPublishPinsSnapshot pins the persistence mirror: kinds, exact
// query, history, index, scroll and the active id.
func TestHubPublishPinsSnapshot(t *testing.T) {
	q := searchQueryText(t, "bicicleta")
	restore := []TabRestore{{
		ID: "t1", Kind: "search", Title: "bicicleta",
		History:      []string{"https://www.olx.ro/oferte/q-bicicleta/"},
		HistoryIndex: 0, Scroll: 12,
		Query: &q,
	}}
	_, _, col := newTestHub(t, restore, "t1")
	snap := col.snaps[len(col.snaps)-1]
	if snap.ActiveID != "t1" {
		t.Errorf("ActiveID = %q, want t1", snap.ActiveID)
	}
	var t1 *TabSnapshot
	for i := range snap.Tabs {
		if snap.Tabs[i].ID == "t1" {
			t1 = &snap.Tabs[i]
		}
	}
	if t1 == nil {
		t.Fatal("restored tab missing from the mirror")
	}
	if t1.Kind != "search" || t1.Scroll != 12 {
		t.Errorf("restored tab mirror wrong: %+v", *t1)
	}
	if len(t1.History) != 1 || t1.History[0] != "https://www.olx.ro/oferte/q-bicicleta/" {
		t.Errorf("history mirror wrong: %v", t1.History)
	}
	if t1.Query == nil || t1.Query.Text != "bicicleta" {
		t.Errorf("query mirror wrong: %+v", t1.Query)
	}
	if len(snap.Tabs) != 3 {
		t.Errorf("mirror must contain the fixed tabs too: %d", len(snap.Tabs))
	}
	// fixed tabs mirror only kind + title
	for i := range snap.Tabs {
		ts := snap.Tabs[i]
		if ts.Kind == "favorites" || ts.Kind == "account" {
			if ts.History != nil || ts.Query != nil {
				t.Errorf("fixed tab %s must carry no history/query: %+v", ts.ID, ts)
			}
		}
	}
}

// TestHubRestoreActiveFallback pins active-tab restore: the persisted
// id selects the tab; unknown ids fall back to the first tab.
func TestHubRestoreActiveFallback(t *testing.T) {
	hub, _, _ := newTestHub(t, nil, "no-such-tab")
	if hub.selected != 0 {
		t.Errorf("unknown active id must select the first tab: %d", hub.selected)
	}
}

// TestHubRestoresListingKindActivate pins that the restored active tab
// (a listing) re-fetches right away: activateInitial must issue the
// fetch for the selected tab only.
func TestHubRestoresListingKindActivate(t *testing.T) {
	w := &fakeTabWiring{}
	col := &snapCollector{}
	th := DefaultTheme()
	hub := newTabHub(th, BuildInfo{}, Wiring{Tabs: w, Favorites: &fakeFavoritesWiring{}}, col.onTabs)
	url := "https://www.olx.ro/d/oferta/bicicleta-IDa1.html"
	hub.setup([]TabRestore{
		{ID: "t1", Kind: "search", Title: "s",
			History: []string{"https://www.olx.ro/oferte/q-bicicleta/"}, HistoryIndex: 0},
		{ID: "t2", Kind: "listing", Title: "L", History: []string{url}, HistoryIndex: 0},
	}, "t2")
	hub.activateInitial()

	// Only the active tab fetches at launch (polite restore).
	if len(w.urls) != 1 || w.urls[0] != url {
		t.Fatalf("only the active tab fetches on launch: %v", w.urls)
	}

	// Selecting the other tab activates its pending restore lazily;
	// t1 has only a URL (no exact query persisted), so the fetch goes
	// through the honest URL reversal.
	hub.selectItem(0)
	if len(w.fromURLs) != 1 {
		t.Fatalf("selecting a restored tab must activate it: %+v", w.fromURLs)
	}
}

// TestHubLabels pins the honest strip labels.
func TestHubLabels(t *testing.T) {
	hub, _, _ := newTestHub(t, nil, "")
	fav := hub.items[len(hub.items)-2]
	acc := hub.items[len(hub.items)-1]
	if fav.label() != "Favorite" || acc.label() != "Cont" {
		t.Errorf("fixed labels wrong: %q, %q", fav.label(), acc.label())
	}
	search := hub.items[0]
	if search.label() != "Căutare" {
		t.Errorf("fresh search tab label = %q", search.label())
	}
	if !strings.Contains(search.label(), "") {
		t.Error("unreachable")
	}
}
