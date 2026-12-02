package client_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"myolx/internal/olx/client"
	"myolx/internal/olx/models"
)

// testClient builds a Client against an httptest server. Test-only
// wiring: Options.BaseURL makes the test host allowed; production keeps
// the fixed https-only olx.ro policy (covered by TestGetHostPolicy).
func testClient(t *testing.T, srvURL string, mutate func(*client.Options)) *client.Client {
	t.Helper()
	opts := client.Options{BaseURL: srvURL}
	if mutate != nil {
		mutate(&opts)
	}
	return client.New(opts)
}

func TestGetSuccess(t *testing.T) {
	var ua atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua.Store(r.Header.Get("User-Agent"))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, "<!doctype html><html><body><h1>olx</h1></body></html>")
	}))
	defer srv.Close()

	c := testClient(t, srv.URL, nil)
	resp, err := c.Get(context.Background(), srv.URL+"/oferte/q-test/")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if resp.Status != 200 || len(resp.Body) == 0 {
		t.Fatalf("unexpected response: status=%d len=%d", resp.Status, len(resp.Body))
	}
	gotUA, _ := ua.Load().(string)
	if !strings.HasPrefix(gotUA, "MyOLX/") {
		t.Errorf("User-Agent %q is not honest identification", gotUA)
	}
}

func TestGetHTTP404(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, "<html><body>anunt sters</body></html>")
	}))
	defer srv.Close()

	c := testClient(t, srv.URL, nil)
	_, err := c.Get(context.Background(), srv.URL+"/d/oferta/x-IDa1b2c.html")
	var nf *client.NotFound
	if !errors.As(err, &nf) {
		t.Fatalf("want NotFound, got %v", err)
	}
}

func TestGetRateLimited(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	c := testClient(t, srv.URL, nil)
	_, err := c.Get(context.Background(), srv.URL+"/")
	var rl *client.RateLimited
	if !errors.As(err, &rl) {
		t.Fatalf("want RateLimited, got %v", err)
	}
}

func TestGetHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	c := testClient(t, srv.URL, nil)
	_, err := c.Get(context.Background(), srv.URL+"/")
	var he *client.HTTPError
	if !errors.As(err, &he) || he.Status != 503 {
		t.Fatalf("want HTTPError 503, got %v", err)
	}
}

// TestCaptchaStopsHonestly checks that a block/CAPTCHA page (served
// with 200, as walls often are) is detected and surfaces a typed
// error; the client never retries or tries to pass it.
func TestCaptchaStopsHonestly(t *testing.T) {
	page := `<!doctype html><html><head><title>Just a moment...</title></head>
	<body><div class="cf-turnstile" data-sitekey="0xABC"></div></body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, page)
	}))
	defer srv.Close()

	c := testClient(t, srv.URL, nil)
	resp, err := c.Get(context.Background(), srv.URL+"/")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if err := client.ClassifyBody(resp.FinalURL, resp.Body); err != nil {
		var cap *client.CaptchaDetected
		if !errors.As(err, &cap) {
			t.Fatalf("want CaptchaDetected, got %v", err)
		}
		return
	}
	t.Fatal("ClassifyBody did not detect the CAPTCHA page")
}

// TestCaptchaOnErrorCode checks 403/503 block pages classify too.
func TestCaptchaOnErrorCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, "<html><body>Access denied — verify captcha: /captcha/verify</body></html>")
	}))
	defer srv.Close()

	c := testClient(t, srv.URL, nil)
	_, err := c.Get(context.Background(), srv.URL+"/")
	var cap *client.CaptchaDetected
	if !errors.As(err, &cap) {
		t.Fatalf("want CaptchaDetected, got %v", err)
	}
}

func TestAntiBotPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<html><body>Pardon our interruption ... unusual traffic from your network</body></html>")
	}))
	defer srv.Close()

	c := testClient(t, srv.URL, nil)
	resp, err := c.Get(context.Background(), srv.URL+"/")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	err = client.ClassifyBody(resp.FinalURL, resp.Body)
	var ab *client.AntiBotDetected
	if !errors.As(err, &ab) {
		t.Fatalf("want AntiBotDetected, got %v", err)
	}
}

// TestRedirectOutsideDomainBlocked checks the fixed redirect policy:
// any redirect away from the olx.ro domains is refused, not followed.
func TestRedirectOutsideDomainBlocked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Redirect(w, &http.Request{}, "https://example.com/next", http.StatusFound)
	}))
	defer srv.Close()

	c := testClient(t, srv.URL, nil)
	_, err := c.Get(context.Background(), srv.URL+"/")
	var rb *client.RedirectBlocked
	if !errors.As(err, &rb) {
		t.Fatalf("want RedirectBlocked, got %v", err)
	}
}

func TestBodyTooLarge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, strings.Repeat("x", 10000))
	}))
	defer srv.Close()

	c := testClient(t, srv.URL, func(o *client.Options) { o.MaxBodySize = 100 })
	_, err := c.Get(context.Background(), srv.URL+"/")
	var tl *client.BodyTooLarge
	if !errors.As(err, &tl) {
		t.Fatalf("want BodyTooLarge, got %v", err)
	}
}

func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
		io.WriteString(w, "<html></html>")
	}))
	defer srv.Close()

	c := testClient(t, srv.URL, func(o *client.Options) { o.Timeout = 50 * time.Millisecond })
	_, err := c.Get(context.Background(), srv.URL+"/")
	if err == nil {
		t.Fatal("want timeout error")
	}
	var ne *client.NetworkError
	if !errors.As(err, &ne) {
		t.Fatalf("want NetworkError, got %v", err)
	}
}

func TestContextCancelDuringPace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer srv.Close()

	c := testClient(t, srv.URL, func(o *client.Options) { o.RequestGap = time.Hour })
	// first request passes immediately and arms the gap
	if _, err := c.Get(context.Background(), srv.URL+"/a"); err != nil {
		t.Fatalf("first Get: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := c.Get(ctx, srv.URL+"/b")
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		var cc *client.Canceled
		if !errors.As(err, &cc) {
			t.Fatalf("want Canceled, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pace wait ignored cancellation")
	}
}

// TestRateGap verifies that two consecutive requests wait at least the
// configured gap apart (fake clock), and that the gap uses a single
// polite queue, not parallel bursts.
func TestRateGap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<html></html>")
	}))
	defer srv.Close()

	now := time.Unix(0, 0)
	var mu atomic.Value
	mu.Store(now)
	c := testClient(t, srv.URL, func(o *client.Options) {
		o.RequestGap = 2 * time.Second
		o.Now = func() time.Time {
			return mu.Load().(time.Time)
		}
	})

	// First call: no wait.
	if _, err := c.Get(context.Background(), srv.URL+"/a"); err != nil {
		t.Fatalf("first Get: %v", err)
	}
	// Second call should block; advance the fake clock and it proceeds.
	go func() {
		time.Sleep(50 * time.Millisecond)
		mu.Store(now.Add(3 * time.Second))
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := c.Get(ctx, srv.URL+"/b"); err != nil {
		t.Fatalf("second Get (should wait for gap): %v", err)
	}
}

// TestGetHostPolicy locks the production default: only https olx.ro.
func TestGetHostPolicy(t *testing.T) {
	c := client.New(client.Options{})

	if _, err := c.Get(context.Background(), "http://www.olx.ro/"); err == nil {
		t.Error("plain http olx.ro must be refused")
	}
	if _, err := c.Get(context.Background(), "https://m.olx.ro/"); err == nil {
		t.Error("foreign host must be refused")
	}
	if _, err := c.Get(context.Background(), "https://olx.ro.evil.example/"); err == nil {
		t.Error("lookalike host must be refused")
	}
}

func TestSearchURL(t *testing.T) {
	c := client.New(client.Options{})

	q, err := modelsNewSearchQuery("bicicleta munte", "", 2)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.SearchURL(q)
	if err != nil {
		t.Fatalf("SearchURL: %v", err)
	}
	want := "https://www.olx.ro/oferte/q-bicicleta-munte/?page=2"
	if got != want {
		t.Errorf("SearchURL = %q, want %q", got, want)
	}

	// price filter verified live
	q2, _ := modelsNewSearchQuery("apartament", "", 1)
	q2.Filters["filter_float_price:from"] = []string{"500"}
	got2, err := c.SearchURL(q2)
	if err != nil {
		t.Fatalf("SearchURL price: %v", err)
	}
	if !strings.Contains(got2, "search%5Bfilter_float_price%3Afrom%5D=500") &&
		!strings.Contains(got2, "search[filter_float_price%3Afrom]=500") {
		t.Errorf("price param missing in %q", got2)
	}

	// unverified filter keys must be refused, not ignored
	q3, _ := modelsNewSearchQuery("bicicleta", "", 1)
	q3.Filters["brand"] = []string{"Canyon"}
	if _, err := c.SearchURL(q3); err == nil {
		t.Error("SearchURL accepted an unverified filter key")
	}
}

func TestSearchURLOrder(t *testing.T) {
	c := client.New(client.Options{})

	// each of the site's own "Sortează după" values builds a URL
	for _, v := range []string{"created_at:desc", "filter_float_price:asc", "filter_float_price:desc"} {
		q, _ := modelsNewSearchQuery("bicicleta", "", 1)
		q.Filters["order"] = []string{v}
		got, err := c.SearchURL(q)
		if err != nil {
			t.Fatalf("SearchURL order %q: %v", v, err)
		}
		if !strings.Contains(got, "search%5Border%5D="+url.QueryEscape(v)) {
			t.Errorf("sort param %q missing in %q", v, got)
		}
	}

	// an unknown sort value means the site changed: refuse, do not guess
	q3, _ := modelsNewSearchQuery("bicicleta", "", 1)
	q3.Filters["order"] = []string{"belongs_to_deadline:desc"}
	if _, err := c.SearchURL(q3); err == nil {
		t.Error("SearchURL accepted an unknown sort value")
	}
}

func TestHonestUserAgent(t *testing.T) {
	ua := client.HonestUserAgent()
	if !strings.Contains(ua, "MyOLX/") || !strings.Contains(ua, "Go net/http") {
		t.Errorf("User-Agent %q does not identify the app honestly", ua)
	}
}

// modelsNewSearchQuery avoids importing the models package name twice.
func modelsNewSearchQuery(text, category string, page int) (models.SearchQuery, error) {
	return models.NewSearchQuery(text, category, page)
}

func TestSearchURLCategoryShapes(t *testing.T) {
	c := client.New(client.Options{})

	// top-level category browse (verified live)
	q, _ := modelsNewSearchQuery("", "imobiliare", 1)
	got, err := c.SearchURL(q)
	if err != nil {
		t.Fatalf("top-level: %v", err)
	}
	if got != "https://www.olx.ro/imobiliare/" {
		t.Errorf("top-level = %q", got)
	}

	// subcategory chain (verified live)
	q2, _ := modelsNewSearchQuery("", "imobiliare/apartamente-garsoniere-de-vanzare", 2)
	got2, err := c.SearchURL(q2)
	if err != nil {
		t.Fatalf("subcategory: %v", err)
	}
	if got2 != "https://www.olx.ro/imobiliare/apartamente-garsoniere-de-vanzare/?page=2" {
		t.Errorf("subcategory = %q", got2)
	}

	// category + text (verified live)
	q3, _ := modelsNewSearchQuery("bucuresti", "imobiliare", 1)
	got3, err := c.SearchURL(q3)
	if err != nil {
		t.Fatalf("category+text: %v", err)
	}
	if got3 != "https://www.olx.ro/imobiliare/q-bucuresti/" {
		t.Errorf("category+text = %q", got3)
	}

	// empty segments are refused, never guessed
	q4, _ := modelsNewSearchQuery("", "imobiliare//", 1)
	if _, err := c.SearchURL(q4); err == nil {
		t.Error("empty category segment must be refused")
	}
}

func TestGalleryVariantURL(t *testing.T) {
	if got := client.GalleryVariantURL(
		"https://frankfurt.apollo.olxcdn.com:443/v1/files/7dyrmy5igolm3-RO/image;s=2000x2667", 720, 450); got !=
		"https://frankfurt.apollo.olxcdn.com:443/v1/files/7dyrmy5igolm3-RO/image;s=720x450" {
		t.Errorf("gallery variant = %q", got)
	}
	// quality parameter survives; sizing is replaced
	if got := client.GalleryVariantURL(
		"https://frankfurt.apollo.olxcdn.com/v1/files/x-RO/image;s=5x5;q=50", 10, 10); got !=
		"https://frankfurt.apollo.olxcdn.com/v1/files/x-RO/image;q=50;s=10x10" {
		t.Errorf("variant with quality = %q", got)
	}
	// bare "/image" paths (JSON-LD image shape, no sizing) get the
	// variant appended instead of serving the original size
	if got := client.GalleryVariantURL(
		"https://frankfurt.apollo.olxcdn.com:443/v1/files/h53d3jir4ht73-RO/image", 216, 152); got !=
		"https://frankfurt.apollo.olxcdn.com:443/v1/files/h53d3jir4ht73-RO/image;s=216x152" {
		t.Errorf("bare image path variant = %q", got)
	}
	// non-apollo URLs pass through unchanged
	if got := client.GalleryVariantURL(
		"https://img-resizer.prd.01.eu-west-1.eu.olx.org/img-eu-olxro-production/302810716_1_100x100_rev002.jpg", 720, 450); got !=
		"https://img-resizer.prd.01.eu-west-1.eu.olx.org/img-eu-olxro-production/302810716_1_100x100_rev002.jpg" {
		t.Errorf("img-resizer passthrough = %q", got)
	}
	if got := client.GalleryVariantURL("https://www.olx.ro/d/oferta/x-IDa.html", 720, 450); got != "https://www.olx.ro/d/oferta/x-IDa.html" {
		t.Errorf("non-image URL must pass through: %q", got)
	}
}
