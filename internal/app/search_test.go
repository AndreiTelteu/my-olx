package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"olxnative/internal/cache"
	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
	"olxnative/internal/ui"
)

// newTestService wires a searchService against an httptest server with
// a manual runner (the test drains the queue itself, standing in for
// the gogpu frame loop).
func newTestService(t *testing.T, handler http.Handler) (*searchService, *uiRunner, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	hc := client.New(client.Options{
		BaseURL:     srv.URL,
		RequestGap:  time.Millisecond, // tests do not need politeness delays
		MaxBodySize: 12 << 20,
	})
	runner := &uiRunner{}
	svc := newSearchService(hc, cache.New(), runner)
	t.Cleanup(func() {
		svc.stop()
		srv.Close()
	})
	return svc, runner, srv
}

// drainRunner flushes queued UI deliveries, standing in for the frame
// loop, and returns the number of deliveries executed.
func drainRunner(r *uiRunner) int {
	r.mu.Lock()
	n := len(r.queue)
	r.mu.Unlock()
	r.drain()
	return n
}

// waitQueued polls until the runner holds at least n queued closures
// (or the deadline passes) and then drains, returning how many ran.
func waitQueued(r *uiRunner, n int, deadline time.Duration) int {
	dl := time.Now().Add(deadline)
	for time.Now().Before(dl) {
		r.mu.Lock()
		pending := len(r.queue)
		r.mu.Unlock()
		if pending >= n {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	return drainRunner(r)
}

func testQuery(text string) models.SearchQuery {
	q, err := models.NewSearchQuery(text, "", 1)
	if err != nil {
		panic(err)
	}
	return q
}

// pageHTML builds a minimal listing page the parser accepts.
func pageHTML(titles ...string) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html><body><div data-testid="listing-grid">`)
	for i, t := range titles {
		b.WriteString(`<div data-testid="l-card" id="` + itoa(1000+i) + `">` +
			`<a data-testid="card-title-link" aria-label="` + t +
			`" href="/d/oferta/` + slug(t) + `-IDa1b2c` + itoa(i) + `.html">` +
			`<h4>` + t + `</h4></a>` +
			`<p data-testid="ad-price">` + itoa(100+i) + ` lei</p>` +
			`<p data-testid="location-date">Bucuresti - 27 noiembrie 2026</p>` +
			`</div>`)
	}
	b.WriteString(`</div></body></html>`)
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func slug(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.Join(strings.Fields(s), "-")), "ă", "a")
}

// TestSearchDeliveryThroughRunner checks the happy path end-to-end:
// worker fetch → parse → queued delivery → drained on the test's
// stand-in for the UI thread.
func TestSearchDeliveryThroughRunner(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	svc, runner, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("Bicicleta albastra", "Bicicleta rosie")))
	}))

	got := make(chan ui.SearchDelivery, 4)
	svc.SearchText("t1", testQuery("bicicleta"), func(d ui.SearchDelivery) { got <- d })
	if waitQueued(runner, 1, 2*time.Second) != 1 {
		t.Fatal("expected one delivery")
	}
	select {
	case d := <-got:
		if d.Err != nil {
			t.Fatalf("delivery error: %v", d.Err)
		}
		if d.Result == nil || len(d.Result.Listings) != 2 {
			t.Fatalf("unexpected result: %+v", d.Result)
		}
		if d.Result.Listings[0].Title != "Bicicleta albastra" {
			t.Errorf("title = %q", d.Result.Listings[0].Title)
		}
		if d.FromCache {
			t.Error("first fetch must not be labeled from cache")
		}
	default:
		t.Fatal("no delivery received")
	}
}

// TestSearchCacheHitAvoidsSecondRequest checks the bounded TTL cache
// short-circuits the network for the same URL.
func TestSearchCacheHitAvoidsSecondRequest(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	svc, runner, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("Bicicleta")))
	}))

	d1 := make(chan ui.SearchDelivery, 1)
	svc.SearchText("t1", testQuery("bicicleta"), func(d ui.SearchDelivery) { d1 <- d })
	waitQueued(runner, 1, 2*time.Second)
	<-d1

	d2 := make(chan ui.SearchDelivery, 1)
	svc.SearchText("t1", testQuery("bicicleta"), func(d ui.SearchDelivery) { d2 <- d })
	waitQueued(runner, 1, 2*time.Second)
	<-d2

	if n := muRequestCount(&mu, &requests); n != 1 {
		t.Errorf("server saw %d requests, want 1 (second must hit cache)", n)
	}
}

func muRequestCount(mu *sync.Mutex, n *int) int {
	mu.Lock()
	defer mu.Unlock()
	return *n
}

// TestSearchSupersededRequestCanceled checks that starting a new search
// cancels the previous one (the server observes the request context
// being canceled) and that the superseded delivery never reaches the UI.
func TestSearchSupersededRequestCanceled(t *testing.T) {
	release := make(chan struct{})
	var mu sync.Mutex
	slowFinishedWithLiveCtx := false
	svc, runner, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/oferte/q-slow/") {
			<-release // block until the test releases
			// client disconnects propagate to the server context with a
			// small delay; poll briefly before declaring it live
			for i := 0; i < 50; i++ {
				if r.Context().Err() != nil {
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			mu.Lock()
			slowFinishedWithLiveCtx = true
			mu.Unlock()
			return // the superseded request is not answered
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("X")))
	}))

	fast := make(chan ui.SearchDelivery, 2)
	svc.SearchText("t1", testQuery("slow"), func(d ui.SearchDelivery) { fast <- d })
	time.Sleep(20 * time.Millisecond)
	svc.SearchText("t1", testQuery("fast"), func(d ui.SearchDelivery) { fast <- d })

	close(release)
	// wait for the fast delivery (the only one allowed through)
	waitQueued(runner, 1, 2*time.Second)
	drainRunner(runner)
	time.Sleep(50 * time.Millisecond)
	drainRunner(runner)

	select {
	case d := <-fast:
		if d.Err != nil {
			t.Fatalf("fast delivery errored: %v", d.Err)
		}
		if d.Result == nil || len(d.Result.Listings) == 0 {
			t.Fatal("fast delivery without result")
		}
	default:
		t.Fatal("fast search never delivered")
	}

	mu.Lock()
	defer mu.Unlock()
	if slowFinishedWithLiveCtx {
		t.Error("slow request finished with a live context although it was superseded")
	}
}

// TestSearchErrorKinds maps server answers to honest UI error kinds.
func TestSearchErrorKinds(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		want    ui.DeliveryErrorKind
		wantErr bool
	}{
		{"rate limited", http.StatusTooManyRequests, "", ui.ErrKindRateLimit, false},
		{"not found", http.StatusNotFound, "anunt sters", ui.ErrKindNotFound, false},
		{"captcha 200", http.StatusOK, `<html><div data-sitekey="x"></div></html>`, ui.ErrKindCaptcha, false},
		{"server error", http.StatusInternalServerError, "oops", ui.ErrKindOther, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, runner, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			got := make(chan ui.SearchDelivery, 1)
			svc.SearchText("t1", testQuery("x"), func(d ui.SearchDelivery) { got <- d })
			waitQueued(runner, 1, 2*time.Second)
			select {
			case d := <-got:
				if d.Err == nil {
					t.Fatalf("want error, got delivery %+v", d)
				}
				de, ok := d.Err.(*ui.DeliveryError)
				if !ok {
					t.Fatalf("error %v is not *ui.DeliveryError", d.Err)
				}
				if de.Kind != tc.want {
					t.Errorf("kind = %d, want %d", de.Kind, tc.want)
				}
			default:
				t.Fatal("no delivery")
			}
		})
	}
}

// TestServiceStopCancelsPending checks stop() cancels in-flight work
// (the app exit path) without panicking or leaking the delivery.
func TestServiceStopCancelsPending(t *testing.T) {
	hold := make(chan struct{})
	svc, runner, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-hold
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("X")))
	}))

	svc.SearchText("t1", testQuery("x"), func(d ui.SearchDelivery) {})
	time.Sleep(20 * time.Millisecond)
	svc.stop()
	close(hold)
	time.Sleep(50 * time.Millisecond)
	if n := drainRunner(runner); n != 0 {
		t.Errorf("%d deliveries arrived after stop", n)
	}
}

// TestSearchDeliveryCarriesFilters pins stage-4b: the parsed public
// filter form and category tree travel with the search delivery (and
// survive the cache round trip), so the UI can render the honest
// filter panel without a second request.
func TestSearchDeliveryCarriesFilters(t *testing.T) {
	html := pageHTML("Bicicleta") +
		`<div data-testid="listing-filters">` +
		`<div data-testid="range-filter"><span class="SKhqU">Pret</span></div>` +
		`<div data-testid="multi-select-filter"><label class="SKhqU">Brand</label></div>` +
		`</div>`
	svc, runner, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(html))
	}))

	got := make(chan ui.SearchDelivery, 2)
	svc.SearchText("tabA", testQuery("bicicleta"), func(d ui.SearchDelivery) { got <- d })
	if waitQueued(runner, 1, 2*time.Second) != 1 {
		t.Fatal("expected one delivery")
	}
	d := <-got
	if d.Err != nil || d.Result == nil {
		t.Fatalf("delivery failed: %+v", d)
	}
	if d.Filters == nil {
		t.Fatal("delivery must carry the parsed filter form")
	}
	if len(d.Filters.Groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(d.Filters.Groups))
	}

	// the cached page delivers filters too (same envelope)
	svc.SearchText("tabA", testQuery("bicicleta"), func(d ui.SearchDelivery) { got <- d })
	if waitQueued(runner, 1, 2*time.Second) != 1 {
		t.Fatal("expected the cached delivery")
	}
	d2 := <-got
	if d2.Filters == nil || len(d2.Filters.Groups) != 2 {
		t.Fatalf("cached delivery lost the filters: %+v", d2)
	}
}
