package ui

import (
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/olx/models"
)

// Persistence kind values of the schema (persistence.TabState.Kind).
const (
	kindSearch    = "search"
	kindListing   = "listing"
	kindFavorites = "favorites"
	kindAccount   = "account"
)

// tabItem is one open tab. The fixed singleton tabs (favorites,
// account) have view == nil and a static widget; every other tab owns
// a pageView with its own navigation history.
type tabItem struct {
	id     string
	fixed  bool
	view   *pageView // nil for fixed tabs
	widget widget.Widget
}

// label is the strip label of the tab.
func (t *tabItem) label() string {
	if t.fixed {
		return fixedTabTitle(t.idKind())
	}
	return truncateLabel(t.view.title())
}

// idKind is the schema kind of a fixed tab.
func (t *tabItem) idKind() string {
	if t.fixed {
		if t.id == FixedFavoritesID {
			return kindFavorites
		}
		return kindAccount
	}
	return t.view.kind()
}

// fixedTabTitle is the honest static title of the singleton tabs.
func fixedTabTitle(kind string) string {
	if kind == kindFavorites {
		return "Favorite"
	}
	return "Cont"
}

// The fixed singleton tabs have reserved ids so restore can find them.
const (
	FixedFavoritesID = "tab-favorites"
	FixedAccountID   = "tab-account"
)

// TabRestore is the persisted state of one tab, mapped by internal/app
// from the workspace document (the UI never imports persistence).
type TabRestore struct {
	ID           string
	Kind         string
	Title        string
	History      []string
	HistoryIndex int
	Scroll       float32
	Query        *models.SearchQuery
}

// tabHub owns the tab strip state: the open tabs, the active tab and
// the workspace mirror published to internal/app. It is created and
// used only on the UI thread (BuildShell and UI-thread callbacks).
//
// Singleton decision (documented in ARCHITECTURE.md): the favorites
// and account screens are fixed, non-closeable singleton tabs at the
// end of the strip. They are account-scoped screens with no OLX
// navigation history; one instance keeps their load state honest and
// the stage-3 features permanently reachable. Browsable tabs
// ("search"/"listing") are freely openable and closeable, like a
// browser's tabs.
type tabHub struct {
	wiring    TabWiring
	favorites FavoritesWiring
	auth      AuthWiring
	images    ImageWiring
	trace     ActionTracer
	th        Theme
	info      BuildInfo

	// favPanel is the singleton favorites panel; logout must reset its
	// remote list (no stale account data after the session is cleared).
	favPanel *favoritesPanel

	items    []*tabItem
	selected int

	// rev counts structural/visual changes (open, close, select,
	// title, hover-independent repaints); the strip repaints from it.
	// sel is the selected index for the content host.
	rev state.Signal[int]
	sel state.Signal[int]

	// onTabsChanged receives the persistence mirror; internal/app
	// keeps the latest snapshot thread-safely for the save at exit.
	onTabsChanged func(TabsSnapshot)

	// onNewTab links new tabs into the content host's parent chain;
	// set by BuildShell after the widgets exist. May be nil in tests.
	onNewTab func(*tabItem)
}

func newTabHub(th Theme, info BuildInfo, w Wiring, onTabsChanged func(TabsSnapshot)) *tabHub {
	return &tabHub{
		wiring:        w.Tabs,
		favorites:     w.Favorites,
		auth:          w.Auth,
		images:        w.Images,
		trace:         w.Trace,
		th:            th,
		info:          info,
		rev:           state.NewSignal(0),
		sel:           state.NewSignal(0),
		onTabsChanged: onTabsChanged,
	}
}

// setup builds the initial tab set: the restored browsable tabs, then
// the fixed singleton tabs, and selects the persisted active tab (or
// the first tab). With no restored browsable tabs a fresh search tab
// is created so the app never starts with an empty strip.
func (h *tabHub) setup(restore []TabRestore, activeID string) {
	for _, r := range restore {
		switch r.Kind {
		case kindSearch, kindListing:
			h.items = append(h.items, h.newRestoredItem(r))
		case kindFavorites, kindAccount:
			// The fixed tabs are always appended below; they are
			// non-closeable singletons, so restored copies of them
			// would only duplicate.
		}
	}
	if len(h.items) == 0 {
		id := NewTabID()
		pv := newPageView(id, h.wiring, h.favorites, h.images, h)
		h.items = append(h.items, &tabItem{id: id, view: pv, widget: buildPageView(h.th, pv)})
	}
	// The fixed singleton tabs are always present and always last:
	// favorites and account stay reachable no matter what the user
	// closed (stage-3 features survive any tab manipulation).
	if h.favorites != nil {
		h.items = append(h.items, h.newFixedItem(FixedFavoritesID, h.buildFavorites()))
	}
	h.items = append(h.items, h.newFixedItem(FixedAccountID, h.buildAccount()))

	h.restoreActive(activeID)
	if h.selected >= len(h.items) {
		h.selected = 0
	}
	h.sel.Set(h.selected)
	h.rev.Set(h.rev.Get() + 1)
	h.publish()
}

func (h *tabHub) findFixed(id string) *tabItem {
	for _, it := range h.items {
		if it.fixed && it.id == id {
			return it
		}
	}
	return nil
}

// newRestoredItem creates a browsable tab from persisted state: the
// full history stack is rebuilt from the URLs and the current page is
// re-fetched on first activation.
func (h *tabHub) newRestoredItem(r TabRestore) *tabItem {
	id := r.ID
	if id == "" {
		id = NewTabID()
	}
	pv := newPageView(id, h.wiring, h.favorites, h.images, h)
	pv.stageRestore(r.Kind, r.Query, r.History, r.HistoryIndex, r.Scroll, r.Title)
	return &tabItem{id: id, view: pv, widget: buildPageView(h.th, pv)}
}

// newFixedItem creates one of the two singleton tabs.
func (h *tabHub) newFixedItem(id string, content widget.Widget) *tabItem {
	return &tabItem{id: id, fixed: true, widget: content}
}

func (h *tabHub) buildFavorites() widget.Widget {
	if h.favorites == nil {
		return honestUnavailable(h.th, "Favoritele conexate la cont nu sunt disponibile în acest build.")
	}
	p := newFavoritesPanel(h.favorites, h.images)
	p.changed = h.favoriteChanged
	h.favPanel = p
	return p.build(h.th)
}

func (h *tabHub) buildAccount() widget.Widget {
	if h.auth == nil {
		return honestUnavailable(h.th, "Ecranul de cont nu este disponibil în acest build.")
	}
	// The logout delivery must also reset every UI state that assumed a
	// verified session (favorites list, detail hearts); the wrapper
	// below keeps that in one place on the UI thread.
	p := newAccountPanel(&logoutAwareAuth{inner: h.auth, hub: h})
	if importer, ok := h.auth.(SessionImporter); ok {
		p.useImporter(importer)
	}
	if signer, ok := h.auth.(BrowserSignIn); ok {
		p.useBrowserSignIn(signer)
	}
	// A confirmed sign-in loads the favorites right away.
	p.signedIn = func() {
		if h.favPanel != nil {
			h.favPanel.refresh()
		}
	}
	return p.build(h.th, h.info)
}

// logoutAwareAuth decorates AuthWiring so a confirmed logout resets
// the session-dependent UI states before the panel reports the
// outcome. It never invents deliveries; it only observes them.
type logoutAwareAuth struct {
	inner AuthWiring
	hub   *tabHub
}

func (l *logoutAwareAuth) AttemptLogin(user, pass string, deliver func(LoginDelivery)) {
	l.inner.AttemptLogin(user, pass, deliver)
}

func (l *logoutAwareAuth) SessionAuthenticated() bool {
	return l.inner.SessionAuthenticated()
}

func (l *logoutAwareAuth) Logout(deliver func(LoginDelivery)) {
	l.inner.Logout(func(d LoginDelivery) {
		if d.State == LoginLoggedOut {
			l.hub.onLoggedOut()
		}
		deliver(d)
	})
}

// onLoggedOut resets every session-dependent UI state on the UI
// thread: the favorites list is remote account data (it must not stay
// on screen after the session is gone) and the detail hearts are
// no longer verifiable.
func (h *tabHub) onLoggedOut() {
	if h.favPanel != nil {
		h.favPanel.onLoggedOut()
	}
	for _, it := range h.items {
		if it.view != nil {
			it.view.resetHeartState()
		}
	}
	h.publish()
}

// favoriteChanged spreads a change olx.ro accepted: the favorites list
// and every open page of the same ad.
func (h *tabHub) favoriteChanged(l models.ListingSummary, favorited bool) {
	if h.favPanel != nil {
		h.favPanel.apply(l, favorited)
	}
	for _, it := range h.items {
		if it.view != nil {
			it.view.setFavorited(adID(l), favorited)
		}
	}
}

// --- tab operations (browser semantics) ---

// note records one action for the crash report (nil-safe).
func (h *tabHub) note(action string) {
	if h.trace != nil {
		h.trace.Note(action)
	}
}

// openNewSearchTab opens a fresh search tab; focus selects it.
func (h *tabHub) openNewSearchTab(focus bool) {
	h.note("new search tab")
	id := NewTabID()
	pv := newPageView(id, h.wiring, h.favorites, h.images, h)
	item := &tabItem{id: id, view: pv, widget: buildPageView(h.th, pv)}
	h.insertItem(item)
	if focus {
		h.selectItem(h.indexOf(item.id))
	}
	h.rev.Set(h.rev.Get() + 1)
	h.publish()
}

// openListingNewTab opens a listing in a new tab; focus selects it
// (foreground) or leaves the current selection (background). Used by
// the result-card gestures.
func (h *tabHub) openListingNewTab(l models.ListingSummary, focus bool) {
	if focus {
		h.note("open listing in new tab (foreground)")
	} else {
		h.note("open listing in new tab (background)")
	}
	id := NewTabID()
	pv := newPageView(id, h.wiring, h.favorites, h.images, h)
	item := &tabItem{id: id, view: pv, widget: buildPageView(h.th, pv)}
	h.insertItem(item)
	pv.openListing(l)
	if focus {
		h.selectItem(h.indexOf(item.id))
	}
	h.rev.Set(h.rev.Get() + 1)
	h.publish()
}

// insertItem places a new browsable tab before the fixed tabs.
func (h *tabHub) insertItem(item *tabItem) {
	if h.onNewTab != nil {
		h.onNewTab(item)
	}
	at := len(h.items)
	for i, it := range h.items {
		if it.fixed {
			at = i
			break
		}
	}
	h.items = append(h.items[:at], append([]*tabItem{item}, h.items[at:]...)...)
	if h.selected >= at {
		h.selected++
	}
}

// closeTab removes the tab at index i and releases its wiring slot
// (all in-flight work for it is cancelled and its deliveries dropped).
func (h *tabHub) closeTab(i int) {
	if i < 0 || i >= len(h.items) {
		return
	}
	item := h.items[i]
	if item.fixed {
		return // the singleton screens are not closeable
	}
	h.note("close tab " + item.id)
	h.wiring.CloseTab(item.id)
	h.items = append(h.items[:i], h.items[i+1:]...)
	// Release the removed tab's widget subtree: its signal bindings
	// (listview item count, image views, pagination) are live only while
	// the widget is in the tree; unmounting drops the subscriptions so a
	// closed tab's deliveries cannot mark orphaned widgets dirty.
	if item.widget != nil {
		widget.UnmountTree(item.widget)
	}

	// Selection follows the browser rule: closing a tab before the
	// selected one shifts the selection; closing the active tab
	// activates the tab at the same position (both clamped).
	closedSelected := i == h.selected
	if i < h.selected {
		h.selected--
	}
	if h.selected >= len(h.items) {
		h.selected = len(h.items) - 1
	}
	if h.selected < 0 {
		h.selected = 0
	}
	h.sel.Set(h.selected)
	h.rev.Set(h.rev.Get() + 1)
	// The tab that takes the closed one's place is now being looked at.
	if v := h.activePageView(); closedSelected && v != nil {
		v.show()
	}
	h.publish()
}

// closeOthers closes every browsable tab except index i.
func (h *tabHub) closeOthers(i int) {
	keep := h.items[i]
	h.note("close other tabs (keep " + keep.id + ")")
	var kept []*tabItem
	for _, it := range h.items {
		if it == keep || it.fixed {
			kept = append(kept, it)
			continue
		}
		h.wiring.CloseTab(it.id)
		if it.widget != nil {
			widget.UnmountTree(it.widget)
		}
	}
	h.items = kept
	h.selected = h.indexOf(keep.id)
	if h.selected < 0 {
		h.selected = 0
	}
	h.sel.Set(h.selected)
	h.rev.Set(h.rev.Get() + 1)
	h.publish()
}

// selectItem selects the tab at index i and runs its pending restore.
func (h *tabHub) selectItem(i int) {
	if i < 0 || i >= len(h.items) || i == h.selected {
		return
	}
	h.note("select tab " + h.items[i].id)
	h.selected = i
	h.sel.Set(i)
	h.rev.Set(h.rev.Get() + 1)
	if v := h.items[i].view; v != nil {
		v.show()
	}
	h.publish()
}

// selectByID selects a tab by id (restore of the active tab).
func (h *tabHub) selectByID(id string) {
	for i, it := range h.items {
		if it.id == id {
			h.selected = i
			h.sel.Set(i)
			if v := it.view; v != nil {
				v.activate()
			}
			h.publish()
			return
		}
	}
}

// closeSelected closes the active tab (Ctrl+W). The fixed singleton
// tabs are never closed.
func (h *tabHub) closeSelected() {
	if h.selected >= 0 && h.selected < len(h.items) {
		h.closeTab(h.selected)
	}
}

// cycleTab moves the selection delta tabs with wrap-around
// (Ctrl+Tab/Ctrl+Shift+Tab stay a documented framework limitation; the
// hub keeps the capability ready for a future gogpu/ui that exposes
// shortcut registration).
func (h *tabHub) cycleTab(delta int) {
	n := len(h.items)
	if n == 0 {
		return
	}
	next := ((h.selected+delta)%n + n) % n
	h.selectItem(next)
}

// activePageView returns the selected tab's page view, or nil for the
// fixed tabs (back/forward shortcuts act only on browsable tabs).
func (h *tabHub) activePageView() *pageView {
	if h.selected >= 0 && h.selected < len(h.items) {
		return h.items[h.selected].view
	}
	return nil
}

// indexOf returns the position of id, or -1.
func (h *tabHub) indexOf(id string) int {
	for i, it := range h.items {
		if it.id == id {
			return i
		}
	}
	return -1
}

// browsableCount counts the closeable (non-fixed) tabs.
func (h *tabHub) browsableCount() int {
	n := 0
	for _, it := range h.items {
		if !it.fixed {
			n++
		}
	}
	return n
}

// pageChanged is called by a pageView after any change that may affect
// its strip label, persistence kind or history (UI thread only).
func (h *tabHub) pageChanged(pv *pageView) {
	h.rev.Set(h.rev.Get() + 1)
	h.publish()
}

// publish mirrors the tab state for persistence. internal/app keeps
// the latest snapshot under a mutex and writes it at exit.
func (h *tabHub) publish() {
	if h.onTabsChanged == nil {
		return
	}
	h.publishLocked()
}

func (h *tabHub) publishLocked() {
	snap := TabsSnapshot{ActiveID: h.activeID()}
	for _, it := range h.items {
		ts := TabSnapshot{ID: it.id, Title: it.label()}
		if it.fixed {
			ts.Kind = it.idKind()
		} else {
			v := it.view
			ts.Kind = v.kind()
			ts.Title = v.title()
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
	h.onTabsChanged(snap)
}

func (h *tabHub) activeID() string {
	if h.selected >= 0 && h.selected < len(h.items) {
		return h.items[h.selected].id
	}
	return ""
}

// restoreActive tells the hub which tab was active when the workspace
// was saved; called by setup callers before first paint.
func (h *tabHub) restoreActive(id string) {
	for i, it := range h.items {
		if it.id == id {
			h.selected = i
			h.sel.Set(i)
			return
		}
	}
}

// activateInitial runs the pending restore of the initially active tab
// (restored tabs fetch politely on first activation).
func (h *tabHub) activateInitial() {
	if h.selected >= 0 && h.selected < len(h.items) {
		if v := h.items[h.selected].view; v != nil {
			v.activate()
		}
	}
}

// NewTabID returns a fresh stable tab identifier (random 12 hex
// characters, ULID-style plain string; uniqueness in one workspace is
// all the schema needs).
func NewTabID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "tab-unknown"
	}
	return "tab" + hex.EncodeToString(b[:])
}

// listingIDFromURL extracts the OLX short ad code from a detail URL
// ("/d/oferta/<slug>-IDa1b2c.html" -> "IDa1b2c"); "" when the URL is
// not a recognizable detail page.
func listingIDFromURL(url string) string {
	i := strings.LastIndex(url, "-ID")
	if i < 0 {
		return ""
	}
	code := url[i+1:]
	for j := 0; j < len(code); j++ {
		c := code[j]
		if c == '.' || c == '/' || c == '?' || c == '#' {
			code = code[:j]
			break
		}
	}
	return code
}

// truncateLabel shortens a strip label with an ellipsis.
func truncateLabel(s string) string {
	const max = 24
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}
