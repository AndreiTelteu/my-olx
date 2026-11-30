package ui

import (
	"errors"
	"github.com/gogpu/ui/geometry"
	"strings"
	"testing"

	"olxnative/internal/olx/models"
)

// fakeFavoritesWiring is the minimal FavoritesWiring for panel tests.
type fakeFavoritesWiring struct {
	err error
}

func (f *fakeFavoritesWiring) FetchFavorites(func(FavoritesDelivery)) {}
func (f *fakeFavoritesWiring) ToggleFavorite(_ string, _ bool, deliver func(ToggleDelivery)) {
	deliver(ToggleDelivery{Err: f.err})
}

// TestToggleHeartRollbackOnError pins the honest toggle: the optimistic
// state is rolled back on failure and no fake favorite remains.
func TestToggleHeartRollbackOnError(t *testing.T) {
	p := newPageView("t1", nil, &fakeFavoritesWiring{
		err: &DeliveryError{Kind: ErrKindFeatureUnavailable, Msg: "Nicio schimbare nu a fost aplicată."},
	}, nil, nil)
	p.mode.Set(modeDetail) // the heart is honest only with a detail open
	p.detail.Set(models.ListingDetail{ListingSummary: models.ListingSummary{ID: "IDa1b2c"}, Favorited: false})

	p.toggleHeart()
	// The fake wiring delivers synchronously, so by the time
	// toggleHeart returns the failed optimistic flip must already be
	// rolled back and the status explained honestly.
	if p.detail.Get().Favorited != false {
		t.Fatal("rollback missing after toggle failure")
	}
	if !strings.Contains(p.status.Get(), "Nicio schimbare nu a fost aplicată") {
		t.Fatalf("honest status missing: %q", p.status.Get())
	}
}

// TestToggleHeartNilWiringNoop: without the heart wiring the button
// does nothing (never fakes state).
func TestToggleHeartNilWiringNoop(t *testing.T) {
	p := newPageView("t1", nil, nil, nil, nil)
	p.mode.Set(modeDetail)
	p.detail.Set(models.ListingDetail{ListingSummary: models.ListingSummary{ID: "IDa1b2c"}})
	p.toggleHeart()
	if p.detail.Get().Favorited {
		t.Fatal("nil wiring must not flip the favorite state")
	}
}

// Pure logic of the search panel, tested without a window or a render.

func TestPriceLabelPrefersOLXDisplay(t *testing.T) {
	l := models.ListingSummary{Price: 4800, Currency: "RON", PriceDisplay: "4 800 lei"}
	if got := priceLabel(l); got != "4 800 lei" {
		t.Errorf("priceLabel = %q", got)
	}

	fallback := models.ListingSummary{Price: 350, Currency: "EUR"}
	if got := priceLabel(fallback); got != "350 EUR" {
		t.Errorf("priceLabel fallback = %q", got)
	}

	none := models.ListingSummary{}
	if got := priceLabel(none); got != "fără preț" {
		t.Errorf("priceLabel none = %q", got)
	}
}

func TestLocationLabel(t *testing.T) {
	l := models.ListingSummary{Location: "Bucuresti, Sectorul 4", PublishedAt: "27 noiembrie 2026"}
	if got := locationLabel(l); got != "Bucuresti, Sectorul 4 · 27 noiembrie 2026" {
		t.Errorf("locationLabel = %q", got)
	}
	only := models.ListingSummary{Location: "Arad"}
	if got := locationLabel(only); got != "Arad" {
		t.Errorf("locationLabel only = %q", got)
	}
}

func TestDetailRowsShape(t *testing.T) {
	d := models.ListingDetail{
		ListingSummary: models.ListingSummary{
			ID: "IDa1b2c", Title: "Titlu", PriceDisplay: "7 500 lei",
			Location: "Breaza",
		},
		Description: "Text descriere",
		SellerName:  "Ghib",
		Parameters: []models.Parameter{
			{Value: "Persoana fizica"},
			{Key: "Stare", Value: "Utilizat"},
		},
	}
	rows := detailRows(d)
	if len(rows) != 6 {
		t.Fatalf("rows = %d, want 6: %+v", len(rows), rows)
	}
	if rows[0].kind != "head" || rows[0].text != "Titlu" || rows[0].sub != "7 500 lei" {
		t.Errorf("head row wrong: %+v", rows[0])
	}
	if rows[1].kind != "text" || rows[1].text != "Text descriere" {
		t.Errorf("description row wrong: %+v", rows[1])
	}
	if rows[2].label != "Vânzător" || rows[2].value != "Ghib" {
		t.Errorf("seller row wrong: %+v", rows[2])
	}
	if rows[3].label != "" || rows[3].value != "Persoana fizica" {
		t.Errorf("standalone param wrong: %+v", rows[3])
	}
	if rows[4].label != "Stare" || rows[4].value != "Utilizat" {
		t.Errorf("keyed param wrong: %+v", rows[4])
	}
	if rows[5].label != "Localitate" || rows[5].value != "Breaza" {
		t.Errorf("location row wrong: %+v", rows[5])
	}
}

// TestDescriptionIsNeverClipped pins the honesty rule for listing
// copy: the wrapped description keeps every word and reserves a line of
// height for each wrapped line.
func TestDescriptionIsNeverClipped(t *testing.T) {
	long := strings.Repeat("cuvânt ", 3000)
	w := staticWrappedText(long, wrappedTextOpts{fontSize: 14, lineHeight: 1.55})
	size := w.Layout(nil, geometry.Constraints{MaxWidth: 680, MaxHeight: geometry.Infinity})
	if got := len(strings.Fields(strings.Join(w.lines, " "))); got != 3000 {
		t.Fatalf("wrapped words = %d, want 3000", got)
	}
	if want := float32(14*1.55) * float32(len(w.lines)); size.Height < want-1 {
		t.Fatalf("height = %v, want %v", size.Height, want)
	}
}

func TestDescribeSearchErrorKinds(t *testing.T) {
	cases := map[DeliveryErrorKind]string{
		ErrKindCaptcha:   "CAPTCHA",
		ErrKindAntiBot:   "anti-bot",
		ErrKindRateLimit: "429",
		ErrKindNotFound:  "404",
	}
	for kind, want := range cases {
		msg := describeDeliveryError(&DeliveryError{Kind: kind})
		if !contains(msg, want) {
			t.Errorf("kind %d message %q lacks %q", kind, msg, want)
		}
	}
	if got := describeDeliveryError(&DeliveryError{Kind: ErrKindOther, Msg: "x"}); got == "" {
		t.Error("other kind must still produce a message")
	}
	if got := describeDeliveryError(nil); got != "" {
		t.Errorf("nil error produced %q", got)
	}
	// a foreign error type is rendered honestly, not hidden
	if got := describeDeliveryError(errors.New("boom")); got == "" {
		t.Error("foreign error message missing")
	}
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}
