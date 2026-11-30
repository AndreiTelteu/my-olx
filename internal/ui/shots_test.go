package ui

// Screenshot harness: renders the real shell tree offscreen (CPU
// rasterizer, no window, no GPU, no network) into PNG files, one per
// product state. Opt-in only:
//
//	OLXNATIVE_SHOTS=<dir> go test ./internal/ui -run TestScreenshots
//
// Relative directories are resolved from the module root. Result and
// detail data come from the golden fixtures captured from real olx.ro
// HTML. Photos are NOT real: the harness paints synthetic stand-ins so
// image slots can be reviewed offline. Nothing here ships in the app.

import (
	"encoding/json"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogpu/gg"
	gapp "github.com/gogpu/ui/app"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/render"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/olx/models"
)

type shotImages struct{}

func (shotImages) CancelTab(string) {}

func (shotImages) RequestImage(_, url string, w, h int, _ bool, deliver func(ImageDelivery)) {
	// Like the app wiring: exactly the requested pixel box.
	deliver(ImageDelivery{Img: standInPhoto(url, w, h)})
}

func standInPhoto(seed string, w, h int) image.Image {
	hs := fnv.New32a()
	_, _ = hs.Write([]byte(seed))
	n := hs.Sum32()
	base := [3]int{60 + int(n%90), 60 + int((n>>8)%90), 60 + int((n>>16)%90)}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	cx, cy, r := w/3+int(n%uint32(w/3+1)), h/2, h/3
	for y := 0; y < h; y++ {
		k := (y * 60) / h
		for x := 0; x < w; x++ {
			c := color.RGBA{uint8(base[0] + 50 - k), uint8(base[1] + 50 - k), uint8(base[2] + 50 - k), 255}
			if (x-cx)*(x-cx)+(y-cy)*(y-cy) < r*r {
				c = color.RGBA{uint8(base[0] / 2), uint8(base[1] / 2), uint8(base[2] / 2), 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func shotFixture(t *testing.T, name string, out any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "olx", "parser", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatal(err)
	}
}

type fakeImportAuth struct{ fakeAuthWiring }

func (*fakeImportAuth) ImportSession(string, func(LoginDelivery)) {}
func (*fakeImportAuth) ImportedSession() bool                     { return false }
func (*fakeImportAuth) SignIn(func(LoginDelivery))                {}
func (*fakeImportAuth) SavedSignIn() bool                         { return false }

type shot struct {
	t    *testing.T
	dir  string
	hub  *tabHub
	win  *gapp.Window
	w, h int
}

func newShot(t *testing.T, dir string, w, h int) *shot {
	hub, root := buildShell(DefaultTheme(), BuildInfo{Version: "0.6.0", Stage: "6", DataDir: "d"},
		Wiring{Tabs: &fakeTabWiring{}, Favorites: &fakeFavoritesWiring{}, Auth: &fakeImportAuth{}, Images: shotImages{}},
		ShellOptions{})
	win := gapp.New().Window()
	win.SetRoot(root)
	if rb, ok := root.(interface{ SetRepaintBoundary(bool) }); ok {
		rb.SetRepaintBoundary(false)
	}
	s := &shot{t: t, dir: dir, hub: hub, win: win, w: w, h: h}
	s.settle()
	return s
}

func (s *shot) draw() image.Image {
	dc := gg.NewContext(s.w, s.h)
	defer func() { _ = dc.Close() }()
	canvas := render.NewCanvas(dc, s.w, s.h)
	// Glass review: instead of an opaque app background, paint a bright
	// synthetic desktop first — the translucent glass fills must show it
	// through, exactly like the real per-pixel-alpha window does. A dark
	// desktop would make any translucency invisible in review.
	paintStandInDesktop(canvas, s.w, s.h)
	s.win.HandleResize(s.w, s.h)
	s.win.Frame()
	s.win.DrawTo(canvas)
	src := dc.Image()
	cp := image.NewRGBA(src.Bounds())
	draw.Draw(cp, cp.Bounds(), src, src.Bounds().Min, draw.Src)
	return cp
}

// paintStandInDesktop fills the canvas with a saturated two-stop
// gradient (purple → warm orange), the worst-case backdrop for text
// contrast over glass. Harness-only; nothing ships.
func paintStandInDesktop(canvas widget.Canvas, w, h int) {
	from, to := [3]float32{0.28, 0.16, 0.55}, [3]float32{0.95, 0.45, 0.20}
	const band = 3
	for y := 0; y < h; y += band {
		t := float32(y) / float32(h)
		c := widget.RGBA(
			from[0]+(to[0]-from[0])*t,
			from[1]+(to[1]-from[1])*t,
			from[2]+(to[2]-from[2])*t,
			1)
		canvas.DrawRect(geometry.NewRect(0, float32(y), float32(w), band), c)
	}
}

// settle runs the frames that stamp bounds and screen origins.
func (s *shot) settle() { s.draw() }

func (s *shot) save(name string) {
	s.settle()
	f, err := os.Create(filepath.Join(s.dir, name+".png"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, s.draw()); err != nil {
		s.t.Fatal(err)
	}
}

func (s *shot) mouse(typ event.MouseEventType, btn event.Button, x, y float32) {
	p := geometry.Pt(x, y)
	var buttons event.ButtonState
	s.win.HandleEvent(event.NewMouseEvent(typ, btn, buttons, p, p, event.ModNone))
}

func (s *shot) view() *pageView { return s.hub.items[0].view }

// search drives one successful delivery through the real page code.
func (s *shot) search(mutate func(*SearchDelivery)) {
	var res models.SearchResult
	var filters models.SearchFilters
	shotFixture(s.t, "search_page.golden.json", &res)
	shotFixture(s.t, "search_filters.golden.json", &filters)
	p := s.view()
	p.query.Set("bicicleta")
	p.startSearch()
	d := SearchDelivery{Result: &res, Filters: &filters, FetchedAt: time.Date(2026, 11, 29, 14, 32, 8, 0, time.Local)}
	if mutate != nil {
		mutate(&d)
	}
	p.deliverSearch(p.gen, p.currentDesc(), d)
}

func (s *shot) detail() {
	var dt models.ListingDetail
	shotFixture(s.t, "detail_page.golden.json", &dt)
	p := s.view()
	p.openListing(dt.ListingSummary)
	p.deliverListing(p.gen, p.currentDesc(), ListingDelivery{Detail: &dt, FetchedAt: time.Date(2026, 11, 29, 14, 33, 2, 0, time.Local)})
}

func TestScreenshots(t *testing.T) {
	dir := os.Getenv("OLXNATIVE_SHOTS")
	if dir == "" {
		t.Skip("set OLXNATIVE_SHOTS=<dir> to render screenshots")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join("..", "..", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var res models.SearchResult
	shotFixture(t, "search_page.golden.json", &res)

	std := func() *shot { return newShot(t, dir, 1180, 780) }

	std().save("01-first-run")

	s := std()
	s.view().query.Set("bicicleta")
	s.view().startSearch()
	s.save("02-loading")

	s = std()
	s.search(nil)
	s.save("03-results")
	s.mouse(event.MouseMove, event.ButtonNone, 500, 400)
	s.save("04-results-hover")

	s = std()
	s.search(func(d *SearchDelivery) {
		d.FromCache = true
		d.Result.TotalPages, d.Result.TotalEstimate, d.Result.HasNext = 25, 1000, true
		d.Result.Query.Page = 5
	})
	s.view().pageCurrent.Set(5)
	s.view().priceFrom.Set("500")
	s.view().priceTo.Set("3000")
	s.view().filtersActive.Set(true)
	s.save("05-results-cache-filtered")

	// A restored scroll offset beyond a shorter page clamps to its end.
	s = std()
	s.search(func(*SearchDelivery) { s.view().pendingScroll = 100000 })
	s.save("05b-results-restored-past-end")

	s = std()
	s.search(nil)
	s.mouse(event.MousePress, event.ButtonLeft, 400, 74)
	s.mouse(event.MouseRelease, event.ButtonLeft, 400, 74)
	s.save("05c-search-focused")

	s = std()
	s.search(func(d *SearchDelivery) {
		d.Result.Listings = nil
		d.Result.TotalPages, d.Result.TotalEstimate, d.Result.HasNext = 0, 0, false
	})
	s.save("06-zero-results")

	s = std()
	s.view().query.Set("bicicleta")
	s.view().startSearch()
	s.view().deliverSearch(s.view().gen, s.view().currentDesc(), SearchDelivery{Err: &DeliveryError{Kind: ErrKindCaptcha}})
	s.save("07-error-captcha")

	s = std()
	s.search(nil)
	s.detail()
	s.save("08-detail")
	s.view().scroll.Set(320)
	s.save("09-detail-scrolled")

	s = std()
	s.hub.selectItem(1)
	s.save("10-favorites-idle")
	s.hub.favPanel.deliver(FavoritesDelivery{Result: &models.FavoritesPage{LoginRequired: true}})
	s.save("11-favorites-login")
	s.hub.favPanel.deliver(FavoritesDelivery{Result: &models.FavoritesPage{Listings: res.Listings[:5]}, FetchedAt: time.Date(2026, 11, 29, 14, 40, 0, 0, time.Local)})
	s.save("12-favorites-list")

	s = std()
	s.hub.selectItem(2)
	s.save("13-account")

	// Background refresh: stale rows stay, the tab spins.
	s = std()
	s.search(nil)
	s.hub.openNewSearchTab(true)
	s.hub.selectItem(0)
	s.save("13b-tab-refreshing")

	s = std()
	s.search(nil)
	s.settle()
	var picker *categoryPicker
	findWidgetByType(s.hub.items[0].widget, &picker)
	if picker != nil {
		pos := picker.ScreenBounds().Min
		s.mouse(event.MousePress, event.ButtonLeft, pos.X+20, pos.Y+10)
		s.mouse(event.MouseRelease, event.ButtonLeft, pos.X+20, pos.Y+10)
		s.save("14-category-menu")
	}

	s = std()
	s.search(nil)
	for _, l := range res.Listings[:6] {
		s.hub.openListingNewTab(l, false)
	}
	s.save("15-many-tabs")
	s.mouse(event.MousePress, event.ButtonRight, 500, 420)
	s.mouse(event.MouseRelease, event.ButtonRight, 500, 420)
	s.save("16-row-menu")

	s = newShot(t, dir, 640, 640)
	s.search(func(d *SearchDelivery) { d.Result.TotalPages = 25; d.Result.HasNext = true })
	s.save("17-narrow-results")
	s.detail()
	s.save("18-narrow-detail")
	s.hub.selectItem(2)
	s.save("19-narrow-account")

	s = newShot(t, dir, 640, 640)
	s.search(func(d *SearchDelivery) { d.Result.TotalPages = 25; d.Result.HasNext = true; d.Result.Query.Page = 12 })
	s.view().pageCurrent.Set(12)
	// Enough rows to overflow the rail (the golden page alone still
	// fits): scrolling (and the honest thumb) must appear instead of
	// shrinking rows.
	for round := 0; round < 2; round++ {
		for _, l := range res.Listings {
			s.hub.openListingNewTab(l, false)
		}
	}
	// Select the last opened tab: the rail must scroll it into view
	// instead of shrinking rows (wheel and follow-selection both scroll).
	s.hub.selectItem(s.hub.browsableCount() - 1)
	s.save("19b-narrow-many-tabs")
	s.hub.selectItem(len(s.hub.items) - 2)
	s.save("19c-narrow-favorites")

	s = std()
	s.hub.selectItem(2)
	s.save("13c-account-top")
	s.mouse(event.MousePress, event.ButtonLeft, 590, 400)
	s.win.HandleEvent(event.NewWheelEvent(geometry.Pt(0, 2000), geometry.Pt(590, 400), geometry.Pt(590, 400), event.ModNone))
	s.save("13d-account-bottom")

	s = newShot(t, dir, 1920, 1040)
	s.search(func(d *SearchDelivery) { d.Result.TotalPages = 25; d.Result.HasNext = true })
	s.save("20-wide-results")
	s.detail()
	s.save("21-wide-detail")
}
