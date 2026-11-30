package ui

import (
	"fmt"

	"github.com/gogpu/ui/a11y"
	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/olx/models"
)

// controlSize is the height of every toolbar and filter control.
const controlSize float32 = 36

// buildPageView constructs one tab's page: query field, search button,
// back/forward history buttons, category picker, the verified filter
// row (price range) with the honest unavailable-groups note,
// pagination controls, status/meta labels and the results/detail list
// wrapped in the gesture host (right-click / middle-click / Ctrl+click
// on result cards).
func buildPageView(th Theme, p *pageView) widget.Widget {
	field := darkField(
		textfield.Placeholder("Caută pe olx.ro (ex: bicicleta)"),
		textfield.ValueSignal(p.query),
		textfield.OnSubmit(func(string) { p.startSearch() }),
		textfield.A11yLabel("Căutare OLX"),
	)

	searchBtn := primaryButton(
		button.TextSignal(p.buttonLabel),
		button.DisabledSignal(p.loading),
		button.SizeOpt(button.Medium),
		button.OnClick(func() { p.startSearch() }),
	)
	// The history arrows are icon buttons (the painter draws a chevron
	// for the arrow labels); they disable at the history ends.
	arrow := func(label string, disabled state.Signal[bool], do func()) widget.Widget {
		return primitives.Box(ghostButton(
			button.Text(label),
			button.DisabledSignal(disabled),
			button.SizeOpt(button.Medium),
			button.OnClick(do),
		)).Width(controlSize)
	}

	toolbar := primitives.HBox(
		arrow("←", p.backDisabled, p.goBack),
		arrow("→", p.fwdDisabled, p.goForward),
		primitives.Expanded(primitives.Box(field).Height(controlSize)),
		searchBtn,
	).
		Gap(th.SpaceSM).
		PaddingXY(resultRowInset, 12).
		PaddingRight(resultEndInset)

	// Filter bar: [category] [price range, apply] … [clear]. The price
	// range stays one unit when the bar wraps on a narrow window.
	price := primitives.HBox(
		filterLabel("Preț"),
		priceField(p.priceFrom, "min"),
		filterLabel("–"),
		priceField(p.priceTo, "max"),
		secondaryButton(
			button.Text("Aplică"),
			button.DisabledSignal(p.loading),
			button.SizeOpt(button.Medium),
			button.OnClick(func() { p.applyPriceFilters() }),
		),
	).Gap(th.SpaceSM)
	controls := newToolRow(th.SpaceSM,
		newCategoryPicker(p, th),
		price,
		// Offered only while the search carries filters.
		newWhen(p.filtersActive, ghostButton(
			button.Text("Șterge filtrele"),
			button.DisabledSignal(p.loading),
			button.SizeOpt(button.Medium),
			button.OnClick(func() { p.clearFilters() }),
		)),
	)

	note := newWrappedText(p.filterNote, wrappedTextOpts{fontSize: 12, color: th.TextSecondary, maxLines: 2})
	filters := primitives.VBox(controls, note).Gap(th.SpaceSM)

	results := func(m viewMode) bool { return m != modeDetail }

	return primitives.Box(
		pageColumn(toolbar),
		newModeGate(pageColumn(primitives.Box(filters).
			PaddingXY(resultRowInset, 0).
			PaddingRight(resultEndInset).
			PaddingBottom(12)), p, results),
		rule(),
		pageColumn(newSummaryLine(p)),
		primitives.Expanded(newResultsArea(p, newResultsList(p), newDetailView(p))),
		// Pagination belongs to the results list only; on a listing
		// detail it would be stale leftovers from the results page.
		newModeGate(newPaginationRow(p, th), p, results),
	)
	// No page background fill: the content host's glass panel
	// (Theme.GlassSurface) is the single translucent layer underneath.
}

// modeGate shows one band of the page only in the modes where it is
// true. The detail view is not a search context: its filter rail and
// the search status line would be stale leftovers there, so the gate
// collapses them to zero height instead of hiding them with fake copy.
// The child stays in the widget tree (Children), so its signals keep
// mounting and its controls are still there when results return.
type modeGate struct {
	widget.WidgetBase
	child widget.Widget
	mode  state.Signal[viewMode]
	want  func(viewMode) bool
}

func newModeGate(child widget.Widget, p *pageView, want func(viewMode) bool) *modeGate {
	g := &modeGate{child: child, mode: p.mode, want: want}
	g.SetVisible(true)
	g.SetEnabled(true)
	if ps, ok := child.(interface{ SetParent(widget.Widget) }); ok {
		ps.SetParent(g)
	}
	return g
}

func (g *modeGate) shown() bool { return g.want(g.mode.Get()) }

func (g *modeGate) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil {
		return
	}
	g.AddBinding(state.BindToSchedulerLayout(g.mode, g, sched))
}

func (g *modeGate) Unmount() {}

func (g *modeGate) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	if !g.shown() {
		g.SetBounds(geometry.FromPointSize(g.Position(), geometry.Size{}))
		return geometry.Size{}
	}
	size := widget.LayoutChild(g.child, ctx, constraints)
	if setter, ok := g.child.(interface{ SetBounds(geometry.Rect) }); ok {
		setter.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
	}
	g.SetBounds(geometry.FromPointSize(g.Position(), size))
	return size
}

func (g *modeGate) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !g.shown() {
		return
	}
	b := g.Bounds()
	if b.IsEmpty() {
		return
	}
	canvas.PushTransform(b.Min)
	widget.StampScreenOrigin(g.child, canvas)
	g.child.Draw(ctx, canvas)
	canvas.PopTransform()
}

func (g *modeGate) Event(ctx widget.Context, e event.Event) bool {
	if !g.shown() {
		return false
	}
	if me, ok := e.(*event.MouseEvent); ok {
		l := *me
		l.Position = me.Position.Sub(g.Bounds().Min)
		return g.child.Event(ctx, &l)
	}
	return g.child.Event(ctx, e)
}

func (g *modeGate) Children() []widget.Widget { return []widget.Widget{g.child} }

// filterLabel is one vertically-centered caption of the filter rail.
// It is plain text, not a disabled control: a label must not read as a
// muted/broken button, and must not pretend to be clickable. The
// filter-rail height matches every 32px control beside it.
func filterLabel(text string) widget.Widget {
	w := &railLabel{text: text}
	w.SetVisible(true)
	w.SetEnabled(true)
	return w
}

// railLabel paints one 32px caption centered on the control line. It is
// not interactive and has no lifecycle bindings.
type railLabel struct {
	widget.WidgetBase
	text string
}

func (w *railLabel) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	width := estimateTextWidth(w.text, 13, false) + 2
	size := constraints.Constrain(geometry.Sz(width, darkScheme.ControlH))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}

func (w *railLabel) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !w.IsVisible() {
		return
	}
	b := w.Bounds()
	if b.IsEmpty() {
		return
	}
	canvas.DrawText(w.text, b, 13, darkScheme.TextSecondary, false, widget.TextAlignLeft)
}

func (w *railLabel) Event(ctx widget.Context, e event.Event) bool { return false }
func (w *railLabel) Children() []widget.Widget                    { return nil }

// priceField is one bounded numeric textfield of the price range. The
// framework field is fixed at 48px; the rail needs one 32px control
// line, so the wrapper constrains it to the shared control height.
func priceField(sig state.Signal[string], placeholder string) widget.Widget {
	f := darkField(
		textfield.Placeholder(placeholder),
		textfield.ValueSignal(sig),
		textfield.A11yLabel("Preț "+placeholder),
	)
	return primitives.Box(f).Width(88).Height(darkScheme.ControlH)
}

// --- category picker (verified context-menu path of stage 4a) ---

// categoryPicker is the filter rail's category select: a fixed 32px
// control with the current category on the left and a painted chevron
// on the right. It is a custom widget because (a) the embedded Inter
// subset has no ▾ glyph — the affordance must be drawn, not typed —
// and (b) opening the verified menu needs the widget.Context, which a
// stock button's OnClick does not receive.
//
// Disabled (honest "se încarcă" label) until the first delivery brings
// the category tree: before that there is no real data to browse from.
type categoryPicker struct {
	widget.WidgetBase
	pv *pageView
	th Theme

	label   string
	enabled bool
	hovered bool
}

const (
	pickerWidth    float32 = 232
	pickerLabelPad float32 = 12
	pickerChevronW float32 = 20
)

// newCategoryPicker builds the category select and keeps its label in
// sync with the delivery's real category state through Mount bindings.
func newCategoryPicker(p *pageView, th Theme) widget.Widget {
	c := &categoryPicker{pv: p, th: th}
	c.SetVisible(true)
	c.SetEnabled(true)
	c.refresh()
	return c
}

// refresh recomputes the honest label for the current signals.
func (c *categoryPicker) refresh() {
	if !c.pv.catReady.Get() {
		c.label = "Categorie: se încarcă"
		if !c.pv.loading.Get() {
			// Nothing is loading: the tree arrives with a results page.
			c.label = "Categorie: după căutare"
		}
		c.enabled = false
		return
	}
	c.label = "Categorie: " + c.pv.catName.Get()
	c.enabled = true
}

func (c *categoryPicker) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil {
		return
	}
	c.AddBinding(state.BindToScheduler(c.pv.catName, c, sched))
	c.AddBinding(state.BindToScheduler(c.pv.catReady, c, sched))
	c.AddBinding(state.BindToScheduler(c.pv.loading, c, sched))
}

// Unmount completes widget.Lifecycle (ADR-008: a Mount without Unmount
// is silently never called by the framework).
func (c *categoryPicker) Unmount() {}

func (c *categoryPicker) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	c.refresh()
	size := constraints.Constrain(geometry.Sz(pickerWidth, c.th.ControlH))
	c.SetBounds(geometry.FromPointSize(c.Position(), size))
	return size
}

func (c *categoryPicker) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !c.IsVisible() {
		return
	}
	// The label is signal-derived; a push-based redraw (category picked)
	// may arrive without a relayout, so refresh here as well.
	c.refresh()
	b := c.Bounds()
	if b.IsEmpty() {
		return
	}
	fill := c.th.Card
	if c.enabled && c.hovered {
		fill = c.th.Raised
	}
	canvas.DrawRoundRect(b, fill, c.th.RadiusControl)
	line := c.th.BorderStrong
	text := c.th.TextPrimary
	chev := c.th.TextSecondary
	if !c.enabled {
		line = c.th.Border
		text = c.th.TextMuted
		chev = c.th.TextMuted
	}
	hairline(canvas, b, line, c.th.RadiusControl)

	labelRect := geometry.NewRect(b.Min.X+pickerLabelPad, b.Min.Y, b.Width()-pickerLabelPad*2-pickerChevronW, b.Height())
	canvas.DrawText(ellipsizeText(canvas, c.label, 13, false, labelRect.Width()), labelRect, 13, text, false, widget.TextAlignLeft)

	chevron := geometry.Pt(b.Max.X-pickerLabelPad-pickerChevronW/2, b.Min.Y+b.Height()/2)
	drawIcon(canvas, iconChevronDown, chevron, chev, fill)
}

func (c *categoryPicker) Event(ctx widget.Context, e event.Event) bool {
	me, ok := e.(*event.MouseEvent)
	if !ok {
		return false
	}
	local := me.Position.Sub(c.Bounds().Min)
	switch me.MouseType {
	case event.MouseLeave:
		if c.hovered {
			c.hovered = false
			c.MarkRedrawLocal()
		}
		return false
	case event.MouseMove:
		in := c.Bounds().Contains(me.Position)
		if in != c.hovered {
			c.hovered = in
			c.MarkRedrawLocal()
		}
		return false
	case event.MousePress:
		if me.Button != event.ButtonLeft || !c.enabled {
			return false
		}
		if local.X >= 0 && local.Y >= 0 && local.X < c.Bounds().Width() && local.Y < c.Bounds().Height() {
			c.showMenu(ctx)
			return true
		}
	}
	return false
}

func (c *categoryPicker) Children() []widget.Widget { return nil }

// The picker replaces a stock button, so it carries the same
// accessibility surface: a combo box with the current category as its
// value and the honest disabled state before the first delivery.
func (c *categoryPicker) AccessibilityRole() a11y.Role { return a11y.RoleComboBox }
func (c *categoryPicker) AccessibilityLabel() string   { return c.label }
func (c *categoryPicker) AccessibilityHint() string    { return "Deschide lista de categorii" }
func (c *categoryPicker) AccessibilityValue() string   { return c.pv.catName.Get() }
func (c *categoryPicker) AccessibilityState() a11y.State {
	return a11y.State{Disabled: !c.enabled, Hidden: !c.IsVisible()}
}
func (c *categoryPicker) AccessibilityActions() []a11y.Action { return nil }

// showMenu opens the category menu at the picker's screen position.
// The tree comes from the current filters signal; with no tree there is
// no menu (the control is disabled before the first delivery, so this
// is defense in depth, never a fake empty menu).
func (c *categoryPicker) showMenu(ctx widget.Context) {
	f := c.pv.filtersSig.Get()
	if f == nil || len(f.Categories) == 0 {
		return
	}
	tree := buildCategoryTree(f.Categories)
	if len(tree) == 0 {
		return
	}
	items := categoryMenuItems(tree, func(sel categorySelection) {
		c.pv.selectCategory(sel)
	})
	pos := c.ScreenBounds().Min
	pos.Y += c.Bounds().Height()
	darkContextMenu(items).Show(ctx, pos)
}

// --- pagination row ---

// paginationRow is a custom control (not stock buttons) because its
// page-number set changes per delivery and gogpu/ui containers keep
// static children; it renders and hit-tests itself from the pageView's
// reactive state, bound through Mount (push-based dirty marking).
type paginationRow struct {
	widget.WidgetBase
	pv *pageView
	th Theme

	// hoverIdx is the interactive chip under the pointer, -1 when none.
	hoverIdx int
}

// newPaginationRow builds the page controls. They render nothing while
// there is nothing to paginate (never a fake page count).
func newPaginationRow(p *pageView, th Theme) widget.Widget {
	r := &paginationRow{pv: p, th: th, hoverIdx: -1}
	r.SetVisible(true)
	r.SetEnabled(true)
	return r
}

// paginationSnapshot is the rendered state of one frame.
type paginationSnapshot struct {
	visible bool
	cur     int
	total   int
	hasNext bool
	links   []pageLink
	prev    bool
	next    bool
}

// snapshot reads the pageView's current pagination state.
func (r *paginationRow) snapshot() paginationSnapshot {
	cur, total, hasNext := r.pv.pagination()
	s := paginationSnapshot{cur: cur, total: total, hasNext: hasNext}
	switch {
	case total > 1:
		s.visible = true
		s.links = pageWindow(cur, total)
		s.prev = cur > 1
		s.next = cur < total
	case hasNext:
		s.visible = true
		s.prev = cur > 1
		s.next = true
	}
	return s
}

// Mount binds the reactive pagination state for push-based repaint.
func (r *paginationRow) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil {
		return
	}
	r.AddBinding(state.BindToScheduler(r.pv.pageTotal, r, sched))
	r.AddBinding(state.BindToScheduler(r.pv.pageCurrent, r, sched))
	r.AddBinding(state.BindToScheduler(r.pv.pageHasNext, r, sched))
}

// Unmount completes widget.Lifecycle: gogpu/ui v0.1.55 calls Mount only
// on widgets implementing the FULL Lifecycle interface (Mount AND
// Unmount); a Mount without Unmount silently never runs and the
// bindings above stay dead.
func (r *paginationRow) Unmount() {}

const (
	pageRowHeight float32 = 52
	pageBtnSize   float32 = 32
	pageBtnGap    float32 = 4
	pageRowPadX   float32 = 8
	pageGapWidth  float32 = 20
)

// buttons returns the rects of one frame, window-local, in layout
// order: prev, numbers, next. The ellipsis entries are not clickable.
// The honest page count is painted separately at the row's right edge
// (it is a label, not a control).
func (r *paginationRow) buttons(s paginationSnapshot) []pageButton {
	var out []pageButton
	x := pageRowPadX
	if s.prev {
		out = append(out, pageButton{label: "←", num: s.cur - 1, rect: geometry.NewRect(x, 0, pageBtnSize, pageBtnSize)})
		x += pageBtnSize + pageBtnGap
	}
	for _, l := range s.links {
		if l.Kind == pageLinkGap {
			out = append(out, pageButton{label: "…", gap: true, rect: geometry.NewRect(x, 0, pageGapWidth, pageBtnSize)})
			x += pageGapWidth + pageBtnGap
			continue
		}
		out = append(out, pageButton{label: fmt.Sprint(l.Num), num: l.Num,
			current: l.Num == s.cur, rect: geometry.NewRect(x, 0, pageBtnSize, pageBtnSize)})
		x += pageBtnSize + pageBtnGap
	}
	if s.next {
		out = append(out, pageButton{label: "→", num: s.cur + 1, rect: geometry.NewRect(x, 0, pageBtnSize, pageBtnSize)})
	}
	return out
}

// totalLabel is the honest page-count text: only ever claims what OLX
// advertised; a page without an advertised total stays unnumbered.
func (r *paginationRow) totalLabel(s paginationSnapshot) string {
	if s.total > 1 {
		return fmt.Sprintf("pagina %d din %d", s.cur, s.total)
	}
	if s.hasNext {
		return fmt.Sprintf("pagina %d", s.cur)
	}
	return ""
}

// pageButton is one control of the pagination row.
type pageButton struct {
	label string
	num   int
	// gap marks the ellipsis entries (drawn, never clickable).
	gap     bool
	current bool
	rect    geometry.Rect
}

func (r *paginationRow) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	s := r.snapshot()
	if !s.visible {
		// No pagination, no reserved band: an empty slot would be a
		// decoration, and this row only exists when there are pages.
		r.SetBounds(geometry.FromPointSize(r.Position(), geometry.Size{}))
		return geometry.Size{}
	}
	size := constraints.Constrain(geometry.Sz(constraints.MaxWidth, pageRowHeight))
	r.SetBounds(geometry.FromPointSize(r.Position(), size))
	return size
}

// railX is the left edge of the pagination controls: the footer shares
// the page's content rail.
func (r *paginationRow) railX() float32 {
	w := min(r.Bounds().Width()-2*r.th.SpaceMD, pageMaxWidth)
	return (r.Bounds().Width() - w) / 2
}

func (r *paginationRow) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !r.IsVisible() {
		return
	}
	bounds := r.Bounds()
	if bounds.IsEmpty() {
		return
	}
	s := r.snapshot()
	if !s.visible {
		return
	}
	canvas.PushTransform(bounds.Min)
	defer canvas.PopTransform()
	canvas.DrawRect(geometry.NewRect(0, 0, bounds.Width(), 1), r.th.Border)
	rail := r.railX()
	railW := bounds.Width() - 2*rail
	canvas.PushTransform(geometry.Pt(rail, (pageRowHeight-pageBtnSize)/2))
	defer canvas.PopTransform()
	end := float32(0)
	for i, b := range r.buttons(s) {
		fill := r.th.Surface
		color := r.th.TextSecondary
		switch {
		case b.current:
			fill, color = r.th.Accent, r.th.OnAccent
			canvas.DrawRoundRect(b.rect, fill, r.th.RadiusControl)
		case !b.gap && i == r.hoverIdx:
			fill, color = r.th.Raised, r.th.TextPrimary
			canvas.DrawRoundRect(b.rect, fill, r.th.RadiusControl)
		}
		switch b.label {
		case "←":
			drawIcon(canvas, iconChevronLeft, b.rect.Center(), color, fill)
		case "→":
			drawIcon(canvas, iconChevronRight, b.rect.Center(), color, fill)
		default:
			canvas.DrawText(b.label, b.rect, 13, color, b.current, widget.TextAlignCenter)
		}
		end = b.rect.Max.X
	}
	// Honest page count, right-aligned: a label, not a control. It
	// yields to the controls when the window is too narrow for both.
	if total := r.totalLabel(s); total != "" {
		tw := canvas.MeasureText(total, 12.5, false) + 2
		if x := railW - pageRowPadX - tw; x > end+r.th.SpaceSM {
			canvas.DrawText(total, geometry.NewRect(x, 0, tw, pageBtnSize), 12.5, r.th.TextSecondary, false, widget.TextAlignRight)
		}
	}
}

func (r *paginationRow) Event(ctx widget.Context, e event.Event) bool {
	me, ok := e.(*event.MouseEvent)
	if !ok {
		return false
	}
	local := me.Position.Sub(r.Bounds().Min)
	local.X -= r.railX()
	local.Y -= (pageRowHeight - pageBtnSize) / 2
	s := r.snapshot()
	switch me.MouseType {
	case event.MouseLeave:
		if r.hoverIdx != -1 {
			r.hoverIdx = -1
			r.MarkRedrawLocal()
		}
		return false
	case event.MouseMove:
		idx := r.hoverIndexAt(local, s)
		if idx != r.hoverIdx {
			r.hoverIdx = idx
			r.MarkRedrawLocal()
		}
		return false
	case event.MousePress:
		if !s.visible || me.Button != event.ButtonLeft {
			return false
		}
		for _, b := range r.buttons(s) {
			if b.gap || b.current {
				continue
			}
			if b.rect.Contains(local) {
				r.pv.gotoPage(b.num)
				return true
			}
		}
		return false
	}
	return false
}

// hoverIndexAt resolves the interactive chip under a local point.
func (r *paginationRow) hoverIndexAt(local geometry.Point, s paginationSnapshot) int {
	if !s.visible {
		return -1
	}
	for i, b := range r.buttons(s) {
		if b.gap || b.current {
			continue
		}
		if b.rect.Contains(local) {
			return i
		}
	}
	return -1
}

func (r *paginationRow) Children() []widget.Widget { return nil }

// listingCount is the honest count phrase: Romanian pluralization is
// not optional copy (1 anunț / 2 anunțuri).
func listingCount(n int) string {
	if n == 1 {
		return "1 anunț"
	}
	return fmt.Sprintf("%d anunțuri", n)
}

// priceLabel renders the honest price text: the exact OLX display when
// we have it, otherwise a neutral label.
func priceLabel(l models.ListingSummary) string {
	if l.PriceDisplay != "" {
		return l.PriceDisplay
	}
	if l.Price > 0 && l.Currency != "" {
		return fmt.Sprintf("%.0f %s", l.Price, l.Currency)
	}
	return "fără preț"
}

func locationLabel(l models.ListingSummary) string {
	if l.PublishedAt != "" {
		return l.Location + " · " + l.PublishedAt
	}
	return l.Location
}

// --- detail rows ---

// detailRow is one logical row of the detail view.
type detailRow struct {
	kind  string // "head", "gallery", "text", "param"
	text  string
	sub   string
	srcs  []string // gallery: every photo, one hero + a thumbnail strip
	label string   // param rows: the field name
	value string   // param rows: the value
}

// detailRows flattens the listing detail into ordered rows. The
// gallery images are real rows right after the head (stage 4b
// requirement: a faithful OLX-like detail page).
func detailRows(d models.ListingDetail) []detailRow {
	rows := []detailRow{
		{kind: "head", text: d.Title, sub: priceLabel(d.ListingSummary)},
	}
	if len(d.Images) > 0 {
		rows = append(rows, detailRow{kind: "gallery", srcs: d.Images})
	}
	if d.Description != "" {
		rows = append(rows, detailRow{kind: "text", text: d.Description})
	}
	if d.SellerName != "" {
		sub := d.SellerName
		if d.SellerSince != "" {
			sub += " · " + d.SellerSince
		}
		rows = append(rows, detailRow{kind: "param", label: "Vânzător", value: sub})
	}
	for _, prm := range d.Parameters {
		if prm.Key == "" {
			rows = append(rows, detailRow{kind: "param", value: prm.Value})
			continue
		}
		rows = append(rows, detailRow{kind: "param", label: prm.Key, value: prm.Value})
	}
	if d.Location != "" {
		rows = append(rows, detailRow{kind: "param", label: "Localitate", value: d.Location})
	}
	return rows
}
