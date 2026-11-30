package app

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"olxnative/internal/persistence"
	"olxnative/internal/ui"
)

// TestTabRequestsDoNotSupersedeEachOther pins the stage-4a invariant:
// a new request in one tab never cancels an in-flight request of
// another tab (stage 2 had a single global cancellation slot).
func TestTabRequestsDoNotSupersedeEachOther(t *testing.T) {
	var live int32
	svc, runner, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&live, 1)
		defer atomic.AddInt32(&live, -1)
		// Both requests overlap; answering either proves it was not
		// cancelled by the other tab's request.
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("X " + strings.TrimPrefix(r.URL.Path, "/oferte/q-"))))
	}))

	a := make(chan ui.SearchDelivery, 1)
	b := make(chan ui.SearchDelivery, 1)
	svc.SearchText("tabA", testQuery("bicicleta"), func(d ui.SearchDelivery) { a <- d })
	svc.SearchText("tabB", testQuery("role"), func(d ui.SearchDelivery) { b <- d })

	if waitQueued(runner, 2, 2*time.Second) != 2 {
		t.Fatal("expected two deliveries")
	}
	drainRunner(runner)
	if n := atomic.LoadInt32(&live); n != 0 {
		t.Errorf("%d requests still live after both were answered", n)
	}
	select {
	case d := <-a:
		if d.Err != nil || d.Result == nil {
			t.Fatalf("tabA delivery failed: %+v", d)
		}
	default:
		t.Fatal("tabA never delivered")
	}
	select {
	case d := <-b:
		if d.Err != nil || d.Result == nil {
			t.Fatalf("tabB delivery failed: %+v", d)
		}
	default:
		t.Fatal("tabB never delivered")
	}
}

// TestCloseTabCancelsAndDrops pins: closing a tab cancels its
// in-flight work and its late delivery is dropped, never delivered
// into a closed tab.
func TestCloseTabCancelsAndDrops(t *testing.T) {
	release := make(chan struct{})
	svc, runner, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("Bicicleta")))
	}))

	got := make(chan ui.SearchDelivery, 1)
	svc.SearchText("tabA", testQuery("bicicleta"), func(d ui.SearchDelivery) { got <- d })
	time.Sleep(20 * time.Millisecond)

	svc.CloseTab("tabA")
	close(release)
	time.Sleep(50 * time.Millisecond)
	if n := drainRunner(runner); n != 0 {
		t.Fatalf("%d deliveries reached the UI after CloseTab", n)
	}
	select {
	case d := <-got:
		t.Fatalf("delivery escaped a closed tab: %+v", d)
	default:
	}
}

// TestOpenListingURLPerTab checks the per-tab detail fetch delivers
// the parsed listing through the runner.
func TestOpenListingURLPerTab(t *testing.T) {
	const detailHTML = `<!doctype html><html><body>` +
		`<div data-testid="offer_title"><h4>Bicicleta albastra</h4></div>` +
		`<div data-testid="ad_description"><div>Test descriere</div></div>` +
		`</body></html>`
	svc, runner, srv := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(detailHTML))
	}))

	got := make(chan ui.ListingDelivery, 1)
	svc.OpenListingURL("tabA", srv.URL+"/d/oferta/bicicleta-albastra-IDa1b2c.html",
		func(d ui.ListingDelivery) { got <- d })
	if waitQueued(runner, 1, 2*time.Second) != 1 {
		t.Fatal("expected one delivery")
	}
	drainRunner(runner)
	select {
	case d := <-got:
		if d.Err != nil {
			t.Fatalf("detail delivery error: %v", d.Err)
		}
		if d.Detail == nil {
			t.Fatal("detail delivery without detail")
		}
	default:
		t.Fatal("detail never delivered")
	}
}

// TestSearchFromURLReversal checks the honest URL → query reversal for
// restored tabs: q-slugs become text (diacritics already lost in the
// slug), page numbers survive, category pages reverse into slug
// chains, and non-search URLs fail honestly. Slug-shaped paths that
// turn out to be dead (e.g. a hand-edited document) are attempted and
// answered honestly with the site's 404 instead of pre-refused: the
// URL is the source of truth.
func TestSearchFromURLReversal(t *testing.T) {
	q, err := queryFromSearchURL("https://www.olx.ro/oferte/q-bicicleta-copii/?page=2")
	if err != nil {
		t.Fatalf("reversal failed: %v", err)
	}
	if q.Text != "bicicleta copii" || q.Page != 2 {
		t.Errorf("reversed query = %+v", q)
	}

	cq, err := queryFromSearchURL("https://www.olx.ro/imobiliare/apartamente-garsoniere-de-vanzare/?page=3")
	if err != nil {
		t.Fatalf("category reversal failed: %v", err)
	}
	if cq.Text != "" || cq.CategoryID != "imobiliare/apartamente-garsoniere-de-vanzare" || cq.Page != 3 {
		t.Errorf("reversed category = %+v", cq)
	}

	for _, u := range []string{
		"https://www.olx.ro/d/oferta/bicicleta-IDa1b2c.html", // detail page
		"https://www.olx.ro/anunturi-salvate/search/",        // favorites
		"https://www.olx.ro/oferte/q-/",                      // empty slug
	} {
		if _, err := queryFromSearchURL(u); err == nil {
			t.Errorf("unrecognized URL must fail honestly: %s", u)
		}
	}
}

// TestTabStatesRoundTripThroughSnapshot pins the UI snapshot ↔ schema
// mapping: kinds, titles, history, index, scroll and the exact query
// survive, and the fixed singleton tabs carry no history.
func TestTabStatesRoundTripThroughSnapshot(t *testing.T) {
	q := testQuery("bicicleta")
	q.Filters["filter_float_price:to"] = []string{"1000"}
	snap := ui.TabsSnapshot{
		ActiveID: "t2",
		Tabs: []ui.TabSnapshot{
			{ID: "t1", Kind: "search", Title: "bicicleta",
				History:      []string{"https://www.olx.ro/oferte/q-bicicleta/"},
				HistoryIndex: 0,
				Scroll:       120.5,
				Query:        &q,
			},
			{ID: "t2", Kind: "listing", Title: "Bicicleta albastra",
				History: []string{
					"https://www.olx.ro/oferte/q-bicicleta/",
					"https://www.olx.ro/d/oferta/bicicleta-albastra-IDa1b2c.html",
				}, HistoryIndex: 1, Scroll: 300},
			{ID: "tab-favorites", Kind: "favorites", Title: "Favorite"},
			{ID: "tab-account", Kind: "account", Title: "Cont"},
		},
	}
	states := tabStatesFromSnapshot(snap)
	if len(states) != 4 {
		t.Fatalf("states = %d, want 4", len(states))
	}
	s1 := states[0]
	if s1.Kind != "search" || s1.Query == nil || s1.Query.Text != "bicicleta" ||
		s1.Query.Filters["filter_float_price:to"][0] != "1000" || s1.Scroll != 120.5 {
		t.Errorf("search tab mapping wrong: %+v", s1)
	}
	s2 := states[1]
	if s2.Kind != "listing" || s2.Query != nil || s2.HistoryIndex != 1 ||
		len(s2.History) != 2 || s2.Scroll != 300 {
		t.Errorf("listing tab mapping wrong: %+v", s2)
	}
	if states[2].Kind != "favorites" || states[2].History != nil || states[2].Query != nil {
		t.Errorf("fixed favorites tab must carry no history/query: %+v", states[2])
	}
	if states[3].Kind != "account" {
		t.Errorf("account kind wrong: %q", states[3].Kind)
	}

	// The mapping must be storable: push it through the schema store.
	store := persistence.NewStore(t.TempDir())
	ws := persistence.NewWorkspace()
	ws.Tabs = states
	ws.ActiveTab = snap.ActiveID
	if err := store.Save(ws); err != nil {
		t.Fatalf("Save: %v", err)
	}
	res, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(res.Workspace.Tabs) != 4 || res.Workspace.ActiveTab != "t2" {
		t.Errorf("round trip through schema failed: %+v", res.Workspace)
	}
}

// TestRestoreTabsFromDocument pins the persisted → UI restore mapping.
func TestRestoreTabsFromDocument(t *testing.T) {
	tabs := []persistence.TabState{
		{ID: "t1", Kind: "search", Title: "bicicleta",
			History: []string{"https://www.olx.ro/oferte/q-bicicleta/"}, HistoryIndex: 0,
			Scroll: 64, Query: &persistence.QueryState{Text: "bicicleta", Page: 1}},
		{ID: "t2", Kind: "listing", Title: "Anunț",
			History: []string{"https://www.olx.ro/d/oferta/x-IDa1.html"}, HistoryIndex: 0},
		{ID: "user-fav-id", Kind: "favorites", Title: "Favorite"},
	}
	// The persisted active tab is a search tab: selected as-is.
	restore, active := restoreTabs(tabs, "t1")
	if len(restore) != 2 {
		t.Fatalf("restore = %d tabs, want 2 (fixed tabs are not restored)", len(restore))
	}
	if restore[0].Query == nil || restore[0].Query.Text != "bicicleta" || restore[0].Scroll != 64 {
		t.Errorf("search restore wrong: %+v", restore[0])
	}
	if restore[1].Kind != "listing" || restore[1].History[0] != "https://www.olx.ro/d/oferta/x-IDa1.html" {
		t.Errorf("listing restore wrong: %+v", restore[1])
	}
	if active != "t1" {
		t.Errorf("active = %q, want \"t1\"", active)
	}

	// The persisted active tab was the favorites singleton: it maps to
	// the fixed tab's reserved id, which BuildShell always creates.
	_, active = restoreTabs(tabs, "user-fav-id")
	if active != ui.FixedFavoritesID {
		t.Errorf("active fixed tab not resolved: %q", active)
	}

	// An unknown persisted id restores with no forced selection.
	_, active = restoreTabs(tabs, "does-not-exist")
	if active != "" {
		t.Errorf("unknown active id must be dropped, got %q", active)
	}
}

// TestQueryRoundTripPersistanceMapping guards the leaf-package rule:
// invalid persisted queries are never fabricated into fetches.
func TestQueryRoundTripPersistanceMapping(t *testing.T) {
	if got := queryFromPersisted(persistence.QueryState{}); got != nil {
		t.Errorf("empty persisted query must not fabricate a fetch: %+v", got)
	}
	got := queryFromPersisted(persistence.QueryState{Text: "bicicleta", Page: 3})
	if got == nil || got.Text != "bicicleta" || got.Page != 3 {
		t.Errorf("query mapping wrong: %+v", got)
	}
	pq := persistedFromQuery(got)
	if pq == nil || pq.Text != "bicicleta" || pq.Page != 3 {
		t.Errorf("reverse mapping wrong: %+v", pq)
	}
	if persistedFromQuery(nil) != nil {
		t.Error("nil query must map to nil")
	}
}

// TestCacheSharedAcrossTabs documents (by test) that the cache stays
// shared: the same URL fetched in two tabs hits the cache once.
func TestCacheSharedAcrossTabs(t *testing.T) {
	var requests int32
	svc, runner, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&requests, 1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("Bicicleta")))
	}))

	d := make(chan ui.SearchDelivery, 2)
	svc.SearchText("tabA", testQuery("bicicleta"), func(dd ui.SearchDelivery) { d <- dd })
	waitQueued(runner, 1, 2*time.Second)
	drainRunner(runner)
	<-d // consume the fresh first delivery

	svc.SearchText("tabB", testQuery("bicicleta"), func(dd ui.SearchDelivery) { d <- dd })
	waitQueued(runner, 1, 2*time.Second)
	drainRunner(runner)

	if atomic.LoadInt32(&requests) != 1 {
		t.Errorf("server saw %d requests, want 1 (cache is shared)", requests)
	}
	select {
	case dd := <-d:
		if !dd.FromCache {
			t.Error("second tab's hit must be labeled from cache")
		}
	default:
		t.Fatal("second delivery missing")
	}
}
