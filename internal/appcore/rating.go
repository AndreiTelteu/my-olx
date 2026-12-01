package appcore

// The seller ratings service: verified star ratings and the review
// list behind the detail page's seller block. It fetches OLX's public
// ratings CDN through internal/olx/client (the only HTTP allowed
// outside session code) and caches one summary per seller for a
// bounded TTL so reopening a detail page does not re-hit the service.
//
// Honesty rules (AGENTS.md): a seller without ratings is delivered as
// ZeroRating, never as a fabricated 0.0; failures are DeliveryErrors
// the frontend renders; nothing is guessed from missing fields.

import (
	"context"
	"sync"
	"time"

	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
)

// ratingCacheTTL bounds how long one seller's rating summary is served
// from memory. Reviews are always fetched fresh (they are the content
// the user opens the popup for), only the summary is cached.
const ratingCacheTTL = 5 * time.Minute

// SellerRatingDelivery is one finished (or failed) seller rating
// summary fetch.
type SellerRatingDelivery struct {
	// Err carries the honest failure; nil on success.
	Err *DeliveryError `json:"err,omitempty"`
	// Rating is the summary; nil on error.
	Rating *models.SellerRating `json:"rating,omitempty"`
	// FetchedAt is when the service answered (cache included).
	FetchedAt time.Time `json:"fetchedAt"`
	// FromCache is true when the summary came from the in-memory TTL
	// cache; the provenance is shown honestly.
	FromCache bool `json:"fromCache"`
}

// SellerReviewsDelivery is one finished (or failed) reviews-page
// fetch.
type SellerReviewsDelivery struct {
	// Err carries the honest failure; nil on success.
	Err *DeliveryError `json:"err,omitempty"`
	// Page is the fetched window of reviews; nil on error.
	Page *models.SellerReviewPage `json:"page,omitempty"`
	// FetchedAt is when the service answered.
	FetchedAt time.Time `json:"fetchedAt"`
}

// RatingService fetches seller ratings and review pages.
type RatingService struct {
	client *client.RatingClient

	mu    sync.Mutex
	cache map[string]ratingCacheEntry
}

type ratingCacheEntry struct {
	rating    models.SellerRating
	fetchedAt time.Time
}

// NewRatingService builds one service over the given client.
func NewRatingService(rc *client.RatingClient) *RatingService {
	return &RatingService{client: rc, cache: map[string]ratingCacheEntry{}}
}

// SellerRating returns the seller's rating summary, serving the TTL
// cache first. ctx cancels the fetch; a canceled context returns an
// empty delivery (the caller is gone).
func (s *RatingService) SellerRating(ctx context.Context, userUUID string) SellerRatingDelivery {
	userUUID = normalizeUUID(userUUID)
	if userUUID == "" {
		return SellerRatingDelivery{Err: &DeliveryError{
			Kind: ErrKindOther,
			Msg:  "Anunțul nu oferă identificatorul de profil al vânzătorului, deci ratingul nu poate fi verificat.",
		}}
	}
	now := time.Now()
	s.mu.Lock()
	e, ok := s.cache[userUUID]
	s.mu.Unlock()
	if ok && now.Sub(e.fetchedAt) < ratingCacheTTL {
		return SellerRatingDelivery{Rating: cloneRating(&e.rating), FetchedAt: e.fetchedAt, FromCache: true}
	}
	r, err := s.client.SellerRating(ctx, userUUID)
	if err != nil {
		if ctx.Err() != nil {
			return SellerRatingDelivery{}
		}
		return SellerRatingDelivery{Err: asDeliveryError(mapClientError(err))}
	}
	s.mu.Lock()
	s.cache[userUUID] = ratingCacheEntry{rating: r, fetchedAt: now}
	// bound the cache: ratings pages do not grow unboundedly in one
	// session, but a stale sweep keeps it honest anyway
	if len(s.cache) > 512 {
		for k, v := range s.cache {
			if now.Sub(v.fetchedAt) > ratingCacheTTL {
				delete(s.cache, k)
			}
		}
	}
	s.mu.Unlock()
	return SellerRatingDelivery{Rating: cloneRating(&r), FetchedAt: now}
}

// SellerReviews returns one page of the seller's received reviews.
// Reviews are never cached: the popup shows what OLX serves now.
func (s *RatingService) SellerReviews(ctx context.Context, userUUID, clusterUUID string, offset, limit int) SellerReviewsDelivery {
	userUUID = normalizeUUID(userUUID)
	if userUUID == "" {
		return SellerReviewsDelivery{Err: &DeliveryError{
			Kind: ErrKindOther,
			Msg:  "Anunțul nu oferă identificatorul de profil al vânzătorului, deci reviewurile nu pot fi verificate.",
		}}
	}
	p, err := s.client.SellerReviews(ctx, userUUID, clusterUUID, offset, limit)
	if err != nil {
		if ctx.Err() != nil {
			return SellerReviewsDelivery{}
		}
		return SellerReviewsDelivery{Err: asDeliveryError(mapClientError(err))}
	}
	return SellerReviewsDelivery{Page: &p, FetchedAt: time.Now()}
}

// normalizeUUID trims the uuid; an unknown placeholder stays empty.
func normalizeUUID(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

// cloneRating copies the summary including its mutable maps/slices, so
// a cached entry can never be mutated by a consumer.
func cloneRating(r *models.SellerRating) *models.SellerRating {
	out := *r
	if r.Stars != nil {
		out.Stars = map[int]int64{}
		for k, v := range r.Stars {
			out.Stars[k] = v
		}
	}
	if r.Tags != nil {
		out.Tags = append([]models.SellerRatingTag(nil), r.Tags...)
	}
	return &out
}
