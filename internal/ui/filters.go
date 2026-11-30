package ui

// Filter-panel logic (stage 4b), kept pure and offline-testable.
//
// Honesty contract (verified live 2026-11-29, docs/research/
// stage4b-filters-categories-images.md): of all the filter groups an
// olx.ro search page offers, only the price range
// (search[filter_float_price:from|to]) actually applies through
// public server-rendered URLs. Every other group — even with values
// copied from the page's own options — answers 404 or is silently
// ignored, and search[order] breaks the organic result list. The UI
// therefore renders: working price inputs, and one honest Romanian
// line listing the groups that cannot be applied here.

import (
	"fmt"
	"strings"

	"olxnative/internal/olx/models"
)

// priceKeys are the two verified filter keys.
const (
	priceKeyFrom = "filter_float_price:from"
	priceKeyTo   = "filter_float_price:to"
)

// isPriceKey reports whether key is one of the verified price keys.
func isPriceKey(key string) bool {
	return key == priceKeyFrom || key == priceKeyTo
}

// unavailableGroups returns the labels of filter groups that cannot
// be applied through public URLs (everything except the price range).
func unavailableGroups(groups []models.FilterGroup) []string {
	var out []string
	for _, g := range groups {
		if isPriceKey(g.Key) && g.Kind == "range" {
			continue
		}
		out = append(out, g.Label)
	}
	return out
}

// unavailableFilterNote is the one honest Romanian line shown under
// the filter row when the page offers groups beyond the price range.
func unavailableFilterNote(groups []models.FilterGroup) string {
	labels := unavailableGroups(groups)
	if len(labels) == 0 {
		return ""
	}
	return fmt.Sprintf(
		"Aici funcționează doar filtrul de preț. Numai pe olx.ro: %s.",
		strings.Join(labels, ", "))
}

// buildFilterQuery derives the new query for an applied price range:
// the current query's text/category are kept, the page resets to 1
// (a filter change is a new search, browser semantics), and the price
// keys are set only for the values actually typed.
func buildFilterQuery(base models.SearchQuery, from, to string) models.SearchQuery {
	q := base
	q.Page = 1
	q.Filters = map[string][]string{}
	if from = normalizePrice(from); from != "" {
		q.Filters[priceKeyFrom] = []string{from}
	}
	if to = normalizePrice(to); to != "" {
		q.Filters[priceKeyTo] = []string{to}
	}
	return q
}

// clearFilterQuery derives the query with every filter removed.
func clearFilterQuery(base models.SearchQuery) models.SearchQuery {
	q := base
	q.Page = 1
	q.Filters = map[string][]string{}
	return q
}

// normalizePrice keeps digits and one optional 1-2 digit decimal
// part ("," or "."; the site displays decimal commas). Ambiguous or
// decorated input ("1.000", "5 lei", "+150") is refused honestly —
// never silently coerced into a different number.
func normalizePrice(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Replace(s, ",", ".", 1)
	if s == "" {
		return ""
	}
	dot := strings.Index(s, ".")
	intPart, fracPart := s, ""
	if dot >= 0 {
		intPart, fracPart = s[:dot], s[dot+1:]
		if len(fracPart) < 1 || len(fracPart) > 2 {
			return ""
		}
		for i := 0; i < len(fracPart); i++ {
			if fracPart[i] < '0' || fracPart[i] > '9' {
				return ""
			}
		}
	}
	if intPart == "" {
		return ""
	}
	for i := 0; i < len(intPart); i++ {
		if intPart[i] < '0' || intPart[i] > '9' {
			return ""
		}
	}
	return s
}

// queryPriceValues extracts the price range of a query for the UI
// ("", when the key is absent).
func queryPriceValues(q models.SearchQuery) (from, to string) {
	if v, ok := q.Filters[priceKeyFrom]; ok && len(v) > 0 {
		from = v[0]
	}
	if v, ok := q.Filters[priceKeyTo]; ok && len(v) > 0 {
		to = v[0]
	}
	return from, to
}

// hasFilters reports whether a query carries any filter values.
func hasFilters(q models.SearchQuery) bool { return len(q.Filters) > 0 }

// --- pagination ---

// pageLinkKind distinguishes real page numbers from ellipsis gaps.
type pageLinkKind int

const (
	pageLinkNum pageLinkKind = iota
	pageLinkGap
)

// pageLink is one entry of the pagination row.
type pageLink struct {
	Kind pageLinkKind
	Num  int
}

// pageWindow builds the bounded page-number window shown between the
// Prev/Next controls: 1, a gap, current±2, a gap, total. Neighbors of
// the edges collapse (no lonely gaps). cur and total are clamped;
// total <= 1 yields an empty window.
func pageWindow(cur, total int) []pageLink {
	if cur < 1 {
		cur = 1
	}
	if total < 1 {
		total = 1
	}
	if cur > total {
		cur = total
	}
	if total <= 1 {
		return nil
	}
	lo, hi := cur-2, cur+2
	if lo < 2 {
		lo = 2
	}
	if hi > total-1 {
		hi = total - 1
	}
	var out []pageLink
	out = append(out, pageLink{pageLinkNum, 1})
	if lo > 2 {
		out = append(out, pageLink{pageLinkGap, 0})
	}
	for p := lo; p <= hi; p++ {
		out = append(out, pageLink{pageLinkNum, p})
	}
	if hi < total-1 {
		out = append(out, pageLink{pageLinkGap, 0})
	}
	if total > 1 {
		out = append(out, pageLink{pageLinkNum, total})
	}
	return out
}

// clampPage keeps a requested page within 1..models.MaxPage (the
// client refuses beyond that).
func clampPage(n int) int {
	if n < 1 {
		return 1
	}
	if n > models.MaxPage {
		return models.MaxPage
	}
	return n
}
