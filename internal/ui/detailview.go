package ui

// The listing detail. Wide windows show two columns: photos and the
// listing's own text scroll on the left, while price, title and the
// actions stay put on the right. Narrow windows stack everything in one
// scrolling column.

import (
	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/core/scrollview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/olx/models"
)

const (
	detailSideMin    float32 = 336
	detailSideMax    float32 = 480
	detailColGap     float32 = 24
	detailParamLabel float32 = 180
	// scrollGutter keeps scrolled content clear of the scroll thumb.
	scrollGutter float32 = 20
	// detailBreakpoint is the content width from which the facts panel
	// gets its own column beside a full-size photo.
	detailBreakpoint = galleryW + resultRowInset + detailColGap + detailSideMin + scrollGutter + 32
)

// detailView rebuilds its subtree when the listing or the layout class
// changes; the favorite state travels through signals and needs no
// rebuild.
type detailView struct {
	widget.WidgetBase
	pv *pageView

	root widget.Widget
	key  string
	wide bool
	// content is the scrolling column, measured for the scroll thumb.
	content *measured
}

func newDetailView(p *pageView) *detailView {
	d := &detailView{pv: p}
	d.SetVisible(true)
	d.SetEnabled(true)
	return d
}

func (d *detailView) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil {
		return
	}
	d.AddBinding(state.BindToSchedulerLayout(d.pv.detail, d, sched))
}

// Unmount completes widget.Lifecycle (ADR-008).
func (d *detailView) Unmount() {}

// detailKey identifies the content a built subtree shows.
func detailKey(l models.ListingDetail) string {
	key := l.ID + "|" + l.URL + "|" + l.Title + "|" + l.PriceDisplay + "|" + l.Description
	for _, s := range l.Images {
		key += "|" + s
	}
	return key
}

func (d *detailView) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(constraints.MaxWidth, constraints.MaxHeight))
	d.SetBounds(geometry.FromPointSize(d.Position(), size))
	detail := d.pv.detail.Get()
	wide := size.Width >= detailBreakpoint
	if key := detailKey(detail); d.root == nil || key != d.key || wide != d.wide {
		if d.root != nil {
			widget.UnmountTree(d.root)
		}
		d.key, d.wide = key, wide
		d.root = d.build(detail, wide)
	}
	adoptChild(d, d.root)
	if m, ok := d.root.(interface{ IsMounted() bool }); !(ok && m.IsMounted()) {
		widget.MountTree(d.root, ctx)
	}
	widget.LayoutChild(d.root, ctx, geometry.Tight(size))
	if s, ok := d.root.(boundsSetter); ok {
		s.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
	}
	return size
}

func (d *detailView) Draw(ctx widget.Context, canvas widget.Canvas) {
	b := d.Bounds()
	if b.IsEmpty() || d.root == nil {
		return
	}
	canvas.PushTransform(b.Min)
	canvas.PushClip(geometry.NewRect(0, 0, b.Width(), b.Height()))
	widget.StampScreenOrigin(d.root, canvas)
	d.root.Draw(ctx, canvas)
	canvas.PopClip()
	canvas.PopTransform()
}

func (d *detailView) Event(ctx widget.Context, e event.Event) bool {
	if d.root == nil {
		return false
	}
	return d.root.Event(ctx, offsetEvent(e, d.Bounds().Min))
}

func (d *detailView) Children() []widget.Widget {
	if d.root == nil {
		return nil
	}
	return []widget.Widget{d.root}
}

// contentHeight is the scrolling column's measured height.
func (d *detailView) contentHeight() float32 {
	if d.content == nil {
		return 0
	}
	return d.content.height
}

func (d *detailView) build(l models.ListingDetail, wide bool) widget.Widget {
	if l.ID == "" && l.Title == "" {
		d.content = nil
		return primitives.Box()
	}
	p := d.pv
	var main []widget.Widget
	// In one column the price and the actions come before the photos:
	// a short window must not open on a picture with no price.
	if !wide {
		main = append(main, d.facts(l, false))
	}
	if len(l.Images) > 0 {
		main = append(main, galleryWidget(p, l.Images))
	}
	if l.Description != "" {
		main = append(main,
			sectionHeading("Descriere"),
			primitives.Box(staticWrappedText(l.Description, wrappedTextOpts{
				fontSize: 14, color: darkScheme.TextPrimary, lineHeight: 1.55,
			})).MaxWidthValue(galleryW),
		)
	}
	if params := detailParams(l); len(params) > 0 {
		main = append(main, sectionHeading("Detalii"), newParamTable(params))
	}
	main = append(main, gap(darkScheme.SpaceLG))
	body := primitives.VBox(main...).Gap(darkScheme.SpaceMD)
	d.content = newMeasured(primitives.Box(body).PaddingTop(darkScheme.SpaceSM))

	scroller := scrollview.New(d.content,
		scrollview.ScrollYSignal(p.scroll),
		scrollview.ScrollStep(48),
		scrollview.OnScroll(func(_, y float32) { p.onScrollChanged(y) }),
	)
	surface := newScrollSurface(scroller, darkScheme.GlassSurface).
		withScrollThumb(p.scroll, d.contentHeight)
	gestures := newGestureList(surface, p)
	if !wide {
		return newColumn(gestures, 720, darkScheme.SpaceMD, true)
	}
	side := primitives.Box(d.facts(l, true)).PaddingTop(darkScheme.SpaceSM)
	return newColumn(newSidePanel(gestures, side, d.content), pageMaxWidth, darkScheme.SpaceMD, true)
}

// facts is the decision panel: what it costs, what it is, who sells it,
// where, and the two actions.
func (d *detailView) facts(l models.ListingDetail, stacked bool) widget.Widget {
	p := d.pv
	price, negotiable := splitPrice(priceLabel(l.ListingSummary), l.PriceNegotiable)
	parts := []widget.Widget{
		staticWrappedText(price, wrappedTextOpts{fontSize: 24, color: darkScheme.TextPrimary, bold: true}),
	}
	if negotiable {
		parts = append(parts, staticWrappedText(negotiableSuffix, wrappedTextOpts{fontSize: 13, color: darkScheme.TextSecondary}))
	}
	if stacked {
		parts = append(parts, gap(4))
	}
	parts = append(parts,
		staticWrappedText(l.Title, wrappedTextOpts{fontSize: 17, color: darkScheme.TextPrimary, bold: true}),
	)
	where := locationLabel(l.ListingSummary)
	if where != "" {
		parts = append(parts, staticWrappedText(where, wrappedTextOpts{fontSize: 13, color: darkScheme.TextSecondary}))
	}
	back := secondaryButton(
		button.Text("← Rezultate"),
		button.DisabledSignal(p.backDisabled),
		button.SizeOpt(button.Medium),
		button.OnClick(func() { p.goBack() }),
	)
	// Beside the photo the actions stack at full width; under it they
	// share one row.
	fullWidth := func(w widget.Widget) widget.Widget { return primitives.HBox(primitives.Expanded(w)) }
	actions := []widget.Widget{back}
	if p.heart != nil {
		actions = []widget.Widget{p.heartButton(), back}
	}
	if stacked {
		parts = append(parts, gap(8))
		for _, a := range actions {
			parts = append(parts, fullWidth(a))
		}
	} else {
		row := make([]widget.Widget, len(actions))
		for i, a := range actions {
			row[i] = primitives.Expanded(a)
		}
		parts = append(parts, primitives.HBox(row...).Gap(darkScheme.SpaceSM))
	}
	if l.SellerName != "" {
		seller := []widget.Widget{
			staticWrappedText("Vânzător", wrappedTextOpts{fontSize: 12, color: darkScheme.TextSecondary}),
			staticWrappedText(l.SellerName, wrappedTextOpts{fontSize: 15, color: darkScheme.TextPrimary, bold: true}),
		}
		if l.SellerSince != "" {
			seller = append(seller, staticWrappedText(l.SellerSince, wrappedTextOpts{fontSize: 12.5, color: darkScheme.TextSecondary}))
		}
		parts = append(parts, rule(), primitives.VBox(seller...).Gap(4))
	}
	return primitives.Box(primitives.VBox(parts...).Gap(darkScheme.SpaceSM)).
		Padding(darkScheme.SpaceMD).
		Background(darkScheme.Card).
		Rounded(darkScheme.RadiusCard).
		BorderStyle(1, darkScheme.Border)
}

// detailParams are the listing's own attribute rows.
func detailParams(l models.ListingDetail) []detailRow {
	var out []detailRow
	for _, r := range detailRows(l) {
		// Seller and locality already lead the facts panel.
		if r.kind == "param" && r.label != "Vânzător" && r.label != "Localitate" {
			out = append(out, r)
		}
	}
	return out
}

func sectionHeading(text string) widget.Widget {
	return primitives.Box(
		staticWrappedText(text, wrappedTextOpts{fontSize: 15, color: darkScheme.TextPrimary, bold: true}),
	).PaddingTop(darkScheme.SpaceSM)
}

// heartButton is the honest favorite toggle: enabled only when a real
// detail page is open and the heart wiring exists.
func (p *pageView) heartButton() widget.Widget {
	if p.heart == nil {
		return primitives.Box()
	}
	return secondaryButton(
		button.TextSignal(heartLabelSignal(p.detail)),
		button.DisabledSignal(p.heartDisabled),
		button.SizeOpt(button.Medium),
		button.OnClick(func() { p.toggleHeart() }),
	)
}

// heartLabelSignal derives the honest heart label from the detail's
// verified state. The leading glyph selects the drawn heart icon.
func heartLabelSignal(src state.Signal[models.ListingDetail]) state.Signal[string] {
	out := state.NewSignal("♡ Salvează la favorite")
	src.SubscribeForever(func(d models.ListingDetail) {
		if d.Favorited {
			out.Set("♥ Elimină din favorite")
		} else {
			out.Set("♡ Salvează la favorite")
		}
	})
	return out
}

// --- side panel ---

// sidePanel keeps the facts panel in place over the right side of a
// full-width scrolling page, so the scroll thumb stays at the page
// edge. The panel's width is what the photo column leaves over.
type sidePanel struct {
	widget.WidgetBase
	main, side widget.Widget
	content    *measured
}

func newSidePanel(main, side widget.Widget, content *measured) *sidePanel {
	s := &sidePanel{main: main, side: side, content: content}
	s.SetVisible(true)
	s.SetEnabled(true)
	adoptChild(s, main)
	adoptChild(s, side)
	return s
}

func (s *sidePanel) Layout(ctx widget.Context, c geometry.Constraints) geometry.Size {
	size := c.Constrain(geometry.Sz(c.MaxWidth, c.MaxHeight))
	used := galleryW + resultRowInset + detailColGap + resultEndInset
	sideW := min(max(size.Width-used, detailSideMin), detailSideMax)
	s.content.reserve = sideW + detailColGap + resultEndInset - scrollGutter
	widget.LayoutChild(s.main, ctx, geometry.Tight(size))
	if b, ok := s.main.(boundsSetter); ok {
		b.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
	}
	side := widget.LayoutChild(s.side, ctx, geometry.Constraints{MinWidth: sideW, MaxWidth: sideW, MaxHeight: size.Height})
	if b, ok := s.side.(boundsSetter); ok {
		b.SetBounds(geometry.NewRect(size.Width-resultEndInset-sideW, 0, sideW, side.Height))
	}
	s.SetBounds(geometry.FromPointSize(s.Position(), size))
	return size
}

func (s *sidePanel) Draw(ctx widget.Context, canvas widget.Canvas) {
	b := s.Bounds()
	if b.IsEmpty() {
		return
	}
	canvas.PushTransform(b.Min)
	defer canvas.PopTransform()
	for _, child := range s.Children() {
		widget.StampScreenOrigin(child, canvas)
		child.Draw(ctx, canvas)
	}
}

// Event offers the panel first; what it ignores (the wheel, presses
// outside it) reaches the page underneath.
func (s *sidePanel) Event(ctx widget.Context, e event.Event) bool {
	local := offsetEvent(e, s.Bounds().Min)
	if s.side.Event(ctx, local) {
		return true
	}
	return s.main.Event(ctx, local)
}

func (s *sidePanel) Children() []widget.Widget { return []widget.Widget{s.main, s.side} }

// measured records its child's laid-out height and keeps its content
// clear of the scroll thumb on the right.
type measured struct {
	widget.WidgetBase
	child  widget.Widget
	height float32
	// reserve is the width left free for a side panel.
	reserve float32
}

func newMeasured(child widget.Widget) *measured {
	m := &measured{child: child}
	m.SetVisible(true)
	m.SetEnabled(true)
	adoptChild(m, child)
	return m
}

func (m *measured) Layout(ctx widget.Context, c geometry.Constraints) geometry.Size {
	w := max(c.MaxWidth-resultRowInset-scrollGutter-m.reserve, 0)
	size := widget.LayoutChild(m.child, ctx, geometry.Constraints{MinWidth: w, MaxWidth: w, MaxHeight: geometry.Infinity})
	if b, ok := m.child.(boundsSetter); ok {
		b.SetBounds(geometry.NewRect(resultRowInset, 0, w, size.Height))
	}
	m.height = size.Height
	out := geometry.Sz(c.MaxWidth, size.Height)
	m.SetBounds(geometry.FromPointSize(m.Position(), out))
	return out
}

func (m *measured) Draw(ctx widget.Context, canvas widget.Canvas) {
	b := m.Bounds()
	canvas.PushTransform(b.Min)
	widget.StampScreenOrigin(m.child, canvas)
	m.child.Draw(ctx, canvas)
	canvas.PopTransform()
}

func (m *measured) Event(ctx widget.Context, e event.Event) bool {
	return m.child.Event(ctx, offsetEvent(e, m.Bounds().Min))
}

func (m *measured) Children() []widget.Widget { return []widget.Widget{m.child} }

// --- parameter table ---

// paramTable paints the listing attributes as label/value rows ruled by
// hairlines.
type paramTable struct {
	widget.WidgetBase
	rows []detailRow
}

const paramRowH float32 = 36

func newParamTable(rows []detailRow) *paramTable {
	t := &paramTable{rows: rows}
	t.SetVisible(true)
	t.SetEnabled(true)
	return t
}

func (t *paramTable) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	size := c.Constrain(geometry.Sz(min(c.MaxWidth, galleryW), paramRowH*float32(len(t.rows))))
	t.SetBounds(geometry.FromPointSize(t.Position(), size))
	return size
}

func (t *paramTable) Draw(_ widget.Context, canvas widget.Canvas) {
	b := t.Bounds()
	if b.IsEmpty() {
		return
	}
	labelW := min(detailParamLabel, b.Width()*0.4)
	y := b.Min.Y
	for _, r := range t.rows {
		canvas.DrawRect(geometry.NewRect(b.Min.X, y, b.Width(), 1), darkScheme.Border)
		x, w := b.Min.X, b.Width()
		if r.label != "" {
			label := ellipsizeText(canvas, r.label, 13, false, labelW-12)
			canvas.DrawText(label, geometry.NewRect(x, y, labelW, paramRowH), 13, darkScheme.TextSecondary, false, widget.TextAlignLeft)
			x, w = x+labelW, w-labelW
		}
		value := ellipsizeText(canvas, r.value, 13, false, w)
		canvas.DrawText(value, geometry.NewRect(x, y, w, paramRowH), 13, darkScheme.TextPrimary, false, widget.TextAlignLeft)
		y += paramRowH
	}
}

func (t *paramTable) Event(widget.Context, event.Event) bool { return false }
func (t *paramTable) Children() []widget.Widget              { return nil }
