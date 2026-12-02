package client

import (
	"fmt"
	"net/url"
	"strings"

	"myolx/internal/olx/models"
)

// URL builders for the page shapes olx.ro serves today. They encode
// what was verified against the live site in stage 2 and re-verified,
// with an expanded bounded pass, in stage 4b (2026-11-29; see
// docs/research/stage4b-filters-categories-images.md):
//
//   - free-text search: https://www.olx.ro/oferte/q-<text>/?page=N
//   - category browse (no text): /<slug-chain>/ — e.g. /imobiliare/,
//     /imobiliare/apartamente-garsoniere-de-vanzare/,
//     /piese-auto/componente-auto/ (verified live)
//   - category + text: /<slug-chain>/q-<text>/ (verified live)
//   - page number: ?page=N (1 means absent; verified on both shapes)
// - price range: ?search[filter_float_price:from|to]=X — restrictive
// values shrink the result set; verified live. Other filter keys,
// even with values copied from the page's own filter options, answer
// HTTP 404 (or are silently ignored on category pages): search[state],
// search[brand], search[compartimentare], search[constructie],
// search[floor], search[photos] (ignored).
// - sort: ?search[order]=<value> — re-verified live on 2026-12-02: the
// ascending-order URL now renders the organic result list, its prices
// non-decreasing (the stage-4b finding that the ordered page lacked
// organic cards no longer holds; the stage-4b research doc keeps the
// old observation). Only the values of the site's own "Sortează după"
// control are accepted; anything else would gamble on undocumented
// site behavior.
//
// Anything else cannot be applied through public HTML URLs today.
// This is reported honestly instead of guessed.

// SearchURL builds the absolute URL for one SearchQuery against this
// client's base URL. CategoryID carries the category's slug chain from
// the root ("imobiliare/apartamente-garsoniere-de-vanzare"), exactly
// the shapes verified live; filter keys not verified against the live
// site produce an error rather than a silently ignored filter.
func (c *Client) SearchURL(q models.SearchQuery) (string, error) {
	if q.Text == "" && q.CategoryID == "" {
		return "", fmt.Errorf("search: at least one of text or category is required")
	}
	slug := slugify(q.Text)
	var path string
	switch {
	case slug != "":
		path = "/oferte/q-" + slug + "/"
		if chain := categoryPath(q.CategoryID); chain != "" {
			path = "/" + chain + "/q-" + slug + "/"
		}
	case q.CategoryID != "":
		chain := categoryPath(q.CategoryID)
		if chain == "" {
			return "", fmt.Errorf("search: category %q is not a usable olx.ro slug chain", q.CategoryID)
		}
		path = "/" + chain + "/"
	default:
		path = "/oferte/"
	}

	vals := url.Values{}
	for key, list := range q.Filters {
		if !knownFilterKey(key) {
			return "", fmt.Errorf("search: filter key %q is not known to work in public olx.ro URLs", key)
		}
		for _, v := range list {
			if key == SortFilterKey && !knownSortValues[v] {
				return "", fmt.Errorf("search: sort %q is not one the live olx.ro sort options", v)
			}
			vals.Add("search["+key+"]", v)
		}
	}
	if q.Page > 1 {
		vals.Set("page", fmt.Sprint(q.Page))
	}
	full := c.base + path
	if enc := vals.Encode(); enc != "" {
		full += "?" + enc
	}
	return full, nil
}

// SortFilterKey is the public olx.ro filter key of the results sort
// ("search[order]"), re-verified live on 2026-12-02.
const SortFilterKey = "order"

// knownFilterKey lists the filter keys verified against the live site
// to actually apply through public server-rendered URLs (stage-2, the
// 2026-11-29 stage-4b re-verification and the 2026-12-02 sort
// re-verification).
func knownFilterKey(key string) bool {
	switch key {
	case "filter_float_price:from", "filter_float_price:to", SortFilterKey:
		return true
	}
	return false
}

// categoryPath normalizes one category slug chain into the URL path
// segments verified live ("a/b/c"). Every segment is slugified and
// must stay non-empty; empty segments or unusable chains are rejected
// so the URL builder never guesses or silently repairs a category URL.
// knownSortValues are the sort values of the live "Sortează după"
// control (re-read from its DOM on 2026-12-02). Any other value means
// the site changed and the URL builder refuses to guess.
var knownSortValues = map[string]bool{
	"relevance:desc":          true,
	"created_at:desc":         true,
	"filter_float_price:asc":  true,
	"filter_float_price:desc": true,
}

func categoryPath(categoryID string) string {
	var segs []string
	for _, s := range strings.Split(strings.TrimSpace(categoryID), "/") {
		slug := slugify(s)
		if slug == "" {
			return ""
		}
		segs = append(segs, slug)
	}
	return strings.Join(segs, "/")
}

// FavoritesPath is the observed URL path of the account favorites
// page ("Anunțuri favorite"), served on the public www host; the
// logged-in content requires the session cookies in the jar.
const FavoritesPath = "/anunturi-salvate/search/"

// FavoritesURL builds the absolute favorites page URL against this
// client's base URL.
func (c *Client) FavoritesURL() string { return c.base + FavoritesPath }

// RootURL returns the absolute homepage URL; the homepage embeds the
// same prerendered state the search parser reads (category tree).
func (c *Client) RootURL() string { return c.base + "/" }

// DetailURL returns the absolute URL of a listing summary.
func DetailURL(l models.ListingSummary) string {
	if strings.HasPrefix(l.URL, "https://") {
		return l.URL
	}
	if strings.HasPrefix(l.URL, "/") {
		return BaseURL + l.URL
	}
	return l.URL
}

// BaseURL is the production https root all built URLs use. Tests
// override it through Options.BaseURL.
const BaseURL = "https://www.olx.ro"

// AuthBaseURL is the production root of OLX's web login host, reachable
// only through ProbeLogin (never through the public Get policy).
const AuthBaseURL = "https://auth.olx.ro"

// slugify lowercases, maps Romanian diacritics to their base letters,
// drops other symbols and joins runs of non-alphanumerics with single
// dashes, matching the way OLX normalizes search text into q-slugs.
func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastDash := true // avoid leading dash
	for _, r := range s {
		var out rune
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			out = r
		case r == 'ă' || r == 'â':
			out = 'a'
		case r == 'ș' || r == 'ş':
			out = 's'
		case r == 'ț' || r == 'ţ':
			out = 't'
		case r == 'î':
			out = 'i'
		case r == 'é' || r == 'è':
			out = 'e'
		case r >= 'A' && r <= 'Z':
			out = r + ('a' - 'A')
		case r == ' ' || r == '-' || r == '_' || r == '.' || r == ',' || r == '/' || r == '+' || r == '&':
			out = '-'
		default:
			continue
		}
		if out == '-' {
			if lastDash {
				continue
			}
			lastDash = true
		} else {
			lastDash = false
		}
		b.WriteRune(out)
	}
	return strings.Trim(b.String(), "-")
}
