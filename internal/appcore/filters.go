package appcore

import (
	"fmt"
	"strings"

	"olxnative/internal/olx/models"
)

// Price filter keys (verified in stage 4b, see internal/ui/filters.go).
const (
	priceKeyFrom = "filter_float_price:from"
	priceKeyTo   = "filter_float_price:to"
)

func isPriceKey(key string) bool {
	return key == priceKeyFrom || key == priceKeyTo
}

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

func unavailableFilterNote(groups []models.FilterGroup) string {
	labels := unavailableGroups(groups)
	if len(labels) == 0 {
		return ""
	}
	return fmt.Sprintf(
		"Aici funcționează doar filtrul de preț. Numai pe olx.ro: %s.",
		strings.Join(labels, ", "))
}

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

func queryPriceValues(q models.SearchQuery) (from, to string) {
	if v, ok := q.Filters[priceKeyFrom]; ok && len(v) > 0 {
		from = v[0]
	}
	if v, ok := q.Filters[priceKeyTo]; ok && len(v) > 0 {
		to = v[0]
	}
	return from, to
}

func priceFromOf(q models.SearchQuery) string {
	f, _ := queryPriceValues(q)
	return f
}

func priceToOf(q models.SearchQuery) string {
	_, t := queryPriceValues(q)
	return t
}

func filterNoteOf(f *models.SearchFilters) string {
	if f == nil {
		return ""
	}
	return unavailableFilterNote(f.Groups)
}
