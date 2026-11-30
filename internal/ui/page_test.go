package ui

import (
	"strings"
	"testing"

	"github.com/gogpu/ui/event"

	"olxnative/internal/olx/models"
)

// --- gesture classification (pure) ---

func TestClassifyCardGesture(t *testing.T) {
	cases := []struct {
		name string
		btn  event.Button
		mods event.Modifiers
		want cardGesture
	}{
		{"plain left", event.ButtonLeft, event.ModNone, cardNone},
		{"ctrl+left", event.ButtonLeft, event.ModCtrl, cardNewTabForeground},
		{"shift+left", event.ButtonLeft, event.ModShift, cardNone},
		{"middle", event.ButtonMiddle, event.ModNone, cardOpenBackground},
		{"right", event.ButtonRight, event.ModNone, cardContextMenu},
		{"ctrl+middle", event.ButtonMiddle, event.ModCtrl, cardOpenBackground},
	}
	for _, tc := range cases {
		if got := classifyCardGesture(tc.btn, tc.mods); got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestCardIndexAt(t *testing.T) {
	if got := cardIndexAt(10, 0, 72, 5); got != 0 {
		t.Errorf("top of first row = %d", got)
	}
	if got := cardIndexAt(80, 0, 72, 5); got != 1 {
		t.Errorf("second row = %d", got)
	}
	// scroll shifts the content coordinate
	if got := cardIndexAt(0, 144, 72, 5); got != 2 {
		t.Errorf("scrolled to third row = %d", got)
	}
	// below the last row: no card
	if got := cardIndexAt(360, 0, 72, 5); got != -1 {
		t.Errorf("below last row = %d", got)
	}
	// degenerate inputs
	if got := cardIndexAt(10, 0, 0, 5); got != -1 {
		t.Errorf("zero row height = %d", got)
	}
	if got := cardIndexAt(10, 0, 72, 0); got != -1 {
		t.Errorf("empty list = %d", got)
	}
}

func TestContextMenuItems(t *testing.T) {
	card := contextMenuItems(contextTarget{URL: "https://www.olx.ro/d/oferta/x-IDa.html",
		Summary: &models.ListingSummary{URL: "https://www.olx.ro/d/oferta/x-IDa.html"}})
	if len(card) != 3 ||
		card[0] != ctxActionOpenForeground || card[1] != ctxActionOpenBackground || card[2] != ctxActionCopyLink {
		t.Errorf("card menu = %v", card)
	}

	detail := contextMenuItems(contextTarget{URL: "https://www.olx.ro/d/oferta/x-IDa.html"})
	if len(detail) != 1 || detail[0] != ctxActionCopyLink {
		t.Errorf("detail menu = %v (an open detail page cannot open itself in a new tab)", detail)
	}

	for _, a := range []contextAction{ctxActionOpenForeground, ctxActionOpenBackground, ctxActionCopyLink} {
		if strings.TrimSpace(contextActionLabel(a)) == "" {
			t.Errorf("action %d has an empty label", a)
		}
	}
	if got := contextActionLabel(ctxActionOpenForeground); got != "Deschide în tab nou" {
		t.Errorf("foreground label = %q", got)
	}
	if got := contextActionLabel(ctxActionOpenBackground); got != "Deschide în fundal" {
		t.Errorf("background label = %q", got)
	}
	if got := contextActionLabel(ctxActionCopyLink); got != "Copiază linkul" {
		t.Errorf("copy label = %q", got)
	}
}

// --- history & restore (pure, no window) ---

// fakeTabWiring records calls; deliveries are never made (tests drive
// the deliver functions directly).
type fakeTabWiring struct {
	searches   []models.SearchQuery
	urls       []string
	fromURLs   []string
	closedTabs []string
}

func (f *fakeTabWiring) SearchText(tabID string, q models.SearchQuery, deliver func(SearchDelivery)) {
	f.searches = append(f.searches, q)
}
func (f *fakeTabWiring) OpenListingURL(tabID, url string, deliver func(ListingDelivery)) {
	f.urls = append(f.urls, url)
}
func (f *fakeTabWiring) SearchFromURL(tabID, url string, deliver func(SearchDelivery)) {
	f.fromURLs = append(f.fromURLs, url)
}
func (f *fakeTabWiring) CloseTab(tabID string) {
	f.closedTabs = append(f.closedTabs, tabID)
}

func searchQueryText(t *testing.T, text string) models.SearchQuery {
	t.Helper()
	q, err := models.NewSearchQuery(text, "", 1)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	return q
}

// TestPageViewHistoryNavigation pins back/forward semantics: new
// navigation truncates forward history, back/forward reload through
// the wiring, and the buttons' honest disabled state follows.
func TestPageViewHistoryNavigation(t *testing.T) {
	w := &fakeTabWiring{}
	p := newPageView("t1", w, nil, nil, nil)

	p.runSearch(searchQueryText(t, "a"))
	p.runSearch(searchQueryText(t, "b"))
	p.runSearch(searchQueryText(t, "c"))
	if len(w.searches) != 3 {
		t.Fatalf("searches = %d, want 3", len(w.searches))
	}
	if len(p.history) != 3 || p.histIdx != 2 {
		t.Fatalf("history = %d entries, idx %d", len(p.history), p.histIdx)
	}
	if p.backDisabled.Get() != false || p.fwdDisabled.Get() != true {
		t.Errorf("button state after third search: back=%v fwd=%v", p.backDisabled.Get(), p.fwdDisabled.Get())
	}

	p.goBack() // to "b"
	if p.histIdx != 1 || p.fwdDisabled.Get() != false {
		t.Fatalf("after back: idx=%d fwd=%v", p.histIdx, p.fwdDisabled.Get())
	}
	p.goForward() // to "c"
	if p.histIdx != 2 {
		t.Fatalf("after forward: idx=%d", p.histIdx)
	}
	p.goBack()
	p.goBack() // to "a"
	p.runSearch(searchQueryText(t, "d"))
	if len(p.history) != 2 {
		t.Fatalf("forward history must be truncated: %d entries", len(p.history))
	}
	if p.currentQuery() != "d" {
		t.Errorf("current query = %q", p.currentQuery())
	}
}

// TestPageViewRestore pins restore staging: the full history stack is
// rebuilt from URLs, the current page is fetched on activation, and
// the scroll offset is applied after the first delivery.
func TestPageViewRestore(t *testing.T) {
	w := &fakeTabWiring{}
	p := newPageView("t1", w, nil, nil, nil)

	urls := []string{
		"https://www.olx.ro/oferte/q-bicicleta/",
		"https://www.olx.ro/d/oferta/bicicleta-albastra-IDa1b2c.html",
	}
	p.stageRestore("listing", nil, urls, 1, 320, "")
	if len(p.history) != 2 || p.histIdx != 1 {
		t.Fatalf("restored history = %d entries, idx %d", len(p.history), p.histIdx)
	}
	if p.history[0].kind != pageSearch || p.history[1].kind != pageListing {
		t.Errorf("entry kinds wrong: %+v", p.history)
	}
	if p.pending == nil {
		t.Fatal("current page must wait for activation")
	}

	p.activate()
	if len(w.urls) != 1 || w.urls[0] != urls[1] {
		t.Fatalf("activation must fetch the current page: %v", w.urls)
	}
	if p.pending != nil {
		t.Error("pending must be consumed by activate")
	}

	// The delivery applies the pending scroll offset.
	p.deliverListing(p.gen, p.currentDesc(), ListingDelivery{
		Detail: &models.ListingDetail{ListingSummary: models.ListingSummary{
			ID: "IDa1b2c", Title: "Bicicleta albastra", URL: urls[1]}},
	})
	if p.scroll.Get() != 320 {
		t.Errorf("scroll = %v, want 320 (restored after delivery)", p.scroll.Get())
	}
	if p.kind() != kindListing {
		t.Errorf("kind = %q, want listing", p.kind())
	}
}

// TestPageViewRestoreSearchWithQuery pins the search-kind restore: the
// exact query re-fetches on activation (not the lossy URL reversal).
func TestPageViewRestoreSearchWithQuery(t *testing.T) {
	w := &fakeTabWiring{}
	p := newPageView("t1", w, nil, nil, nil)

	urls := []string{"https://www.olx.ro/oferte/q-bicicleta/"}
	p.stageRestore("search", &[]models.SearchQuery{searchQueryText(t, "bicicleta")}[0], urls, 0, 0, "")
	p.activate()
	if len(w.searches) != 1 || w.searches[0].Text != "bicicleta" {
		t.Fatalf("exact query must be used on restore: %+v", w.searches)
	}
	if len(w.fromURLs) != 0 {
		t.Errorf("URL reversal must not be needed: %v", w.fromURLs)
	}
}

// TestPageViewRestoreV1FallsBackToURL pins the schema-v1 fallback: no
// query was persisted, so the URL is reversed honestly by the wiring.
func TestPageViewRestoreV1FallsBackToURL(t *testing.T) {
	w := &fakeTabWiring{}
	p := newPageView("t1", w, nil, nil, nil)

	urls := []string{"https://www.olx.ro/oferte/q-bicicleta/?page=2"}
	p.stageRestore("search", nil, urls, 0, 0, "")
	p.activate()
	if len(w.fromURLs) != 1 || w.fromURLs[0] != urls[0] {
		t.Fatalf("v1 tab must re-fetch through the reversed URL: %v", w.fromURLs)
	}
}

// TestPageViewURLUpdate pins that the canonical search URL recorded
// from the delivery lands in the right history entry.
func TestPageViewURLUpdate(t *testing.T) {
	w := &fakeTabWiring{}
	p := newPageView("t1", w, nil, nil, nil)

	p.runSearch(searchQueryText(t, "bicicleta"))
	desc := p.currentDesc()
	if desc.url != "" {
		t.Fatal("a search desc starts URL-less; the URL comes with the delivery")
	}
	r := models.SearchResult{
		Query:    desc.query,
		PageURL:  "https://www.olx.ro/oferte/q-bicicleta/",
		Listings: []models.ListingSummary{},
	}
	p.deliverSearch(p.gen, desc, SearchDelivery{Result: &r})
	if got := p.currentDesc().url; got != r.PageURL {
		t.Errorf("canonical URL = %q, want %q", got, r.PageURL)
	}
}

// TestPageViewSupersededDeliveryIgnored pins the UI-side generation
// guard: a stale delivery must not overwrite newer state.
func TestPageViewSupersededDeliveryIgnored(t *testing.T) {
	w := &fakeTabWiring{}
	p := newPageView("t1", w, nil, nil, nil)

	p.runSearch(searchQueryText(t, "veche"))
	stale := p.currentDesc()
	p.runSearch(searchQueryText(t, "noua")) // increments gen

	r := models.SearchResult{Query: stale.query, PageURL: "https://www.olx.ro/oferte/q-veche/"}
	p.deliverSearch(p.gen-1, stale, SearchDelivery{Result: &r})
	if p.currentQuery() != "noua" {
		t.Errorf("stale delivery overwrote state: %q", p.currentQuery())
	}
}

// TestPageViewHeartGuards pins the honest heart enablement.
func TestPageViewHeartGuards(t *testing.T) {
	w := &fakeTabWiring{}
	fav := &fakeFavoritesWiring{}
	p := newPageView("t1", w, fav, nil, nil)

	p.runSearch(searchQueryText(t, "x")) // results mode: heart disabled
	if !p.heartDisabled.Get() {
		t.Error("heart must be disabled outside the detail view")
	}
	p.mode.Set(modeDetail)
	if p.heartDisabled.Get() {
		t.Error("heart must be enabled in the detail view with wiring")
	}
}

// TestListingIDFromURLAndLabel pins the URL helpers.
func TestListingIDFromURLAndLabel(t *testing.T) {
	if got := listingIDFromURL("https://www.olx.ro/d/oferta/bicicleta-albastra-IDa1b2c.html"); got != "IDa1b2c" {
		t.Errorf("ID = %q", got)
	}
	if got := listingIDFromURL("https://www.olx.ro/oferte/q-bicicleta/"); got != "" {
		t.Errorf("search URL must not produce an ad id: %q", got)
	}
	long := "o denumire foarte lunga de anunt care depaseste limita afisarii"
	got := truncateLabel(long)
	if len([]rune(got)) > 24 || !strings.HasSuffix(got, "…") {
		t.Errorf("truncateLabel = %q", got)
	}
	if truncateLabel("scurt") != "scurt" {
		t.Error("short labels must pass through unchanged")
	}
}
