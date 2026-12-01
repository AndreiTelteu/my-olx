// Package models holds the shared domain types for OLX data.
//
// These are the contracts between the scraping layer (internal/olx
// client/parser) and the UI layer. Nothing here talks HTTP or HTML; the
// types only describe data. Keeping the contract in a leaf package lets
// the parser and the UI evolve independently and gives golden-fixture
// tests a stable target.
package models

import (
	"fmt"
	"strings"
	"time"
)

// ListingSummary is a single OLX ad as shown in a result list.
type ListingSummary struct {
	// ID is the stable OLX ad identifier (the short code in the URL, e.g.
	// "IDkAquY"). OLX's numeric internal ID is not stable enough to
	// display; the short code is what the ad URL uses.
	ID string
	// NumericID is OLX's internal numeric ad id when the page provides
	// one (card element id, structured data); 0 when unknown.
	NumericID int64
	// Title is the ad title as shown on OLX.
	Title string
	// Price is the numeric price in the currency's major unit; 0 means
	// "no numeric price given" (free, exchange-only or negotiable-only
	// ads). Fractional display prices keep their value (e.g. 1336.91).
	Price float64
	// PriceDisplay is the price text OLX shows without the "Prețul e
	// negociabil" suffix (e.g. "4 800 lei", "1 336,91 lei"); the UI
	// renders the negotiable label itself from PriceNegotiable. It is
	// authoritative when it disagrees with Price.
	PriceDisplay string
	// Currency is an ISO 4217 code, e.g. "RON" or "EUR"; empty when no
	// numeric price is shown.
	Currency string
	// PriceNegotiable mirrors OLX's "Prețul e negociabil" flag.
	PriceNegotiable bool
	// Location is the location label as shown on the card (city and,
	// when given, district), e.g. "Bucuresti, Sectorul 4".
	Location string
	// PublishedAt is the publish/refresh label as shown (e.g.
	// "27 noiembrie 2026", "Reactualizat la 27 noiembrie 2026").
	PublishedAt string
	// ImageURL is the primary thumbnail URL; empty when the ad has none.
	ImageURL string
	// URL is the absolute https://olx.ro link to the ad, without
	// tracking query parameters.
	URL string
	// Promoted is true when OLX marks the ad as promoted in the results
	// list (its card link carries the "promoted" search reason).
	Promoted bool
}

// ListingDetail is one OLX ad with everything shown on the detail page.
type ListingDetail struct {
	ListingSummary
	// Description is the ad body text.
	Description string
	// SellerName is the public seller display name.
	SellerName string
	// SellerSince is the seller's registration label, if shown (e.g.
	// "Pe OLX din iunie 2026").
	SellerSince string
	// Parameters are the ordered key/value attributes of the ad
	// (e.g. "Număr camere": "2", "Suprafață": "56 m²"). OLX also shows
	// standalone attributes with no key; those get an empty Key.
	Parameters []Parameter
	// Images are the gallery image URLs in display order.
	Images []string
	// CategoryPath is the category breadcrumb URLs, outermost first.
	CategoryPath []string
	// Favorited is the user's remote OLX favorite state for this ad.
	// Stage 2 always leaves it false; favorites arrive in stage 3.
	Favorited bool
	// SellerUUID is the seller's OLX user UUID from the ad's embedded
	// state (ad.user.uuid), used to query the public ratings service.
	// Empty when the page carries none (older markup, removed ads).
	SellerUUID string
}

// Parameter is one key/value attribute pair on a listing detail page.
type Parameter struct {
	Key   string
	Value string
}

// SellerRating is the verified rating summary of one seller (the
// "Vânzător" cluster of OLX's public ratings service). It exists only
// for sellers who received at least one verified rating; a zero Score
// with ZeroRating true means "no ratings yet" — never a fabricated 0.0.
type SellerRating struct {
	// ClusterUUID is the rating cluster the summary belongs to (the
	// seller's "Vânzător" cluster); the review list endpoint filters
	// by it.
	ClusterUUID string
	// Score is the average star value OLX shows (e.g. 4.8, on a 1..5
	// scale). Zero when the seller has no ratings yet (see ZeroRating).
	Score float64
	// ZeroRating is true when the seller exists but has no ratings;
	// the UI says so honestly instead of showing 0 stars.
	ZeroRating bool
	// TotalCount is the number of ratings ever received (including
	// deleted ones); ValidCount is the visible ones.
	TotalCount   int64
	ValidCount   int64
	DeletedCount int64
	// Stars maps 1..5 to how many ratings carry that star value.
	Stars map[int]int64
	// Tags are the highlighted aspects buyers checked (e.g. "Preț
	// corect"), with how many ratings mention them.
	Tags []SellerRatingTag
}

// SellerRatingTag is one highlighted aspect of a rating.
type SellerRatingTag struct {
	Name     string
	Positive bool
	Quantity int64
}

// SellerReview is one received rating entry from the seller's profile:
// stars, the buyer, the ad it concerns, the checked tags and the
// optional free-text comment.
type SellerReview struct {
	// RatingUUID identifies the rating (stable remote id).
	RatingUUID string
	// Stars is the 1..5 star value of this rating.
	Stars int
	// BuyerName is the public display name of the buyer who rated.
	BuyerName string
	// AdTitle/AdImageURL describe the ad the rating was placed on.
	AdTitle    string
	AdImageURL string
	// PlacedAt is when the rating was placed (zero when unknown).
	PlacedAt time.Time
	// Verified is OLX's "rating verified" flag (placed through a real
	// delivery). Deleted is OLX's moderation flag; the UI must show
	// deleted ratings as deleted, never silently drop the count.
	Verified bool
	Deleted  bool
	// Tags are the checked aspects of this single rating.
	Tags []SellerRatingTag
	// Comment is the buyer's free text, when OLX exposes one.
	Comment string
	// CommentEdited marks the "(Edited)" badge OLX shows.
	CommentEdited bool
}

// SellerReviewPage is one page of a seller's received reviews.
type SellerReviewPage struct {
	// Entries are the reviews of this page, in OLX display order
	// (newest first, verified last-removed excluded by OLX itself).
	Entries []SellerReview
	// TotalCount is the total number of received ratings; the UI
	// derives "load more" from it, never from an invented page count.
	TotalCount int64
	// Offset is this page's start index in the full list.
	Offset int64
}

// Validate returns an error when a listing cannot be rendered usefully.
func (l ListingSummary) Validate() error {
	if l.ID == "" {
		return fmt.Errorf("listing: empty ID")
	}
	if l.URL == "" {
		return fmt.Errorf("listing %s: empty URL", l.ID)
	}
	return nil
}

// SearchQuery describes one OLX search with its public filters.
// Category-dependent filter keys are opaque at this layer; the parser/UI
// stages define and validate the per-category keys.
type SearchQuery struct {
	// Text is the free-text query; may be empty for pure category browsing.
	Text string
	// CategoryID is the OLX category as the slug chain from the root
	// ("imobiliare/apartamente-garsoniere-de-vanzare"), exactly the
	// URL shapes verified live in stage 4b; empty for the root. The
	// client derives the URL path from it and refuses unusable chains.
	CategoryID string
	// Filters maps a public filter key to its chosen values, e.g.
	// "filter_float_price:from" -> ["500"]. Order inside a value list
	// is preserved.
	Filters map[string][]string
	// Page is the 1-based result page number.
	Page int
}

// NewSearchQuery normalizes q and validates it: at least one of text or
// category must be set, and page must be within the supported range.
func NewSearchQuery(text, categoryID string, page int) (SearchQuery, error) {
	q := SearchQuery{
		Text:       trim(text),
		CategoryID: trim(categoryID),
		Filters:    map[string][]string{},
		Page:       page,
	}
	if q.Page == 0 {
		q.Page = 1
	}
	if q.Page < 1 || q.Page > MaxPage {
		return SearchQuery{}, fmt.Errorf("search: page %d outside 1..%d", q.Page, MaxPage)
	}
	if q.Text == "" && q.CategoryID == "" {
		return SearchQuery{}, fmt.Errorf("search: at least one of text or category is required")
	}
	return q, nil
}

func trim(s string) string { return strings.TrimSpace(s) }

// MaxPage is the highest page number the client will request. OLX serves
// at most 100 pages per query (the live site advertised 25 for a popular
// query; the limit stays conservative until observed higher).
const MaxPage = 100

// SearchResult is one page of results for a SearchQuery.
type SearchResult struct {
	// Query is the query that produced this page.
	Query SearchQuery
	// Listings are the ads on this page, in OLX display order. Promoted
	// ads are marked through ListingSummary.Promoted, not reordered:
	// the UI decides how to label them.
	Listings []ListingSummary
	// TotalEstimate is OLX's advertised total count, when shown; 0 if unknown.
	TotalEstimate int64
	// TotalPages is the number of result pages OLX advertises; 0 if unknown.
	TotalPages int
	// HasNext is true when a next page exists.
	HasNext bool
	// PageURL is the OLX URL this page was parsed from.
	PageURL string
	// Note is an honest human-readable message from the page when the
	// result set is not a plain match (e.g. OLX showing extended
	// results after finding nothing for the query). Empty otherwise.
	Note string
}

// Empty is true when the page contains no listings.
func (r SearchResult) Empty() bool { return len(r.Listings) == 0 }

// FilterOption is one selectable value inside a filter group, as
// offered by the OLX search page's filter form.
type FilterOption struct {
	// Value is the machine value OLX uses (e.g. "used", "12_inch").
	Value string
	// Label is the human label shown on the site (e.g. "Utilizat").
	Label string
	// Selected is true when OLX marks the option as currently applied.
	Selected bool
}

// FilterGroup is one public filter of a search page: a labeled set of
// options (select/multi-select), a numeric range, or another control.
type FilterGroup struct {
	// Label is the human filter name as shown ("Brand", "Pret").
	Label string
	// Key is the OLX query-parameter key for this filter when it could
	// be determined (e.g. "filter_float_price:from"). Empty when OLX
	// does not expose the key in the server-rendered markup; applying
	// such a filter through plain URLs is not supported yet.
	Key string
	// Kind describes the control: "select" or "range" today.
	Kind string
	// Options are the selectable values; empty for range filters.
	Options []FilterOption
}

// CategoryInfo is one node of the OLX category tree.
type CategoryInfo struct {
	// ID is OLX's numeric category id.
	ID int64
	// Name is the display name ("Imobiliare").
	Name string
	// Slug is the normalized name used in URLs ("imobiliare").
	Slug string
	// ParentID is the parent category id; 0 for root categories.
	ParentID int64
	// ListingCount is the advertised number of ads, when known.
	ListingCount int64
}

// FavoritesPage is the parsed state of OLX's favorites page
// ("Anunțuri favorite", /anunturi-salvate/), the account-scoped list
// of observed ads. It is remote account data: LoginRequired is the
// honest "this is not yours without a session" signal, never an
// empty-list substitute.
type FavoritesPage struct {
	// Listings are the ads in the account's favorites list.
	Listings []ListingSummary
	// TotalEstimate is the advertised total when shown; 0 if unknown.
	TotalEstimate int64
	// HasNext is true when more favorites pages exist.
	HasNext bool
	// PageURL is the OLX URL this page was parsed from.
	PageURL string
	// LoginRequired is true when OLX shows its logged-out panel
	// ("Intră în cont"). The UI must surface this, not an empty list.
	LoginRequired bool
}

// Empty is true when the page contains no listings and asks for none.
func (f FavoritesPage) Empty() bool { return len(f.Listings) == 0 }

// SearchFilters is the full public filter set of one search page.
type SearchFilters struct {
	// Groups are the filter controls shown on the page.
	Groups []FilterGroup
	// Categories are the category tree entries offered in the category
	// dropdown, when the page provides them.
	Categories []CategoryInfo
}
