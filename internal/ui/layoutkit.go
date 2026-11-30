package ui

// Small layout widgets the stock primitives do not offer: a centered
// content column, a state switcher, hairline rules, the message panel
// every empty/error state shares and the static loading skeleton.

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
)

// pageMaxWidth is the widest the page content grows: wider rows put a
// title and its price half a monitor apart.
const pageMaxWidth float32 = 1120

type parentSetter interface{ SetParent(widget.Widget) }

type boundsSetter interface{ SetBounds(geometry.Rect) }

func adoptChild(parent, child widget.Widget) {
	if ps, ok := child.(parentSetter); ok {
		ps.SetParent(parent)
	}
}

// offsetEvent moves a positional event into a child's coordinates.
func offsetEvent(e event.Event, origin geometry.Point) event.Event {
	switch ev := e.(type) {
	case *event.MouseEvent:
		local := *ev
		local.Position = ev.Position.Sub(origin)
		return &local
	case *event.WheelEvent:
		local := *ev
		local.Position = ev.Position.Sub(origin)
		return &local
	}
	return e
}

// column centers its child horizontally, capped at maxW, with a fixed
// side gutter. With fill it takes the whole offered height.
type column struct {
	widget.WidgetBase
	child  widget.Widget
	maxW   float32
	gutter float32
	fill   bool
}

func newColumn(child widget.Widget, maxW, gutter float32, fill bool) *column {
	c := &column{child: child, maxW: maxW, gutter: gutter, fill: fill}
	c.SetVisible(true)
	c.SetEnabled(true)
	adoptChild(c, child)
	return c
}

// pageColumn is the shared content rail of every screen.
func pageColumn(child widget.Widget) *column {
	return newColumn(child, pageMaxWidth, darkScheme.SpaceMD, false)
}

func (c *column) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	w := constraints.MaxWidth - 2*c.gutter
	if w > c.maxW {
		w = c.maxW
	}
	if w < 0 {
		w = 0
	}
	cc := geometry.Constraints{MinWidth: w, MaxWidth: w, MaxHeight: constraints.MaxHeight}
	if c.fill {
		cc.MinHeight = constraints.MaxHeight
	}
	size := widget.LayoutChild(c.child, ctx, cc)
	if c.fill {
		size.Height = constraints.MaxHeight
	}
	if s, ok := c.child.(boundsSetter); ok {
		s.SetBounds(geometry.NewRect((constraints.MaxWidth-w)/2, 0, w, size.Height))
	}
	out := constraints.Constrain(geometry.Sz(constraints.MaxWidth, size.Height))
	c.SetBounds(geometry.FromPointSize(c.Position(), out))
	return out
}

func (c *column) Draw(ctx widget.Context, canvas widget.Canvas) {
	b := c.Bounds()
	if b.IsEmpty() {
		return
	}
	canvas.PushTransform(b.Min)
	widget.StampScreenOrigin(c.child, canvas)
	c.child.Draw(ctx, canvas)
	canvas.PopTransform()
}

func (c *column) Event(ctx widget.Context, e event.Event) bool {
	return c.child.Event(ctx, offsetEvent(e, c.Bounds().Min))
}

func (c *column) Children() []widget.Widget { return []widget.Widget{c.child} }

// layoutBinder installs one relayout binding for a switchHost.
type layoutBinder func(w widget.Widget, sched widget.SchedulerRef) widget.Unbinder

func relayoutOn[T any](sig state.ReadonlySignal[T]) layoutBinder {
	return func(w widget.Widget, sched widget.SchedulerRef) widget.Unbinder {
		return state.BindToSchedulerLayout(sig, w, sched)
	}
}

// switchHost shows exactly one child, chosen by pick on every layout.
// The bound signals trigger the relayout. Only the shown child is
// exposed through Children: the framework's layer-tree walk has no
// visibility check (see contentHost.Children), so an off-screen child
// would keep its texture composited over the visible one.
type switchHost struct {
	widget.WidgetBase
	pick    func() widget.Widget
	binders []layoutBinder
}

func newSwitchHost(pick func() widget.Widget, binders ...layoutBinder) *switchHost {
	h := &switchHost{pick: pick, binders: binders}
	h.SetVisible(true)
	h.SetEnabled(true)
	return h
}

func (h *switchHost) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil {
		return
	}
	for _, bind := range h.binders {
		h.AddBinding(bind(h, sched))
	}
}

// Unmount completes widget.Lifecycle (ADR-008).
func (h *switchHost) Unmount() {}

func (h *switchHost) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(constraints.MaxWidth, constraints.MaxHeight))
	if child := h.pick(); child != nil {
		// A child shown for the first time was never part of SetRoot's
		// mount walk: mount it here so its bindings are live.
		adoptChild(h, child)
		if m, ok := child.(interface{ IsMounted() bool }); !(ok && m.IsMounted()) {
			widget.MountTree(child, ctx)
		}
		widget.LayoutChild(child, ctx, geometry.Tight(size))
		if s, ok := child.(boundsSetter); ok {
			s.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
		}
	}
	h.SetBounds(geometry.FromPointSize(h.Position(), size))
	return size
}

func (h *switchHost) Draw(ctx widget.Context, canvas widget.Canvas) {
	b := h.Bounds()
	child := h.pick()
	if b.IsEmpty() || child == nil {
		return
	}
	canvas.PushTransform(b.Min)
	canvas.PushClip(geometry.NewRect(0, 0, b.Width(), b.Height()))
	widget.StampScreenOrigin(child, canvas)
	child.Draw(ctx, canvas)
	canvas.PopClip()
	canvas.PopTransform()
}

func (h *switchHost) Event(ctx widget.Context, e event.Event) bool {
	child := h.pick()
	if child == nil {
		return false
	}
	return child.Event(ctx, offsetEvent(e, h.Bounds().Min))
}

func (h *switchHost) Children() []widget.Widget {
	if child := h.pick(); child != nil {
		return []widget.Widget{child}
	}
	return nil
}

// rule is one full-width 1px hairline.
func rule() widget.Widget {
	return primitives.Box(primitives.Box()).Height(1).Background(darkScheme.Border)
}

// flex is the spacer that absorbs the free space of a box.
func flex() widget.Widget { return primitives.Expanded(primitives.Box(primitives.Box())) }

// gap is a fixed vertical spacer.
func gap(h float32) widget.Widget { return primitives.Box(primitives.Box()).Height(h) }

// iconBadge is the 48px tile that heads a message panel.
type iconBadge struct {
	widget.WidgetBase
	kind  iconKind
	color widget.Color
}

const iconBadgeSize float32 = 48

func newIconBadge(kind iconKind, color widget.Color) *iconBadge {
	b := &iconBadge{kind: kind, color: color}
	b.SetVisible(true)
	b.SetEnabled(true)
	return b
}

func (b *iconBadge) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	size := c.Constrain(geometry.Sz(c.MaxWidth, iconBadgeSize))
	b.SetBounds(geometry.FromPointSize(b.Position(), size))
	return size
}

func (b *iconBadge) Draw(_ widget.Context, canvas widget.Canvas) {
	r := b.Bounds()
	if r.IsEmpty() {
		return
	}
	tile := geometry.NewRect(r.Min.X+(r.Width()-iconBadgeSize)/2, r.Min.Y, iconBadgeSize, iconBadgeSize)
	canvas.DrawRoundRect(tile, darkScheme.Card, darkScheme.RadiusCard)
	hairline(canvas, tile, darkScheme.Border, darkScheme.RadiusCard)
	drawIcon(canvas, b.kind, tile.Center(), b.color, darkScheme.Card)
}

func (b *iconBadge) Event(widget.Context, event.Event) bool { return false }
func (b *iconBadge) Children() []widget.Widget              { return nil }

// messagePanel is the shared shape of every empty, error and
// sign-in-required state: icon, one heading, one explanation and the
// recovery actions, centered in the free area.
func messagePanel(icon widget.Widget, title string, body widget.Widget, actions ...widget.Widget) widget.Widget {
	parts := []widget.Widget{
		icon,
		gap(4),
		staticWrappedText(title, wrappedTextOpts{fontSize: 17, color: darkScheme.TextPrimary, center: true, bold: true}),
		body,
	}
	if len(actions) > 0 {
		row := append([]widget.Widget{flex()}, actions...)
		row = append(row, flex())
		parts = append(parts, gap(4), primitives.HBox(row...).Gap(darkScheme.SpaceSM))
	}
	content := primitives.VBox(parts...).Gap(darkScheme.SpaceSM)
	return primitives.Box(newColumn(content, 480, darkScheme.SpaceMD, false)).
		PaddingTop(72).
		Background(darkScheme.Surface)
}

// skeleton paints the static shape of result rows while a page loads.
// It is structure only: no text, no numbers, nothing that could read as
// a listing.
type skeleton struct{ widget.WidgetBase }

func newSkeleton() *skeleton {
	s := &skeleton{}
	s.SetVisible(true)
	s.SetEnabled(true)
	return s
}

func (s *skeleton) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	size := c.Constrain(geometry.Sz(c.MaxWidth, c.MaxHeight))
	s.SetBounds(geometry.FromPointSize(s.Position(), size))
	return size
}

func (s *skeleton) Draw(_ widget.Context, canvas widget.Canvas) {
	b := s.Bounds()
	if b.IsEmpty() {
		return
	}
	w := min(b.Width()-2*darkScheme.SpaceMD, pageMaxWidth)
	x := b.Min.X + (b.Width()-w)/2
	for y := b.Min.Y; y+resultRowHeight <= b.Max.Y; y += resultRowHeight {
		top := y + resultRowPad
		canvas.DrawRoundRect(geometry.NewRect(x+resultRowInset, top, resultThumbW, resultThumbH), darkScheme.Card, 0)
		tx := x + resultRowInset + resultThumbW + resultTextGap
		canvas.DrawRoundRect(geometry.NewRect(tx, top+8, w*0.40, 12), darkScheme.Raised, 4)
		canvas.DrawRoundRect(geometry.NewRect(tx, top+resultThumbH-18, w*0.22, 10), darkScheme.Card, 4)
		canvas.DrawRoundRect(geometry.NewRect(x+w-resultRowInset-88, top+8, 88, 14), darkScheme.Raised, 4)
		canvas.DrawRect(geometry.NewRect(x, y+resultRowHeight-1, w, 1), darkScheme.Border)
	}
}

func (s *skeleton) Event(widget.Context, event.Event) bool { return false }
func (s *skeleton) Children() []widget.Widget              { return nil }

// toolRow lays controls of one height in a row, with the last one
// pushed to the right edge. When the window is too narrow for all of
// them it wraps onto further lines instead of pushing controls off
// screen.
type toolRow struct {
	widget.WidgetBase
	items []widget.Widget
	gap   float32
}

func newToolRow(gap float32, items ...widget.Widget) *toolRow {
	r := &toolRow{items: items, gap: gap}
	r.SetVisible(true)
	r.SetEnabled(true)
	for _, it := range items {
		adoptChild(r, it)
	}
	return r
}

func (r *toolRow) Layout(ctx widget.Context, c geometry.Constraints) geometry.Size {
	var x, y, line float32
	for i, it := range r.items {
		size := widget.LayoutChild(it, ctx, geometry.Constraints{MaxWidth: c.MaxWidth, MaxHeight: c.MaxHeight})
		if x > 0 && size.Width > 0 && x+size.Width > c.MaxWidth {
			x, y, line = 0, y+line+r.gap, 0
		}
		at := x
		if i == len(r.items)-1 && size.Width > 0 {
			at = c.MaxWidth - size.Width
		}
		if b, ok := it.(boundsSetter); ok {
			b.SetBounds(geometry.NewRect(at, y, size.Width, size.Height))
		}
		if size.Width > 0 {
			x += size.Width + r.gap
		}
		line = max(line, size.Height)
	}
	out := c.Constrain(geometry.Sz(c.MaxWidth, y+line))
	r.SetBounds(geometry.FromPointSize(r.Position(), out))
	return out
}

func (r *toolRow) Draw(ctx widget.Context, canvas widget.Canvas) {
	b := r.Bounds()
	if b.IsEmpty() {
		return
	}
	canvas.PushTransform(b.Min)
	defer canvas.PopTransform()
	for _, it := range r.items {
		widget.StampScreenOrigin(it, canvas)
		it.Draw(ctx, canvas)
	}
}

func (r *toolRow) Event(ctx widget.Context, e event.Event) bool {
	local := offsetEvent(e, r.Bounds().Min)
	for _, it := range r.items {
		if it.Event(ctx, local) {
			return true
		}
	}
	return false
}

func (r *toolRow) Children() []widget.Widget { return r.items }

// when shows child only while the condition holds; otherwise it takes
// no space and receives no events.
type when struct {
	widget.WidgetBase
	child widget.Widget
	cond  state.Signal[bool]
}

func newWhen(cond state.Signal[bool], child widget.Widget) *when {
	w := &when{child: child, cond: cond}
	w.SetVisible(true)
	w.SetEnabled(true)
	adoptChild(w, child)
	return w
}

func (w *when) Mount(ctx widget.Context) {
	if sched := ctx.Scheduler(); sched != nil {
		w.AddBinding(state.BindToSchedulerLayout(w.cond, w, sched))
	}
}

// Unmount completes widget.Lifecycle (ADR-008).
func (w *when) Unmount() {}

func (w *when) Layout(ctx widget.Context, c geometry.Constraints) geometry.Size {
	var size geometry.Size
	if w.cond.Get() {
		size = widget.LayoutChild(w.child, ctx, c)
		if b, ok := w.child.(boundsSetter); ok {
			b.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
		}
	}
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}

func (w *when) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !w.cond.Get() {
		return
	}
	b := w.Bounds()
	canvas.PushTransform(b.Min)
	widget.StampScreenOrigin(w.child, canvas)
	w.child.Draw(ctx, canvas)
	canvas.PopTransform()
}

func (w *when) Event(ctx widget.Context, e event.Event) bool {
	if !w.cond.Get() {
		return false
	}
	return w.child.Event(ctx, offsetEvent(e, w.Bounds().Min))
}

func (w *when) Children() []widget.Widget {
	if !w.cond.Get() {
		return nil
	}
	return []widget.Widget{w.child}
}
