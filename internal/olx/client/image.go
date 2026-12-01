package client

// Image fetching for OLX's own image CDN. HTTP for the whole
// application lives in this package (AGENTS.md); the image client is
// the same polite pattern as the page client, with its own policy:
//
//   - an explicit allowlist of the image hosts observed in real olx.ro
//     pages (verified live 2026-11-29; see
//     docs/research/stage4b-filters-categories-images.md). Any other
//     domain is refused before a connection is attempted, so ad or
//     tracking images can never be fetched through this client.
//   - https only, honest User-Agent, no cookies (the CDN must never
//     receive session material), no Referer (verified unnecessary).
//   - a separate, conservative pacing limiter with a shorter gap than
//     pages (thumbnails are fetched in batches, one per result card)
//     and a smaller body cap.
//   - every call takes a context; cancellation and timeouts abort the
//     request and the body read. Nothing retries automatically.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ImageHosts is the explicit allowlist of image CDN hosts observed in
// real olx.ro pages. The bare (non-443) forms are compared after
// stripping default ports. Documented exactly; never widened silently.
//
//   - frankfurt.apollo.olxcdn.com — result-card thumbnails and detail
//     gallery images ("/v1/files/<id>-RO/image;s=WxH;q=Q"), in the
//     2026-11 fixtures and on live pages.
//   - img-resizer.prd.01.eu-west-1.eu.olx.org — resized variants
//     ("/img-eu-olxro-production/<id>_N_WxH_revNNN.jpg"), observed in
//     the live search page markup.
//
// ireland.apollo.olxcdn.com appears on live pages only as a
// preconnect hint with no observed image URLs; it stays out of the
// allowlist until images are actually observed there.
var ImageHosts = []string{
	"frankfurt.apollo.olxcdn.com",
	"img-resizer.prd.01.eu-west-1.eu.olx.org",
}

// Defaults for one ImageClient.
const (
	DefaultImageTimeout     = 15 * time.Second
	DefaultImageRequestGap  = 300 * time.Millisecond // batches of small images
	DefaultImageMaxBodySize = 8 << 20                // thumbnails/galleries are ≪ 1 MB today
)

// ImageOptions configure one ImageClient. The zero value is usable.
type ImageOptions struct {
	// HTTPClient is the underlying client; nil creates a fresh one
	// (never http.DefaultClient).
	HTTPClient *http.Client
	// Timeout bounds one whole request including the body read.
	Timeout time.Duration
	// RequestGap is the minimum interval between two consecutive image
	// requests (the image limiter is separate from the page limiter).
	RequestGap time.Duration
	// MaxBodySize caps the response body in bytes.
	MaxBodySize int64
	// UserAgent overrides the default honest identification.
	UserAgent string
	// BaseURL overrides nothing in production; it exists for tests to
	// point the *page* URL building elsewhere. Image URLs must already
	// be absolute; the allowed hosts below are what matters.
	// AllowedHosts extends the image allowlist (tests use httptest).
	AllowedHosts []string
	// Now lets tests freeze the clock used for rate limiting.
	Now func() time.Time
}

// ImageClient fetches images from OLX's own CDN hosts politely.
type ImageClient struct {
	http        *http.Client
	userAgent   string
	maxBody     int64
	allowedHost map[string]bool
	now         func() time.Time
	pacer       *pacer
}

// NewImageClient creates an ImageClient with defaults for anything
// unset in opts.
func NewImageClient(opts ImageOptions) *ImageClient {
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{}
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultImageTimeout
	}
	if hc.Timeout == 0 {
		hc.Timeout = timeout
	}
	gap := opts.RequestGap
	if gap <= 0 {
		gap = DefaultImageRequestGap
	}
	maxBody := opts.MaxBodySize
	if maxBody <= 0 {
		maxBody = DefaultImageMaxBodySize
	}
	allowed := map[string]bool{}
	for _, h := range ImageHosts {
		allowed[h] = true
	}
	for _, h := range opts.AllowedHosts {
		allowed[strings.ToLower(h)] = true
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	ua := opts.UserAgent
	if ua == "" {
		ua = HonestUserAgent()
	}
	return &ImageClient{
		http:        hc,
		userAgent:   ua,
		maxBody:     maxBody,
		allowedHost: allowed,
		now:         now,
		pacer:       newPacer(gap, now),
	}
}

// ImageResponse is one fetched image payload.
type ImageResponse struct {
	// Body is the raw image bytes, capped at MaxBodySize.
	Body []byte
	// ContentType is the response Content-Type without parameters,
	// e.g. "image/webp".
	ContentType string
	// FinalURL is the URL the bytes came from after redirects.
	FinalURL string
}

// GetImage fetches one image URL with the image policy. The host must
// be on the explicit allowlist and the scheme https; anything else is
// a typed refusal before any connection is made.
func (c *ImageClient) GetImage(ctx context.Context, urlStr string) (*ImageResponse, error) {
	u, err := url.Parse(urlStr)
	if err != nil {
		return nil, &InvalidURL{URL: urlStr, Err: err}
	}
	if u.Scheme != "https" {
		return nil, &ImageHostBlocked{URL: urlStr,
			Err: fmt.Errorf("only https image URLs are allowed, got %q", u.Scheme)}
	}
	if !c.allowedHost[strings.ToLower(stripDefaultPort(u.Host))] {
		return nil, &ImageHostBlocked{URL: urlStr,
			Err: fmt.Errorf("host %q is not an observed olx.ro image host", u.Host)}
	}
	if _, err := c.pacer.reserve(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return nil, &InvalidURL{URL: urlStr, Err: err}
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/jpeg,image/png,*/*;q=0.8")
	req.Header.Set("Accept-Language", "ro-RO,ro;q=0.9,en;q=0.8")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &NetworkError{URL: urlStr, Err: err}
	}
	defer func() {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
	}()
	if resp.StatusCode >= 400 {
		return nil, &ImageHTTPStatus{URL: urlStr, Status: resp.StatusCode}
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
	ct = strings.TrimSpace(strings.ToLower(ct))
	if ct != "" && !strings.HasPrefix(ct, "image/") {
		return nil, &ImageHTTPStatus{URL: urlStr, Status: resp.StatusCode,
			Reason: "non-image content type " + ct}
	}
	return &ImageResponse{Body: body, ContentType: ct, FinalURL: resp.Request.URL.String()}, nil
}

// GalleryVariantURL rewrites the sizing parameter of an apollo CDN
// gallery URL ("/v1/files/<id>-RO/image;s=WxH") to the requested
// variant, so the app fetches a reasonably sized image instead of the
// multi-megapixel original OLX embeds. URLs on other hosts (or without
// the observed shape) are returned unchanged — the app then fetches
// the URL the page itself carries.
func GalleryVariantURL(raw string, w, h int) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return raw
	}
	if strings.ToLower(stripDefaultPort(u.Host)) != "frankfurt.apollo.olxcdn.com" {
		return raw
	}
	// the sizing lives in the matrix suffix "/image;s=WxH(;q=Q)";
	// the file part must be exactly "image"
	base := u.Path
	if i := strings.Index(base, ";"); i >= 0 {
		base = base[:i]
	}
	if !strings.HasSuffix(strings.TrimSuffix(base, "/"), "/image") {
		return raw
	}
	return replaceImageVariant(u, w, h)
}

// replaceImageVariant rebuilds the URL string with a new s=WxH sizing
// parameter, preserving any q= quality parameter. A path without any
// matrix suffix ("/image", the JSON-LD image shape observed on detail
// pages) gets the sizing appended: the bare path serves the original
// multi-megapixel file, never wanted for a display box.
func replaceImageVariant(u *url.URL, w, h int) string {
	s := u.Path
	if !strings.Contains(s, ";") {
		return u.String() + ";s=" + strconv.Itoa(w) + "x" + strconv.Itoa(h)
	}
	base := s[:strings.Index(s, ";")]
	rest := s[strings.Index(s, ";"):]
	// drop any existing s= parameter
	for _, part := range strings.Split(rest, ";") {
		if part == "" || strings.HasPrefix(part, "s=") {
			continue
		}
		base += ";" + part
	}
	return u.Scheme + "://" + u.Host + base + ";s=" + strconv.Itoa(w) + "x" + strconv.Itoa(h)
}

// stripDefaultPort removes the explicit ":443" suffix (apollo URLs
// carry it) so host comparisons stay stable.
func stripDefaultPort(host string) string {
	if strings.HasSuffix(host, ":443") {
		return host[:len(host)-4]
	}
	return host
}

// ImageDiskKey is the stable disk-cache file stem for one image URL
// (full SHA-256, hex). Exported so the cache layer and tests agree on
// the naming without sharing state.
func ImageDiskKey(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return hex.EncodeToString(sum[:])
}

// Typed image errors -------------------------------------------------

// ImageHostBlocked means the image URL host is outside the explicit
// observed-CDN allowlist (or the scheme is not https). Never retried.
type ImageHostBlocked struct {
	URL string
	Err error
}

func (e *ImageHostBlocked) Error() string {
	return fmt.Sprintf("blocked image host for %q: %v", e.URL, e.Err)
}

// ImageHTTPStatus means the CDN answered with an error status or a
// non-image content type. Never retried.
type ImageHTTPStatus struct {
	URL    string
	Status int
	Reason string
}

func (e *ImageHTTPStatus) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("image request for %q failed: %s", e.URL, e.Reason)
	}
	return fmt.Sprintf("image request for %q answered HTTP %d", e.URL, e.Status)
}
