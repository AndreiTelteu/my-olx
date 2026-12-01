// Package parser transforms captured olx.ro HTML into olxnative
// models. It is pure: no network, no clock, no OS.
//
// Primary source is the server-rendered DOM (data-testid markers of the
// current live markup). The embedded window.__PRERENDERED_STATE__ JSON
// is a secondary source only: it fills gaps the DOM does not carry
// (category tree, filter keys observed on ads) and is never allowed to
// override DOM-observed listings when both are present.
//
// Every function takes the page body bytes and the absolute base URL of
// the page, so relative links resolve correctly.
package parser

import (
	"strings"

	"golang.org/x/net/html"

	"olxnative/internal/olx/models"
)

// ErrUnsupportedMarkup reports a page whose expected structure is
// missing entirely (not an ad-listing page, layout changed upstream).
type ErrUnsupportedMarkup struct {
	Detail string
}

func (e *ErrUnsupportedMarkup) Error() string {
	return "parser: unsupported olx.ro markup: " + e.Detail
}

// ParseSearch parses one search/category results page.
func ParseSearch(body []byte, pageURL string) (models.SearchResult, error) {
	res := models.SearchResult{
		Query:   models.SearchQuery{Page: pageOf(pageURL)},
		PageURL: pageURL,
	}
	root, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return res, &ErrUnsupportedMarkup{Detail: "html parse failed: " + err.Error()}
	}

	cards := findTestIDAll(root, "l-card")
	listingGrid := findTestID(root, "listing-grid")
	if len(cards) == 0 && listingGrid == nil {
		return res, &ErrUnsupportedMarkup{Detail: "no listing cards and no listing grid"}
	}

	for _, card := range cards {
		if ls, ok := parseCard(card, pageURL); ok {
			res.Listings = append(res.Listings, ls)
		}
	}

	res.TotalEstimate, res.Note = parseCountMessage(root)
	if fwd := findTestID(root, "pagination-forward"); fwd != nil {
		res.HasNext = true
	}
	if tp, ok := parseTotalPages(root); ok {
		res.TotalPages = tp
	}

	// The DOM carries a real thumbnail src only for the cards in the
	// first viewport; below the fold the server ships OLX's local
	// no_thumbnail placeholder and the real photo URLs live only in the
	// embedded state. Fill the missing thumbnails from the state; it
	// never overrides a real DOM-observed image.
	st := extractPrerenderedState(root)
	if thumbs := stateThumbnails(st); len(thumbs) > 0 {
		for i := range res.Listings {
			if res.Listings[i].ImageURL != "" {
				continue
			}
			if u := thumbs[res.Listings[i].NumericID]; u != "" {
				res.Listings[i].ImageURL = u
			}
		}
	}

	// Secondary source: fill in totals only when the DOM showed real
	// cards but no count message (a listing page without its counter).
	// When the DOM shows no cards at all, the state's advertised totals
	// are ignored too: an empty result stays empty.
	if st != nil && res.TotalEstimate == 0 && len(res.Listings) > 0 {
		l, _ := stateListing(st)
		res.TotalPages, res.TotalEstimate = stateTotals(l)
	}
	if res.TotalPages > 0 && res.TotalEstimate > 0 && !res.HasNext {
		res.HasNext = res.Query.Page < res.TotalPages
	}
	return res, nil
}

// ParseFilters parses the public filter form of a search page, using
// the DOM for labels/options and the embedded state for per-category
// filter keys (observed on the ads of that page, the only key source
// the server markup exposes).
func ParseFilters(body []byte) (models.SearchFilters, error) {
	var out models.SearchFilters
	root, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return out, &ErrUnsupportedMarkup{Detail: "html parse failed: " + err.Error()}
	}

	out.Groups = parseFilterGroups(root)

	if st := extractPrerenderedState(root); st != nil {
		out.Categories = parseCategories(st)
		mergeFilterKeysFromAds(out.Groups, st)
	}
	return out, nil
}

// ParseDetail parses one listing detail page.
func ParseDetail(body []byte, pageURL string) (models.ListingDetail, error) {
	var d models.ListingDetail
	root, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return d, &ErrUnsupportedMarkup{Detail: "html parse failed: " + err.Error()}
	}

	d.URL = pageURL
	d.ID = adIDFromURL(pageURL)

	if t := findTestID(root, "offer_title"); t != nil {
		d.Title = textOf(t)
	}
	if p := findTestID(root, "ad-price-container"); p != nil {
		txt := textOf(p)
		price, cur := parsePriceText(txt)
		d.Price = price
		d.Currency = cur
		d.PriceDisplay = firstLine(txt)
		d.PriceNegotiable = containsNegotiable(txt)
	}
	if desc := findTestID(root, "ad_description"); desc != nil {
		d.Description = descriptionOf(desc)
	}
	if pc := findTestID(root, "ad-parameters-container"); pc != nil {
		d.Parameters = parseDetailParams(pc)
	}
	if name := findTestID(root, "user-profile-user-name"); name != nil {
		d.SellerName = textOf(name)
	}
	if since := findTestID(root, "member-since"); since != nil {
		d.SellerSince = textOf(since)
	}
	if posted := findTestID(root, "ad-posted-at"); posted != nil {
		d.PublishedAt = textOf(posted)
	}
	d.Images = parseGalleryImages(root)
	d.CategoryPath = parseBreadcrumbCategory(root, pageURL)
	d.Favorited = parseFavoriteState(root)

	// The embedded state (secondary source) carries the seller's user
	// UUID (ad.user.uuid), which the DOM never shows; the public
	// ratings service addresses sellers by it.
	if st := extractPrerenderedState(root); st != nil {
		d.SellerUUID = stateSellerUUID(st)
	}

	// Structured data (secondary source): fill only what the DOM left
	// empty, e.g. location and numeric id from schema.org JSON-LD.
	if ld := extractJSONLD(root); ld != nil {
		fillDetailFromJSONLD(&d, ld)
	}
	// The summary's thumbnail is the first gallery photo, from whichever
	// source filled the gallery: a favorite saved from the detail page
	// must carry an image for the favorites row (the favorites list
	// renders ListingSummary.ImageURL, which ParseDetail never filled
	// before — saved rows showed the placeholder only).
	if len(d.Images) > 0 {
		d.ImageURL = d.Images[0]
	}
	if d.Title == "" {
		return d, &ErrUnsupportedMarkup{Detail: "no title on detail page"}
	}
	if d.ID == "" {
		return d, &ErrUnsupportedMarkup{Detail: "no ad id could be derived from the detail URL"}
	}
	return d, nil
}

// ParseFavorites parses the favorites page ("Anunțuri favorite",
// /anunturi-salvate/). Two honest outcomes are possible:
//
//   - the page shows OLX's logged-in favorites grid (the same l-card
//     markup as search results); the ads are parsed as account data;
//   - the page shows the logged-out panel (data-testid
//     "observed-log-in" — verified live 2026-11-29); the result
//     carries LoginRequired and NO listings.
//
// A page with neither the cards nor the panel is unsupported markup:
// the parser fails rather than inventing an empty list.
func ParseFavorites(body []byte, pageURL string) (models.FavoritesPage, error) {
	var res models.FavoritesPage
	root, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return res, &ErrUnsupportedMarkup{Detail: "html parse failed: " + err.Error()}
	}
	res.PageURL = pageURL

	if findTestID(root, "observed-log-in") != nil {
		res.LoginRequired = true
		return res, nil
	}

	cards := findTestIDAll(root, "l-card")
	listingGrid := findTestID(root, "listing-grid")
	if len(cards) == 0 && listingGrid == nil {
		return res, &ErrUnsupportedMarkup{Detail: "no favorites cards and no login panel"}
	}
	for _, card := range cards {
		if ls, ok := parseCard(card, pageURL); ok {
			res.Listings = append(res.Listings, ls)
		}
	}
	if msg := findTestID(root, "listing-count-msg"); msg != nil {
		if n, ok := parseCount(textOf(msg)); ok {
			res.TotalEstimate = n
		}
	}
	if fwd := findTestID(root, "pagination-forward"); fwd != nil {
		res.HasNext = true
	}
	return res, nil
}

// stateSellerUUID extracts the seller's user UUID from the detail
// page's embedded state (window.__PRERENDERED_STATE__ → ad.ad.user).
// It returns "" when the page carries no state or no user object —
// the detail page of a removed ad ships an SPA shell without state.
func stateSellerUUID(st map[string]any) string {
	if st == nil {
		return ""
	}
	ad, ok := st["ad"].(map[string]any)
	if !ok {
		return ""
	}
	inner, ok := ad["ad"].(map[string]any)
	if !ok {
		return ""
	}
	user, ok := inner["user"].(map[string]any)
	if !ok {
		return ""
	}
	return jsonStr(user["uuid"])
}

// parseFavoriteState reads the remote favorite state of an ad from
// the detail page's heart button (data-testid "observe-ad", verified
// live 2026-11-29: aria-label "Salvează ca favorit", aria-disabled).
//
// The logged-in variant of the button could not be verified without an
// account; the parser treats a clear removal label as favorited and,
// when present, trusts aria-pressed. Unverifiable state stays false —
// the parser never guesses a favorite.
func parseFavoriteState(root *html.Node) bool {
	btn := findTestID(root, "observe-ad")
	if btn == nil {
		return false
	}
	if pressed := attrOf(btn, "aria-pressed"); pressed != "" {
		return strings.EqualFold(pressed, "true")
	}
	label := strings.ToLower(attrOf(btn, "aria-label"))
	return strings.Contains(label, "elimin") || strings.Contains(label, "remove")
}

// parseCard extracts one result card. ok is false when the card lacks
// the minimum viable fields (id + title + url).
func parseCard(card *html.Node, pageURL string) (models.ListingSummary, bool) {
	var ls models.ListingSummary
	ls.NumericID = numericIDOf(card)

	// Title + URL + promotion marker come from the title link.
	link := findTestIDWithin(card, "card-title-link")
	if link == nil {
		return ls, false
	}
	href := attrOf(link, "href")
	if href == "" {
		return ls, false
	}
	abs := absolutize(href, pageURL)
	if abs == "" {
		return ls, false
	}
	ls.URL = abs
	ls.ID = adIDFromURL(abs)
	ls.Promoted = isPromotedHref(href)
	for _, a := range link.Attr {
		if a.Key == "aria-label" {
			ls.Title = strings.TrimSpace(a.Val)
		}
	}
	if h4 := findTagWithin(link, "h4"); h4 != nil && ls.Title == "" {
		ls.Title = textOf(h4)
	}
	if ls.Title == "" {
		return ls, false
	}

	if price := findTestIDWithin(card, "ad-price"); price != nil {
		txt := textOf(price)
		ls.Price, ls.Currency = parsePriceText(txt)
		ls.PriceDisplay = firstLine(txt)
		ls.PriceNegotiable = containsNegotiable(txt)
	}
	if loc := findTestIDWithin(card, "location-date"); loc != nil {
		ls.Location, ls.PublishedAt = parseLocationDate(textOf(loc))
	}
	if img := findTagWithin(card, "img"); img != nil {
		if src := attrOf(img, "src"); src != "" && !isPlaceholderImage(src) {
			ls.ImageURL = absolutizeMedia(src, pageURL)
		}
	}
	return ls, true
}

// isPlaceholderImage detects OLX's no-thumbnail placeholder: below the
// fold the server ships cards with a local svg instead of the real
// photo; the real URL is only in the embedded state.
func isPlaceholderImage(src string) bool {
	return strings.Contains(src, "no_thumbnail")
}

// parseCountMessage extracts "Am găsit peste 1.000 rezultate pentru
// tine" style totals, or an honest note when OLX did not find a plain
// match (extended-results message).
func parseCountMessage(root *html.Node) (int64, string) {
	if msg := findTestID(root, "listing-count-msg"); msg != nil {
		txt := textOf(msg)
		if n, ok := parseCount(txt); ok {
			return n, ""
		}
		return 0, strings.TrimSpace(txt)
	}
	return 0, ""
}

// ParsePriceForTest exposes parsePriceText to the golden test package
// without widening the parser's real API surface. It is used only by
// tests; production code never calls it.
func ParsePriceForTest(s string) (float64, string) { return parsePriceText(s) }
