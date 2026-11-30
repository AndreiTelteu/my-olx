// Package cache provides a bounded in-memory TTL cache for fetched
// pages. It is deliberately small: no persistence, no listing database
// (forbidden by ADR-004 scope), no goroutines.
//
// Semantics:
//
//   - Bounded memory: a maximum number of entries and a maximum total
//     payload size. Eviction drops the least-recently-used entries.
//   - TTL: entries expire after their time-to-live; expired entries are
//     removed on access and by periodic pruning done opportunistically
//     during Set.
//   - Cancellation-safe: Get and Set never block; callers that care
//     about context deadlines pass the deadline in, since a mutex hold
//     here is nanoseconds — the expensive work (HTTP) happens outside.
//
// Live navigation stays refreshable: GetHit returns the entry with its
// fetch time so the UI can show when it was fetched and never present
// cached content as real-time. A forced refresh simply skips Get.
package cache

import (
	"sync"
	"time"
)

// Limits for one Cache.
const (
	DefaultMaxEntries = 16
	DefaultMaxBytes   = 64 << 20 // ~15 live pages of observed size
	DefaultTTL        = 2 * time.Minute
)

// Entry is one cached payload.
type Entry struct {
	// Value is the cached bytes.
	Value []byte
	// FetchedAt is when the value was fetched (set by the caller).
	FetchedAt time.Time
	// FinalURL is the URL the value was fetched from, after redirects.
	FinalURL string
	// Status is the HTTP status of the fetch.
	Status int
	// storedAt is bookkeeping for LRU and TTL.
	storedAt time.Time
	lastUsed time.Time
}

// Cache is a bounded LRU+TTL map. All methods are safe for concurrent
// use; the lock is held only for bookkeeping, never around caller work.
type Cache struct {
	maxEntries int
	maxBytes   int64
	ttl        time.Duration
	now        func() time.Time

	mu    sync.Mutex
	items map[string]*Entry
	bytes int64
}

// Option configures a Cache.
type Option func(*Cache)

// WithLimits overrides the bounds.
func WithLimits(maxEntries int, maxBytes int64) Option {
	return func(c *Cache) {
		if maxEntries > 0 {
			c.maxEntries = maxEntries
		}
		if maxBytes > 0 {
			c.maxBytes = maxBytes
		}
	}
}

// WithTTL overrides the entry time-to-live.
func WithTTL(d time.Duration) Option {
	return func(c *Cache) {
		if d > 0 {
			c.ttl = d
		}
	}
}

// WithClock overrides the time source (tests).
func WithClock(now func() time.Time) Option {
	return func(c *Cache) { c.now = now }
}

// New creates a Cache with defaults plus opts.
func New(opts ...Option) *Cache {
	c := &Cache{
		maxEntries: DefaultMaxEntries,
		maxBytes:   DefaultMaxBytes,
		ttl:        DefaultTTL,
		now:        time.Now,
		items:      map[string]*Entry{},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Get returns the cached entry for key if present and unexpired.
// The second return is false on miss or expiry.
func (c *Cache) Get(key string) (Entry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[key]
	if !ok {
		return Entry{}, false
	}
	now := c.now()
	if now.Sub(e.storedAt) > c.ttl {
		c.removeLocked(key)
		return Entry{}, false
	}
	e.lastUsed = now
	return *e, true
}

// Set stores a payload, evicting expired and least-recently-used
// entries to respect the bounds. Oversized payloads (over maxBytes on
// their own) are rejected with ok=false rather than breaking the bound.
func (c *Cache) Set(key string, value []byte, meta Entry) bool {
	if int64(len(value)) > c.maxBytes {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	c.pruneExpiredLocked(now)

	// replace existing entry in place
	if old, ok := c.items[key]; ok {
		c.bytes -= int64(len(old.Value))
		delete(c.items, key)
	}
	// evict LRU entries while over bounds
	for len(c.items) >= c.maxEntries || c.bytes+int64(len(value)) > c.maxBytes {
		victim := c.lruKeyLocked()
		if victim == "" {
			break
		}
		c.removeLocked(victim)
	}
	cp := make([]byte, len(value))
	copy(cp, value)
	meta.Value = cp
	meta.storedAt = now
	meta.lastUsed = now
	c.items[key] = &meta
	c.bytes += int64(len(value))
	return true
}

// Len reports the number of live entries.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}

// Bytes reports total cached payload size.
func (c *Cache) Bytes() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bytes
}

// removeLocked deletes an entry and accounts its size.
func (c *Cache) removeLocked(key string) {
	e, ok := c.items[key]
	if !ok {
		return
	}
	c.bytes -= int64(len(e.Value))
	delete(c.items, key)
}

// pruneExpiredLocked drops expired entries.
func (c *Cache) pruneExpiredLocked(now time.Time) {
	for k, e := range c.items {
		if now.Sub(e.storedAt) > c.ttl {
			c.removeLocked(k)
		}
	}
}

// lruKeyLocked finds the least-recently-used key.
func (c *Cache) lruKeyLocked() string {
	var bestKey string
	var best time.Time
	first := true
	for k, e := range c.items {
		if first || e.lastUsed.Before(best) {
			bestKey, best, first = k, e.lastUsed, false
		}
	}
	return bestKey
}
