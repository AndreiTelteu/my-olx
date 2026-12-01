package parser

import (
	"errors"
	"os"
	"testing"
)

// The fixture is synthetic: its shape follows the site's own query, but
// no real answer has been captured (it needs a signed-in account).
func TestParseObservedAds(t *testing.T) {
	body, err := os.ReadFile("testdata/observed_ads.synthetic.json")
	if err != nil {
		t.Fatal(err)
	}
	page, err := ParseObservedAds(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Listings) != 1 || page.TotalEstimate != 2 {
		t.Fatalf("listings=%d total=%d, want the one olx.ro ad of 2", len(page.Listings), page.TotalEstimate)
	}
	l := page.Listings[0]
	if l.ID != "IDaaaa1" || l.PriceDisplay != "1 500 lei" || !l.PriceNegotiable ||
		l.Location != "Cluj-Napoca" || l.PublishedAt != "Reactualizat la 28.11.2026" ||
		l.ImageURL != "https://frankfurt.apollo.olxcdn.com/v1/files/x-RO/image;s=216x152" {
		t.Fatalf("listing = %+v", l)
	}
}

// The live API label may embed the negotiable suffix (the synthetic
// fixture above carries the bare price); the parser must keep the
// plain value and leave the flag to PriceNegotiable.
func TestParseObservedAdsStripsNegotiableSuffixFromLabel(t *testing.T) {
	body := []byte(`{"data":{"clientCompatibleObservedAds":{"data":[
		{"id":100000003,"title":"Anunț sintetic doi","url":"https://olx.ro/d/oferta/anunt-sintetic-doi-IDbbbb2.html",
			"last_refresh_time":"2026-11-28T10:15:00+02:00","location":{"city":{"name":"Iași"}},
			"params":[{"key":"price","value":{"__typename":"PriceParam","value":7500,"negotiable":true,
				"label":"7 500 lei Prețul e negociabil","currency":"RON"}}],
			"promotion":{"top_ad":false}}],"metadata":{"total_elements":1}}}}`)
	page, err := ParseObservedAds(body)
	if err != nil {
		t.Fatal(err)
	}
	l := page.Listings[0]
	if l.PriceDisplay != "7 500 lei" || !l.PriceNegotiable {
		t.Fatalf("PriceDisplay=%q PriceNegotiable=%v, want \"7 500 lei\" + true", l.PriceDisplay, l.PriceNegotiable)
	}
}

func TestParseObservedAdsNeverInventsAnEmptyList(t *testing.T) {
	_, err := ParseObservedAds([]byte(`{"errors":[{"message":"Unauthorized"}]}`))
	if !errors.Is(err, ErrObservedUnauthorized) {
		t.Fatalf("err = %v, want unauthorized", err)
	}
	for _, body := range []string{`{}`, `<html>`, `{"errors":[{"message":"boom"}]}`} {
		if _, err := ParseObservedAds([]byte(body)); err == nil {
			t.Errorf("%q must be an error", body)
		}
	}
}
