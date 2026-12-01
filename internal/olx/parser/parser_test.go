package parser_test

import (
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"olxnative/internal/olx/models"
	"olxnative/internal/olx/parser"
)

// updateGolden regenerates the golden files when -update-golden is
// passed. Golden output must otherwise never change silently: any diff
// needs a conscious review of the new parsing behavior.
var updateGolden = flag.Bool("update-golden", false, "rewrite golden files")

const searchURL = "https://www.olx.ro/oferte/q-bicicleta/?page=1"
const favoritesURL = "https://www.olx.ro/anunturi-salvate/search/"

// searchPageFixture is the minimized real capture of the live search
// results page (see testdata/search_page.html).
func TestSearchGolden(t *testing.T) {
	body := readFixture(t, "search_page.html")
	got, err := parser.ParseSearch(body, searchURL)
	if err != nil {
		t.Fatalf("ParseSearch: %v", err)
	}
	golden(t, "search_page.golden.json", got)
}

// filtersGolden checks the filter form and category tree parsing.
func TestFiltersGolden(t *testing.T) {
	body := readFixture(t, "search_page.html")
	got, err := parser.ParseFilters(body)
	if err != nil {
		t.Fatalf("ParseFilters: %v", err)
	}
	golden(t, "search_filters.golden.json", got)
}

// detailGolden checks the listing detail parsing.
func TestDetailGolden(t *testing.T) {
	body := readFixture(t, "detail_page.html")
	got, err := parser.ParseDetail(body,
		"https://www.olx.ro/d/oferta/bicicleta-canyon-spectral-al6-2024-xl-IDl6Z2n.html")
	if err != nil {
		t.Fatalf("ParseDetail: %v", err)
	}
	golden(t, "detail_page.golden.json", got)
}

// TestFavoritesGolden checks the synthetic favorites page (wrapper
// synthetic, real card markup — see the fixture header): four account
// listings with pagination.
func TestFavoritesGolden(t *testing.T) {
	body := readFixture(t, "favorites_page.synthetic.html")
	got, err := parser.ParseFavorites(body, favoritesURL)
	if err != nil {
		t.Fatalf("ParseFavorites: %v", err)
	}
	golden(t, "favorites_page.golden.json", got)
}

// TestFavoritesLoggedOutGolden pins the honest logged-out outcome:
// LoginRequired is reported and no listings are invented.
func TestFavoritesLoggedOutGolden(t *testing.T) {
	body := readFixture(t, "favorites_loggedout.synthetic.html")
	got, err := parser.ParseFavorites(body, favoritesURL)
	if err != nil {
		t.Fatalf("ParseFavorites: %v", err)
	}
	golden(t, "favorites_loggedout.golden.json", got)
}

// TestFavoritesUnsupportedMarkup: a page without cards and without
// the login panel must fail, never return a silently empty list.
func TestFavoritesUnsupportedMarkup(t *testing.T) {
	body := readFixture(t, "detail_removed.html")
	_, err := parser.ParseFavorites(body, favoritesURL)
	var unsupported *parser.ErrUnsupportedMarkup
	if !errors.As(err, &unsupported) {
		t.Fatalf("want ErrUnsupportedMarkup, got %v", err)
	}
}

// TestDetailSellerUUID pins the seller uuid extraction from the real
// embedded state shape (window.__PRERENDERED_STATE__ → ad.ad.user):
// the ratings service addresses sellers by it, so a captured uuid
// must survive parsing exactly.
func TestDetailSellerUUID(t *testing.T) {
	body := readFixture(t, "detail_state.synthetic.html")
	got, err := parser.ParseDetail(body,
		"https://www.olx.ro/d/oferta/persoana-fizica-vand-apartement-1-camera-floresti-str-florilor-3-min-de-jysk-IDl6Ten.html")
	if err != nil {
		t.Fatalf("ParseDetail: %v", err)
	}
	if got.SellerUUID != "c3fef2b0-d417-468a-afe1-06eb72339453" {
		t.Fatalf("SellerUUID = %q, want the captured uuid", got.SellerUUID)
	}
}

// TestDetailSellerUUIDAbsent checks the honest absence path: the older
// capture (detail_page.html) ships no embedded state at all, so the
// uuid stays empty and the UI must not invent a profile link.
func TestDetailSellerUUIDAbsent(t *testing.T) {
	body := readFixture(t, "detail_page.html")
	got, err := parser.ParseDetail(body,
		"https://www.olx.ro/d/oferta/bicicleta-canyon-spectral-al6-2024-xl-IDl6Z2n.html")
	if err != nil {
		t.Fatalf("ParseDetail: %v", err)
	}
	if got.SellerUUID != "" {
		t.Fatalf("SellerUUID = %q, want empty without embedded state", got.SellerUUID)
	}
}

// TestDetailFavoriteStateLoggedOut pins the observed logged-out heart:
// aria-label "Salvează ca favorit" and no aria-pressed → not favorited.
func TestDetailFavoriteStateLoggedOut(t *testing.T) {
	body := readFixture(t, "detail_page.html")
	d, err := parser.ParseDetail(body,
		"https://www.olx.ro/d/oferta/bicicleta-canyon-spectral-al6-2024-xl-IDl6Z2n.html")
	if err != nil {
		t.Fatalf("ParseDetail: %v", err)
	}
	if d.Favorited {
		t.Fatal("logged-out detail page must not report Favorited")
	}
}

// TestDetailFavoriteStateLoggedIn covers the unverifiable-without-
// account variants in synthetic markup: aria-pressed=true and the
// removal label both read as favorited.
func TestDetailFavoriteStateLoggedIn(t *testing.T) {
	cases := map[string]string{
		"pressed":    `<button type="button" data-testid="observe-ad" aria-label="Elimină din favorite" aria-pressed="true"></button>`,
		"label-only": `<button type="button" data-testid="observe-ad" aria-label="Elimină din favorite"></button>`,
	}
	for name, btn := range cases {
		page := `<!doctype html><html><body><div data-testid="detail-scope"><h4 data-testid="offer_title">T</h4>` + btn + `</div></body></html>`
		d, err := parser.ParseDetail([]byte(page), "https://www.olx.ro/d/oferta/x-IDa1b2c.html")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !d.Favorited {
			t.Errorf("%s: want Favorited=true", name)
		}
	}
}

// TestPromotedVsOrganic verifies the promoted/organic split observed on
// the live page at capture time: 12 promoted, 40 organic, interleaved
// by OLX, with organic results preserved in place.
func TestPromotedVsOrganic(t *testing.T) {
	body := readFixture(t, "search_page.html")
	res, err := parser.ParseSearch(body, searchURL)
	if err != nil {
		t.Fatalf("ParseSearch: %v", err)
	}
	promoted, organic := 0, 0
	for _, l := range res.Listings {
		if l.Promoted {
			promoted++
		} else {
			organic++
		}
	}
	if promoted != 12 || organic != 40 {
		t.Errorf("promuted=%d organic=%d, want 12/40", promoted, organic)
	}
	// promoted cards must come with the promoted URL marker stripped
	// from the stored URL (tracking-free canonical link)
	for _, l := range res.Listings {
		if strings.Contains(l.URL, "search_reason") {
			t.Errorf("listing %s URL keeps tracking query: %s", l.ID, l.URL)
		}
		if err := l.Validate(); err != nil {
			t.Errorf("listing %s invalid: %v", l.ID, err)
		}
	}
}

// TestSearchMalformed checks that a structurally broken page (captured
// markup mangled beyond recognition) fails with ErrUnsupportedMarkup
// instead of panicking or fabricating data.
func TestSearchMalformed(t *testing.T) {
	body := readFixture(t, "malformed_search.html")
	res, err := parser.ParseSearch(body, searchURL)
	if err == nil {
		t.Fatalf("expected error for malformed page, got %+v", res)
	}
	var unsupported *parser.ErrUnsupportedMarkup
	if !asUnsupported(err, unsupported) {
		t.Fatalf("error %v is not *ErrUnsupportedMarkup", err)
	}
}

// TestSearchNoCardsWithState checks the honest path when the DOM has no
// cards: the parser does NOT substitute ads or advertised totals from
// the embedded state (state is secondary and must not invent data the
// DOM did not show); the result is a clean empty page.
func TestSearchNoCardsWithState(t *testing.T) {
	body := readFixture(t, "state_without_cards.html")
	res, err := parser.ParseSearch(body, searchURL)
	if err != nil {
		t.Fatalf("ParseSearch: %v", err)
	}
	if !res.Empty() {
		t.Fatalf("expected empty result, got %d listings", len(res.Listings))
	}
	if res.TotalEstimate != 0 || res.TotalPages != 0 || res.HasNext {
		t.Errorf("state totals leaked into an empty DOM page: %+v", res)
	}
}

// TestDetail404LikePage checks that a "removed listing" page (real
// 404 body shape: SPA shell without any detail content) fails cleanly.
func TestDetail404LikePage(t *testing.T) {
	body := readFixture(t, "detail_removed.html")
	_, err := parser.ParseDetail(body,
		"https://www.olx.ro/d/oferta/vand-licenta-taxi-cu-masina-IDh9JoE.html")
	if err == nil {
		t.Fatal("expected error for removed listing page")
	}
}

// TestPriceVariants covers the price display shapes observed on live
// OLX pages (and the honest fallbacks for text-only states).
func TestPriceVariants(t *testing.T) {
	cases := []struct {
		in       string
		price    float64
		currency string
		neg      bool
	}{
		{"4 800 lei", 4800, "RON", false},
		{"1 336,91 lei", 1336.91, "RON", false},
		{"700 EUR", 700, "EUR", false},
		{"350 €", 350, "EUR", false},
		{"1 200 lei Prețul e negociabil", 1200, "RON", true},
		{"Prețul e negociabil", 0, "", true},
		{"Gratuit", 0, "", false},
		{"", 0, "", false},
	}
	for _, tc := range cases {
		p, cur := parsePrice(tc.in)
		if p != tc.price || cur != tc.currency {
			t.Errorf("parsePrice(%q) = %v %q, want %v %q", tc.in, p, cur, tc.price, tc.currency)
		}
	}
}

// golden compares got with the golden file byte-for-byte (after
// canonical JSON encoding with sorted map keys).
func golden(t *testing.T, name string, got any) {
	t.Helper()
	data, err := json.MarshalIndent(goldenNormalize(got), "", "  ")
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	data = append(data, '\n')
	path := filepath.Join("testdata", name)
	if *updateGolden {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatalf("write golden %s: %v", name, err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (run with -update-golden to create)", name, err)
	}
	if string(want) != string(data) {
		t.Errorf("%s: parsed output differs from golden byte-for-byte; diff:\n%s",
			name, firstDiff(string(want), string(data)))
	}
}

// goldenNormalize removes capture-time variance so goldens stay stable:
// listing order and content are exact; only nothing else varies here.
// (Kept as an identity hook for future fields like fetched-at.)
func goldenNormalize(v any) any { return v }

func firstDiff(a, b string) string {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			lo := i - 120
			if lo < 0 {
				lo = 0
			}
			return "want ..." + a[lo:i] + "\ngot  ..." + b[lo:i]
		}
	}
	return "length differs"
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func parsePrice(s string) (float64, string) {
	// exercise the unexported logic through the exported detail parse
	// helper exposed for tests
	return parser.ParsePriceForTest(s)
}

func asUnsupported(err error, _ *parser.ErrUnsupportedMarkup) bool {
	var target *parser.ErrUnsupportedMarkup
	return errors.As(err, &target)
}

var _ = models.ListingSummary{} // keep models import for golden docs
