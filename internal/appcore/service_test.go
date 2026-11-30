package appcore

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"olxnative/internal/cache"
	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
	"olxnative/internal/persistence"
)

func newTestService(t *testing.T, handler http.Handler) (*SearchService, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	hc := client.New(client.Options{
		BaseURL:     srv.URL,
		RequestGap:  time.Millisecond,
		MaxBodySize: 12 << 20,
	})
	svc := NewSearchService(hc, cache.New())
	t.Cleanup(func() {
		svc.Stop()
		srv.Close()
	})
	return svc, srv
}

func testQuery(text string) models.SearchQuery {
	q, err := models.NewSearchQuery(text, "", 1)
	if err != nil {
		panic(err)
	}
	return q
}

func pageHTML(titles ...string) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html><body><div data-testid="listing-grid">`)
	for i, t := range titles {
		b.WriteString(`<div data-testid="l-card" id="` + itoa(1000+i) + `">` +
			`<a data-testid="card-title-link" aria-label="` + t +
			`" href="/d/oferta/` + slug(t) + `-IDa1b2c` + itoa(i) + `.html">` +
			`<h4>` + t + `</h4></a>` +
			`<p data-testid="ad-price">` + itoa(100+i) + ` lei</p>` +
			`<p data-testid="location-date">Bucuresti - 27 noiembrie 2026</p>` +
			`</div>`)
	}
	b.WriteString(`</div></body></html>`)
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func slug(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(s), "-")), "ă", "a")
}

func TestSearchDeliveryDirect(t *testing.T) {
	svc, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("Bicicleta albastra", "Bicicleta rosie")))
	}))

	got := make(chan SearchDelivery, 4)
	svc.SearchText("t1", testQuery("bicicleta"), func(d SearchDelivery) { got <- d })
	select {
	case d := <-got:
		if d.Err != nil {
			t.Fatalf("delivery error: %v", d.Err)
		}
		if d.Result == nil || len(d.Result.Listings) != 2 {
			t.Fatalf("unexpected result: %+v", d.Result)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no delivery received")
	}
}

func TestCloseTabCancelsAndDrops(t *testing.T) {
	release := make(chan struct{})
	svc, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("Bicicleta")))
	}))

	got := make(chan SearchDelivery, 1)
	svc.SearchText("tabA", testQuery("bicicleta"), func(d SearchDelivery) { got <- d })
	time.Sleep(20 * time.Millisecond)

	svc.CloseTab("tabA")
	close(release)
	time.Sleep(50 * time.Millisecond)
	select {
	case d := <-got:
		t.Fatalf("delivery escaped a closed tab: %+v", d)
	default:
	}
}

func TestTabRequestsDoNotSupersedeEachOther(t *testing.T) {
	var live int32
	svc, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&live, 1)
		defer atomic.AddInt32(&live, -1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("X " + strings.TrimPrefix(r.URL.Path, "/oferte/q-"))))
	}))

	a := make(chan SearchDelivery, 1)
	b := make(chan SearchDelivery, 1)
	svc.SearchText("tabA", testQuery("bicicleta"), func(d SearchDelivery) { a <- d })
	svc.SearchText("tabB", testQuery("role"), func(d SearchDelivery) { b <- d })

	var gotA, gotB SearchDelivery
	for i := 0; i < 2; i++ {
		select {
		case d := <-a:
			gotA = d
		case d := <-b:
			gotB = d
		case <-time.After(2 * time.Second):
			t.Fatal("missing delivery")
		}
	}
	if gotA.Err != nil || gotA.Result == nil {
		t.Fatalf("tabA delivery failed: %+v", gotA)
	}
	if gotB.Err != nil || gotB.Result == nil {
		t.Fatalf("tabB delivery failed: %+v", gotB)
	}
	_ = live
}

func TestSearchFromURLReversalAppcore(t *testing.T) {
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
}

func TestTabStatesRoundTripThroughSnapshotAppcore(t *testing.T) {
	q := testQuery("bicicleta")
	q.Filters["filter_float_price:to"] = []string{"1000"}
	snap := TabsSnapshot{
		ActiveID: "t2",
		Tabs: []TabSnapshot{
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
	states := TabStatesFromSnapshot(snap)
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

func TestRestoreTabsFromDocumentAppcore(t *testing.T) {
	tabs := []persistence.TabState{
		{ID: "t1", Kind: "search", Title: "bicicleta",
			History: []string{"https://www.olx.ro/oferte/q-bicicleta/"}, HistoryIndex: 0,
			Scroll: 64, Query: &persistence.QueryState{Text: "bicicleta", Page: 1}},
		{ID: "t2", Kind: "listing", Title: "Anunț",
			History: []string{"https://www.olx.ro/d/oferta/x-IDa1.html"}, HistoryIndex: 0},
		{ID: "user-fav-id", Kind: "favorites", Title: "Favorite"},
	}
	restore, active := RestoreTabs(tabs, "t1")
	if len(restore) != 2 {
		t.Fatalf("restore = %d tabs, want 2", len(restore))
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
	_, active = RestoreTabs(tabs, "user-fav-id")
	if active != FixedFavoritesID {
		t.Errorf("active fixed tab not resolved: %q", active)
	}
	_, active = RestoreTabs(tabs, "does-not-exist")
	if active != "" {
		t.Errorf("unknown active id must be dropped, got %q", active)
	}
}

func TestQueryRoundTripPersistanceMappingAppcore(t *testing.T) {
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

// TestCacheSharedAcrossTabsAppcore documents shared cache.
func TestCacheSharedAcrossTabsAppcore(t *testing.T) {
	var requests int32
	svc, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&requests, 1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("Bicicleta")))
	}))

	d := make(chan SearchDelivery, 2)
	svc.SearchText("tabA", testQuery("bicicleta"), func(dd SearchDelivery) { d <- dd })
	// wait first
	select {
	case <-d:
	case <-time.After(2 * time.Second):
		t.Fatal("first delivery missing")
	}

	svc.SearchText("tabB", testQuery("bicicleta"), func(dd SearchDelivery) { d <- dd })
	select {
	case dd := <-d:
		if !dd.FromCache {
			t.Error("second tab's hit must be labeled from cache")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second delivery missing")
	}

	if atomic.LoadInt32(&requests) != 1 {
		t.Errorf("server saw %d requests, want 1 (cache is shared)", requests)
	}
	_ = sync.Mutex{}
}
