package appcore

import (
	"sync"
	"testing"
	"time"

	"olxnative/internal/olx/models"
)

// pageCollector records the page states the hub published.
type pageCollector struct {
	mu    sync.Mutex
	pages map[string]PageState
}

func newPageCollector() *pageCollector { return &pageCollector{pages: map[string]PageState{}} }

func (c *pageCollector) StripChanged(TabsSnapshot) {}
func (c *pageCollector) PageChanged(p PageState) {
	c.mu.Lock()
	c.pages[p.TabID] = p
	c.mu.Unlock()
}

func (c *pageCollector) get(tabID string) (PageState, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.pages[tabID]
	return p, ok
}

// listingFetch records the detail URLs the hub requested.
type listingFetch struct {
	mu     sync.Mutex
	opened []string
}

func (f *listingFetch) SearchText(string, models.SearchQuery, func(SearchDelivery)) {}
func (f *listingFetch) SearchFromURL(string, string, func(SearchDelivery))          {}
func (f *listingFetch) CloseTab(string)                                             {}
func (f *listingFetch) OpenListingURL(_ string, url string, _ func(ListingDelivery)) {
	f.mu.Lock()
	f.opened = append(f.opened, url)
	f.mu.Unlock()
}

// TestOpenSearchTabPublishesFirstRunState pins the fresh-tab fix: a new
// search tab must publish its first-run PageState in the same cycle —
// without it the frontend keeps the loading fallback on screen forever.
func TestOpenSearchTabPublishesFirstRunState(t *testing.T) {
	col := newPageCollector()
	h := NewHub(nil, nil, col)
	setup := h.Setup(nil, "")
	initial := setup.ActiveID

	h.OpenSearchTab()
	snap, ok := h.Mirror()
	if !ok || len(snap.Tabs) != 4 { // 2 browsable + 2 fixed
		t.Fatalf("strip after open = %+v", snap)
	}
	// The newly opened tab sits right before the fixed ones.
	newID := snap.Tabs[1].ID
	if newID == initial || newID == FixedFavoritesID || newID == FixedAccountID {
		t.Fatalf("unexpected new tab id %q (active before: %q)", newID, initial)
	}
	if snap.ActiveID != newID {
		t.Fatalf("new tab must take focus, active = %q", snap.ActiveID)
	}
	p, ok := col.get(newID)
	if !ok {
		t.Fatal("no PageState published for the new tab (the loading-fallback bug)")
	}
	if p.Mode != ModeResults || p.Loading || p.Started {
		t.Fatalf("first-run state wrong: mode=%q loading=%v started=%v", p.Mode, p.Loading, p.Started)
	}
}

// TestStartSearchPastedListingLink pins the pasted-link behavior: an
// OLX ad URL typed into the search field opens the ad's detail page in
// a new focused tab, requested at its canonical URL (query dropped).
func TestStartSearchPastedListingLink(t *testing.T) {
	fetch := &listingFetch{}
	col := newPageCollector()
	h := NewHub(fetch, nil, col)
	setup := h.Setup(nil, "")

	link := "https://www.olx.ro/d/oferta/ssd-acer-fa200-pcie-4-0-de-4-tb-m-2-2280-7200-mb-s-nou-IDkZiyu.html?ad_source=ip%7Ccool%40base&reason=ip%7Crecommended"
	h.StartSearch(setup.ActiveID, link)

	fetch.mu.Lock()
	opened := fetch.opened
	fetch.mu.Unlock()
	if len(opened) != 1 {
		t.Fatalf("the pasted link must fetch exactly one listing, got %v", opened)
	}
	if want := "https://www.olx.ro/d/oferta/ssd-acer-fa200-pcie-4-0-de-4-tb-m-2-2280-7200-mb-s-nou-IDkZiyu.html"; opened[0] != want {
		t.Fatalf("canonical URL wrong: %q", opened[0])
	}
	snap, _ := h.Mirror()
	// 1 original + 1 new + 2 fixed.
	if len(snap.Tabs) != 4 {
		t.Fatalf("strip after paste = %d tabs, want 4", len(snap.Tabs))
	}
	newTab := snap.Tabs[1]
	if newTab.Kind != KindListing {
		t.Fatalf("pasted link must open a listing tab, kind = %q", newTab.Kind)
	}
	if snap.ActiveID != newTab.ID {
		t.Fatalf("the new listing tab must take focus, active = %q", snap.ActiveID)
	}
}

// TestEmitDetailUnderHubLock pins the emit path: deliverListing runs
// with the hub lock held, so emitDetail must never lock the hub again
// (sync.Mutex is not reentrant — re-locking here deadlocked the whole
// hub: every tab stopped delivering).
func TestEmitDetailUnderHubLock(t *testing.T) {
	col := newPageCollector()
	h := NewHub(&listingFetch{}, nil, col)
	h.Setup(nil, "")
	got := make(chan bool, 1)
	h.SetDetailSink(func(d models.ListingDetail) {
		if d.ID != "IDx" {
			t.Errorf("wrong detail: %q", d.ID)
		}
		got <- true
	})
	detail := models.ListingDetail{ListingSummary: models.ListingSummary{
		ID: "IDx", URL: "https://www.olx.ro/d/oferta/x-IDx.html", Title: "T",
	}}
	done := make(chan bool, 1)
	go func() {
		h.apply(func() { h.emitDetail(detail) })
		done <- true
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("emitDetail deadlocked the hub lock")
	}
	select {
	case <-got:
	default:
		t.Fatal("the sink did not receive the detail")
	}
}
