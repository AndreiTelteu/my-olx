package appcore

// The OLX category tree as its own small fetch: the always-visible
// category picker needs the tree even on a fresh tab, before any
// search has delivered its page filters. The olx.ro homepage embeds
// the same prerendered state the search parser reads, so one cheap
// request (cached, like every other page) keeps the picker honest
// without a search round-trip.

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"olxnative/internal/cache"
	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
	"olxnative/internal/olx/parser"
)

// categoriesTTL is how long the in-memory category tree stays fresh.
// The tree changes at most a few times a year; the TTL only bounds a
// long-running app session, not correctness.
const categoriesTTL = 24 * time.Hour

// categoriesMemo is the process-wide cache of the parsed tree.
type categoriesMemo struct {
	mu       sync.Mutex
	cats     []models.CategoryInfo
	fetched  time.Time
	fetching bool
	// waiters are woken when the in-flight fetch lands (single-flight:
	// concurrent callers share one request instead of racing).
	waiters []chan categoriesResult
}

type categoriesResult struct {
	cats []models.CategoryInfo
	err  error
}

var memo categoriesMemo

// Categories returns the OLX category tree, fetching the homepage once
// per TTL window (single-flight). A failure returns the typed client
// error; the UI keeps the picker visible and reports honestly.
func (s *SearchService) Categories(ctx context.Context) ([]models.CategoryInfo, error) {
	memo.mu.Lock()
	if fresh := memo.serveFreshLocked(); fresh != nil {
		memo.mu.Unlock()
		return fresh, nil
	}
	if memo.fetching {
		// Share the in-flight fetch.
		ch := make(chan categoriesResult, 1)
		memo.waiters = append(memo.waiters, ch)
		memo.mu.Unlock()
		select {
		case r := <-ch:
			return r.cats, r.err
		case <-ctx.Done():
			return nil, mapClientError(ctx.Err())
		}
	}
	memo.fetching = true
	memo.mu.Unlock()

	cats, err := s.fetchCategories(ctx)

	memo.mu.Lock()
	memo.fetching = false
	if err == nil {
		memo.cats = cats
		memo.fetched = time.Now()
	} else {
		// A failure must not pin a broken state: the next caller
		// retries the fetch (rate limiting and anti-bot walls are
		// transient by design, never bypassed).
		memo.fetched = time.Time{}
	}
	waiters := memo.waiters
	memo.waiters = nil
	memo.mu.Unlock()

	res := categoriesResult{cats: cats, err: err}
	for _, ch := range waiters {
		ch <- res
	}
	if err != nil {
		return nil, err
	}
	return cats, nil
}

// serveFreshLocked returns the cached tree when it is still in TTL.
func (m *categoriesMemo) serveFreshLocked() []models.CategoryInfo {
	if m.fetched.IsZero() || time.Since(m.fetched) > categoriesTTL {
		return nil
	}
	return m.cats
}

// fetchCategories performs the homepage fetch + parse + cache use, the
// same recipe as fetchSearch but for the root page.
func (s *SearchService) fetchCategories(ctx context.Context) ([]models.CategoryInfo, error) {
	homeURL := s.client.RootURL()

	if e, ok := s.cache.Get(cacheKey(homeURL)); ok {
		var cc cachedCategories
		if jerr := json.Unmarshal(e.Value, &cc); jerr == nil && len(cc.Categories) > 0 {
			return cc.Categories, nil
		}
	}

	resp, err := s.client.Get(ctx, homeURL)
	if err != nil {
		return nil, mapClientError(err)
	}
	// Block pages are sometimes served with 200; classify the body.
	if berr := client.ClassifyBody(homeURL, resp.Body); berr != nil {
		slog.Warn("olx.ro block page served with 200", "url", homeURL, "err", berr)
		return nil, mapClientError(berr)
	}

	filters, ferr := parser.ParseFilters(resp.Body)
	if ferr != nil {
		return nil, &DeliveryError{
			Kind: ErrKindOther,
			Msg:  "Pagina principală are un format pe care aplicația nu îl recunoaște: " + ferr.Error(),
		}
	}
	if len(filters.Categories) == 0 {
		return nil, &DeliveryError{
			Kind: ErrKindOther,
			Msg:  "Pagina principală nu conține arborele de categorii.",
		}
	}

	if data, jerr := json.Marshal(cachedCategories{Categories: filters.Categories}); jerr == nil {
		s.cache.Set(cacheKey(homeURL), data, cache.Entry{
			FetchedAt: time.Now(),
			FinalURL:  resp.FinalURL,
			Status:    resp.Status,
		})
	}
	return filters.Categories, nil
}

// cachedCategories is what the TTL cache stores under the homepage URL.
type cachedCategories struct {
	Categories []models.CategoryInfo `json:"categories"`
}
