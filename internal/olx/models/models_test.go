package models_test

import (
	"strings"
	"testing"

	"olxnative/internal/olx/models"
)

func TestNewSearchQueryDefaults(t *testing.T) {
	q, err := models.NewSearchQuery("  apartament 2 camere  ", "", 0)
	if err != nil {
		t.Fatalf("NewSearchQuery: %v", err)
	}
	if q.Text != "apartament 2 camere" {
		t.Errorf("Text = %q, want trimmed value", q.Text)
	}
	if q.Page != 1 {
		t.Errorf("Page = %d, want 1", q.Page)
	}
	if q.Filters == nil {
		t.Error("Filters must be initialized")
	}
}

func TestNewSearchQueryValidation(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		categoryID string
		page       int
		wantErr    bool
	}{
		{"text only", "opel astra", "", 1, false},
		{"category only", "", "imobiliare-apartamente-2-camere", 1, false},
		{"both empty", "", "", 1, true},
		{"whitespace only", "   ", "", 1, true},
		{"page too low", "opel astra", "", 0, false}, // 0 normalizes to 1
		{"negative page", "opel astra", "", -3, true},
		{"page over max", "", "auto", models.MaxPage + 1, true},
		{"max page ok", "opel astra", "", models.MaxPage, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := models.NewSearchQuery(tc.text, tc.categoryID, tc.page)
			if (err != nil) != tc.wantErr {
				t.Fatalf("NewSearchQuery(%q, %q, %d) error = %v, wantErr %v",
					tc.text, tc.categoryID, tc.page, err, tc.wantErr)
			}
		})
	}
}

func TestListingValidation(t *testing.T) {
	valid := models.ListingSummary{ID: "123", URL: "https://www.olx.ro/d/oferta/123.html"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	noID := models.ListingSummary{URL: "https://www.olx.ro"}
	if err := noID.Validate(); err == nil || !strings.Contains(err.Error(), "empty ID") {
		t.Errorf("empty ID: got %v, want empty-ID error", err)
	}

	noURL := models.ListingSummary{ID: "123"}
	if err := noURL.Validate(); err == nil || !strings.Contains(err.Error(), "empty URL") {
		t.Errorf("empty URL: got %v, want empty-URL error", err)
	}
}

func TestSearchResultEmpty(t *testing.T) {
	if (models.SearchResult{}).Empty() != true {
		t.Error("a result with no listings must be Empty")
	}
	withListings := models.SearchResult{Listings: []models.ListingSummary{{ID: "1", URL: "https://www.olx.ro"}}}
	if withListings.Empty() != false {
		t.Error("a result with listings must not be Empty")
	}
}
