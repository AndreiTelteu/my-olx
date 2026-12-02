package appcore

// The per-tab page state machine, ported from the legacy pageView:
// navigation history with entry identity (seq), truncation on new
// navigation, honest loading/error/provenance states, pagination as
// history entries, per-entry scroll, and the strip title/kind
// derivation.
//
// All methods here are internal: they run with the hub's mutex held
// (ADR-012 §5 — there is no UI thread; the hub serializes every state
// mutation). Deliveries arrive through hub delivery entry points,
// which re-check the tab's generation under the lock before applying.

import (
	crand "crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"myolx/internal/olx/client"
	"myolx/internal/olx/models"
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
		return KindListing
	}
	return KindSearch
}

// statusKind classifies the honest status line so the frontend paints
// the provenance dot (the kind travels alongside the copy — never
// parsed from text).
type statusKind int

const (
	statusNeutral statusKind = iota // informational / idle / empty result
	statusLoading                   // fetch in flight
	statusError                     // delivery failure (CAPTCHA, anti-bot, 429, …)
	statusCache                     // served from cache (honest provenance)
)

func (k statusKind) String() string {
	switch k {
	case statusLoading:
		return StatusLoading
	case statusError:
		return StatusError
	case statusCache:
		return StatusCache
	default:
		return StatusNeutral
	}
}

// pageTab owns one browsable tab's page: results, detail, back/forward
// history and the honest states. One instance per application tab.
//
// The page never talks HTTP: every fetch goes through tabFetch, whose
// per-tab cancellation slot supersedes in-tab requests and drops
// deliveries for closed or superseded requests.
type pageTab struct {
	tabID  string
	fetch  tabFetch
	memory pageMemoryWiring
	hub    *Hub

	// gen identifies the newest request; deliveries from superseded
	// requests are ignored (the wiring drops stale deliveries too —
	// this is the second line of defense).
	gen int
	// seq numbers history entries so a delivery can find its entry
	// even after the user navigated away and back.
	seq int

	mode       pageMode
	status     string
	statusKind statusKind
	// err is the structured honest failure behind statusError.
	err *DeliveryError
	// refreshErr keeps what is on screen and says why it is not newer.
	refreshErr *DeliveryError
	results    []models.ListingSummary
	detail     *models.ListingDetail
	hasDet     bool

	// loading disables navigation; refreshing is true while a fresh
	// copy loads behind the content already on screen (spinner).
	loading    bool
	refreshing bool
	// started is true once this tab has begun its first real
	// navigation (search or restored page). The first-run empty state
	// shows only before that — never after an honest zero-result
	// search, where the list owns the explanation.
	started bool
	// delivered is true when the current page's results arrived: only
	// then is an empty list an honest "no results".
	delivered bool
	// query text of the text field
	queryText string
	// meta line under the list ("peste N rezultate · din cache, preluat la …")
	meta string

	// stage-4b filter form of the current page (data only; the panel
	// is rendered in M3).
	filters *models.SearchFilters

	// pagination state of the current results page.
	pageTotal   int
	pageHasNext bool
	pageCurrent int

	// keepResultsView is set by gotoPage: pagination loads a search
	// through the same results surface, so the page keeps its
	// "results" mode while the next page fetches (the frontend keeps
	// the pager mounted, the glass chip keeps its animated glide).
	// Any other navigation (first search, listing) clears it.
	keepResultsView bool

	// scroll is the two-way offset of the results/detail list; fed by
	// the frontend (SetScroll) and persisted with the workspace.
	scroll float32
	// pendingScroll is the offset to apply after the next fresh
	// delivery (restore or back/forward step), published as
	// PageState.Scroll and applied by the frontend once (DeliverySeq).
	pendingScroll float32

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
	pending    *pageDesc
	pendingNew bool

	// restoreTitle is the strip title the tab was saved with. A
	// restored tab that has not been activated yet has no derived
	// state to build a title from, so the strip keeps the persisted
	// title until the first activation — from then on the title
	// derives from live state again.
	restoreTitle string
}

// pageMode enumerates what the content area shows.
type pageMode int

const (
	modeResults pageMode = iota
	modeLoading
	modeDetail
)

func (m pageMode) String() string {
	switch m {
	case modeLoading:
		return ModeLoading
	case modeDetail:
		return ModeDetail
	default:
		return ModeResults
	}
}

// --- restore staging ---

// stageRestore rebuilds the persisted state of this tab: the full
// history stack (from the URLs) and the current page, which re-fetches
// on first activation. The exact query survives only for the current
// page; older entries re-fetch through the reversed search URL
// (honest URL-as-source-of-truth).
func (p *pageTab) stageRestore(kind string, query *models.SearchQuery, urls []string, histIdx int, scroll float32, title string) {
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
	case kind == KindListing:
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

// --- activation ---

// activate runs the tab's pending restore fetch. Called when the tab
// is selected for the first time after launch (or immediately for the
// initially active tab).
func (p *pageTab) activate() {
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
func (p *pageTab) show() {
	if p.pending != nil {
		p.activate()
		return
	}
	if p.histIdx < 0 || p.histIdx >= len(p.history) {
		// A fresh tab has nothing to load and refresh() would no-op
		// silently: publish the first-run state explicitly, otherwise
		// the frontend never receives a PageState for this tab and keeps
		// its loading fallback on screen forever.
		p.notifyChanged()
		return
	}
	p.refresh()
}

// showRemembered puts the stored version of desc on screen, if the
// wiring has one.
func (p *pageTab) showRemembered(desc pageDesc) bool {
	if p.memory == nil {
		return false
	}
	switch desc.kind {
	case pageSearch:
		d, found := p.memory.RememberedSearch(desc.query, desc.url)
		if !found || d.Result == nil {
			return false
		}
		p.started = true
		p.prepareSearch(desc)
		p.deliverSearch(p.gen, desc, d)
	case pageListing:
		d, found := p.memory.RememberedListing(desc.url)
		if !found || d.Detail == nil {
			return false
		}
		p.started = true
		p.deliverListing(p.gen, desc, d)
	}
	return true
}

// refresh fetches the current page again without taking it off screen.
func (p *pageTab) refresh() {
	if p.loading || p.refreshing || p.pending != nil ||
		p.histIdx < 0 || p.histIdx >= len(p.history) {
		return
	}
	desc := p.history[p.histIdx]
	if desc.kind == pageSearch && desc.query.Text == "" && desc.query.CategoryID == "" && desc.url == "" {
		return
	}
	p.gen++
	gen := p.gen
	p.refreshing = true
	p.notifyChanged()
	search := func(d SearchDelivery) {
		if gen != p.gen {
			return
		}
		p.applyRefreshResult(func() {
			if d.Err != nil {
				p.refreshFailed(d.Err)
				return
			}
			p.deliverSearch(gen, desc, d)
		})
	}
	switch {
	case desc.kind == pageListing:
		p.fetch.OpenListingURL(p.tabID, desc.url, func(d ListingDelivery) {
			if gen != p.gen {
				return
			}
			p.applyRefreshResult(func() {
				if d.Err != nil {
					p.refreshFailed(d.Err)
					return
				}
				p.deliverListing(gen, desc, d)
			})
		})
	case desc.query.Text != "" || desc.query.CategoryID != "":
		p.fetch.SearchText(p.tabID, desc.query, search)
	default:
		p.fetch.SearchFromURL(p.tabID, desc.url, search)
	}
}

// applyRefreshResult clears the refreshing flag and applies the
// delivery under the hub lock (the delivery callback runs on the
// worker goroutine).
func (p *pageTab) applyRefreshResult(apply func()) {
	p.hub.apply(func() {
		p.refreshing = false
		apply()
	})
}

// refreshFailed keeps what is on screen and says why it is not newer.
func (p *pageTab) refreshFailed(err error) {
	de := asDeliveryError(err)
	p.refreshErr = de
	p.status = "Actualizarea a eșuat. " + describeDeliveryError(de)
	p.statusKind = statusError
	p.notifyChanged()
}

// --- navigation ---

// runSearch starts a new search, replacing any forward history
// (browser semantics).
func (p *pageTab) runSearch(q models.SearchQuery) {
	p.navigate(pageDesc{kind: pageSearch, query: q, seq: p.nextSeq()})
}

// startSearch launches one search for the typed text, preserving the
// tab's current category and filter context (the site keeps both
// inside a category scope as well).
func (p *pageTab) startSearch(text string) {
	if p.loading {
		return
	}
	base := p.currentDesc().query
	q, err := models.NewSearchQuery(text, base.CategoryID, 1)
	if err != nil {
		p.status = "Scrie ce cauți (cuvântul cheie nu poate fi gol)."
		p.statusKind = statusNeutral
		p.err = nil
		p.notifyChanged()
		return
	}
	q.Filters = base.Filters
	p.runSearch(q)
}

// gotoPage navigates to one result page of the current search (a new
// history entry, like every navigation).
func (p *pageTab) gotoPage(n int) {
	if p.loading {
		return
	}
	base := p.currentDesc().query
	if base.Text == "" && base.CategoryID == "" {
		return // nothing to paginate yet
	}
	q := base
	// A page change stays on the results surface (the frontend keeps
	// the pager and its animated chip instead of remounting it).
	p.keepResultsView = p.mode == modeResults
	q.Page = clampPage(n)
	p.runSearch(q)
}

// setCategory switches the tab to the given category (slug chain),
// preserving the current text and filters, page 1.
func (p *pageTab) setCategory(categoryID string) {
	if p.loading {
		return
	}
	base := p.currentDesc().query
	text := base.Text
	if text == "" {
		text = p.queryText
	}
	q, err := models.NewSearchQuery(text, categoryID, 1)
	if err != nil {
		p.status = "Alege o categorie sau scrie ce cauți."
		p.statusKind = statusNeutral
		p.err = nil
		p.notifyChanged()
		return
	}
	q.Filters = base.Filters
	p.runSearch(q)
}

// applyPriceFilter applies the typed price range as a new search
// (page 1, history entry), preserving text/category.
// setSort applies one olx.ro "Sortează după" choice ("relevance:desc",
// "created_at:desc", "filter_float_price:asc/desc") as a new search
// (page 1, history entry), preserving text, category and price filters.
// The sort option value is stored in client.SortFilterKey-derived
// Filters["order"] and the URL builder validates it against the live
// site's sort values; "relevance:desc" (Oferte pentru tine) is stored
// as NO key — it is the URL the site serves without the param, so
// history, cache and persistence stay backward compatible.
func (p *pageTab) setSort(sort string) {
	if p.loading {
		return
	}
	base := p.currentDesc().query
	if base.Text == "" && base.CategoryID == "" {
		text := p.queryText
		b, err := models.NewSearchQuery(text, "", 1)
		if err != nil {
			p.status = "Scrie mai întâi ce cauți sau alege o categorie."
			p.statusKind = statusNeutral
			p.err = nil
			p.notifyChanged()
			return
		}
		base = b
	}
	q := base
	q.Page = 1
	q.Filters = make(map[string][]string, len(base.Filters)+1)
	for k, v := range base.Filters {
		q.Filters[k] = v
	}
	if sort == "" || sort == "relevance:desc" {
		delete(q.Filters, client.SortFilterKey)
	} else {
		q.Filters[client.SortFilterKey] = []string{sort}
	}
	p.runSearch(q)
}

func (p *pageTab) applyPriceFilter(from, to string) {
	if p.loading {
		return
	}
	base := p.currentDesc().query
	if base.Text == "" && base.CategoryID == "" {
		text := p.queryText
		b, err := models.NewSearchQuery(text, "", 1)
		if err != nil {
			p.status = "Scrie mai întâi ce cauți sau alege o categorie."
			p.statusKind = statusNeutral
			p.err = nil
			p.notifyChanged()
			return
		}
		base = b
	}
	p.runSearch(buildFilterQuery(base, from, to))
}

// openListing navigates to a listing detail page in this tab.
func (p *pageTab) openListing(l models.ListingSummary) {
	url := l.URL
	p.navigate(pageDesc{kind: pageListing, listing: l, url: url, seq: p.nextSeq()})
}

// navigate truncates forward history and loads desc.
func (p *pageTab) navigate(desc pageDesc) {
	p.rememberScroll()
	start := p.histIdx + 1
	if start < 0 {
		start = 0
	}
	if start > len(p.history) {
		start = len(p.history)
	}
	p.history = append(p.history[:start], desc)
	p.histIdx = len(p.history) - 1
	p.pendingScroll = 0
	p.scroll = 0
	p.load(desc)
}

// goBack/goForward move through this tab's own history, reloading each
// page through the wiring (cache first).
func (p *pageTab) canBack() bool    { return p.histIdx > 0 }
func (p *pageTab) canForward() bool { return p.histIdx < len(p.history)-1 }

func (p *pageTab) goBack() {
	if !p.canBack() {
		return
	}
	p.step(-1)
}

func (p *pageTab) goForward() {
	if !p.canForward() {
		return
	}
	p.step(1)
}

// step moves through history, restoring where each page was left.
func (p *pageTab) step(delta int) {
	p.rememberScroll()
	p.histIdx += delta
	d := p.history[p.histIdx]
	p.pendingScroll = d.scroll
	p.scroll = 0
	p.load(d)
}

func (p *pageTab) rememberScroll() {
	if p.histIdx >= 0 && p.histIdx < len(p.history) && !p.loading {
		p.history[p.histIdx].scroll = p.scroll
	}
}

// setScroll stores the live offset reported by the frontend (called
// with the hub lock held; publishing is the caller's decision — the
// frontend owns its own scroll, no echo event is needed).
func (p *pageTab) setScroll(v float32) {
	p.scroll = v
	if p.histIdx >= 0 && p.histIdx < len(p.history) && !p.loading {
		p.history[p.histIdx].scroll = v
	}
}

// retry asks again for the current page after a failure.
func (p *pageTab) retry() {
	if p.loading || p.histIdx < 0 || p.histIdx >= len(p.history) {
		return
	}
	p.load(p.history[p.histIdx])
}

func (p *pageTab) nextSeq() int {
	p.seq++
	return p.seq
}

// load fetches desc through the wiring. gen guards the delivery; the
// wiring's per-tab slot cancels superseded work and drops deliveries
// for closed tabs.
func (p *pageTab) load(desc pageDesc) {
	p.gen++
	gen := p.gen

	p.started = true
	p.refreshing = false
	p.refreshErr = nil
	p.loading = true
	p.delivered = false
	// Pagination between result pages keeps the results mode, so
	// the frontend pager stays mounted and the glass chip keeps
	// gliding; every other navigation shows loading.
	if !(p.keepResultsView && desc.kind == pageSearch && p.mode == modeResults) {
		p.mode = modeLoading
	}
	p.keepResultsView = false
	p.status = "Se încarcă de pe olx.ro…"
	p.statusKind = statusLoading
	p.err = nil
	p.meta = ""

	switch desc.kind {
	case pageSearch:
		p.prepareSearch(desc)
		p.status = "Se încarcă rezultatele de pe olx.ro…"
		if desc.query.Text != "" || desc.query.CategoryID != "" {
			p.fetch.SearchText(p.tabID, desc.query, func(d SearchDelivery) {
				p.applyDelivery(func() { p.deliverSearch(gen, desc, d) })
			})
		} else if desc.url != "" {
			// Restored history entry: only the URL survived, so the
			// wiring reverses it honestly into a query.
			p.fetch.SearchFromURL(p.tabID, desc.url, func(d SearchDelivery) {
				p.applyDelivery(func() { p.deliverSearch(gen, desc, d) })
			})
		} else {
			p.loading = false
			p.mode = modeResults
			p.notifyChanged()
			return
		}
	case pageListing:
		if desc.listing.Title != "" {
			p.status = "Se încarcă anunțul…"
		} else {
			p.status = "Se încarcă anunțul restabilit…"
		}
		p.fetch.OpenListingURL(p.tabID, desc.url, func(d ListingDelivery) {
			p.applyDelivery(func() { p.deliverListing(gen, desc, d) })
		})
	}
	p.notifyChanged()
}

// applyDelivery applies one fetch delivery under the hub lock.
func (p *pageTab) applyDelivery(apply func()) {
	p.hub.apply(apply)
}

// prepareSearch mirrors a search entry into the page's controls.
func (p *pageTab) prepareSearch(desc pageDesc) {
	if desc.query.Text != "" {
		p.queryText = desc.query.Text
	}
	if desc.query.Page > 0 {
		p.pageCurrent = desc.query.Page
	} // else: a URL-reversed restored entry; the page arrives with the delivery
}

// deliverSearch applies one search delivery, ignoring stale
// generations (called with the hub lock held).
func (p *pageTab) deliverSearch(gen int, desc pageDesc, d SearchDelivery) {
	if gen != p.gen {
		return // superseded by a newer request in this tab
	}
	p.loading = false
	p.err = nil
	if d.Err != nil {
		de := asDeliveryError(d.Err)
		p.mode = modeResults
		p.status = describeDeliveryError(de)
		p.statusKind = statusError
		p.err = de
		p.notifyChanged()
		return
	}
	r := d.Result
	p.mode = modeResults
	// The restored-URL path fetches through the wiring's URL reversal,
	// so desc.query is the zero value; the delivered result carries
	// the page actually shown.
	page := desc.query.Page
	if page <= 0 {
		page = r.Query.Page
	}
	if page <= 0 {
		page = 1
	}
	p.pageCurrent = page
	switch {
	case r.Empty():
		p.status = noResultsStatus
		p.statusKind = statusNeutral
	default:
		// The page position is the pagination row's job; this line is
		// the count alone.
		p.status = listingCount(len(r.Listings)) + "."
		p.statusKind = statusNeutral
	}

	// Filter form + category tree travel with the page (parsed from
	// the same body). The honest filter panel is rendered from it in M3.
	p.filters = d.Filters

	p.pageTotal = r.TotalPages
	p.pageHasNext = r.HasNext
	if r.Note != "" {
		// OLX's own honest message about the result set (e.g. extended
		// results after finding no direct match)
		p.status = r.Note
		p.statusKind = statusNeutral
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
		p.statusKind = statusCache
	} else {
		if b.Len() > 0 {
			b.WriteString(" · ")
		}
		fmt.Fprintf(&b, "preluat la %s", d.FetchedAt.Format("15:04:05"))
	}
	p.meta = strings.TrimSpace(b.String())
	p.results = r.Listings
	p.delivered = true

	// The parsed page URL is the canonical history entry.
	p.updateEntryURL(desc, r.PageURL)
	p.applyPendingScroll()
	p.notifyChanged()
}

// deliverListing applies one listing delivery (hub lock held).
func (p *pageTab) deliverListing(gen int, desc pageDesc, d ListingDelivery) {
	if gen != p.gen {
		return
	}
	p.loading = false
	p.err = nil
	if d.Err != nil {
		de := asDeliveryError(d.Err)
		p.mode = modeResults
		p.status = describeDeliveryError(de)
		p.statusKind = statusError
		p.err = de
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
	// already known about this ad until the account answers (M3+).
	if prev := p.detail; prev != nil && p.hasDet && prev.ID == dt.ID && prev.Favorited {
		dt.Favorited = true
	}
	p.detail = &dt
	p.hasDet = true
	p.mode = modeDetail
	p.hub.emitDetail(dt) // the history service snapshots favorited ads
	p.status = ""
	var b strings.Builder
	// OLX ad IDs start with "ID" (e.g. "IDl6YPl"); strip the prefix for the
	// label so it does not read "Anunț IDl6YPl" with the word glued to the ID.
	fmt.Fprintf(&b, "Anunț %s", strings.TrimPrefix(dt.ID, "ID"))
	if d.FromCache {
		fmt.Fprintf(&b, " · din cache, preluat la %s", fetchedLabel(d.FetchedAt))
		p.statusKind = statusCache
	} else {
		fmt.Fprintf(&b, " · preluat la %s", d.FetchedAt.Format("15:04:05"))
		p.statusKind = statusNeutral
	}
	p.meta = b.String()
	p.applyPendingScroll()
	p.notifyChanged()
}

// updateEntryURL records the canonical URL of a search page once it is
// known (the wiring builds it), then refreshes the workspace mirror.
func (p *pageTab) updateEntryURL(desc pageDesc, url string) {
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

// applyPendingScroll marks the offset to restore after the first
// successful delivery of a restored tab (the offset is clamped by the
// DOM to the freshly measured content, so it must be applied when the
// rows exist). The frontend applies it once per DeliverySeq.
func (p *pageTab) applyPendingScroll() {
	if p.pendingScroll != 0 {
		p.scroll = p.pendingScroll
		p.pendingScroll = 0
	}
}

// notifyChanged tells the hub that this tab's title/kind/history may
// have changed (strip label + persistence mirror + page event).
func (p *pageTab) notifyChanged() {
	p.hub.markDirty(p.tabID)
}

// busy reports a fetch in flight, shown as the tab's spinner.
func (p *pageTab) busy() bool { return p.loading || p.refreshing }

// --- title & kind (strip + persistence) ---

// title is the strip label: honest, derived from the tab's current
// history entry (not from the view mode — a failed detail fetch must
// not relabel the tab, the page is still that listing).
//
// A restored tab keeps its persisted strip title until first
// activation (pending != nil): before activation there is no derived
// state to rebuild the title from, and overwriting it with a generic
// "Căutare"/"Anunț" would publish a worse title into the workspace
// mirror on every save.
func (p *pageTab) title() string {
	if p.pending != nil && p.restoreTitle != "" {
		return p.restoreTitle
	}
	d := p.currentDesc()
	switch d.kind {
	case pageListing:
		if t := p.detailTitle(); p.mode == modeDetail && t != "" {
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

func (p *pageTab) detailTitle() string {
	if p.detail != nil {
		return p.detail.Title
	}
	return ""
}

// kind is the persistence kind of the tab's current page (its history
// entry; the fresh-tab default is "search").
func (p *pageTab) kind() string {
	if p.currentDesc().kind == pageListing {
		return KindListing
	}
	return KindSearch
}

// currentQuery returns the free-text of the page being shown.
func (p *pageTab) currentQuery() string {
	if p.histIdx >= 0 && p.histIdx < len(p.history) && p.history[p.histIdx].kind == pageSearch {
		return p.history[p.histIdx].query.Text
	}
	return p.queryText
}

// currentDesc returns the history entry the tab is on (zero value for
// a fresh tab).
func (p *pageTab) currentDesc() pageDesc {
	if p.histIdx >= 0 && p.histIdx < len(p.history) {
		return p.history[p.histIdx]
	}
	return pageDesc{}
}

// snapshotQuery returns the exact query of the current page for
// persistence, or nil for listing pages and fresh tabs.
func (p *pageTab) snapshotQuery() *models.SearchQuery {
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
func (p *pageTab) snapshotScroll() float32 {
	if p.pending != nil {
		return p.pendingScroll
	}
	return p.scroll
}

// pageState builds the serializable snapshot of this tab's page.
func (p *pageTab) pageState() PageState {
	return PageState{
		TabID:          p.tabID,
		Mode:           p.mode.String(),
		Status:         p.status,
		StatusKind:     p.statusKind.String(),
		Error:          p.err,
		Meta:           p.meta,
		Results:        p.results,
		Detail:         p.detail,
		Started:        p.started,
		Delivered:      p.delivered,
		Loading:        p.loading,
		Refreshing:     p.refreshing,
		QueryText:      p.queryText,
		CategoryID:     p.currentDesc().query.CategoryID,
		Filters:        p.filters,
		PageCurrent:    p.pageCurrent,
		PageTotal:      p.pageTotal,
		PageHasNext:    p.pageHasNext,
		DeliverySeq:    p.seq + p.gen,
		Scroll:         p.scroll,
		BackEnabled:    p.canBack(),
		ForwardEnabled: p.canForward(),
		PriceFrom:      priceFromOf(p.currentDesc().query),
		PriceTo:        priceToOf(p.currentDesc().query),
		FilterNote:     filterNoteOf(p.filters),
		Sort:           sortOf(p.currentDesc().query),
	}
}

// --- copy & small helpers (ported verbatim) ---

// noResultsStatus is the status copy of an empty delivery.
const noResultsStatus = "Niciun rezultat pentru această căutare."

// listingCount is the honest count phrase: Romanian pluralization is
// not optional copy (1 anunț / 2 anunțuri).
func listingCount(n int) string {
	if n == 1 {
		return "1 anunț"
	}
	return fmt.Sprintf("%d anunțuri", n)
}

// fetchedLabel is the time of day for today's fetches and carries the
// date for older, remembered ones.
func fetchedLabel(t time.Time) string {
	if y, m, d := time.Now().Date(); t.Year() == y && t.Month() == m && t.Day() == d {
		return t.Format("15:04:05")
	}
	return t.Format("02.01.2006, 15:04")
}

// asDeliveryError normalizes any error into the honest delivery error
// (mapClientError already produced *DeliveryError values; the
// defensive path keeps an unexpected raw error honest).
func asDeliveryError(err error) *DeliveryError {
	if err == nil {
		return &DeliveryError{Kind: ErrKindOther, Msg: "eroare necunoscută"}
	}
	if de, ok := err.(*DeliveryError); ok {
		return de
	}
	return &DeliveryError{Kind: ErrKindOther, Msg: err.Error()}
}

// describeDeliveryError describes any delivery failure for the user
// (the honest Romanian copy of the legacy UI, verbatim).
func describeDeliveryError(err *DeliveryError) string {
	if err == nil {
		return ""
	}
	switch err.Kind {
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
		return err.Msg
	}
	return "Cererea către olx.ro a eșuat: " + err.Msg
}

// listingURLFromText returns the canonical OLX ad URL when text is an
// ad link of the shape /d/oferta/<slug>-IDxxxx.html (the search field
// accepts pasted links); "" for anything else. The scheme is optional
// and the query/fragment are dropped: the canonical ad URL is the bare
// .html path, exactly what the parser produces for card links.
func listingURLFromText(text string) string {
	t := strings.TrimSpace(text)
	t = strings.Trim(t, "<>")
	t = strings.TrimSpace(t)
	if t == "" {
		return ""
	}
	low := strings.ToLower(t)
	if strings.HasPrefix(low, "olx.ro/") || strings.HasPrefix(low, "www.olx.ro/") {
		t = "https://" + t
	}
	u, err := url.Parse(t)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host != "www.olx.ro" && host != "olx.ro" {
		return ""
	}
	if !strings.Contains(u.Path, "/d/oferta/") {
		return ""
	}
	canonical := "https://" + u.Host + u.Path
	if listingIDFromURL(canonical) == "" {
		return ""
	}
	return canonical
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

// clampPage keeps a requested page within 1..models.MaxPage (the
// client refuses beyond that).
func clampPage(n int) int {
	if n < 1 {
		return 1
	}
	if n > models.MaxPage {
		return models.MaxPage
	}
	return n
}

// stripLabel shortens a strip label with an ellipsis.
func stripLabel(s string) string {
	const max = 24
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

// NewTabID returns a fresh stable tab identifier (random 12 hex
// characters, ULID-style plain string; uniqueness in one workspace is
// all the schema needs).
func NewTabID() string {
	var b [6]byte
	if _, err := crand.Read(b[:]); err != nil {
		return "tab-unknown"
	}
	return "tab" + hex.EncodeToString(b[:])
}
