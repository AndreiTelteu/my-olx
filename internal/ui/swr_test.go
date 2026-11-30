package ui

import (
	"testing"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/olx/models"
)

// memoryWiring remembers one search and one listing page.
type memoryWiring struct {
	fakeTabWiring
	listingDeliver func(ListingDelivery)
}

func (m *memoryWiring) RememberedSearch(models.SearchQuery, string) (SearchDelivery, bool) {
	return SearchDelivery{}, false
}

func (m *memoryWiring) RememberedListing(url string) (ListingDelivery, bool) {
	return ListingDelivery{FromCache: true, Detail: &models.ListingDetail{
		ListingSummary: models.ListingSummary{ID: "IDa", URL: url, Title: "Titlu memorat"},
	}}, true
}

func (m *memoryWiring) OpenListingURL(_, _ string, deliver func(ListingDelivery)) {
	m.listingDeliver = deliver
}

const swrListing = "https://www.olx.ro/d/oferta/a-IDa.html"

func TestRestoredTabShowsRememberedPageWhileRefreshing(t *testing.T) {
	w := &memoryWiring{}
	p := newPageView("t1", w, nil, nil, nil)
	p.stageRestore(kindListing, nil, []string{swrListing}, 0, 0, "Titlu salvat")
	p.show()

	if p.mode.Get() != modeDetail || p.loading.Get() || !p.busy() {
		t.Fatalf("mode=%v loading=%v busy=%v: want the remembered page with a spinner",
			p.mode.Get(), p.loading.Get(), p.busy())
	}
	if p.title() != "Titlu memorat" {
		t.Fatalf("title = %q", p.title())
	}
	w.listingDeliver(ListingDelivery{Err: &DeliveryError{Kind: ErrKindRateLimit}})
	if p.busy() || p.mode.Get() != modeDetail || p.statusKind.Get() != statusError {
		t.Fatalf("a failed refresh must keep the page and say so: busy=%v mode=%v", p.busy(), p.mode.Get())
	}
	p.show()
	if !p.busy() || p.mode.Get() != modeDetail {
		t.Fatal("selecting a loaded tab must refresh behind its content")
	}
}

// TestListingTitleStaysWhileLoading pins the strip label: it never
// falls back to the generic word while a listing loads.
func TestListingTitleStaysWhileLoading(t *testing.T) {
	p := newPageView("t1", &fakeTabWiring{}, nil, nil, nil)
	p.stageRestore(kindListing, nil, []string{swrListing}, 0, 0, "Titlu salvat")
	p.activate()
	if got := p.title(); got != "Titlu salvat" {
		t.Fatalf("title while loading = %q", got)
	}
}

// TestRowsFollowNewDataOfTheSameLength pins the list cache fix: page 2
// with as many rows as page 1 must replace what is drawn.
func TestRowsFollowNewDataOfTheSameLength(t *testing.T) {
	hub, root := buildDispatchShell(t)
	win, _ := newDispatchWindow(t, root)
	p := hub.items[0].view
	drawn := func(title string) bool {
		p.query.Set("x")
		p.startSearch()
		p.deliverSearch(p.gen, p.currentDesc(), SearchDelivery{Result: &models.SearchResult{
			Listings: []models.ListingSummary{{ID: "ID1", Title: title}},
		}})
		var c uitest.MockCanvas
		for range 2 {
			win.HandleResize(1100, 760)
			win.Frame()
			c = uitest.MockCanvas{}
			win.DrawTo(&c)
		}
		return hasRow(root, title)
	}
	if !drawn("Prima") {
		t.Fatal("first rows not drawn")
	}
	if !drawn("A doua") {
		t.Fatal("rows of the second delivery not drawn: stale list cache")
	}
}

type fakeSigner struct {
	fakeAuthWiring
	deliver func(LoginDelivery)
}

func (f *fakeSigner) SignIn(d func(LoginDelivery)) { f.deliver = d }
func (f *fakeSigner) SavedSignIn() bool            { return false }

// TestBrowserSignInOnce pins the account card: one window at a time, and
// the favorites reload only after a confirmed sign-in.
func TestBrowserSignInOnce(t *testing.T) {
	signer := &fakeSigner{}
	p := newAccountPanel(signer)
	p.useBrowserSignIn(signer)
	reloads := 0
	p.signedIn = func() { reloads++ }
	p.signIn()
	first := signer.deliver
	signer.deliver = nil
	p.signIn()
	if signer.deliver != nil || !p.loading.Get() {
		t.Fatal("a second window must not open while one is waiting")
	}
	first(LoginDelivery{State: LoginLoggedOut, Msg: "închisă"})
	if p.loading.Get() || reloads != 0 {
		t.Fatalf("loading=%v reloads=%d after a closed window", p.loading.Get(), reloads)
	}
	p.signIn()
	signer.deliver(LoginDelivery{State: LoginLoggedIn, Msg: "ok"})
	if reloads != 1 || p.logoutDisabled.Get() {
		t.Fatalf("reloads=%d logoutDisabled=%v after signing in", reloads, p.logoutDisabled.Get())
	}
}

// favoritesFake records changes and answers when the test says so.
type favoritesFake struct {
	fakeFavoritesWiring
	ids    []string
	answer func(ToggleDelivery)
	saved  bool
}

func (f *favoritesFake) ToggleFavorite(id string, _ bool, deliver func(ToggleDelivery)) {
	f.ids = append(f.ids, id)
	f.answer = deliver
}

func (f *favoritesFake) FavoriteState(_ string, deliver func(bool, bool)) { deliver(f.saved, true) }

func TestHeartUsesNumericIDAndSurvivesRefresh(t *testing.T) {
	fav := &favoritesFake{saved: true}
	p := newPageView("t1", &fakeTabWiring{}, fav, nil, nil)
	p.openListing(models.ListingSummary{ID: "IDa", URL: swrListing})
	detail := func() {
		p.deliverListing(p.gen, p.currentDesc(), ListingDelivery{Detail: &models.ListingDetail{
			ListingSummary: models.ListingSummary{ID: "IDa", NumericID: 42, URL: swrListing},
		}})
	}
	detail()
	if !p.detail.Get().Favorited {
		t.Fatal("a saved ad must open with its heart on")
	}
	p.toggleHeart()
	p.toggleHeart() // ignored while the first change is in flight
	if len(fav.ids) != 1 || fav.ids[0] != "42" || p.detail.Get().Favorited {
		t.Fatalf("ids=%v favorited=%v", fav.ids, p.detail.Get().Favorited)
	}
	detail() // a background refresh before the answer
	if p.detail.Get().Favorited {
		t.Fatal("the account's old answer must not undo a change in flight")
	}
	fav.answer(ToggleDelivery{Err: &DeliveryError{Kind: ErrKindRateLimit}})
	if !p.detail.Get().Favorited || p.heartDisabled.Get() {
		t.Fatal("a refused change must roll back and re-enable the heart")
	}
}

func TestFavoritesRowLeavesOnlyWhenAccepted(t *testing.T) {
	fav := &favoritesFake{}
	p := newFavoritesPanel(fav, nil)
	p.items.Set([]models.ListingSummary{{NumericID: 1}, {NumericID: 2}})
	p.remove(0)
	if len(p.items.Get()) != 2 {
		t.Fatal("the row must stay until olx.ro accepts")
	}
	fav.answer(ToggleDelivery{Err: &DeliveryError{Kind: ErrKindRateLimit}})
	if len(p.items.Get()) != 2 {
		t.Fatal("a refused removal keeps the row")
	}
	p.remove(0)
	fav.answer(ToggleDelivery{})
	if got := p.items.Get(); len(got) != 1 || got[0].NumericID != 2 || p.status.Get() != "1 anunț favorit." {
		t.Fatalf("items=%+v status=%q", got, p.status.Get())
	}
}

// TestClickOnRowHeartRemoves clicks the drawn heart through the real
// window: that row, and only a press on the heart, asks for removal.
func TestClickOnRowHeartRemoves(t *testing.T) {
	fav := &favoritesFake{}
	hub, root := buildShell(DefaultTheme(), BuildInfo{},
		Wiring{Tabs: &fakeTabWiring{}, Favorites: fav}, ShellOptions{})
	win, _ := newDispatchWindow(t, root)
	hub.selectItem(1)
	hub.favPanel.items.Set([]models.ListingSummary{{NumericID: 1, Title: "a"}, {NumericID: 2, Title: "b"}})
	for range 2 {
		win.Frame()
		win.DrawTo(&uitest.MockCanvas{})
	}
	var remover *favoriteRemover
	findWidgetByType(root, &remover)
	if remover == nil {
		t.Fatal("favorites list not shown")
	}
	origin := remover.ScreenBounds().Min
	right := remover.Bounds().Width() - resultEndInset
	press := func(x float32) {
		click(win, event.ButtonLeft, event.ModNone, origin.Add(geometry.Pt(x, resultRowHeight*1.5)))
	}
	press(200)
	if len(fav.ids) != 0 {
		t.Fatalf("a press on the title removed %v", fav.ids)
	}
	press(right - heartColumn/2)
	if len(fav.ids) != 1 || fav.ids[0] != "2" {
		t.Fatalf("heart press removed %v, want the second row", fav.ids)
	}
}

// hasRow reports whether a mounted result row shows title.
func hasRow(w widget.Widget, title string) bool {
	if row, ok := w.(*resultRowView); ok && row.item.Title == title {
		return true
	}
	for _, child := range w.Children() {
		if hasRow(child, title) {
			return true
		}
	}
	return false
}
