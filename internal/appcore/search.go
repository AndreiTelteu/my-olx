package appcore

// The fetch layer over internal/olx (client + parser) with the TTL
// cache and the per-tab slots. Ported from the legacy SearchService:
// the fetch bodies are verbatim; only the delivery seam changed —
// guarded deliveries call back into the hub directly (no UI thread).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"olxnative/internal/cache"
	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
	"olxnative/internal/olx/parser"
)

// tabFetch is the fetch contract the hub consumes. It matches the
// legacy TabWiring/PageMemory contract shape; the concrete production
// implementation is SearchService, tests may substitute fakes.
type tabFetch interface {
	// SearchText fetches one search result page for the tab.
	SearchText(tabID string, q models.SearchQuery, deliver func(SearchDelivery))
	// OpenListingURL fetches the detail page of one listing URL for
	// the tab (card clicks and restored listing tabs).
	OpenListingURL(tabID string, listingURL string, deliver func(ListingDelivery))
	// SearchFromURL fetches a search page derived from an OLX search
	// URL: restored tabs whose exact query was not persisted (URL-only
	// history entries). The reversal is honest about its losses.
	SearchFromURL(tabID string, rawURL string, deliver func(SearchDelivery))
	// CloseTab releases the tab's request slot: all in-flight work for
	// the tab is cancelled and its deliveries are dropped from then on.
	CloseTab(tabID string)
}

// pageMemoryWiring is the optional recall seam (ADR-009): a restored
// tab shows the remembered version at once, labeled with its fetch
// time, while a fresh one loads. Recall is synchronous and local
// (never HTTP).
type pageMemoryWiring interface {
	RememberedSearch(q models.SearchQuery, rawURL string) (SearchDelivery, bool)
	RememberedListing(listingURL string) (ListingDelivery, bool)
}

// spawnFn starts one worker goroutine (the host routes it through the
// crash reporter so a panicking fetch writes a report — ADR-008
// continuation). Nil means plain goroutines (tests).
type spawnFn func(name string, fn func())

// SearchService implements tabFetch and pageMemoryWiring over one
// HTTP client, the TTL cache and the per-tab slots.
//
// The cache stays shared between tabs (it is keyed by URL and holds
// immutable fetched pages); what is per-tab is the supersede/cancel
// semantics and the delivery guard.
type SearchService struct {
	client *client.Client
	cache  *cache.Cache
	slots  *slotSet
	// spawn starts worker goroutines; nil in tests (plain goroutines).
	spawn spawnFn
	// memory keeps pages across restarts; nil remembers nothing.
	Memory *PageMemory
}

func NewSearchService(c *client.Client, cc *cache.Cache) *SearchService {
	return &SearchService{client: c, cache: cc, slots: newSlotSet()}
}

// SetPageMemory wires the page memory (nil-safe).
func (s *SearchService) SetPageMemory(m *PageMemory) { s.Memory = m }

// setCrash routes worker goroutines through the crash reporter
// (nil-safe).
func (s *SearchService) SetCrash(r crashSpawner) {
	if r == nil {
		return
	}
	s.spawn = func(name string, fn func()) { r.Go(name, fn) }
}

// crashSpawner is the slice of the crash reporter the fetch layer
// needs (satisfied by *crash.Reporter).
type crashSpawner interface {
	Go(name string, fn func())
}

func (s *SearchService) goFetch(fn func()) {
	if s.spawn != nil {
		s.spawn("search-worker", fn)
		return
	}
	go fn()
}

// stop cancels all in-flight requests and the service context (app
// exit path).
func (s *SearchService) Stop() { s.slots.stop() }

// onCloseTab lets the tab-slot cancellation also release other per-tab
// resources (image slots in M3, wired by the host).
func (s *SearchService) SetOnCloseTab(fn func(tabID string)) {
	s.slots.setOnCloseTab(fn)
}

// SearchText implements tabFetch.
func (s *SearchService) SearchText(tabID string, q models.SearchQuery, deliver func(SearchDelivery)) {
	ctx, gen := s.slots.begin(tabID)
	s.goFetch(func() {
		d := s.fetchSearch(ctx, q)
		if ctx.Err() != nil {
			return // superseded or app exiting: no delivery at all
		}
		s.slots.deliver(tabID, gen, func() { deliver(d) })
	})
}

// SearchFromURL implements tabFetch: it reverses an OLX search URL
// into a query and fetches it.
func (s *SearchService) SearchFromURL(tabID string, rawURL string, deliver func(SearchDelivery)) {
	q, err := queryFromSearchURL(rawURL)
	if err != nil {
		d := SearchDelivery{Err: &DeliveryError{
			Kind: ErrKindOther,
			Msg:  "Istoricul acestei file conține un URL pe care aplicația nu îl poate reîncărca onest: " + err.Error(),
		}}
		// The URL reversal fails synchronously; arm the tab's slot so
		// the honest error is still delivered — a restored tab may
		// reach this path before any fetch ever ran (its slot does not
		// exist yet), and a dropped delivery would leave the tab
		// loading forever.
		gen := s.slots.arm(tabID)
		s.slots.deliver(tabID, gen, func() { deliver(d) })
		return
	}
	s.SearchText(tabID, *q, deliver)
}

// CloseTab releases the tab's request slot.
func (s *SearchService) CloseTab(tabID string) {
	s.slots.CloseTab(tabID)
}

// OpenListingURL implements tabFetch.
func (s *SearchService) OpenListingURL(tabID string, listingURL string, deliver func(ListingDelivery)) {
	ctx, gen := s.slots.begin(tabID)
	s.goFetch(func() {
		d := s.fetchListing(ctx, listingURL)
		if ctx.Err() != nil {
			return
		}
		s.slots.deliver(tabID, gen, func() { deliver(d) })
	})
}

// fetchSearch performs one search page fetch + parse + cache use.
func (s *SearchService) fetchSearch(ctx context.Context, q models.SearchQuery) SearchDelivery {
	deliverErr := func(err error) SearchDelivery {
		return SearchDelivery{Err: mapClientError(err)}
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
			return SearchDelivery{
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
			return SearchDelivery{} // superseded; dropped by ctx check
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
		return SearchDelivery{Err: &DeliveryError{
			Kind: ErrKindOther,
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
	s.Memory.save(rememberedPage{URL: searchURL, FetchedAt: fetched,
		Search: &cachedSearch{Result: res, Filters: filters}})

	return SearchDelivery{
		Result:    &res,
		Filters:   filters,
		FetchedAt: fetched,
	}
}

// fetchListing performs one detail page fetch + parse + cache use.
func (s *SearchService) fetchListing(ctx context.Context, listingURL string) ListingDelivery {
	if e, ok := s.cache.Get(cacheKey(listingURL)); ok {
		var d models.ListingDetail
		if jerr := json.Unmarshal(e.Value, &d); jerr == nil {
			return ListingDelivery{
				Detail:    &d,
				FetchedAt: e.FetchedAt,
				FromCache: true,
			}
		}
	}

	resp, err := s.client.Get(ctx, listingURL)
	if err != nil {
		if ctx.Err() != nil {
			return ListingDelivery{}
		}
		return ListingDelivery{Err: mapClientError(err)}
	}
	if berr := client.ClassifyBody(listingURL, resp.Body); berr != nil {
		return ListingDelivery{Err: mapClientError(berr)}
	}

	detail, perr := parser.ParseDetail(resp.Body, resp.FinalURL)
	if perr != nil {
		return ListingDelivery{Err: &DeliveryError{
			Kind: ErrKindOther,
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
	s.Memory.save(rememberedPage{URL: listingURL, FetchedAt: fetched, Listing: &detail})

	return ListingDelivery{
		Detail:    &detail,
		FetchedAt: fetched,
	}
}

// RememberedSearch implements pageMemoryWiring: the stored version of
// a search page, by its query or (URL-only history entries) its URL.
func (s *SearchService) RememberedSearch(q models.SearchQuery, rawURL string) (SearchDelivery, bool) {
	if q.Text == "" && q.CategoryID == "" {
		reversed, err := queryFromSearchURL(rawURL)
		if err != nil {
			return SearchDelivery{}, false
		}
		q = *reversed
	}
	searchURL, err := s.client.SearchURL(q)
	if err != nil {
		return SearchDelivery{}, false
	}
	p, ok := s.Memory.load(searchURL)
	if !ok || p.Search == nil {
		return SearchDelivery{}, false
	}
	return SearchDelivery{Result: &p.Search.Result, Filters: p.Search.Filters,
		FetchedAt: p.FetchedAt, FromCache: true}, true
}

// RememberedListing implements pageMemoryWiring for one listing page.
func (s *SearchService) RememberedListing(listingURL string) (ListingDelivery, bool) {
	p, ok := s.Memory.load(listingURL)
	if !ok || p.Listing == nil {
		return ListingDelivery{}, false
	}
	return ListingDelivery{Detail: p.Listing, FetchedAt: p.FetchedAt, FromCache: true}, true
}

// queryFromSearchURL reverses an olx.ro search URL into a SearchQuery.
// The q-slug is one-way (diacritics and punctuation are lost); the
// reversal is honest about that: the re-fetched page may differ from
// the original query text, but the URL is the source of truth.
// Category pages (verified live shapes) reverse into the slug chain:
// /<a>/q-<text>/, /<a>/<b>/q-<text>/, /<a>/<b>/.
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

// mapClientError translates typed client errors into the honest
// delivery error kinds. The frontend never imports
// internal/olx/client.
func mapClientError(err error) error {
	var captcha *client.CaptchaDetected
	var antibot *client.AntiBotDetected
	var rl *client.RateLimited
	var nf *client.NotFound

	switch {
	case errors.As(err, &captcha):
		return &DeliveryError{Kind: ErrKindCaptcha, Msg: captcha.Error()}
	case errors.As(err, &antibot):
		return &DeliveryError{Kind: ErrKindAntiBot, Msg: antibot.Error()}
	case errors.As(err, &rl):
		return &DeliveryError{Kind: ErrKindRateLimit, Msg: rl.Error()}
	case errors.As(err, &nf):
		return &DeliveryError{Kind: ErrKindNotFound, Msg: nf.Error()}
	}
	return &DeliveryError{Kind: ErrKindOther, Msg: err.Error()}
}

// cacheKey namespaces cache entries by URL.
func cacheKey(url string) string { return fmt.Sprintf("page:%s", url) }

// cachedSearch is the cache envelope of one search page: the parsed
// result plus the page's public filter form. The cache and the page
// memory are process-local or disposable files, so the envelope shape
// can change between versions safely.
type cachedSearch struct {
	Result  models.SearchResult   `json:"result"`
	Filters *models.SearchFilters `json:"filters,omitempty"`
}

// compile-time proof the service satisfies the core contracts.
var (
	_ tabFetch         = (*SearchService)(nil)
	_ pageMemoryWiring = (*SearchService)(nil)
)
