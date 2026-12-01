package client

// Seller ratings fetching for OLX's public ratings service
// (rating-cdn.css.olx.io). HTTP for the whole application lives in
// this package (AGENTS.md); the rating client is the same polite
// pattern as the image client, with its own policy:
//
//   - one explicit host, rating-cdn.css.olx.io, verified live
//     2026-12-01 from the olx.ro web app's own network requests (both
//     the detail page and the seller profile's "Ratinguri" tab use
//     it). Any other domain is refused before a connection is made.
//   - https only, honest User-Agent, no cookies: the ratings CDN is
//     public account data and must never receive session material.
//   - a separate conservative pacing limiter: ratings are fetched one
//     per user action (open the detail popup), so a small gap is
//     plenty.
//   - every call takes a context; cancellation and timeouts abort the
//     request and the body read. Nothing retries automatically.
//
// The two endpoints observed on the live site (both GET, both public):
//
//   - /ratings/v1/public/olxro/user/<uuid>/eligibleClusters?includeScores=true
//     → the rating clusters of one seller with score summaries.
//   - /ratings/v2/public/olxro/user/<uuid>/receivedRatings
//     ?offset=&limit=&filterByCategoryClusterUUID=<cluster>
//     → one page of the seller's received ratings (stars, buyer, ad,
//     date, tags, optional comment).

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"olxnative/internal/olx/models"
)

// RatingHost is the explicit host of OLX's public ratings service,
// observed live in the olx.ro web app (2026-12-01). Documented
// exactly; never widened silently.
const RatingHost = "rating-cdn.css.olx.io"

// Defaults for one RatingClient.
const (
	DefaultRatingTimeout     = 15 * time.Second
	DefaultRatingRequestGap  = 1 * time.Second // one fetch per user action
	DefaultRatingMaxBodySize = 2 << 20         // observed payloads are < 50 KB
	DefaultRatingPageSize    = 20              // the size the live site requests
)

// RatingOptions configure one RatingClient. The zero value is usable.
type RatingOptions struct {
	// HTTPClient is the underlying client; nil creates a fresh one
	// (never http.DefaultClient).
	HTTPClient *http.Client
	// Timeout bounds one whole request including the body read.
	Timeout time.Duration
	// RequestGap is the minimum interval between two consecutive
	// rating requests (separate limiter from pages/images).
	RequestGap time.Duration
	// MaxBodySize caps the response body in bytes.
	MaxBodySize int64
	// UserAgent overrides the default honest identification.
	UserAgent string
	// SiteCode selects the OLX site namespace in the endpoint path
	// (default "olxro", the only site this app serves).
	SiteCode string
	// BaseURL overrides the https://RatingHost root (tests use an
	// httptest server; production never sets it).
	BaseURL string
	// Now lets tests freeze the clock used for rate limiting.
	Now func() time.Time
}

// RatingClient fetches public seller ratings from OLX's ratings CDN.
type RatingClient struct {
	http      *http.Client
	userAgent string
	maxBody   int64
	site      string
	base      string
	// baseHost is the host the base URL carries (tests wire httptest);
	// in production it is always the ratings host.
	baseHost string
	pacer    *pacer
}

// NewRatingClient creates a RatingClient with defaults for anything
// unset in opts.
func NewRatingClient(opts RatingOptions) *RatingClient {
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{}
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultRatingTimeout
	}
	if hc.Timeout == 0 {
		hc.Timeout = timeout
	}
	gap := opts.RequestGap
	if gap <= 0 {
		gap = DefaultRatingRequestGap
	}
	maxBody := opts.MaxBodySize
	if maxBody <= 0 {
		maxBody = DefaultRatingMaxBodySize
	}
	site := opts.SiteCode
	if site == "" {
		site = "olxro"
	}
	base := "https://" + RatingHost
	baseHost := RatingHost
	if opts.BaseURL != "" {
		base = strings.TrimSuffix(opts.BaseURL, "/")
		if bu, err := url.Parse(base); err == nil && bu.Host != "" {
			baseHost = bu.Host
		}
	}
	ua := opts.UserAgent
	if ua == "" {
		ua = HonestUserAgent()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &RatingClient{
		http:      hc,
		userAgent: ua,
		maxBody:   maxBody,
		site:      site,
		base:      base,
		baseHost:  baseHost,
		pacer:     newPacer(gap, now),
	}
}

// getJSON fetches one endpoint and decodes the JSON body into v.
func (c *RatingClient) getJSON(ctx context.Context, path string, v any) error {
	u := c.base + path
	pu, err := url.Parse(u)
	if err != nil {
		return &InvalidURL{URL: u, Err: err}
	}
	if pu.Scheme != "https" && pu.Scheme != "http" {
		return &HostBlocked{URL: u, Err: fmt.Errorf("only http(s) URLs are allowed, got %q", pu.Scheme)}
	}
	// The host must be the ratings service host, or the host the test
	// wiring put into the base URL. Plain http survives only when the
	// base URL itself was wired to it (httptest on loopback).
	if !strings.EqualFold(stripDefaultPort(pu.Host), stripDefaultPort(c.baseHost)) {
		return &HostBlocked{URL: u, Err: fmt.Errorf("host %q is not the ratings service host", pu.Host)}
	}

	if _, err := c.pacer.reserve(ctx); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return &InvalidURL{URL: u, Err: err}
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "ro-RO,ro;q=0.9,en;q=0.8")

	resp, err := c.http.Do(req)
	if err != nil {
		return &NetworkError{URL: u, Err: err}
	}
	defer func() {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
	}()
	if resp.StatusCode == http.StatusTooManyRequests {
		return &RateLimited{URL: u, Status: resp.StatusCode}
	}
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, c.maxBody))
		return classifyStatus(u, resp.StatusCode, body)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBody+1))
	if err != nil {
		if ctx.Err() != nil {
			return &Canceled{URL: u, Err: ctx.Err()}
		}
		return &NetworkError{URL: u, Err: err}
	}
	if int64(len(body)) > c.maxBody {
		return &BodyTooLarge{URL: u, Limit: c.maxBody}
	}
	if err := json.Unmarshal(body, v); err != nil {
		return &UnsupportedContent{URL: u, ContentType: "undecodable JSON: " + err.Error()}
	}
	return nil
}

// --- wire shapes (observed live 2026-12-01) -------------------------

type ratingClustersEnvelope struct {
	Clusters []ratingCluster `json:"clusters"`
}

type ratingCluster struct {
	UUID   string           `json:"uuid"`
	Name   string           `json:"name"`
	Type   string           `json:"type"`
	Scores *ratingScoreWire `json:"scoreDetails"`
}

type ratingScoreWire struct {
	Value   float64          `json:"value"`
	Details map[string]int64 `json:"details"`
	Ratings ratingCountsWire `json:"ratings"`
	Tags    []ratingTagWire  `json:"tags"`
}

type ratingCountsWire struct {
	TotalCount   int64 `json:"totalCount"`
	ValidCount   int64 `json:"validCount"`
	DeletedCount int64 `json:"deletedCount"`
}

type ratingTagWire struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Quantity int64  `json:"quantity"`
}

type ratingReviewsEnvelope struct {
	TotalCount int64              `json:"totalCount"`
	Entries    []ratingReviewWire `json:"entries"`
}

type ratingReviewWire struct {
	AdTitle       string          `json:"adTitle"`
	AdImageURL    string          `json:"adImageURL"`
	SellerName    string          `json:"sellerName"`
	RatingUUID    string          `json:"ratingUUID"`
	PlacedDate    int64           `json:"placedDate"` // unix milliseconds
	Stars         int             `json:"stars"`
	BuyerName     string          `json:"buyerName"`
	Deleted       bool            `json:"deleted"`
	Verified      bool            `json:"verified"`
	Tags          []ratingTagWire `json:"tags"`
	Comment       *string         `json:"comment"`
	CommentEdited bool            `json:"commentEdited"`
}

// --- public methods --------------------------------------------------

// SellerRating fetches the verified rating summary of one seller.
// It selects the seller's "Vânzător" (pay_and_ship) cluster; when the
// seller has several clusters but no scores, the result is the honest
// ZeroRating. Unknown uuid shapes or hosts are typed errors.
func (c *RatingClient) SellerRating(ctx context.Context, userUUID string) (models.SellerRating, error) {
	var out models.SellerRating
	if strings.TrimSpace(userUUID) == "" {
		return out, &InvalidURL{URL: "rating://user/", Err: fmt.Errorf("empty seller uuid")}
	}
	var env ratingClustersEnvelope
	path := fmt.Sprintf("/ratings/v1/public/%s/user/%s/eligibleClusters?includeScores=true",
		url.PathEscape(c.site), url.PathEscape(userUUID))
	if err := c.getJSON(ctx, path, &env); err != nil {
		return out, err
	}
	pick := -1
	for i, cl := range env.Clusters {
		if cl.Type == "pay_and_ship" || strings.EqualFold(cl.Name, "Vânzător") {
			pick = i
			break
		}
	}
	if pick < 0 && len(env.Clusters) > 0 {
		// no seller cluster but a score elsewhere: still honest data
		for i, cl := range env.Clusters {
			if cl.Scores != nil {
				pick = i
				break
			}
		}
	}
	if pick < 0 {
		out.ZeroRating = true
		return out, nil
	}
	cl := env.Clusters[pick]
	out.ClusterUUID = cl.UUID
	if cl.Scores == nil {
		out.ZeroRating = true
		return out, nil
	}
	out.Score = cl.Scores.Value
	out.TotalCount = cl.Scores.Ratings.TotalCount
	out.ValidCount = cl.Scores.Ratings.ValidCount
	out.DeletedCount = cl.Scores.Ratings.DeletedCount
	out.Stars = map[int]int64{}
	for star := 1; star <= 5; star++ {
		out.Stars[star] = cl.Scores.Details["stars_"+strconv.Itoa(star)]
	}
	out.Tags = tagsFromWire(cl.Scores.Tags)
	return out, nil
}

// SellerReviews fetches one page of a seller's received ratings,
// newest first as OLX serves them. offset/limit select the window;
// limit<=0 means the page size observed on the live site.
func (c *RatingClient) SellerReviews(ctx context.Context, userUUID, clusterUUID string, offset, limit int) (models.SellerReviewPage, error) {
	var out models.SellerReviewPage
	if strings.TrimSpace(userUUID) == "" {
		return out, &InvalidURL{URL: "rating://user/", Err: fmt.Errorf("empty seller uuid")}
	}
	if limit <= 0 {
		limit = DefaultRatingPageSize
	}
	q := url.Values{}
	q.Set("offset", strconv.Itoa(offset))
	q.Set("limit", strconv.Itoa(limit))
	if clusterUUID != "" {
		q.Set("filterByCategoryClusterUUID", clusterUUID)
	}
	var env ratingReviewsEnvelope
	path := fmt.Sprintf("/ratings/v2/public/%s/user/%s/receivedRatings?%s",
		url.PathEscape(c.site), url.PathEscape(userUUID), q.Encode())
	if err := c.getJSON(ctx, path, &env); err != nil {
		return out, err
	}
	out.TotalCount = env.TotalCount
	out.Offset = int64(offset)
	for _, e := range env.Entries {
		r := models.SellerReview{
			RatingUUID:    e.RatingUUID,
			Stars:         e.Stars,
			BuyerName:     e.BuyerName,
			AdTitle:       e.AdTitle,
			AdImageURL:    e.AdImageURL,
			Verified:      e.Verified,
			Deleted:       e.Deleted,
			Tags:          tagsFromWire(e.Tags),
			CommentEdited: e.CommentEdited,
		}
		if e.Comment != nil {
			r.Comment = strings.TrimSpace(*e.Comment)
		}
		if e.PlacedDate > 0 {
			r.PlacedAt = time.UnixMilli(e.PlacedDate)
		}
		out.Entries = append(out.Entries, r)
	}
	return out, nil
}

// tagsFromWire maps the wire tags onto the domain type; OLX marks the
// positive ones with type "positive".
func tagsFromWire(wire []ratingTagWire) []models.SellerRatingTag {
	if len(wire) == 0 {
		return nil
	}
	out := make([]models.SellerRatingTag, 0, len(wire))
	for _, t := range wire {
		out = append(out, models.SellerRatingTag{
			Name:     t.Name,
			Positive: strings.EqualFold(t.Type, "positive"),
			Quantity: t.Quantity,
		})
	}
	return out
}
