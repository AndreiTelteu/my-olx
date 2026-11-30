package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"olxnative/internal/cache"
	"olxnative/internal/crash"
	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
	"olxnative/internal/olx/parser"
	"olxnative/internal/ui"
)

// uiRunner marshals closures onto the gogpu UI thread. Worker
// goroutines call RunOnUI; the callback registered with gogpu's
// OnUpdate drains the queue inside the frame loop, so every delivered
// function runs on the OS main thread with the widget tree idle.
type uiRunner struct {
	mu    sync.Mutex
	queue []func()
	// wake is called after each enqueue so the frame loop spins even
	// when the app was idle.
	wake func()
}

func (r *uiRunner) RunOnUI(f func()) {
	if f == nil {
		return
	}
	r.mu.Lock()
	r.queue = append(r.queue, f)
	r.mu.Unlock()
	if r.wake != nil {
		r.wake()
	}
}

// drain executes and clears the pending queue. Called only from the
// gogpu frame loop (UI thread).
func (r *uiRunner) drain() {
	for {
		r.mu.Lock()
		if len(r.queue) == 0 {
			r.mu.Unlock()
			return
		}
		batch := r.queue
		r.queue = nil
		r.mu.Unlock()
		for _, f := range batch {
			f()
		}
	}
}

// tabSlot is one tab's request slot inside the searchService. Stage 4a
// supersedes the single global slot: every tab owns its own
// cancellation context, so opening a page in one tab never cancels an
// in-flight request of another tab, and closing a tab cancels all of
// its own work.
type tabSlot struct {
	gen    int
	closed bool
	cancel context.CancelFunc
}

// searchService implements ui.TabWiring: it owns the HTTP client, the
// TTL cache and the per-tab request contexts, and delivers parsed
// results to the UI thread. The UI never sees HTTP.
//
// The cache stays shared between tabs (it is keyed by URL and holds
// immutable fetched pages); what is per-tab is the supersede/cancel
// semantics and the delivery guard below.
type searchService struct {
	client *client.Client
	cache  *cache.Cache
	runner *uiRunner
	// crash writes a crash report if a worker goroutine panics; nil in
	// tests (plain goroutines).
	crash *crash.Reporter
	// memory keeps pages across restarts; nil remembers nothing.
	memory *pageMemory
	// ctx is the app-lifetime context; every request derives from it.
	ctx    context.Context
	cancel context.CancelFunc

	mu           sync.Mutex
	slots        map[string]*tabSlot
	onCloseTabFn func(tabID string)
}

func newSearchService(c *client.Client, cc *cache.Cache, runner *uiRunner) *searchService {
	ctx, cancel := context.WithCancel(context.Background())
	return &searchService{client: c, cache: cc, runner: runner, ctx: ctx, cancel: cancel, slots: map[string]*tabSlot{}}
}

// setCrash wires the crash reporter (nil-safe: tests use plain
// goroutines).
func (s *searchService) setCrash(r *crash.Reporter) { s.crash = r }

// goFetch starts one worker goroutine through the crash reporter when
// one is wired.
func (s *searchService) goFetch(fn func()) {
	if s.crash != nil {
		s.crash.Go("search-worker", fn)
		return
	}
	go fn()
}

// stop cancels all in-flight requests and the service context (app
// exit path).
func (s *searchService) stop() {
	s.mu.Lock()
	for _, sl := range s.slots {
		sl.cancel()
	}
	s.slots = map[string]*tabSlot{}
	s.mu.Unlock()
	s.cancel()
}

// begin cancels the tab's previous request and arms a fresh one. It
// returns the new request context (derived from the app-lifetime
// context) and the delivery generation used by the guard.
func (s *searchService) begin(tabID string) (context.Context, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl := s.slots[tabID]
	if sl == nil {
		sl = &tabSlot{}
		s.slots[tabID] = sl
	}
	if sl.cancel != nil {
		sl.cancel() // supersede the tab's previous request
	}
	sl.gen++
	ctx, cancel := context.WithCancel(s.ctx)
	sl.cancel = cancel
	return ctx, sl.gen
}

// CloseTab releases a tab's slot: all in-flight work for the tab is
// cancelled and its deliveries are dropped from then on (ui.TabWiring).
// The image wiring for the tab is closed through the wired hook so a
// closed tab's image deliveries are dropped too.
func (s *searchService) CloseTab(tabID string) {
	s.mu.Lock()
	sl := s.slots[tabID]
	delete(s.slots, tabID)
	hook := s.onCloseTabFn
	s.mu.Unlock()
	if sl != nil {
		sl.cancel()
	}
	if hook != nil {
		hook(tabID)
	}
}

// deliverable reports (on the UI thread) whether a delivery from
// generation gen of tabID may still reach the UI. Closed tabs and
// superseded generations are dropped here — the second line of defense
// after context cancellation, covering fetches that completed just as
// the tab closed or was superseded.
func (s *searchService) deliverable(tabID string, gen int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl := s.slots[tabID]
	return sl != nil && !sl.closed && sl.gen == gen
}

// deliver queues one guarded delivery: the closure runs on the UI
// thread only when its tab is still open and its generation is current.
func (s *searchService) deliver(tabID string, gen int, d func()) {
	s.runner.RunOnUI(func() {
		if !s.deliverable(tabID, gen) {
			slog.Debug("delivery dropped (tab closed or superseded)", "tab", tabID, "gen", gen)
			return
		}
		d()
	})
}

// SearchText implements ui.TabWiring.
func (s *searchService) SearchText(tabID string, q models.SearchQuery, deliver func(ui.SearchDelivery)) {
	ctx, gen := s.begin(tabID)
	s.goFetch(func() {
		d := s.fetchSearch(ctx, q)
		if ctx.Err() != nil {
			return // superseded or app exiting: no delivery at all
		}
		s.deliver(tabID, gen, func() { deliver(d) })
	})
}

// SearchFromURL implements ui.TabWiring: it reverses an OLX search URL
// into a query and fetches it. Used by restored tabs whose exact query
// was not persisted (schema v1 documents): the reversal drops
// diacritics and punctuation (the q-slug is one-way), which is reported
// here honestly instead of guessed.
func (s *searchService) SearchFromURL(tabID string, rawURL string, deliver func(ui.SearchDelivery)) {
	q, err := queryFromSearchURL(rawURL)
	if err != nil {
		d := ui.SearchDelivery{Err: &ui.DeliveryError{
			Kind: ui.ErrKindOther,
			Msg:  "Istoricul acestei file conține un URL pe care aplicația nu îl poate reîncărca onest: " + err.Error(),
		}}
		// The URL reversal fails synchronously; arm the tab's slot so the
		// honest error is still delivered — a restored tab may reach this
		// path before any fetch ever ran (its slot does not exist yet),
		// and a dropped delivery would leave the tab loading forever.
		_, gen := s.begin(tabID)
		s.deliver(tabID, gen, func() { deliver(d) })
		return
	}
	s.SearchText(tabID, *q, deliver)
}

// OpenListingURL implements ui.TabWiring.
func (s *searchService) OpenListingURL(tabID string, listingURL string, deliver func(ui.ListingDelivery)) {
	ctx, gen := s.begin(tabID)
	s.goFetch(func() {
		d := s.fetchListing(ctx, listingURL)
		if ctx.Err() != nil {
			return
		}
		s.deliver(tabID, gen, func() { deliver(d) })
	})
}

// fetchSearch performs one search page fetch + parse + cache use.
func (s *searchService) fetchSearch(ctx context.Context, q models.SearchQuery) ui.SearchDelivery {
	deliverErr := func(err error) ui.SearchDelivery {
		return ui.SearchDelivery{Err: mapClientError(err)}
	}

	searchURL, err := s.client.SearchURL(q)
	if err != nil {
		return deliverErr(err)
	}

	// cache first: a hit avoids a request entirely. The hit is
	// labeled FromCache so the UI never presents it as real-time.
	if e, ok := s.cache.Get(cacheKey(searchURL)); ok {
		var cs cachedSearch
		if jerr := json.Unmarshal(e.Value, &cs); jerr == nil {
			slog.Debug("search served from cache", "url", searchURL, "fetched_at", e.FetchedAt)
			return ui.SearchDelivery{
				Result:    &cs.Result,
				Filters:   cs.Filters,
				FetchedAt: e.FetchedAt,
				FromCache: true,
			}
		}
	}

	resp, err := s.client.Get(ctx, searchURL)
	if err != nil {
		if ctx.Err() != nil {
			return ui.SearchDelivery{} // superseded; dropped by ctx check
		}
		return deliverErr(err)
	}
	// Block pages are sometimes served with 200; classify the body.
	if berr := client.ClassifyBody(searchURL, resp.Body); berr != nil {
		slog.Warn("olx.ro block page served with 200", "url", searchURL, "err", berr)
		return deliverErr(berr)
	}

	res, perr := parser.ParseSearch(resp.Body, resp.FinalURL)
	if perr != nil {
		return ui.SearchDelivery{Err: &ui.DeliveryError{
			Kind: ui.ErrKindOther,
			Msg:  "Pagina de rezultate are un format pe care aplicația nu îl recunoaște: " + perr.Error(),
		}}
	}

	// The page's public filter form and category tree are parsed from
	// the same body (cheap, no second request) and travel with the
	// delivery so the UI can render the honest filter panel.
	var filters *models.SearchFilters
	if f, ferr := parser.ParseFilters(resp.Body); ferr == nil {
		filters = &f
	}

	if data, jerr := json.Marshal(cachedSearch{Result: res, Filters: filters}); jerr == nil {
		s.cache.Set(cacheKey(searchURL), data, cache.Entry{
			FetchedAt: time.Now(),
			FinalURL:  resp.FinalURL,
			Status:    resp.Status,
		})
	}

	fetched := time.Now()
	s.memory.save(rememberedPage{URL: searchURL, FetchedAt: fetched,
		Search: &cachedSearch{Result: res, Filters: filters}})

	return ui.SearchDelivery{
		Result:    &res,
		Filters:   filters,
		FetchedAt: fetched,
	}
}

// fetchListing performs one detail page fetch + parse + cache use.
func (s *searchService) fetchListing(ctx context.Context, listingURL string) ui.ListingDelivery {
	if e, ok := s.cache.Get(cacheKey(listingURL)); ok {
		var d models.ListingDetail
		if jerr := json.Unmarshal(e.Value, &d); jerr == nil {
			return ui.ListingDelivery{
				Detail:    &d,
				FetchedAt: e.FetchedAt,
				FromCache: true,
			}
		}
	}

	resp, err := s.client.Get(ctx, listingURL)
	if err != nil {
		if ctx.Err() != nil {
			return ui.ListingDelivery{}
		}
		return ui.ListingDelivery{Err: mapClientError(err)}
	}
	if berr := client.ClassifyBody(listingURL, resp.Body); berr != nil {
		return ui.ListingDelivery{Err: mapClientError(berr)}
	}

	detail, perr := parser.ParseDetail(resp.Body, resp.FinalURL)
	if perr != nil {
		return ui.ListingDelivery{Err: &ui.DeliveryError{
			Kind: ui.ErrKindOther,
			Msg:  "Pagina anunțului are un format pe care aplicația nu îl recunoaște: " + perr.Error(),
		}}
	}

	if data, jerr := json.Marshal(detail); jerr == nil {
		s.cache.Set(cacheKey(listingURL), data, cache.Entry{
			FetchedAt: time.Now(),
			FinalURL:  resp.FinalURL,
			Status:    resp.Status,
		})
	}

	fetched := time.Now()
	s.memory.save(rememberedPage{URL: listingURL, FetchedAt: fetched, Listing: &detail})

	return ui.ListingDelivery{
		Detail:    &detail,
		FetchedAt: fetched,
	}
}

// RememberedSearch implements ui.PageMemory: the stored version of a
// search page, by its query or (URL-only history entries) its URL.
func (s *searchService) RememberedSearch(q models.SearchQuery, rawURL string) (ui.SearchDelivery, bool) {
	if q.Text == "" && q.CategoryID == "" {
		reversed, err := queryFromSearchURL(rawURL)
		if err != nil {
			return ui.SearchDelivery{}, false
		}
		q = *reversed
	}
	searchURL, err := s.client.SearchURL(q)
	if err != nil {
		return ui.SearchDelivery{}, false
	}
	p, ok := s.memory.load(searchURL)
	if !ok || p.Search == nil {
		return ui.SearchDelivery{}, false
	}
	return ui.SearchDelivery{Result: &p.Search.Result, Filters: p.Search.Filters,
		FetchedAt: p.FetchedAt, FromCache: true}, true
}

// RememberedListing implements ui.PageMemory for one listing page.
func (s *searchService) RememberedListing(listingURL string) (ui.ListingDelivery, bool) {
	p, ok := s.memory.load(listingURL)
	if !ok || p.Listing == nil {
		return ui.ListingDelivery{}, false
	}
	return ui.ListingDelivery{Detail: p.Listing, FetchedAt: p.FetchedAt, FromCache: true}, true
}

// queryFromSearchURL reverses an olx.ro search URL into a SearchQuery.
// The q-slug is one-way (diacritics and punctuation are lost); the
// reversal is honest about that: the re-fetched page may differ from
// the original query text, but the URL is the source of truth.
// Category pages (stage 4b, verified live shapes) reverse into the
// slug chain: /<a>/q-<text>/, /<a>/<b>/q-<text>/, /<a>/<b>/.
func queryFromSearchURL(rawURL string) (*models.SearchQuery, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	path := strings.TrimSuffix(u.Path, "/")
	page := 1
	if u.Query().Get("page") != "" {
		var p int
		if _, perr := fmt.Sscanf(u.Query().Get("page"), "%d", &p); perr == nil && p >= 1 && p <= models.MaxPage {
			page = p
		}
	}
	// "/<chain>/q-<slug>" (the chain may be empty for /oferte/) ->
	// free-text search, optionally scoped to a category
	if i := strings.Index(path, "/q-"); i >= 0 {
		slug := path[i+3:]
		if slug == "" {
			return nil, fmt.Errorf("empty search slug in %q", rawURL)
		}
		text := strings.ReplaceAll(slug, "-", " ")
		cat := strings.TrimPrefix(strings.TrimSuffix(path[:i], "/"), "/oferte")
		if cat == "oferte" {
			cat = ""
		}
		q, qerr := models.NewSearchQuery(text, cat, page)
		if qerr != nil {
			return nil, qerr
		}
		return &q, nil
	}
	// "/<a>/<b>[/...]" -> category browse (no free text). The URL
	// shapes verified live are one to two segments deep; deeper chains
	// reverse the same way. Navigation/detail/favorites paths are not
	// search URLs and are refused.
	segs := nonEmpty(strings.Split(path, "/"))
	if len(segs) >= 1 && len(segs) <= 4 &&
		segs[0] != "oferte" && segs[0] != "d" && segs[0] != "anunturi-salvate" &&
		!strings.HasPrefix(segs[0], "q-") {
		chain := strings.Join(segs, "/")
		q, qerr := models.NewSearchQuery("", chain, page)
		if qerr != nil {
			return nil, qerr
		}
		return &q, nil
	}
	return nil, fmt.Errorf("not a recognized olx.ro search URL")
}

// nonEmpty drops empty segments (leading/trailing slashes).
func nonEmpty(segs []string) []string {
	var out []string
	for _, s := range segs {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// mapClientError translates typed client errors into the honest UI
// error kinds. The UI never imports internal/olx/client.
func mapClientError(err error) error {
	var captcha *client.CaptchaDetected
	var antibot *client.AntiBotDetected
	var rl *client.RateLimited
	var nf *client.NotFound

	switch {
	case errors.As(err, &captcha):
		return &ui.DeliveryError{Kind: ui.ErrKindCaptcha, Msg: captcha.Error()}
	case errors.As(err, &antibot):
		return &ui.DeliveryError{Kind: ui.ErrKindAntiBot, Msg: antibot.Error()}
	case errors.As(err, &rl):
		return &ui.DeliveryError{Kind: ui.ErrKindRateLimit, Msg: rl.Error()}
	case errors.As(err, &nf):
		return &ui.DeliveryError{Kind: ui.ErrKindNotFound, Msg: nf.Error()}
	}
	return &ui.DeliveryError{Kind: ui.ErrKindOther, Msg: err.Error()}
}

// cacheKey namespaces cache entries by URL.
func cacheKey(url string) string { return fmt.Sprintf("page:%s", url) }

// cachedSearch is the cache envelope of one search page: the parsed
// result plus the page's public filter form (the stage-4b filter and
// category UI is built from it). The memory cache is process-local,
// so the envelope shape can change between versions safely.
type cachedSearch struct {
	Result  models.SearchResult   `json:"result"`
	Filters *models.SearchFilters `json:"filters,omitempty"`
}

// onCloseTab lets the tab-slot cancellation also drop image
// deliveries for the tab (wired by Run: search slot + image slots
// close together).
func (s *searchService) onCloseTab(fn func(tabID string)) {
	s.onCloseTabFn = fn
}

// compile-time proof the service satisfies the UI contract.
var (
	_ ui.TabWiring  = (*searchService)(nil)
	_ ui.PageMemory = (*searchService)(nil)
)
