package cache_test

import (
	"sync"
	"testing"
	"time"

	"olxnative/internal/cache"
)

func TestSetGet(t *testing.T) {
	c := cache.New()
	if !c.Set("k", []byte("v"), cache.Entry{FinalURL: "https://www.olx.ro/x", Status: 200}) {
		t.Fatal("Set rejected a normal payload")
	}
	e, ok := c.Get("k")
	if !ok || string(e.Value) != "v" || e.FinalURL != "https://www.olx.ro/x" {
		t.Fatalf("Get = %+v ok=%v", e, ok)
	}
	if c.Len() != 1 || c.Bytes() != 1 {
		t.Errorf("Len=%d Bytes=%d", c.Len(), c.Bytes())
	}
}

func TestTTLExpiry(t *testing.T) {
	now := time.Unix(0, 0)
	c := cache.New(cache.WithClock(func() time.Time { return now }), cache.WithTTL(time.Minute))
	c.Set("k", []byte("v"), cache.Entry{})

	now = now.Add(90 * time.Second)
	if _, ok := c.Get("k"); ok {
		t.Fatal("entry survived its TTL")
	}
	if c.Len() != 0 {
		t.Errorf("expired entry not removed, Len=%d", c.Len())
	}
}

func TestLRUEviction(t *testing.T) {
	now := time.Unix(0, 0)
	c := cache.New(
		cache.WithClock(func() time.Time { return now }),
		cache.WithLimits(2, 1<<20),
	)
	c.Set("a", []byte("1"), cache.Entry{})
	now = now.Add(time.Second)
	c.Set("b", []byte("2"), cache.Entry{})
	now = now.Add(time.Second)
	c.Get("a") // touch a; b becomes LRU
	now = now.Add(time.Second)
	c.Set("c", []byte("3"), cache.Entry{})

	if _, ok := c.Get("b"); ok {
		t.Error("b should have been evicted as LRU")
	}
	if _, ok := c.Get("a"); !ok {
		t.Error("a should have survived (recently used)")
	}
	if _, ok := c.Get("c"); !ok {
		t.Error("c should have survived (freshly set)")
	}
}

func TestByteBoundEvictsEverythingWhenNeeded(t *testing.T) {
	c := cache.New(cache.WithLimits(10, 100))
	for i := 0; i < 10; i++ {
		key := string(rune('a' + i))
		if !c.Set(key, make([]byte, 20), cache.Entry{}) {
			t.Fatalf("Set %q rejected", key)
		}
	}
	if c.Bytes() > 100 {
		t.Errorf("byte bound violated: %d", c.Bytes())
	}
	if c.Len() > 10 {
		t.Errorf("entry bound violated: %d", c.Len())
	}
}

func TestOversizedRejected(t *testing.T) {
	c := cache.New(cache.WithLimits(10, 100))
	if c.Set("big", make([]byte, 200), cache.Entry{}) {
		t.Error("oversized payload accepted")
	}
	if c.Len() != 0 {
		t.Error("oversized payload stored")
	}
}

func TestConcurrentUse(t *testing.T) {
	c := cache.New()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			key := string(rune('a' + i))
			for j := 0; j < 100; j++ {
				c.Set(key, []byte(key), cache.Entry{})
				c.Get(key)
			}
		}(i)
	}
	wg.Wait()
}

// TestStaleNeverFresh documents the contract the UI relies on: a cached
// hit always carries its fetch time, so callers can present it honestly
// (and a refresh bypasses Get entirely).
func TestStaleNeverFresh(t *testing.T) {
	now := time.Unix(1000, 0)
	c := cache.New(cache.WithClock(func() time.Time { return now }))
	fetchedAt := time.Unix(900, 0)
	c.Set("page", []byte("html"), cache.Entry{FetchedAt: fetchedAt})
	e, ok := c.Get("page")
	if !ok {
		t.Fatal("miss")
	}
	if e.FetchedAt != fetchedAt {
		t.Errorf("FetchedAt = %v, want %v", e.FetchedAt, fetchedAt)
	}
}
