package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/gogpu/gg"
	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/render"
	"github.com/gogpu/ui/uitest"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/olx/models"
)

// TestRailLabelIsPlainCenteredSecondaryText pins the filter-rail label:
// readable secondary text on the control line, NOT a muted disabled
// button (a label must not pretend to be clickable or read as broken).
func TestRailLabelIsPlainCenteredSecondaryText(t *testing.T) {
	w := filterLabel("Preț: de la").(*railLabel)
	w.Layout(nil, geometry.Constraints{MaxWidth: 400, MaxHeight: 100})
	if got := w.Bounds().Height(); got != DefaultTheme().ControlH {
		t.Fatalf("rail label height = %v, want control height %v", got, DefaultTheme().ControlH)
	}
	c := &uitest.MockCanvas{}
	w.Draw(nil, c)
	if len(c.Texts) != 1 {
		t.Fatalf("rail label drew %d texts, want 1", len(c.Texts))
	}
	call := c.Texts[0]
	if call.Text != "Preț: de la" {
		t.Fatalf("rail label text = %q", call.Text)
	}
	if call.Color != DefaultTheme().TextSecondary {
		t.Fatalf("rail label color = %+v, want TextSecondary", call.Color)
	}
	if call.Color == DefaultTheme().TextMuted {
		t.Fatal("rail label must not render as muted/disabled text")
	}
}

// TestPaginationHiddenOnDetail pins the redesign fix: pagination belongs
// to the results list; on a listing detail it must not render stale
// page controls over the article.
func TestPaginationHiddenOnDetail(t *testing.T) {
	p := newPageView("t1", &fakeTabWiring{}, nil, nil, nil)
	p.pageTotal.Set(5)
	p.pageCurrent.Set(2)
	row := newPaginationRow(p, DefaultTheme())
	gate := newModeGate(row, p, func(m viewMode) bool { return m != modeDetail })

	p.mode.Set(modeResults)
	if !gate.shown() {
		t.Fatal("pagination must show in results mode")
	}
	p.mode.Set(modeDetail)
	if gate.shown() {
		t.Fatal("pagination must not show on a listing detail")
	}
	p.mode.Set(modeResults)
	if cur, total, _ := p.pagination(); cur != 2 || total != 5 {
		t.Fatalf("pagination state lost: cur=%d total=%d", cur, total)
	}
}

// TestNightStandardCanonTokens pins the user-locked canon world: a
// dark-only category-standard app with the single #2563EB accent,
// hairline discipline, 4px spacing and verified contrast; nothing invented.
func TestNightStandardCanonTokens(t *testing.T) {
	th := DefaultTheme()
	if th.RadiusCard != 12 || th.RadiusControl != 6 {
		t.Fatalf("radius = control %v card %v, want 6/12", th.RadiusControl, th.RadiusCard)
	}
	if th.SpaceXS != 4 || th.SpaceSM != 8 || th.SpaceMD != 16 || th.SpaceLG != 24 || th.SpaceXL != 32 {
		t.Fatalf("spacing scale not 4px: %+v", th)
	}
	// dark-only: every surface is near-black
	if lum(th.Root) > 0.02 || lum(th.Surface) > 0.02 || lum(th.Card) > 0.02 {
		t.Fatalf("surfaces not dark-only: root=%+v surface=%+v card=%+v", th.Root, th.Surface, th.Card)
	}
	// honest accent + contrast floor (WCAG AA 4.5:1) for primary action + text
	if contrastRatio(th.OnAccent, th.Accent) < 4.5 {
		t.Fatalf("OnAccent on Accent = %.2f:1, want >=4.5", contrastRatio(th.OnAccent, th.Accent))
	}
	if contrastRatio(th.TextPrimary, th.Root) < 4.5 {
		t.Fatalf("TextPrimary on Root = %.2f:1, want >=4.5", contrastRatio(th.TextPrimary, th.Root))
	}
	if contrastRatio(th.TextSecondary, th.Root) < 4.5 {
		t.Fatalf("TextSecondary on Root = %.2f:1, want >=4.5", contrastRatio(th.TextSecondary, th.Root))
	}
}

func lum(c widget.Color) float32 {
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

func lin(v float32) float32 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return float32(math.Pow(float64((v+0.055)/1.055), 2.4))
}

func contrastRatio(a, b widget.Color) float32 {
	la, lb := lum(a), lum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// TestTabsNeverOverlap pins the rail's geometry under load: however
// many tabs are open, browsable rows keep one constant full width
// (they scroll, they never shrink), the visible rows stay inside the
// scroll region, nothing overlaps the header's "+" or the pinned
// fixed rows, and the selected tab is always scrolled into view.
func TestTabsNeverOverlap(t *testing.T) {
	for _, height := range []float32{480, 720, 1080} {
		for _, extra := range []int{0, 2, 8, 20, 60} {
			hub, _ := buildDispatchShell(t)
			for range extra {
				hub.openNewSearchTab(true)
			}
			w := newSidebarWidget(hub)
			w.computeLayout(geometry.Sz(th_.RailWidth, height))
			rowW := th_.RailWidth - 2*railPadX
			for i, it := range hub.items {
				if it.fixed {
					continue
				}
				if got := w.tabRects[i].Width(); math.Abs(float64(got-rowW)) > 0.01 {
					t.Errorf("h=%v tabs=%d: row %d is %v wide, want the full %v", height, extra+1, i, got, rowW)
				}
			}
			// Visible browsable rows (inside the scroll region) must not
			// overlap each other, the "+" header or the pinned rows.
			visible := func(r geometry.Rect) bool {
				return r.Min.Y >= w.rowsRegion.Min.Y && r.Max.Y <= w.rowsRegion.Max.Y
			}
			var vis []geometry.Rect
			for i, it := range hub.items {
				if it.fixed || !visible(w.tabRects[i]) {
					continue
				}
				vis = append(vis, w.tabRects[i])
			}
			for i, a := range vis {
				if a.Max.Y > w.rowsRegion.Max.Y {
					t.Errorf("h=%v tabs=%d: visible row %d leaves the region: %+v", height, extra+1, i, a)
				}
				for j, b := range vis[i+1:] {
					if a.Min.Y < b.Max.Y && b.Min.Y < a.Max.Y {
						t.Errorf("h=%v tabs=%d: rows %d and %d overlap", height, extra+1, i, i+1+j)
					}
				}
			}
			// Header and pinned fixed rows never collide with anything.
			if w.newTabRect.Max.Y > w.rowsRegion.Min.Y {
				t.Errorf("h=%v: header leaves the rows region", height)
			}
			for i, it := range hub.items {
				if !it.fixed {
					continue
				}
				if w.tabRects[i].Min.Y < w.rowsRegion.Max.Y {
					t.Errorf("h=%v: fixed row %d enters the rows region", height, i)
				}
			}
			// The selected browsable tab is scrolled into view.
			sel := w.hub.selected
			if !hub.items[sel].fixed {
				r := w.tabRects[sel]
				if r.Min.Y < w.rowsRegion.Min.Y || r.Max.Y > w.rowsRegion.Max.Y {
					t.Errorf("h=%v tabs=%d: selected row not in view: %+v", height, extra+1, r)
				}
			}
		}
	}
}

// th_ is the shared test theme (the redesign tests read tokens, the
// rail reads them too).
var th_ = DefaultTheme()

// TestTextWidthCoversRealMeasurement keeps the layout estimate honest
// against the embedded font: wrapped copy must not overflow its box.
func TestTextWidthCoversRealMeasurement(t *testing.T) {
	dc := gg.NewContext(10, 10)
	defer func() { _ = dc.Close() }()
	canvas := render.NewCanvas(dc, 10, 10)
	samples := []string{
		"Aici funcționează doar filtrul de preț. Numai pe olx.ro: Brand, Stare.",
		"Vand Bicicleta canyon spectral al6 2024 intr-o stare perfecta fara zgarieturi",
		"Formularul nu transmite datele: în această etapă autentificarea se încearcă",
		"Apasă „Reîmprospătează” pentru a încărca lista reală din contul tău OLX.",
		"Bicicleta canyon spectral al6 2024 xl",
		"7 500 lei",
	}
	for _, s := range samples {
		for _, bold := range []bool{false, true} {
			real := canvas.MeasureText(s, 14, bold)
			if got := estimateTextWidth(s, 14, bold); got < real*0.99 {
				t.Errorf("estimate %.1f below measured %.1f (bold=%v): %q", got, real, bold, s)
			}
		}
	}
}

// TestHistoryKeepsScrollPerPage pins browser-like scrolling: a new page
// opens at its top, and going back returns to where the list was left.
func TestHistoryKeepsScrollPerPage(t *testing.T) {
	p := newPageView("t1", &fakeTabWiring{}, nil, nil, nil)
	deliver := func() {
		p.deliverSearch(p.gen, p.currentDesc(), SearchDelivery{
			Result: &models.SearchResult{Listings: []models.ListingSummary{{ID: "IDa"}}},
		})
	}
	p.query.Set("bicicleta")
	p.startSearch()
	deliver()
	p.scroll.Set(640)

	p.openListing(models.ListingSummary{ID: "IDa", URL: "https://www.olx.ro/d/oferta/a-IDa.html"})
	if got := p.scroll.Get(); got != 0 {
		t.Fatalf("a newly opened page must start at the top, scroll = %v", got)
	}
	p.deliverListing(p.gen, p.currentDesc(), ListingDelivery{Detail: &models.ListingDetail{}})

	p.goBack()
	deliver()
	if got := p.scroll.Get(); got != 640 {
		t.Fatalf("back must restore the list position, scroll = %v", got)
	}
}

// TestLongPastedValueDrawsOnlyWhatShows pins the paste fix: a field
// holding kilobytes hands the renderer only the visible slice, in the
// app's text color, at either end of the value.
func TestLongPastedValueDrawsOnlyWhatShows(t *testing.T) {
	value := "start=" + strings.Repeat("abc123; ", 800) + "end=1"
	for _, scrolled := range []bool{false, true} {
		c := &uitest.MockCanvas{}
		full := c.MeasureText(value, 14, false)
		st := &textfield.PaintState{
			Bounds:      geometry.NewRect(0, 0, 400, 36),
			ContentRect: geometry.NewRect(11, 7, 378, 22),
			TextRect:    geometry.NewRect(11, 7, 378, 22),
			DisplayText: value, Focused: true,
		}
		if scrolled {
			st.TextRect.Min.X -= full - 378
		}
		darkTextFieldPainter{}.PaintTextField(c, st)
		if len(c.Texts) != 1 {
			t.Fatalf("drew %d texts", len(c.Texts))
		}
		call := c.Texts[0]
		if len(call.Text) > 120 || call.Color != DefaultTheme().TextPrimary {
			t.Fatalf("scrolled=%v: drew %d bytes in %+v", scrolled, len(call.Text), call.Color)
		}
		if scrolled && !strings.HasSuffix(call.Text, "end=1") || !scrolled && !strings.HasPrefix(call.Text, "start=") {
			t.Fatalf("scrolled=%v: wrong slice %q", scrolled, call.Text)
		}
		if st.DisplayText != value {
			t.Fatal("the field's own state must keep the whole value")
		}
	}
}
