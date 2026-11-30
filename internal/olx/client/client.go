// Package client fetches public olx.ro HTML pages over HTTP.
//
// Design rules (AGENTS.md, ADR-002):
//
//   - It is an ordinary, polite HTTP client: it identifies itself
//     honestly, waits between requests, follows no evasive tricks and
//     never bypasses CAPTCHA or anti-bot walls. When OLX answers with a
//     block page, it stops and reports it.
//   - The UI never performs HTTP requests; internal/app owns this
//     package. HTTP lives only here and in internal/session (stage 3).
//   - Every call takes a context; cancellation and timeouts abort the
//     request and the body read.
//   - Only https://olx.ro and https://www.olx.ro are followed; a
//     redirect anywhere else (including m.olx.ro's HTTP variants) is a
//     typed error, not a silent follow.
//
// The cookie jar is a seam (http.CookieJar): stage 3 injects the
// persistent protected session (internal/session) through Options.Jar;
// accepted cookies are scoped to the olx.ro domains by the store.
package client

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Version is injected by the wiring layer so the User-Agent reports the
// real application version. The zero value is replaced by "dev".
var Version = ""

// Defaults for one Client.
const (
	DefaultTimeout        = 30 * time.Second
	DefaultRequestGap     = 3 * time.Second // conservative human-paced gap
	DefaultMaxBodySize    = 12 << 20        // observed pages reach ~4.2 MB
	DefaultMaxRedirects   = 5
	honestUserAgentPrefix = "OLXNative"
)

// Options configure one Client. The zero value is usable: every field
// has a sane default applied in New.
type Options struct {
	// HTTPClient is the underlying client; when nil a fresh
	// http.Client is created (never http.DefaultClient). Callers that
	// need a custom transport (tests, proxy-less policies) set this.
	HTTPClient *http.Client
	// Jar is the cookie jar seam for stage 3; nil means stateless.
	Jar http.CookieJar
	// Timeout bounds one whole request including the body read.
	Timeout time.Duration
	// RequestGap is the minimum interval between two consecutive
	// requests (rate limiting). Calls queue politely; nothing retries
	// automatically.
	RequestGap time.Duration
	// MaxBodySize caps the response body in bytes.
	MaxBodySize int64
	// MaxRedirects bounds the redirect chain.
	MaxRedirects int
	// UserAgent overrides the default honest identification.
	UserAgent string
	// AllowedHosts restricts which hosts may be requested or reached
	// through redirects. Empty means {www.olx.ro, olx.ro}.
	AllowedHosts []string
	// BaseURL overrides the https://www.olx.ro root for URL building
	// (tests use an httptest server; production never sets it).
	// An explicit BaseURL implies its host is allowed.
	BaseURL string
	// AuthBaseURL overrides the https://auth.olx.ro root used only by
	// ProbeLogin (tests). It never widens the public Get policy.
	AuthBaseURL string
	// GraphQLURL overrides the favorites gateway (tests).
	GraphQLURL string
	// TokenURL overrides the sign-in token endpoint (tests).
	TokenURL string
	// Now lets tests freeze the clock used for rate limiting.
	Now func() time.Time
}

// Client requests public pages from olx.ro politely.
type Client struct {
	http        *http.Client
	userAgent   string
	gap         time.Duration // kept for Options documentation parity; pacing lives in the pacer
	maxBody     int64
	allowedHost map[string]bool
	extraHost   map[string]bool
	now         func() time.Time
	base        string
	authBase    string
	graphqlURL  string
	tokenURL    string

	pacer *pacer
}

// New creates a Client with defaults for anything unset in opts.
func New(opts Options) *Client {
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{}
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if hc.Timeout == 0 {
		hc.Timeout = timeout
	}
	gap := opts.RequestGap
	if gap <= 0 {
		gap = DefaultRequestGap
	}
	maxBody := opts.MaxBodySize
	if maxBody <= 0 {
		maxBody = DefaultMaxBodySize
	}
	maxRedirects := opts.MaxRedirects
	if maxRedirects <= 0 {
		maxRedirects = DefaultMaxRedirects
	}
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return fmt.Errorf("stopped after %d redirects", maxRedirects)
		}
		if err := checkHostFixed(req.URL.Host); err != nil {
			return &RedirectBlocked{URL: req.URL.String(), Err: err}
		}
		return nil
	}
	allowed := map[string]bool{"www.olx.ro": true, "olx.ro": true}
	extra := map[string]bool{}
	for _, h := range opts.AllowedHosts {
		hl := strings.ToLower(h)
		allowed[hl] = true
		extra[hl] = true
	}
	authBase := AuthBaseURL
	if opts.AuthBaseURL != "" {
		authBase = strings.TrimSuffix(opts.AuthBaseURL, "/")
	}
	base := BaseURL
	if opts.BaseURL != "" {
		bu, err := url.Parse(opts.BaseURL)
		if err != nil {
			panic("client: invalid Options.BaseURL: " + err.Error())
		}
		if bu.Host != "" {
			// test-only wiring: the BaseURL host becomes allowed and may
			// serve plain http (httptest); the production default keeps
			// https-only olx.ro.
			hl := strings.ToLower(bu.Host)
			allowed[hl] = true
			extra[hl] = true
		}
		base = strings.TrimSuffix(opts.BaseURL, "/")
	}
	graphqlURL := GraphQLURL
	if opts.GraphQLURL != "" {
		graphqlURL = opts.GraphQLURL
	} else if opts.BaseURL != "" {
		// test wiring never reaches the live gateway
		graphqlURL = base + "/graphql"
	}
	tokenURL := TokenURL
	if opts.TokenURL != "" {
		tokenURL = opts.TokenURL
	} else if opts.BaseURL != "" {
		tokenURL = base + "/oauth2/token"
	}
	ua := opts.UserAgent
	if ua == "" {
		ua = HonestUserAgent()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Client{
		http:        hc,
		userAgent:   ua,
		gap:         gap,
		maxBody:     maxBody,
		allowedHost: allowed,
		extraHost:   extra,
		now:         now,
		base:        base,
		authBase:    authBase,
		graphqlURL:  graphqlURL,
		tokenURL:    tokenURL,
		pacer:       newPacer(gap, now),
	}
}

// HonestUserAgent builds the default identification string. It names
// the application truthfully instead of pretending to be a browser.
func HonestUserAgent() string {
	v := Version
	if v == "" {
		v = "dev"
	}
	return fmt.Sprintf("%s/%s (+personal olx.ro browsing client; Go net/http)", honestUserAgentPrefix, v)
}

// Response is one fetched page.
type Response struct {
	// Body is the (already decompressed) response body, capped at the
	// client's MaxBodySize.
	Body []byte
	// Status is the HTTP status code.
	Status int
	// FinalURL is the URL after redirects.
	FinalURL string
	// ContentType is the response Content-Type, when given.
	ContentType string
}

// Get fetches urlStr with polite pacing and typed error handling.
// ctx cancels the request, the rate-limit wait and the body read.
func (c *Client) Get(ctx context.Context, urlStr string) (*Response, error) {
	u, err := url.Parse(urlStr)
	if err != nil {
		return nil, &InvalidURL{URL: urlStr, Err: err}
	}
	if err := c.checkHost(u.Host); err != nil {
		return nil, &HostBlocked{URL: urlStr, Err: err}
	}
	if u.Scheme != "https" && !c.extraHost[strings.ToLower(u.Host)] {
		return nil, &HostBlocked{URL: urlStr, Err: fmt.Errorf("only https is allowed, got %q", u.Scheme)}
	}

	if err := c.pace(ctx); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return nil, &InvalidURL{URL: urlStr, Err: err}
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "ro-RO,ro;q=0.9,en;q=0.8")

	resp, err := c.http.Do(req)
	if err != nil {
		var rb *RedirectBlocked
		if asErr(err, &rb) {
			return nil, rb
		}
		return nil, &NetworkError{URL: urlStr, Err: err}
	}
	defer func() {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
	}()

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &RateLimited{URL: urlStr, Status: resp.StatusCode}
	}
	if resp.StatusCode >= 400 {
		// Read a bounded snippet so callers can inspect block pages.
		body, _ := io.ReadAll(io.LimitReader(resp.Body, c.maxBody))
		return nil, classifyStatus(urlStr, resp.StatusCode, body)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBody+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, &Canceled{URL: urlStr, Err: ctx.Err()}
		}
		return nil, &NetworkError{URL: urlStr, Err: err}
	}
	if int64(len(body)) > c.maxBody {
		return nil, &BodyTooLarge{URL: urlStr, Limit: c.maxBody}
	}
	ct := resp.Header.Get("Content-Type")
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = ct[:i]
	}
	if ct != "" && !strings.Contains(ct, "html") && !strings.Contains(ct, "xml") && !strings.Contains(ct, "text") {
		return nil, &UnsupportedContent{URL: urlStr, ContentType: ct}
	}
	return &Response{
		Body:        body,
		Status:      resp.StatusCode,
		FinalURL:    resp.Request.URL.String(),
		ContentType: resp.Header.Get("Content-Type"),
	}, nil
}

// pace reserves this call's serialized start time and waits until it.
// See pacer.go for the concurrency contract (stage-3 review fix).
func (c *Client) pace(ctx context.Context) error {
	_, err := c.pacer.reserve(ctx)
	return err
}

// checkHostFixed is the redirect policy: redirects may only stay on
// the fixed olx.ro domains, never on hosts wired in for tests.
func checkHostFixed(host string) error {
	h := strings.ToLower(host)
	if h == "www.olx.ro" || h == "olx.ro" {
		return nil
	}
	return fmt.Errorf("host %q is outside the allowed olx.ro domains", host)
}

// checkHost reports whether host is allowed by this client's policy.
func (c *Client) checkHost(host string) error {
	if c.allowedHost[strings.ToLower(host)] {
		return nil
	}
	return fmt.Errorf("host %q is outside the allowed olx.ro domains", host)
}
