package ui

// Stage-6 QA tests: the three review decisions from the stage-5
// round — (a) restored tabs keep their persisted strip title until
// first activation, (b) the logout button is enabled only on a
// verified LoginLoggedIn delivery. Decision (c) (corrupt-backup
// naming) is pinned in internal/persistence.

import (
	"strings"
	"testing"

	"olxnative/internal/olx/models"
)

// TestRestoredTabKeepsPersistedTitleUntilActivation pins decision (a):
// a restored, non-activated tab publishes its persisted strip title;
// activation refreshes the title from derived state as before.
func TestRestoredTabKeepsPersistedTitleUntilActivation(t *testing.T) {
	w := &fakeTabWiring{}
	title := "apartament 2 camere decomandat"
	p := newPageView("t1", w, nil, nil, nil)
	urls := []string{"https://www.olx.ro/oferte/q-apartament/"}
	p.stageRestore("search", nil, urls, 0, 0, title)

	// Before activation: the persisted title survives (no derived
	// state exists yet — the search text was never loaded).
	if got := p.title(); got != title {
		t.Errorf("title before activation = %q, want the persisted %q", got, title)
	}

	// Activation starts the fetch; the title derives from state again
	// (a URL-only search entry has no query text yet: honest generic).
	p.activate()
	if got := p.title(); got == title {
		t.Errorf("title after activation must derive from live state, got the persisted %q", got)
	}

	// A URL-only restored entry carries no query text (documented
	// honest reversal), so after activation the strip shows the derived
	// generic label — never the stale persisted one once live state
	// exists.
	p.deliverSearch(p.gen, p.currentDesc(), SearchDelivery{
		Result: &models.SearchResult{PageURL: urls[0]},
	})
	if got := p.title(); got != "Căutare" {
		t.Errorf("title after delivery = %q, want the derived generic label", got)
	}
}

// TestRestoredListingTabKeepsPersistedTitleUntilActivation is the
// decision-(a) detail-page variant: a restored listing tab whose
// summary title is unknown (URL-only history entry) keeps the
// persisted strip title instead of the generic "Anunț" until the
// detail is actually fetched.
func TestRestoredListingTabKeepsPersistedTitleUntilActivation(t *testing.T) {
	w := &fakeTabWiring{}
	title := "iPhone 15 Pro 256GB"
	p := newPageView("t1", w, nil, nil, nil)
	url := "https://www.olx.ro/d/oferta/telefon-IDa1b2c.html"
	p.stageRestore("listing", nil, []string{url}, 0, 0, title)

	if got := p.title(); got != title {
		t.Errorf("title before activation = %q, want the persisted %q", got, title)
	}
	// The persistence mirror must carry the persisted title too (the
	// save at exit reads it, so the document must not degrade).
	if got := p.snapshotQuery(); got != nil {
		t.Errorf("a listing tab must persist no query, got %+v", got)
	}

	// The label must not fall back to "Anunț" while the page loads (the
	// strip would change under the pointer); the delivery then names it.
	p.activate()
	if got := p.title(); got != title {
		t.Errorf("title while loading = %q, want %q kept", got, title)
	}
	p.deliverListing(p.gen, p.currentDesc(), ListingDelivery{Detail: &models.ListingDetail{
		ListingSummary: models.ListingSummary{URL: url, Title: "Titlu nou"},
	}})
	if got := p.title(); got != "Titlu nou" {
		t.Errorf("title after delivery = %q, want the delivered one", got)
	}
}

// TestHubRestoresPersistedTitles pins the mirror end-to-end: after
// hub.setup with restored tabs, the published snapshot carries the
// persisted titles of the not-yet-activated tabs.
func TestHubRestoresPersistedTitles(t *testing.T) {
	w := &fakeTabWiring{}
	fav := &fakeFavoritesWiring{}
	auth := &fakeAuthWiring{}
	latest := TabsSnapshot{}
	hub := newTabHub(DefaultTheme(), BuildInfo{}, Wiring{Tabs: w, Favorites: fav, Auth: auth},
		func(s TabsSnapshot) { latest = s })
	hub.setup([]TabRestore{
		{ID: "tA", Kind: kindSearch, Title: "daewoo matiz",
			History:      []string{"https://www.olx.ro/oferte/q-daewoo/"},
			HistoryIndex: 0},
		{ID: "tB", Kind: kindListing, Title: "bicicleta fete 20 inch",
			History:      []string{"https://www.olx.ro/d/oferta/bicicleta-IDx1y2z3.html"},
			HistoryIndex: 0},
	}, "tA")

	snap := latest
	byID := map[string]TabSnapshot{}
	for _, ts := range snap.Tabs {
		byID[ts.ID] = ts
	}
	if ts, ok := byID["tB"]; !ok || ts.Title != "bicicleta fete 20 inch" {
		t.Errorf("non-activated restored tab must publish the persisted title, got %+v", ts)
	}
}

// fakeSessionAuthWiring is an AuthWiring stub with a configurable
// persisted-session flag for the logout-button decision.
type fakeSessionAuthWiring struct {
	session bool
}

func (f *fakeSessionAuthWiring) AttemptLogin(user, pass string, deliver func(LoginDelivery)) {}
func (f *fakeSessionAuthWiring) Logout(deliver func(LoginDelivery)) {
	deliver(LoginDelivery{State: LoginLoggedOut, Msg: "ștearsă"})
}
func (f *fakeSessionAuthWiring) SessionAuthenticated() bool { return f.session }

// TestLogoutButtonDisabledWithoutVerifiedLogin pins decision (b): the
// logout button is enabled only while the panel holds a verified
// LoginLoggedIn delivery; at startup (no delivery) it stays disabled,
// and when a protected session exists on disk the panel explains why
// instead of enabling a guess.
func TestLogoutButtonDisabledWithoutVerifiedLogin(t *testing.T) {
	// Unknown state (no session on disk): disabled, no special copy.
	p := newAccountPanel(&fakeSessionAuthWiring{})
	if !p.logoutDisabled.Get() {
		t.Error("logout must start disabled (no verified login delivery)")
	}
	if p.status.Get() != "" {
		t.Errorf("no session on disk must not add an explanation, got %q", p.status.Get())
	}

	// A protected session exists on disk: still disabled, with the
	// honest explanation of why the state cannot be known.
	p2 := newAccountPanel(&fakeSessionAuthWiring{session: true})
	if !p2.logoutDisabled.Get() {
		t.Error("a persisted-session flag alone must not enable logout")
	}
	if s := p2.status.Get(); !strings.Contains(s, "sesiune protejată") {
		t.Errorf("missing honest explanation for the persisted session: %q", s)
	}

	// A verified LoginLoggedIn delivery enables it; a later logged-out
	// delivery disables it again.
	p3 := newAccountPanel(&fakeSessionAuthWiring{})
	p3.deliver(LoginDelivery{State: LoginLoggedIn, Msg: "conectat"})
	if p3.logoutDisabled.Get() {
		t.Error("a verified LoginLoggedIn delivery must enable logout")
	}
	p3.deliver(LoginDelivery{State: LoginLoggedOut, Msg: "ieșit"})
	if !p3.logoutDisabled.Get() {
		t.Error("after logout the button must be disabled again")
	}
}

// TestLogoutButtonDisabledSignalWiring checks the derived-signal
// wiring (the state signal drives logoutDisabled and loading the way
// the build options consume them).
func TestLogoutButtonDisabledSignalWiring(t *testing.T) {
	p := newAccountPanel(&fakeSessionAuthWiring{})
	if p.loading.Get() {
		t.Error("loading must start false")
	}
	// The subscription pattern used by the build: state changes drive
	// both derived signals.
	p.state.Set(LoginPending)
	if !p.loading.Get() || !p.logoutDisabled.Get() {
		t.Error("pending must show loading and keep logout disabled")
	}
	p.state.Set(LoginLoggedIn)
	if p.loading.Get() || p.logoutDisabled.Get() {
		t.Error("logged-in must stop loading and enable logout")
	}
}
