package appcore

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// homeWithState builds a minimal homepage whose prerendered state
// carries a two-root category tree, the shape parseCategories reads.
func homeWithState() string {
	list := `{"3":{"id":3,"name":"Imobiliare","normalizedName":"imobiliare","parentId":0},` +
		`"4":{"id":4,"name":"Auto, moto si ambarcatiuni","normalizedName":"auto-masini-moto-ambarcatiuni","parentId":0},` +
		`"10":{"id":10,"name":"Autoturisme","normalizedName":"autoturisme","parentId":5}}`
	// parentId 5 above is deliberate: id 5 is absent, so only the two
	// root categories form complete chains (10 keeps parentID=5 and is
	// still listed as a node).
	state := `{"categories":{"list":` + list + `,"counts":{"3":12}}}`
	escaped := strings.ReplaceAll(state, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	return `<!doctype html><html><body><script>` +
		`window.__PRERENDERED_STATE__="` + escaped + `";` +
		`</script></body></html>`
}

// resetCategoriesMemo isolates each test from the package-global memo.
func resetCategoriesMemo(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		memo.mu.Lock()
		defer memo.mu.Unlock()
		memo.cats = nil
		memo.fetched = time.Time{}
		memo.fetching = false
		memo.waiters = nil
	})
}

func TestCategories_FetchParseAndMemo(t *testing.T) {
	resetCategoriesMemo(t)
	var hits atomic.Int64
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(homeWithState()))
	})
	svc, _ := newTestService(t, handler)

	cats, err := svc.Categories(context.Background())
	if err != nil {
		t.Fatalf("Categories: %v", err)
	}
	if len(cats) != 3 {
		t.Fatalf("want 3 category nodes, got %d", len(cats))
	}
	if cats[0].ID != 3 || cats[0].Name != "Imobiliare" || cats[0].Slug != "imobiliare" {
		t.Fatalf("wrong first node: %+v", cats[0])
	}
	if cats[0].ListingCount != 12 {
		t.Fatalf("ListingCount not carried: %+v", cats[0])
	}

	// Second call within the TTL is served from the memo: no request.
	if _, err := svc.Categories(context.Background()); err != nil {
		t.Fatalf("second Categories: %v", err)
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("memo hit expected 1 request, got %d", got)
	}
}

func TestCategories_ErrorRetriesAndDoesNotPin(t *testing.T) {
	resetCategoriesMemo(t)
	var block atomic.Bool
	var hits atomic.Int64
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if block.Load() {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte("access denied"))
			return
		}
		w.Write([]byte(homeWithState()))
	})
	svc, _ := newTestService(t, handler)

	block.Store(true)
	if _, err := svc.Categories(context.Background()); err == nil {
		t.Fatal("expected an honest error for the block page")
	}
	// A failure must not pin the memo: the next call retries and, once
	// the wall is gone, succeeds.
	block.Store(false)
	cats, err := svc.Categories(context.Background())
	if err != nil {
		t.Fatalf("retry after block: %v", err)
	}
	if len(cats) == 0 {
		t.Fatal("retry returned no categories")
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("want 2 requests (failure + retry), got %d", got)
	}
}

func TestCategories_SingleFlight(t *testing.T) {
	resetCategoriesMemo(t)
	var hits atomic.Int64
	gate := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		<-gate // hold the first fetch while the second caller joins
		w.Write([]byte(homeWithState()))
	})
	svc, _ := newTestService(t, handler)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = svc.Categories(context.Background())
		}()
	}
	// Give both callers time to reach the fetch, then release it.
	time.Sleep(50 * time.Millisecond)
	close(gate)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %d: %v", i, err)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("single-flight expected 1 request, got %d", got)
	}
}
