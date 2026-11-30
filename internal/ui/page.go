package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/olx/models"
)

// pageKind identifies what one history entry holds.
type pageKind int

const (
	pageSearch pageKind = iota
	pageListing
)

// pageDesc is one entry of a tab's navigation history: a search result
// page or a listing detail page. Query carries the exact search so a
// restored tab can re-fetch it without guessing from the URL.
type pageDesc struct {
	kind    pageKind
	query   models.SearchQuery    // pageSearch: the exact search
	listing models.ListingSummary // pageListing: the card or restore summary
	url     string                // canonical OLX URL of the page
	seq     int                   // identity within one tab's history
	// scroll is where the user left this page, restored on back/forward
	// (in memory only; the workspace persists the current page's offset).
	scroll float32
}

// persistenceKind maps the entry to the schema Kind value.
func (d pageDesc) persistenceKind() string {
	if d.kind == pageListing {
		return kindListing
	}
	return kindSearch
}

// pageView owns the per-tab browser page: search results, listing
// detail, back/forward history and the honest loading/error states.
// One instance exists per application tab; all its signals are set
// from UI-thread code only (deliveries run there), and every widget
// reads state through signals, so no widget rebuild is ever needed
// from worker goroutines.
//
// The view never talks HTTP: every fetch goes through TabWiring, whose
// per-tab cancellation slot supersedes in-tab requests and drops
// deliveries for closed or superseded requests.
type pageView struct {
	tabID  string
	wiring TabWiring
	heart  FavoritesWiring
	images ImageWiring
	hub    *tabHub

	// gen identifies the newest request; deliveries from superseded
	// requests are ignored. The wiring drops stale deliveries too;
	// this is the UI-side second line of defense.
	gen int
	// seq numbers history entries so a delivery can find its entry
	// even after the user navigated away and back.
	seq int

	mode       state.Signal[viewMode]
	status     state.Signal[string]
	statusKind state.Signal[statusKind]
	results    state.Signal[[]models.ListingSummary]
	detail     state.Signal[models.ListingDetail]
	hasDet     state.Signal[bool]

	// loading disables the navigation buttons
	loading state.Signal[bool]
	// refreshing is true while a fresh copy loads behind the content
	// already on screen (the tab shows a spinner).
	refreshing state.Signal[bool]
	// started is true once this tab has begun its first real
	// navigation (search or restored page). The first-run empty state
	// shows only before that — never after an honest zero-result
	// search, where the list owns the explanation.
	started state.Signal[bool]
	// delivered is true when the current page's results arrived: only
	// then is an empty list an honest "no results".
	delivered state.Signal[bool]
	// query text of the text field
	query state.Signal[string]
	// meta line under the list ("1.000 rezultate · pagina 1 · preluat la …")
	meta state.Signal[string]

	// stage-4b filter & category state. The parsed filter form of the
	// current page drives the panel; the price fields mirror the
	// current query's verified price keys.
	filtersSig    state.Signal[*models.SearchFilters]
	priceFrom     state.Signal[string]
	priceTo       state.Signal[string]
	catChain      state.Signal[string]
	catName       state.Signal[string]
	catReady      state.Signal[bool]
	filterNote    state.Signal[string]
	filtersActive state.Signal[bool]

	// pagination state of the current results page.
	pageTotal   state.Signal[int]
	pageHasNext state.Signal[bool]
	pageCurrent state.Signal[int]

	// scroll is the two-way offset of the results/detail list; bound
	// to the listview so the app can persist and restore it.
	scroll state.Signal[float32]

	// derived signals (kept writable because the widget options take
	// signals.Signal, not the readonly view)
	backDisabled  state.Signal[bool]
	fwdDisabled   state.Signal[bool]
	buttonLabel   state.Signal[string]
	rowCount      state.Signal[int]
	detailFavID   state.Signal[string]
	heartDisabled state.Signal[bool]
	// toggling is the ad whose favorite change awaits olx.ro; "" none.
	toggling string

	// history is this tab's navigation stack; histIdx is the current
	// entry (-1 for a brand-new tab that never navigated).
	history []pageDesc
	histIdx int

	// pending holds the restored current page of a persisted tab. The
	// page re-fetches on first activation (polite: restoring N tabs
	// must not fire N simultaneous requests; the fetch happens when
	// the user actually opens the tab, or right away for the active
	// tab). pendingNew marks a page beyond the restored URL list (its
	// canonical URL was not saved): activate() appends it to history.
	pending       *pageDesc
	pendingNew    bool
	pendingScroll float32

	// restoreTitle is the strip title the tab was saved with. A restored
	// tab that has not been activated yet has no derived state to build a
	// title from (its detail is not fetched, its search text is not
	// loaded), so the strip keeps the persisted title until the first
	// activation — from then on the title derives from live state again
	// (stage-6 decision; see ARCHITECTURE.md).
	restoreTitle string
}

// statusKind classifies the honest status line so the provenance dot
// paints the state (DESIGN.md "stări pictate"): the kind is carried
// alongside the copy and set wherever the copy is set — the dot never
// parses text.
type statusKind int

const (
	statusNeutral statusKind = iota // informational / idle / empty result
	statusLoading                   // fetch in flight
	statusError                     // delivery failure (CAPTCHA, anti-bot, 429, …)
	statusCache                     // served from cache (honest provenance)
)

// viewMode enumerates what the result area currently shows.
type viewMode int

const (
	modeResults viewMode = iota
	modeLoading
	modeDetail
)

// newPageView creates one tab's page view. Restore data is staged via
// stageRestore and fetched on first activate.
func newPageView(tabID string, w TabWiring, heart FavoritesWiring, images ImageWiring, hub *tabHub) *pageView {
	p := &pageView{
		tabID:         tabID,
		wiring:        w,
		heart:         heart,
		images:        images,
		hub:           hub,
		mode:          state.NewSignal(modeResults),
		status:        state.NewSignal(""),
		statusKind:    state.NewSignal(statusNeutral),
		results:       state.NewSignal[[]models.ListingSummary](nil),
		detail:        state.NewSignal(models.ListingDetail{}),
		histIdx:       -1,
		hasDet:        state.NewSignal(false),
		loading:       state.NewSignal(false),
		refreshing:    state.NewSignal(false),
		started:       state.NewSignal(false),
		delivered:     state.NewSignal(false),
		query:         state.NewSignal(""),
		meta:          state.NewSignal(""),
		scroll:        state.NewSignal[float32](0),
		backDisabled:  state.NewSignal(true),
		fwdDisabled:   state.NewSignal(true),
		buttonLabel:   state.NewSignal("Caută"),
		rowCount:      state.NewSignal(0),
		detailFavID:   state.NewSignal(""),
		heartDisabled: state.NewSignal(true),
		filtersSig:    state.NewSignal[*models.SearchFilters](nil),
		priceFrom:     state.NewSignal(""),
		priceTo:       state.NewSignal(""),
		catChain:      state.NewSignal(""),
		catName:       state.NewSignal("Toate"),
		catReady:      state.NewSignal(false),
		filterNote:    state.NewSignal(""),
		filtersActive: state.NewSignal(false),
		pageTotal:     state.NewSignal(0),
		pageHasNext:   state.NewSignal(false),
		pageCurrent:   state.NewSignal(1),
	}
	// derived signals follow their sources; the wiring deliveries run
	// on the UI thread, so these subscriptions always fire there
	p.loading.SubscribeForever(func(bool) { p.syncNavButtons() })
	p.mode.SubscribeForever(func(viewMode) { p.syncNavButtons(); p.syncHeartEnabled(); p.syncRowCount() })
	p.results.SubscribeForever(func([]models.ListingSummary) { p.syncRowCount() })
	return p
}

// stageRestore rebuilds the persisted state of this tab: the full
// history stack (from the URLs) and the current page, which re-fetches
// on first activation. The exact query survives only for the current
// page; older entries re-fetch through the reversed search URL
// (honest URL-as-source-of-truth, see ARCHITECTURE.md).
func (p *pageView) stageRestore(kind string, query *models.SearchQuery, urls []string, histIdx int, scroll float32, title string) {
	p.restoreTitle = title
	p.history = make([]pageDesc, 0, len(urls)+1)
	for _, u := range urls {
		if u == "" {
			continue
		}
		p.history = append(p.history, pageDescFromURL(u))
	}
	// Restored entries must carry unique identities: every fresh entry
	// gets one through nextSeq, and without this loop all restored
	// entries would share seq 0 — a delivery would then match the first
	// search entry instead of the current one (updateEntryURL).
	for i := range p.history {
		p.seq++
		p.history[i].seq = p.seq
	}
	if histIdx < 0 || histIdx >= len(p.history) {
		// The current page had no URL when saved (a search whose
		// canonical URL was not yet delivered): it is appended as a
		// new entry by activate().
		p.histIdx = len(p.history) - 1
		if query != nil {
			p.pending = &pageDesc{kind: pageSearch, query: *query, seq: p.nextSeq()}
			p.pendingNew = true
		}
		p.pendingScroll = scroll
		return
	}
	p.histIdx = histIdx
	cur := &p.history[p.histIdx]
	switch {
	case kind == kindListing:
		cur.kind = pageListing
		cur.listing = models.ListingSummary{URL: cur.url, ID: listingIDFromURL(cur.url), Title: title}
	case query != nil:
		cur.kind = pageSearch
		cur.query = *query
	}
	d := *cur
	p.pending = &d
	p.pendingNew = false
	p.pendingScroll = scroll
}

// pageDescFromURL classifies one OLX URL into a history entry: detail
// pages ("/d/oferta/") become listing entries, anything else is
// treated as a search page re-fetched through the reversed URL.
func pageDescFromURL(u string) pageDesc {
	if i := strings.Index(u, "/d/oferta/"); i >= 0 {
		return pageDesc{kind: pageListing, url: u,
			listing: models.ListingSummary{URL: u, ID: listingIDFromURL(u)}}
	}
	return pageDesc{kind: pageSearch, url: u}
}

// activate runs the tab's pending restore fetch. Called when the tab
// is selected for the first time after launch (or immediately for the
// initially active tab).
func (p *pageView) activate() {
	if p.pending == nil {
		return
	}
	d := *p.pending
	p.pending = nil
	if p.pendingNew {
		p.pendingNew = false
		p.history = append(p.history, d)
		p.histIdx = len(p.history) - 1
	}
	if p.showRemembered(d) {
		p.refresh()
		return
	}
	p.load(d)
}

// show runs when the user selects the tab: a restored tab opens, an
// already loaded one keeps its content and fetches a fresh copy.
func (p *pageView) show() {
	if p.pending != nil {
		p.activate()
		return
	}
	p.refresh()
}

// showRemembered puts the stored version of desc on screen, if the
// wiring has one.
func (p *pageView) showRemembered(desc pageDesc) bool {
	memory, ok := p.wiring.(PageMemory)
	if !ok {
		return false
	}
	switch desc.kind {
	case pageSearch:
		d, found := memory.RememberedSearch(desc.query, desc.url)
		if !found || d.Result == nil {
			return false
		}
		p.started.Set(true)
		p.prepareSearch(desc)
		p.deliverSearch(p.gen, desc, d)
	case pageListing:
		d, found := memory.RememberedListing(desc.url)
		if !found || d.Detail == nil {
			return false
		}
		p.started.Set(true)
		p.deliverListing(p.gen, desc, d)
	}
	return true
}

// refresh fetches the current page again without taking it off screen.
func (p *pageView) refresh() {
	if p.loading.Get() || p.refreshing.Get() || p.pending != nil ||
		p.histIdx < 0 || p.histIdx >= len(p.history) {
		return
	}
	desc := p.history[p.histIdx]
	if desc.kind == pageSearch && desc.query.Text == "" && desc.query.CategoryID == "" && desc.url == "" {
		return
	}
	p.gen++
	gen := p.gen
	p.refreshing.Set(true)
	p.notifyChanged()
	search := func(d SearchDelivery) {
		if gen != p.gen {
			return
		}
		p.refreshing.Set(false)
		if d.Err != nil {
			p.refreshFailed(d.Err)
			return
		}
		p.deliverSearch(gen, desc, d)
	}
	switch {
	case desc.kind == pageListing:
		p.wiring.OpenListingURL(p.tabID, desc.url, func(d ListingDelivery) {
			if gen != p.gen {
				return
			}
			p.refreshing.Set(false)
			if d.Err != nil {
				p.refreshFailed(d.Err)
				return
			}
			p.deliverListing(gen, desc, d)
		})
	case desc.query.Text != "" || desc.query.CategoryID != "":
		p.wiring.SearchText(p.tabID, desc.query, search)
	default:
		p.wiring.SearchFromURL(p.tabID, desc.url, search)
	}
}

// refreshFailed keeps what is on screen and says why it is not newer.
func (p *pageView) refreshFailed(err error) {
	p.status.Set("Actualizarea a eșuat. " + describeDeliveryError(err))
	p.statusKind.Set(statusError)
	p.notifyChanged()
}

// --- navigation ---

// runSearch starts a new search from the query field, replacing any
// forward history (browser semantics).
func (p *pageView) runSearch(q models.SearchQuery) {
	p.navigate(pageDesc{kind: pageSearch, query: q, seq: p.nextSeq()})
}

// startSearch launches one search for the current query text,
// preserving the tab's current category and filter context (the site
// keeps both inside a category scope as well).
func (p *pageView) startSearch() {
	if p.loading.Get() {
		return
	}
	text := p.query.Get()
	base := p.currentDesc().query
	q, err := models.NewSearchQuery(text, base.CategoryID, 1)
	if err != nil {
		p.status.Set("Scrie ce cauți (cuvântul cheie nu poate fi gol).")
		p.statusKind.Set(statusNeutral)
		return
	}
	q.Filters = base.Filters
	p.runSearch(q)
}

// --- stage-4b filter, category and page actions ---

// applyPriceFilters builds the query with the typed price range and
// runs it (a filter change is a new search: page 1, history entry).
func (p *pageView) applyPriceFilters() {
	if p.loading.Get() {
		return
	}
	base := p.currentDesc().query
	if base.Text == "" && base.CategoryID == "" {
		text := p.query.Get()
		b, err := models.NewSearchQuery(text, "", 1)
		if err != nil {
			p.status.Set("Scrie mai întâi ce cauți sau alege o categorie.")
			p.statusKind.Set(statusNeutral)
			return
		}
		base = b
	}
	p.runSearch(buildFilterQuery(base, p.priceFrom.Get(), p.priceTo.Get()))
}

// clearFilters runs the current search without any filter.
func (p *pageView) clearFilters() {
	if p.loading.Get() {
		return
	}
	base := p.currentDesc().query
	if base.Text == "" && base.CategoryID == "" {
		text := p.query.Get()
		b, err := models.NewSearchQuery(text, "", 1)
		if err != nil {
			p.status.Set("Scrie mai întâi ce cauți sau alege o categorie.")
			p.statusKind.Set(statusNeutral)
			return
		}
		base = b
	}
	p.runSearch(clearFilterQuery(base))
}

// selectCategory runs the picker's choice: the current text and
// filters are kept inside the new category scope, page 1.
func (p *pageView) selectCategory(sel categorySelection) {
	if p.loading.Get() {
		return
	}
	base := p.currentDesc().query
	if base.Text == "" && base.CategoryID == "" {
		// a fresh tab: the picker may be the first action; use the
		// typed text if any (an empty text is a pure category browse)
		base.Text = p.query.Get()
	}
	q, err := models.NewSearchQuery(base.Text, sel.Chain, 1)
	if err != nil {
		p.status.Set("Această categorie nu poate fi deschisă onest: " + err.Error())
		p.statusKind.Set(statusError)
		return
	}
	q.Filters = base.Filters
	p.runSearch(q)
}

// gotoPage navigates to one result page of the current search (a new
// history entry, like every navigation).
func (p *pageView) gotoPage(n int) {
	if p.loading.Get() {
		return
	}
	base := p.currentDesc().query
	if base.Text == "" && base.CategoryID == "" {
		return // nothing to paginate yet
	}
	q := base
	q.Page = clampPage(n)
	p.runSearch(q)
}

// openListing navigates to a listing detail page in this tab.
func (p *pageView) openListing(l models.ListingSummary) {
	url := l.URL
	p.navigate(pageDesc{kind: pageListing, listing: l, url: url, seq: p.nextSeq()})
}

// navigate truncates forward history and loads desc.
func (p *pageView) navigate(desc pageDesc) {
	p.rememberScroll()
	p.history = append(p.history[:p.histIdx+1], desc)
	p.histIdx = len(p.history) - 1
	p.pendingScroll = 0
	p.scroll.Set(0)
	p.load(desc)
}

// goBack/goForward move through this tab's own history, reloading each
// page through the wiring (cache first).
func (p *pageView) goBack() {
	if p.histIdx <= 0 {
		return
	}
	p.step(-1)
}

func (p *pageView) goForward() {
	if p.histIdx >= len(p.history)-1 {
		return
	}
	p.step(1)
}

// step moves through history, restoring where each page was left.
func (p *pageView) step(delta int) {
	p.rememberScroll()
	p.histIdx += delta
	d := p.history[p.histIdx]
	p.pendingScroll = d.scroll
	p.scroll.Set(0)
	p.load(d)
}

func (p *pageView) rememberScroll() {
	if p.histIdx >= 0 && p.histIdx < len(p.history) && !p.loading.Get() {
		p.history[p.histIdx].scroll = p.scroll.Get()
	}
}

// retry asks again for the current page after a failure.
func (p *pageView) retry() {
	if p.loading.Get() || p.histIdx < 0 || p.histIdx >= len(p.history) {
		return
	}
	p.load(p.history[p.histIdx])
}

func (p *pageView) nextSeq() int {
	p.seq++
	return p.seq
}

// load fetches desc through the wiring. gen guards the delivery; the
// wiring's per-tab slot cancels superseded work and drops deliveries
// for closed tabs.
func (p *pageView) load(desc pageDesc) {
	p.gen++
	gen := p.gen

	p.started.Set(true)
	p.refreshing.Set(false)
	p.loading.Set(true)
	p.delivered.Set(false)
	p.mode.Set(modeLoading)
	p.status.Set("Se încarcă de pe olx.ro…")
	p.statusKind.Set(statusLoading)
	p.meta.Set("")

	switch desc.kind {
	case pageSearch:
		p.prepareSearch(desc)
		p.status.Set("Se încarcă rezultatele de pe olx.ro…")
		p.statusKind.Set(statusLoading)
		if desc.query.Text != "" || desc.query.CategoryID != "" {
			p.wiring.SearchText(p.tabID, desc.query, func(d SearchDelivery) {
				p.deliverSearch(gen, desc, d)
			})
		} else if desc.url != "" {
			// Restored history entry: only the URL survived, so the
			// wiring reverses it honestly into a query.
			p.wiring.SearchFromURL(p.tabID, desc.url, func(d SearchDelivery) {
				p.deliverSearch(gen, desc, d)
			})
		} else {
			p.loading.Set(false)
			p.mode.Set(modeResults)
			return
		}
	case pageListing:
		if desc.listing.Title != "" {
			p.status.Set("Se încarcă anunțul…")
		} else {
			p.status.Set("Se încarcă anunțul restabilit…")
		}
		p.wiring.OpenListingURL(p.tabID, desc.url, func(d ListingDelivery) {
			p.deliverListing(gen, desc, d)
		})
	}
	p.notifyChanged()
}

// prepareSearch mirrors a search entry into the page's controls.
func (p *pageView) prepareSearch(desc pageDesc) {
	if desc.query.Text != "" {
		p.query.Set(desc.query.Text)
	}
	p.syncFilterFields(desc.query)
	p.syncCategory(desc.query.CategoryID)
	if desc.query.Page > 0 {
		p.pageCurrent.Set(desc.query.Page)
	} // else: a URL-reversed restored entry; the page arrives with the delivery
}

// categoryChainFromURL extracts the display-only category slug chain
// of an olx.ro search/category URL: the path segments without the
// "/oferte" root, the "q-<text>" tail and the "d/oferta/" detail
// prefix. "" when the URL is not a category/search page. This is only
// the picker's label source for restored entries without a persisted
// query; it must stay in sync with the wiring's URL shapes.
func categoryChainFromURL(u string) string {
	j := strings.Index(u, "://")
	if j < 0 {
		return "" // not an absolute URL; nothing to derive
	}
	u = u[j+3:]
	if k := strings.Index(u, "/"); k >= 0 {
		u = u[k+1:]
	} else {
		return ""
	}
	if strings.Contains(u, "d/oferta/") {
		return "" // detail page: no category label
	}
	if idx := strings.Index(u, "/q-"); idx >= 0 {
		u = u[:idx]
	}
	if q := strings.IndexAny(u, "?#"); q >= 0 {
		u = u[:q]
	}
	u = strings.TrimSuffix(u, "/")
	if u == "oferte" || u == "" {
		return "" // the root free-text scope has no category
	}
	return u
}

// syncFilterFields mirrors a query's verified price keys into the
// panel's fields (back/forward restore the applied state honestly).
func (p *pageView) syncFilterFields(q models.SearchQuery) {
	from, to := queryPriceValues(q)
	p.priceFrom.Set(from)
	p.priceTo.Set(to)
	p.filtersActive.Set(hasFilters(q))
}

// syncCategory updates the category picker label for a query's chain,
// resolving the display name against the last-known tree.
func (p *pageView) syncCategory(chain string) {
	p.catChain.Set(chain)
	label := chain
	if f := p.filtersSig.Get(); f != nil {
		label = categoryLabel(f.Categories, chain)
	}
	p.catName.Set(label)
}

// deliverSearch applies one search delivery on the UI thread, ignoring
// stale generations.
func (p *pageView) deliverSearch(gen int, desc pageDesc, d SearchDelivery) {
	if gen != p.gen {
		return // superseded by a newer request in this tab
	}
	p.loading.Set(false)
	if d.Err != nil {
		p.mode.Set(modeResults)
		p.status.Set(describeDeliveryError(d.Err))
		p.statusKind.Set(statusError)
		p.notifyChanged()
		return
	}
	r := d.Result
	p.mode.Set(modeResults)
	// The restored-URL path (schema v1 or a URL-only history entry)
	// fetches through the wiring's URL reversal, so desc.query is the
	// zero value; the delivered result carries the page actually shown.
	page := desc.query.Page
	if page <= 0 {
		page = r.Query.Page
	}
	if page <= 0 {
		page = 1
	}
	p.pageCurrent.Set(page)
	switch {
	case r.Empty():
		p.status.Set(noResultsStatus)
		p.statusKind.Set(statusNeutral)
	default:
		// The page position is the pagination row's job; this line is
		// the count alone.
		p.status.Set(listingCount(len(r.Listings)) + ".")
		p.statusKind.Set(statusNeutral)
	}

	// Filter form + category tree travel with the page (parsed from
	// the same body). The panel shows the honest state from them.
	p.filtersSig.Set(d.Filters)
	p.catReady.Set(d.Filters != nil && len(d.Filters.Categories) > 0)
	if d.Filters != nil {
		p.filterNote.Set(unavailableFilterNote(d.Filters.Groups))
		chain := desc.query.CategoryID
		if chain == "" {
			// A URL-reversed restored entry carries no persisted query;
			// the chain shown in the picker is derived display-only from
			// the page URL (the authoritative reversal lives in the
			// wiring's SearchFromURL).
			chain = categoryChainFromURL(desc.url)
		}
		p.syncCategory(chain)
	} else {
		p.filterNote.Set("")
	}
	p.pageTotal.Set(r.TotalPages)
	p.pageHasNext.Set(r.HasNext)
	if r.Note != "" {
		// OLX's own honest message about the result set (e.g. extended
		// results after finding no direct match)
		p.status.Set(r.Note)
		p.statusKind.Set(statusNeutral)
	}
	var b strings.Builder
	if r.TotalEstimate > 0 {
		fmt.Fprintf(&b, "peste %d rezultate", r.TotalEstimate)
	}
	// The current page/total is already the pagination row's honest
	// label; repeating it here would state one fact twice on one screen.
	if d.FromCache {
		if b.Len() > 0 {
			b.WriteString(" · ")
		}
		fmt.Fprintf(&b, "din cache, preluat la %s", fetchedLabel(d.FetchedAt))
		p.statusKind.Set(statusCache)
	} else {
		if b.Len() > 0 {
			b.WriteString(" · ")
		}
		fmt.Fprintf(&b, "preluat la %s", d.FetchedAt.Format("15:04:05"))
	}
	p.meta.Set(strings.TrimSpace(b.String()))
	p.results.Set(r.Listings)
	p.delivered.Set(true)

	// The parsed page URL is the canonical history entry.
	p.updateEntryURL(desc, r.PageURL)
	p.applyPendingScroll()
	p.notifyChanged()
}

// deliverListing applies one listing delivery on the UI thread.
func (p *pageView) deliverListing(gen int, desc pageDesc, d ListingDelivery) {
	if gen != p.gen {
		return
	}
	p.loading.Set(false)
	if d.Err != nil {
		p.mode.Set(modeResults)
		p.status.Set(describeDeliveryError(d.Err))
		p.statusKind.Set(statusError)
		p.notifyChanged()
		return
	}
	dt := *d.Detail
	// the summary data from the results page stays authoritative for
	// the promoted flag; the detail page does not carry it
	dt.Promoted = desc.listing.Promoted
	// The entry remembers the title, so a later reload of this page does
	// not fall back to a generic tab label.
	for i := range p.history {
		if p.history[i].seq == desc.seq && p.history[i].kind == pageListing && dt.Title != "" {
			p.history[i].listing.Title = dt.Title
		}
	}
	// The public page does not say what the account saved: keep what is
	// already known about this ad until the account answers.
	if prev := p.detail.Get(); prev.ID == dt.ID && p.hasDet.Get() {
		dt.Favorited = prev.Favorited
	}
	p.detail.Set(dt)
	p.hasDet.Set(true)
	p.mode.Set(modeDetail)
	p.status.Set("")
	var b strings.Builder
	fmt.Fprintf(&b, "Anunț %s", dt.ID)
	if d.FromCache {
		fmt.Fprintf(&b, " · din cache, preluat la %s", fetchedLabel(d.FetchedAt))
		p.statusKind.Set(statusCache)
	} else {
		fmt.Fprintf(&b, " · preluat la %s", d.FetchedAt.Format("15:04:05"))
		p.statusKind.Set(statusNeutral)
	}
	p.meta.Set(b.String())
	p.applyPendingScroll()
	p.notifyChanged()
	p.syncFavoriteState()
}

// adID is the numeric id favorites are keyed by; "" when unknown.
func adID(l models.ListingSummary) string {
	if l.NumericID <= 0 {
		return ""
	}
	return strconv.FormatInt(l.NumericID, 10)
}

// syncFavoriteState asks the account whether the open ad is saved.
func (p *pageView) syncFavoriteState() {
	states, ok := p.heart.(FavoriteStates)
	id := adID(p.detail.Get().ListingSummary)
	if !ok || id == "" {
		return
	}
	states.FavoriteState(id, func(favorited, known bool) {
		if known && p.toggling != id {
			p.setFavorited(id, favorited)
		}
	})
}

// setFavorited updates the heart if the open ad is still id.
func (p *pageView) setFavorited(id string, favorited bool) {
	dt := p.detail.Get()
	if adID(dt.ListingSummary) != id || dt.Favorited == favorited {
		return
	}
	dt.Favorited = favorited
	p.detail.Set(dt)
}

// updateEntryURL records the canonical URL of a search page once it is
// known (the wiring builds it), then refreshes the workspace mirror.
func (p *pageView) updateEntryURL(desc pageDesc, url string) {
	if url == "" {
		return
	}
	for i := range p.history {
		if p.history[i].seq == desc.seq && p.history[i].kind == pageSearch {
			p.history[i].url = url
			break
		}
	}
}

// fetchedLabel is the time of day for today's fetches and carries the
// date for older, remembered ones.
func fetchedLabel(t time.Time) string {
	if y, m, d := time.Now().Date(); t.Year() == y && t.Month() == m && t.Day() == d {
		return t.Format("15:04:05")
	}
	return t.Format("02.01.2006, 15:04")
}

// busy reports a fetch in flight, shown as the tab's spinner.
func (p *pageView) busy() bool { return p.loading.Get() || p.refreshing.Get() }

// applyPendingScroll restores the persisted scroll offset after the
// first successful delivery of a restored tab (the offset is clamped
// by the listview to the freshly measured content, so it must be
// applied when the rows exist).
func (p *pageView) applyPendingScroll() {
	if p.pendingScroll == 0 {
		return
	}
	p.scroll.Set(p.pendingScroll)
	p.pendingScroll = 0
	p.notifyChanged()
}

// onScrollChanged is called by the results list on every scroll; it
// only refreshes the persisted mirror.
func (p *pageView) onScrollChanged(float32) {
	if p.hub != nil {
		p.hub.publish()
	}
}

// notifyChanged tells the hub that this tab's title/kind/history may
// have changed (strip label + persistence mirror).
func (p *pageView) notifyChanged() {
	if p.hub != nil {
		p.hub.pageChanged(p)
	}
}

// --- title & kind (strip + persistence) ---

// title is the strip label: honest, derived from the tab's current
// history entry (not from the view mode — a failed detail fetch must
// not relabel the tab, the page is still that listing).
//
// A restored tab keeps its persisted strip title until first
// activation (pending != nil): before activation there is no derived
// state to rebuild the title from, and overwriting it with a generic
// "Căutare"/"Anunț" would publish a worse title into the workspace
// mirror on every save. activate() clears pending, so from the first
// activation on the title derives from live state as before.
func (p *pageView) title() string {
	if p.pending != nil && p.restoreTitle != "" {
		return p.restoreTitle
	}
	d := p.currentDesc()
	switch d.kind {
	case pageListing:
		if t := p.detail.Get().Title; p.mode.Get() == modeDetail && t != "" {
			return t
		}
		if d.listing.Title != "" {
			return d.listing.Title
		}
		return "Anunț"
	default:
		if q := p.currentQuery(); q != "" {
			return q
		}
		return "Căutare"
	}
}

// kind is the persistence kind of the tab's current page (its history
// entry; the fresh-tab default is "search").
func (p *pageView) kind() string {
	if p.currentDesc().kind == pageListing {
		return kindListing
	}
	return kindSearch
}

// currentQuery returns the free-text of the page being shown.
func (p *pageView) currentQuery() string {
	if p.histIdx >= 0 && p.histIdx < len(p.history) && p.history[p.histIdx].kind == pageSearch {
		return p.history[p.histIdx].query.Text
	}
	return p.query.Get()
}

// activePagination exposes the pagination state for the panel.
func (p *pageView) pagination() (cur, total int, hasNext bool) {
	return p.pageCurrent.Get(), p.pageTotal.Get(), p.pageHasNext.Get()
}

// paginationVisible reports whether the page controls should show:
// at least two pages known, or a next page advertised.
func (p *pageView) paginationVisible() bool {
	_, total, hasNext := p.pagination()
	return total > 1 || hasNext
}

// currentDesc returns the history entry the tab is on (zero value for
// a fresh tab).
func (p *pageView) currentDesc() pageDesc {
	if p.histIdx >= 0 && p.histIdx < len(p.history) {
		return p.history[p.histIdx]
	}
	return pageDesc{}
}

// snapshotQuery returns the exact query of the current page for
// persistence, or nil for listing pages and fresh tabs.
func (p *pageView) snapshotQuery() *models.SearchQuery {
	d := p.currentDesc()
	if d.kind != pageSearch {
		return nil
	}
	q := d.query
	return &q
}

// snapshotScroll returns the persisted scroll offset: the live list
// offset once the tab is active, or the restored offset for a tab
// whose pending restore has not run yet — so an exit before re-opening
// a restored tab keeps its saved scroll intact.
func (p *pageView) snapshotScroll() float32 {
	if p.pending != nil {
		return p.pendingScroll
	}
	return p.scroll.Get()
}

// syncNavButtons keeps back/forward/search honest.
func (p *pageView) syncNavButtons() {
	p.backDisabled.Set(p.histIdx <= 0)
	p.fwdDisabled.Set(p.histIdx >= len(p.history)-1)
	if p.loading.Get() {
		p.buttonLabel.Set("Se încarcă…")
	} else {
		p.buttonLabel.Set("Caută")
	}
}

// syncHeartEnabled: the heart is honest only with a real detail open.
func (p *pageView) syncHeartEnabled() {
	p.heartDisabled.Set(p.mode.Get() != modeDetail || p.heart == nil || p.toggling != "")
}

// syncRowCount is the result list's row count.
func (p *pageView) syncRowCount() {
	p.rowCount.Set(len(p.results.Get()))
}

// buildItem renders one row of the current view.
func (p *pageView) buildItem(index int) widget.Widget {
	list := p.results.Get()
	if index < 0 || index >= len(list) {
		return primitives.Box(primitives.Text(""))
	}
	return buildResultRow(resultThumbWidget(p, list[index]), list[index])
}

// onItemClick routes a plain left click: result rows open the detail
// in this tab; detail rows do nothing. Ctrl+click, middle-click and
// right-click are intercepted earlier by the gesture wrapper.
func (p *pageView) onItemClick(index int) {
	if p.mode.Get() != modeResults {
		return
	}
	list := p.results.Get()
	if index < 0 || index >= len(list) {
		return
	}
	p.openListing(list[index])
}

// contentHeight is the full scrollable height of the result list.
func (p *pageView) contentHeight() float32 {
	return float32(len(p.results.Get())) * resultRowHeight
}

// gestureTarget resolves the context-menu/gesture target of a result
// row (results mode) or of the open detail page (detail mode).
func (p *pageView) gestureTarget(index int) (contextTarget, bool) {
	switch p.mode.Get() {
	case modeResults:
		list := p.results.Get()
		if index < 0 || index >= len(list) {
			return contextTarget{}, false
		}
		l := list[index]
		if l.URL == "" {
			return contextTarget{}, false
		}
		return contextTarget{URL: l.URL, Summary: &l}, true
	case modeDetail:
		d := p.detail.Get()
		if d.URL == "" {
			return contextTarget{}, false
		}
		return contextTarget{URL: d.URL}, true
	default:
		return contextTarget{}, false
	}
}

// inResultsMode reports whether the fixed-row gesture hit-testing is
// meaningful right now (rows have a fixed height only in results mode).
func (p *pageView) inResultsMode() bool { return p.mode.Get() == modeResults }

// --- favorite heart (stage-3 honesty, per detail) ---

// toggleHeart flips the remote favorite state of the open detail
// optimistically; any failure rolls the state back and shows the
// honest reason. No local-only favorite is ever kept.
func (p *pageView) toggleHeart() {
	if p.heart == nil || p.heartDisabled.Get() {
		return
	}
	dt := p.detail.Get()
	id := adID(dt.ListingSummary)
	next := !dt.Favorited
	dt.Favorited = next
	p.toggling = id
	p.syncHeartEnabled()
	p.detail.Set(dt) // optimistic
	p.heart.ToggleFavorite(id, next, func(d ToggleDelivery) {
		p.toggling = ""
		p.syncHeartEnabled()
		// the user may have moved to another page meanwhile
		open := adID(p.detail.Get().ListingSummary) == id && p.mode.Get() == modeDetail
		if d.Err != nil {
			// Roll back and explain honestly.
			p.setFavorited(id, !next)
			if open {
				p.status.Set(describeDeliveryError(d.Err))
				p.statusKind.Set(statusError)
			}
			return
		}
		if open {
			if next {
				p.status.Set("Salvat la favorite.")
			} else {
				p.status.Set("Eliminat din favorite.")
			}
			p.statusKind.Set(statusNeutral)
		}
		if p.hub != nil {
			p.hub.favoriteChanged(dt.ListingSummary, next)
		}
	})
}

// resetHeartState clears the optimistic favorite flag of the open
// detail after the protected session was deleted: the heart state is
// remote account data and is no longer verifiable (the next toggle
// reports login-required). Nothing else about the page changes.
func (p *pageView) resetHeartState() {
	dt := p.detail.Get()
	if !dt.Favorited {
		return
	}
	dt.Favorited = false
	p.detail.Set(dt)
}

// --- error copy (honest, Romanian) ---

// describeDeliveryError describes any wiring failure for the user.
func describeDeliveryError(err error) string {
	if err == nil {
		return ""
	}
	if de, ok := err.(*DeliveryError); ok {
		switch de.Kind {
		case ErrKindCaptcha:
			return "olx.ro a afișat un CAPTCHA. Aplicația se oprește onest — nu încearcă să îl ocolească. Reîncearcă mai târziu."
		case ErrKindAntiBot:
			return "olx.ro a activat o pagină anti-bot. Aplicația se oprește onest și nu evită protecția. Reîncearcă mai târziu."
		case ErrKindRateLimit:
			return "olx.ro a limitat temporar cererile (HTTP 429). Așteaptă un moment și reîncearcă."
		case ErrKindNotFound:
			return "Anunțul nu mai este disponibil (404)."
		case ErrKindLoginRequired:
			return "Această funcție are nevoie de un cont OLX conectat. Vezi fila „Cont”."
		case ErrKindFeatureUnavailable:
			return de.Msg
		}
		return "Cererea către olx.ro a eșuat: " + de.Msg
	}
	return "Cererea către olx.ro a eșuat: " + err.Error()
}
