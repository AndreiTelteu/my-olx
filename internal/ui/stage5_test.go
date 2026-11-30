package ui

// Stage-5 integration scenarios at UI level: restore fidelity of
// multi-entry histories, the honest display of URL-reversed restored
// pages, logout consistency and error navigability.

import (
	"strings"
	"testing"

	"olxnative/internal/olx/models"
)

// TestStageRestoreMultiSearchUniqueSeqs pins the fixed identity bug:
// restored history entries must carry unique identities, so a delivery
// updates the URL of the *current* entry only, and back-navigation
// re-fetches the earlier entry's own URL.
func TestStageRestoreMultiSearchUniqueSeqs(t *testing.T) {
	w := &fakeTabWiring{}
	p := newPageView("t1", w, nil, nil, nil)

	urls := []string{
		"https://www.olx.ro/oferte/q-bicicleta/",
		"https://www.olx.ro/oferte/q-bicicleta/?page=2",
	}
	p.stageRestore("search", nil, urls, 1, 0, "")
	p.activate()
	if len(w.fromURLs) != 1 {
		t.Fatalf("activation must fetch via the URL path: %v", w.fromURLs)
	}

	// The delivery's canonical URL must land on the current (second)
	// entry, not on the first one with a matching (restored) seq.
	desc := p.currentDesc()
	p.deliverSearch(p.gen, desc, SearchDelivery{Result: &models.SearchResult{
		Query:   models.SearchQuery{Page: 2},
		PageURL: urls[1],
	}})
	if got := p.history[0].url; got != urls[0] {
		t.Errorf("the earlier entry's URL was rewritten: %q", got)
	}
	if got := p.history[1].url; got != urls[1] {
		t.Errorf("current entry URL = %q, want %q", got, urls[1])
	}

	// Back navigation re-fetches the first entry's own URL.
	p.goBack()
	if len(w.fromURLs) != 2 || w.fromURLs[1] != urls[0] {
		t.Fatalf("back must re-fetch the first entry's URL: %v", w.fromURLs)
	}
}

// TestDeliverSearchURLReversedPageNumber pins the fixed "pagina 0":
// a URL-reversed restored delivery shows the page the result actually
// carries, in the status line and the meta line.
func TestDeliverSearchURLReversedPageNumber(t *testing.T) {
	w := &fakeTabWiring{}
	p := newPageView("t1", w, nil, nil, nil)

	urls := []string{"https://www.olx.ro/oferte/q-bicicleta/?page=2"}
	p.stageRestore("search", nil, urls, 0, 0, "")
	p.activate()
	p.deliverSearch(p.gen, p.currentDesc(), SearchDelivery{Result: &models.SearchResult{
		Query:      models.SearchQuery{Page: 2},
		PageURL:    urls[0],
		TotalPages: 4,
		Listings:   []models.ListingSummary{{}},
	}})
	if s := p.status.Get(); !strings.Contains(s, "1 anunț") {
		t.Errorf("status = %q, want the honest count", s)
	}
	if m := p.meta.Get(); !strings.Contains(m, "preluat la") {
		t.Errorf("meta = %q, want the fetch time", m)
	}
	if cur, _, _ := p.pagination(); cur != 2 {
		t.Errorf("pagination current = %d, want 2", cur)
	}
}

// TestCategoryChainFromURL pins the display-only chain extraction for
// restored entries without a persisted query.
func TestCategoryChainFromURL(t *testing.T) {
	cases := []struct{ url, want string }{
		{"https://www.olx.ro/imobiliare/apartamente-garsoniere-de-vanzare/", "imobiliare/apartamente-garsoniere-de-vanzare"},
		// A root free-text search has no category scope: no chain.
		{"https://www.olx.ro/oferte/q-bicicleta/?page=2", ""},
		{"https://www.olx.ro/d/oferta/x-IDa1.html", ""},
		{"not a url", ""},
	}
	for _, tc := range cases {
		if got := categoryChainFromURL(tc.url); got != tc.want {
			t.Errorf("categoryChainFromURL(%q) = %q, want %q", tc.url, got, tc.want)
		}
	}

	// The chain shows on a delivered category page restored by URL.
	w := &fakeTabWiring{}
	p := newPageView("t1", w, nil, nil, nil)
	url := "https://www.olx.ro/imobiliare/apartamente-garsoniere-de-vanzare/?page=3"
	p.stageRestore("search", nil, []string{url}, 0, 0, "")
	p.activate()
	p.deliverSearch(p.gen, p.currentDesc(), SearchDelivery{
		Result:  &models.SearchResult{Query: models.SearchQuery{Page: 3}, PageURL: url},
		Filters: &models.SearchFilters{},
	})
	if got := p.catName.Get(); got != "imobiliare/apartamente-garsoniere-de-vanzare" {
		t.Errorf("category label = %q, want the slug chain", got)
	}
}

// TestTabNavigableAfterHonestError pins: an error delivery leaves the
// loading state, shows the honest Romanian message and the tab keeps
// its history usable (back stays available, a new search works).
func TestTabNavigableAfterHonestError(t *testing.T) {
	w := &fakeTabWiring{}
	p := newPageView("t1", w, nil, nil, nil)

	p.runSearch(searchQueryText(t, "bicicleta"))
	p.runSearch(searchQueryText(t, "gresita"))
	p.deliverSearch(p.gen, p.currentDesc(), SearchDelivery{
		Err: &DeliveryError{Kind: ErrKindRateLimit},
	})
	if p.loading.Get() {
		t.Fatal("an error delivery must end the loading state")
	}
	if s := p.status.Get(); !strings.Contains(s, "429") && !strings.Contains(s, "limitat") {
		t.Errorf("honest rate-limit copy missing: %q", s)
	}
	if p.backDisabled.Get() {
		t.Error("back must stay usable after an error")
	}
	p.runSearch(searchQueryText(t, "incercare-noua"))
	if len(w.searches) != 3 {
		t.Errorf("tab must remain navigable: %d searches", len(w.searches))
	}
}

// fakeAuthWiring always completes Logout honestly (the store has
// cleared state; there is nothing to fake).
type fakeAuthWiring struct{}

func (f *fakeAuthWiring) AttemptLogin(user, pass string, deliver func(LoginDelivery)) {}
func (f *fakeAuthWiring) Logout(deliver func(LoginDelivery)) {
	deliver(LoginDelivery{State: LoginLoggedOut, Msg: "ștearsă"})
}
func (f *fakeAuthWiring) SessionAuthenticated() bool { return false }

// fakeFavoritesWiring already exists in page_test.go (fakeFavoritesWiring
// with ToggleFavorite/FetchFavorites); the favorites panel here uses it.
// favoritesPanelDeliver is reached directly through the panel below.

// TestLogoutResetsSessionDependentUI pins logout consistency: the
// favorites list is cleared with the login-required copy and the open
// detail hearts reset — no stale authenticated UI survives.
func TestLogoutResetsSessionDependentUI(t *testing.T) {
	w := &fakeTabWiring{}
	fav := &fakeFavoritesWiring{}
	auth := &fakeAuthWiring{}
	th := DefaultTheme()
	hub := newTabHub(th, BuildInfo{}, Wiring{Tabs: w, Favorites: fav, Auth: auth}, nil)
	hub.setup(nil, "")

	// Simulate an authenticated session's leftovers: the favorites
	// list is loaded and a detail page shows a favorited heart.
	if hub.favPanel == nil {
		t.Fatal("the singleton favorites panel must be registered for logout reset")
	}
	hub.favPanel.items.Set([]models.ListingSummary{{ID: "IDx"}})
	hub.favPanel.status.Set("3 anunțuri favorite · preluat la 10:00:00.")

	// A page view with a favorited detail.
	pv := hub.items[0].view
	pv.mode.Set(modeDetail)
	pv.detail.Set(models.ListingDetail{
		ListingSummary: models.ListingSummary{ID: "IDa1b2c"},
		Favorited:      true,
	})

	// Logout through the decorated account wiring (what the panel calls).
	panel := hub.items[len(hub.items)-1].view // fixed tabs have no view; build again
	_ = panel
	auth2 := &logoutAwareAuth{inner: auth, hub: hub}
	done := false
	auth2.Logout(func(d LoginDelivery) { done = true })
	if !done {
		t.Fatal("logout delivery missing")
	}

	if items := hub.favPanel.items.Get(); len(items) != 0 {
		t.Errorf("favorites list must be cleared on logout: %d items", len(items))
	}
	if s := hub.favPanel.status.Get(); !strings.Contains(s, "după conectare") {
		t.Errorf("favorites must show the login-required copy: %q", s)
	}
	if dt := pv.detail.Get(); dt.Favorited {
		t.Error("the heart state must reset on logout")
	}
}

// TestDeliverListingErrorKeepsTabKind pins ADR-006's kind rule at the
// restored-tab edge: a failed detail fetch must not relabel the tab.
func TestDeliverListingErrorKeepsTabKind(t *testing.T) {
	w := &fakeTabWiring{}
	p := newPageView("t1", w, nil, nil, nil)
	url := "https://www.olx.ro/d/oferta/bicicleta-IDa1b2c.html"
	p.stageRestore("listing", nil, []string{url}, 0, 0, "")
	p.activate()
	p.deliverListing(p.gen, p.currentDesc(), ListingDelivery{
		Err: &DeliveryError{Kind: ErrKindNotFound},
	})
	if p.kind() != kindListing {
		t.Errorf("kind = %q, want listing (a failed fetch does not relabel)", p.kind())
	}
	if p.loading.Get() {
		t.Error("the loading state must end on an error delivery")
	}
}
