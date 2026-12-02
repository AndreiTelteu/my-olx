package appcore

import (
	"testing"

	"myolx/internal/olx/models"
)

func TestBuildFilterQueryKeepsSort(t *testing.T) {
	base, err := models.NewSearchQuery("apartament", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	base.Filters[sortKey] = []string{"created_at:desc"}

	q := buildFilterQuery(base, "500", "1000")
	if sortOf(q) != "created_at:desc" {
		t.Errorf("sort lost while applying price: %q", sortOf(q))
	}
	if q.Filters[priceKeyFrom] == nil || q.Filters[priceKeyFrom][0] != "500" {
		t.Error("price-from missing")
	}
	if q.Filters[priceKeyTo] == nil || q.Filters[priceKeyTo][0] != "1000" {
		t.Error("price-to missing")
	}
}

func TestSortOf(t *testing.T) {
	q, _ := models.NewSearchQuery("bicicleta", "", 1)
	if got := sortOf(q); got != "" {
		t.Errorf("sortOf = %q, want empty (site default)", got)
	}
	q.Filters[sortKey] = []string{"filter_float_price:desc"}
	if got := sortOf(q); got != "filter_float_price:desc" {
		t.Errorf("sortOf = %q, want filter_float_price:desc", got)
	}
}
