package ui

import (
	"math"

	"github.com/gogpu/ui/core/menu"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
)

// Sidebar geometry (DIP). The tab rail is a custom widget because the
// stock tabview fixes its tab set at construction and offers no dynamic
// add/remove, no middle-click and no per-tab context menu — verified
// against gogpu/ui v0.1.55 (core/tabview: private cfg.tabs slice,
// handleGestureClick only reacts to ButtonLeft).
//
// The rail is vertical (stage: glass redesign): browsable tabs run as
// full-width rows in a scrollable region, and the two fixed singleton
// tabs (Favorite, Cont) are pinned at the bottom of the rail, above the
// right-hand content panel. Rows never shrink: overflow is handled by
// scrolling, exactly like the user asked — many tabs stay readable.
const (
	railHeaderH    float32 = 44 // header band with the new-tab button
	railNewTabSize float32 = 32 // "+" button square
	railPadX       float32 = 10
	railRowGap     float32 = 2
	railEdge       float32 = 8
	railCloseW     float32 = 24
	railIconW      float32 = 22
	railWheelStep  float32 = 48 // one wheel notch
	railThumbW     float32 = 4
	railLabelSize  float32 = 13
	railSpinnerW   float32 = 18
	// railSpinnerMinRow keeps the spinner inside rows that still have
	// label room; narrower rows show it centered instead.
	railSpinnerMinRow float32 = 72
)

// sidebarWidget paints the glass tab rail and handles its gestures:
// left-click selects / closes, middle-click closes, right-click opens
// the tab context menu, wheel scrolls the browsable rows. The rail
// background is Theme.GlassRail — a translucent fill over the
// transparent window, so the desktop shows through (glass look).
type sidebarWidget struct {
	widget.WidgetBase
	hub *tabHub

	// hoverIdx is the hovered hub item for visual feedback, -1 when none.
	hoverIdx int
	// pressedIdx is the item under an active press (pressed state).
	pressedIdx int

	// scrollY is the vertical scroll offset of the browsable rows.
	scrollY float32
	// rowsRegion is the scrollable viewport between header and pinned
	// fixed rows, refreshed in Layout.
	rowsRegion geometry.Rect
	// contentH is the full browsable rows height; > region height means
	// the rail scrolls.
	contentH float32

	// computed hit geometry (local coordinates), refreshed in Layout
	tabRects   []geometry.Rect
	closeRects []geometry.Rect
	newTabRect geometry.Rect

	// lastPointer is the pointer position in local coordinates for
	// hover feedback; written from Event (UI thread) only.
	lastPointer geometry.Point
}

func newSidebarWidget(hub *tabHub) *sidebarWidget {
	w := &sidebarWidget{hub: hub, hoverIdx: -1, pressedIdx: -1}
	w.SetVisible(true)
	w.SetEnabled(true)
	return w
}

func (w *sidebarWidget) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(w.hub.th.RailWidth, constraints.MaxHeight))
	w.computeLayout(size)
	return size
}

// syncHitGeometry guards Draw/Event against stale hit rectangles.
//
// tabRects/closeRects are computed in Layout, while Draw and Event
// iterate hub.items. A tab count change that escaped the scheduler's
// relayout (a dead or missed binding) must degrade to a one-frame
// stale repaint, never to an index-out-of-range panic — the stage-6
// middle-click crash was exactly this: a tab inserted during event
// dispatch, no relayout before the next draw, then Draw indexing
// tabRects[i] past the end. The relayout path itself is the rev signal
// binding below; this is defense in depth only.
func (w *sidebarWidget) syncHitGeometry() {
	if len(w.tabRects) != len(w.hub.items) {
		w.computeLayout(geometry.Sz(w.hub.th.RailWidth, w.Bounds().Height()))
	}
}

// browsableRowsRegion returns the viewport the browsable rows scroll
// in: between the header band and the pinned fixed rows.
func (w *sidebarWidget) browsableRowsRegion(size geometry.Size, fixedTop float32) geometry.Rect {
	top := railHeaderH + railEdge
	bottom := fixedTop - railEdge
	if bottom < top {
		bottom = top
	}
	return geometry.NewRect(railPadX, top, size.Width-2*railPadX, bottom-top)
}

// computeLayout refreshes the rail hit rectangles for one rail size.
// Browsable rows keep one constant width — they never shrink together;
// when they do not all fit, the region scrolls instead. The fixed
// singleton rows are pinned at the bottom edge.
func (w *sidebarWidget) computeLayout(size geometry.Size) {
	n := len(w.hub.items)
	w.tabRects = append(w.tabRects[:0], make([]geometry.Rect, n)...)
	w.closeRects = append(w.closeRects[:0], make([]geometry.Rect, n)...)
	th := w.hub.th
	rowH := th.TabHeight
	rowW := max(size.Width-2*railPadX, 0)

	// Header: the "+" new-tab button, top-left.
	w.newTabRect = geometry.NewRect(railPadX, (railHeaderH-railNewTabSize)/2, railNewTabSize, railNewTabSize)

	// Fixed singleton rows, pinned at the bottom edge, last item lowest.
	fixedCount := 0
	for _, it := range w.hub.items {
		if it.fixed {
			fixedCount++
		}
	}
	fixedTop := size.Height - railEdge - float32(fixedCount)*(rowH+railRowGap)
	for i, it := range w.hub.items {
		if !it.fixed {
			continue
		}
		k := fixedCount - 1
		for j := 0; j < i; j++ {
			if w.hub.items[j].fixed {
				k--
			}
		}
		y := size.Height - railEdge - float32(k+1)*(rowH+railRowGap) + railRowGap
		w.tabRects[i] = geometry.NewRect(railPadX, y, rowW, rowH)
	}

	w.rowsRegion = w.browsableRowsRegion(size, fixedTop)
	w.contentH = max(float32(w.hub.browsableCount())*(rowH+railRowGap)-railRowGap, 0)
	w.clampScroll()
	w.followSelectedRow()

	// Browsable rows run down from the region top, shifted by scrollY.
	y := w.rowsRegion.Min.Y - w.scrollY
	for i, it := range w.hub.items {
		if it.fixed {
			continue
		}
		r := geometry.NewRect(railPadX, y, rowW, rowH)
		w.tabRects[i] = r
		if r.Width() >= railCloseW+12 {
			w.closeRects[i] = geometry.NewRect(r.Max.X-4-railCloseW, r.Min.Y+(rowH-railCloseW)/2, railCloseW, railCloseW)
		}
		y += rowH + railRowGap
	}
}

// clampScroll keeps the offset inside the real content.
func (w *sidebarWidget) clampScroll() {
	w.scrollY = max(min(w.scrollY, w.maxScroll()), 0)
}

// maxScroll is how far the browsable rows can scroll.
func (w *sidebarWidget) maxScroll() float32 {
	return max(w.contentH-w.rowsRegion.Height(), 0)
}

// followSelectedRow scrolls the selection into view: when the selected
// browsable tab sits outside the visible region (opened in the
// background, reached with shortcuts), the rail scrolls to reveal it.
func (w *sidebarWidget) followSelectedRow() {
	sel := w.hub.selected
	if sel < 0 || sel >= len(w.hub.items) || w.hub.items[sel].fixed {
		return
	}
	rowH := w.hub.th.TabHeight + railRowGap
	offset := float32(w.browsableIndex(sel)) * rowH
	if offset < w.scrollY {
		w.scrollY = offset
	} else if top := offset + w.hub.th.TabHeight - w.rowsRegion.Height(); top > w.scrollY {
		w.scrollY = top
	}
	w.clampScroll()
}

// browsableIndex returns how many browsable tabs precede hub index i.
func (w *sidebarWidget) browsableIndex(i int) int {
	n := 0
	for j := 0; j < i && j < len(w.hub.items); j++ {
		if !w.hub.items[j].fixed {
			n++
		}
	}
	return n
}

func (w *sidebarWidget) Draw(ctx widget.Context, canvas widget.Canvas) {
	bounds := w.Bounds()
	if bounds.IsEmpty() {
		return
	}
	w.syncHitGeometry()
	th := w.hub.th
	canvas.PushTransform(bounds.Min)
	defer canvas.PopTransform()

	// Glass rail: a translucent fill over the transparent window; the
	// desktop shows through at the GlassRail alpha (DESIGN.md "Glass").
	canvas.DrawRect(geometry.NewRect(0, 0, bounds.Width(), bounds.Height()), th.GlassRail)
	// The rail's right hairline separates it from the content panel.
	canvas.DrawRect(geometry.NewRect(bounds.Width()-1, 0, 1, bounds.Height()), th.Border)

	spinning := false
	// Browsable rows draw clipped to the scroll region.
	canvas.PushClip(w.rowsRegion)
	for i, it := range w.hub.items {
		if it.fixed {
			continue
		}
		spinning = w.drawRow(ctx, canvas, i, it, th)
	}
	canvas.PopClip()

	// Honest scroll thumb: painted only when the rows actually overflow.
	if w.maxScroll() > 0 {
		track := w.rowsRegion
		frac := track.Height() / w.contentH
		h := max(track.Height()*frac, railThumbW*6)
		y := track.Min.Y + (track.Height()-h)*(w.scrollY/w.maxScroll())
		canvas.DrawRoundRect(geometry.NewRect(track.Max.X+2, y, railThumbW, h), th.BorderStrong, railThumbW/2)
	}

	// Fixed singleton rows: pinned at the bottom, over their own
	// hairline so they read as a separate group.
	if fixedTop := w.fixedRowsTop(bounds.Height()); fixedTop > railHeaderH {
		canvas.DrawRect(geometry.NewRect(railPadX, fixedTop-railEdge-1, bounds.Width()-2*railPadX, 1), th.Border)
	}
	for i, it := range w.hub.items {
		if !it.fixed {
			continue
		}
		_ = w.drawRow(ctx, canvas, i, it, th)
	}

	// New-tab button: an icon control in the header band.
	plusColor := th.TextSecondary
	if w.newTabRect.Contains(w.lastPointer) {
		canvas.DrawRoundRect(w.newTabRect, th.GlassHover, th.RadiusControl)
		plusColor = th.TextPrimary
	}
	drawIcon(canvas, iconPlus, w.newTabRect.Center(), plusColor, th.GlassRail)

	if spinning {
		w.keepAnimating(ctx)
	}
}

// fixedRowsTop returns the top edge of the pinned fixed-row group.
func (w *sidebarWidget) fixedRowsTop(height float32) float32 {
	n := 0
	for _, it := range w.hub.items {
		if it.fixed {
			n++
		}
	}
	if n == 0 {
		return height
	}
	return height - railEdge - float32(n)*(w.hub.th.TabHeight+railRowGap)
}

// drawRow paints one tab row (browsable or fixed) and reports whether
// it is busy (spinner on screen).
func (w *sidebarWidget) drawRow(ctx widget.Context, canvas widget.Canvas, i int, it *tabItem, th Theme) bool {
	r := w.tabRects[i]
	selected := i == w.hub.selected
	fill := widget.Color{}
	color := th.TextSecondary
	switch {
	case selected:
		fill, color = th.AccentSoft, th.TextPrimary
		canvas.DrawRoundRect(r, fill, th.RadiusControl)
		// A 2px accent bar on the left edge marks the active row even
		// when the soft fill washes out over a bright desktop.
		canvas.DrawRoundRect(geometry.NewRect(r.Min.X, r.Min.Y+6, 2.5, r.Height()-12), th.Accent, 1.25)
	case i == w.pressedIdx || i == w.hoverIdx:
		fill, color = th.GlassHover, th.TextPrimary
		canvas.DrawRoundRect(r, fill, th.RadiusControl)
	}
	mid := r.Center().Y

	kind := iconSearch
	if it.fixed {
		kind = iconUser
		if it.idKind() == kindFavorites {
			kind = iconHeart
		}
	} else if it.view != nil && it.view.kind() == kindListing {
		kind = iconChevronRight
	}
	drawIcon(canvas, kind, geometry.Pt(r.Min.X+railPadX+railIconW/2, mid), color, fill)

	// Label after the icon, before the close target; ellipsized with the
	// real text measurement (textmeasure.go).
	label := geometry.NewRect(r.Min.X+railPadX+railIconW, mid-10, r.Width()-railPadX*2-railIconW, 20)
	cc := w.closeRects[i]
	if !it.fixed && !cc.IsEmpty() {
		label.Max.X = cc.Min.X - 4
	}
	busy := it.view != nil && it.view.busy()
	if busy {
		if r.Width() >= railSpinnerMinRow {
			drawSpinner(canvas, geometry.Pt(label.Min.X+6, mid), ctx, th.Accent)
			label.Min.X += railSpinnerW
		} else {
			drawSpinner(canvas, geometry.Pt(r.Center().X, mid), ctx, th.Accent)
			label.Max.X = label.Min.X
		}
	}
	if label.Width() >= 12 {
		canvas.PushClip(label)
		text := ellipsizeText(canvas, it.label(), railLabelSize, selected, label.Width())
		canvas.DrawText(text, label, railLabelSize, color, selected, widget.TextAlignLeft)
		canvas.PopClip()
	}
	if !it.fixed && !cc.IsEmpty() {
		ccol := th.TextMuted
		if i == w.hoverIdx || selected {
			ccol = th.TextSecondary
		}
		if cc.Contains(w.lastPointer) {
			canvas.DrawRoundRect(cc, th.GlassHover, th.RadiusControl)
			ccol = th.TextPrimary
		}
		drawIcon(canvas, iconClose, cc.Center(), ccol, fill)
	}
	return busy
}

// keepAnimating asks for the next frame while a spinner is on screen
// (the pattern of the framework's own indeterminate indicator).
func (w *sidebarWidget) keepAnimating(ctx widget.Context) {
	if ctx == nil {
		return
	}
	w.SetNeedsRedraw(true)
	if sched, ok := ctx.(widget.AnimationScheduler); ok {
		sched.ScheduleAnimationFrame()
		return
	}
	ctx.InvalidateRect(w.Bounds())
}

// drawSpinner paints a rotating three-quarter ring.
func drawSpinner(canvas widget.Canvas, c geometry.Point, ctx widget.Context, color widget.Color) {
	var turn float64
	if ctx != nil {
		turn = float64(ctx.Now().UnixMilli()%900) / 900 * 2 * math.Pi
	}
	const radius, segments = 5.0, 12
	at := func(k int) geometry.Point {
		a := turn + float64(k)/segments*1.5*math.Pi
		return geometry.Pt(c.X+float32(radius*math.Cos(a)), c.Y+float32(radius*math.Sin(a)))
	}
	for k := range segments {
		canvas.DrawLine(at(k), at(k+1), color, iconStroke)
	}
}

func (w *sidebarWidget) Event(ctx widget.Context, e event.Event) bool {
	switch ev := e.(type) {
	case *event.MouseEvent:
		return w.mouseEvent(ctx, ev)
	case *event.WheelEvent:
		local := ev.Position.Sub(w.Bounds().Min)
		if !w.rowsRegion.Contains(local) {
			return false
		}
		w.scrollY -= ev.Delta.Y * railWheelStep
		w.clampScroll()
		w.applyScroll()
		w.MarkRedrawLocal()
		return true
	}
	return false
}

func (w *sidebarWidget) mouseEvent(ctx widget.Context, me *event.MouseEvent) bool {
	w.syncHitGeometry()
	local := me.Position.Sub(w.Bounds().Min)
	w.lastPointer = local

	switch me.MouseType {
	case event.MouseLeave:
		w.lastPointer = geometry.Pt(-1, -1)
		w.hoverIdx = -1
		w.pressedIdx = -1
		w.MarkRedrawLocal()
		return false
	case event.MouseMove:
		// Row, close and "+" hover fills follow the pointer too.
		w.hoverIdx = w.indexAt(local)
		w.MarkRedrawLocal()
		return false
	case event.MouseRelease:
		if w.pressedIdx != -1 {
			w.pressedIdx = -1
			w.MarkRedrawLocal()
		}
		return false
	case event.MousePress:
		if idx := w.indexAt(local); idx >= 0 {
			switch me.Button {
			case event.ButtonLeft:
				if cr := w.closeRects[idx]; !cr.IsEmpty() && cr.Contains(local) {
					w.hub.closeTab(idx)
					return true
				}
				w.pressedIdx = idx
				w.MarkRedrawLocal()
				w.hub.selectItem(idx)
				return true
			case event.ButtonMiddle:
				w.hub.closeTab(idx)
				return true
			case event.ButtonRight:
				w.showTabMenu(ctx, local, idx)
				return true
			}
			return false
		}
		if me.Button == event.ButtonLeft && w.newTabRect.Contains(local) {
			w.hub.openNewSearchTab(true)
			return true
		}
		return false
	}
	return false
}

// applyScroll refreshes the row rectangles after a scroll without a
// full relayout: only their vertical positions change.
func (w *sidebarWidget) applyScroll() {
	rowH := w.hub.th.TabHeight + railRowGap
	y := w.rowsRegion.Min.Y - w.scrollY
	for i, it := range w.hub.items {
		if it.fixed {
			continue
		}
		r := geometry.NewRect(w.tabRects[i].Min.X, y, w.tabRects[i].Width(), w.tabRects[i].Height())
		w.tabRects[i] = r
		if r.Width() >= railCloseW+12 {
			w.closeRects[i] = geometry.NewRect(r.Max.X-4-railCloseW, r.Min.Y+(r.Height()-railCloseW)/2, railCloseW, railCloseW)
		}
		y += rowH
	}
}

// indexAt returns the item under a local point, or -1. Browsable rows
// count only inside the scroll region: rows scrolled out of the
// viewport (they extend past it before clipping) must not be hit.
func (w *sidebarWidget) indexAt(p geometry.Point) int {
	inRegion := w.rowsRegion.Contains(p) || w.newTabRect.Contains(p) ||
		p.Y >= w.fixedRowsTop(w.Bounds().Height())
	for i, r := range w.tabRects {
		if r.Contains(p) && inRegion {
			return i
		}
	}
	return -1
}

// showTabMenu opens the tab context menu: close this tab (browsable
// tabs only — the singleton screens are fixed) and close the others.
func (w *sidebarWidget) showTabMenu(ctx widget.Context, pos geometry.Point, idx int) {
	var items []menu.MenuItem
	if !w.hub.items[idx].fixed {
		i := idx
		items = append(items, menu.Item("Închide fila", "", func() { w.hub.closeTab(i) }))
	}
	if w.hub.browsableCount() > 1 {
		i := idx
		items = append(items, menu.Item("Închide celelalte file", "", func() { w.hub.closeOthers(i) }))
	}
	if len(items) == 0 {
		return
	}
	darkContextMenu(items).Show(ctx, pos.Add(w.ScreenBounds().Min))
}

// Mount binds the hub's revision signal: any tab change (open, close,
// select, title, kind) refreshes the rail. The rail's layout depends
// on the tab count, so the binding invalidates layout too.
func (w *sidebarWidget) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil {
		return
	}
	w.AddBinding(state.BindToSchedulerLayout(w.hub.rev, w, sched))
}

// Unmount completes widget.Lifecycle. gogpu/ui v0.1.55 only calls Mount
// on widgets that satisfy the FULL Lifecycle interface (Mount AND
// Unmount — widget/lifecycle.go type-asserts Lifecycle, and WidgetBase
// provides no default Unmount). Without this method the framework
// silently skipped Mount, the rev binding never fired, the rail never
// relaid out on tab changes and the first structural change drew stale
// hit geometry: the stage-6 middle-click crash (hotfix 2026-12-02).
func (w *sidebarWidget) Unmount() {}

func (w *sidebarWidget) Children() []widget.Widget { return nil }

// --- content host ---

// contentHost shows the selected tab's content over the glass panel.
// Only the selected child is laid out, drawn, exposed as Children and
// visited by the framework: reporting every tab here put every tab's
// repaint-boundary textures in the layer tree, and the compositor
// blitted them all — the previous tab's list stayed painted over the
// new tab for ever (stale-tab bug).
type contentHost struct {
	widget.WidgetBase
	hub *tabHub
}

func newContentHost(hub *tabHub) *contentHost {
	w := &contentHost{hub: hub}
	w.SetVisible(true)
	w.SetEnabled(true)
	// Parent links for the whole workspace: opened tabs are adopted
	// outside the initial MountTree (see Layout). Hidden pages are not
	// in Children, so their bindings mount lazily on first selection.
	for _, it := range hub.items {
		if it.widget != nil {
			if ps, ok := it.widget.(interface{ SetParent(widget.Widget) }); ok {
				ps.SetParent(w)
			}
		}
	}
	return w
}

// adopt links a new tab's content into the host (parent chain for
// upward dirty propagation, ADR-028).
func (w *contentHost) adopt(item *tabItem) {
	if item.widget != nil {
		if ps, ok := item.widget.(interface{ SetParent(widget.Widget) }); ok {
			ps.SetParent(w)
		}
	}
}

func (w *contentHost) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(constraints.MaxWidth, constraints.MaxHeight))
	if child := w.current(); child != nil {
		// Tabs created after startup (middle-click, Ctrl+click, '+') are
		// adopted outside the initial MountTree of SetRoot; without this
		// mount-on-first-layout their subtree (listview bindings,
		// image views, pagination row) would stay unmounted forever and
		// its push-based invalidations would never fire. Re-set the
		// parent because UnmountTree clears it when a tab is closed.
		if ps, ok := child.(interface{ SetParent(widget.Widget) }); ok {
			ps.SetParent(w)
		}
		if m, ok := child.(interface{ IsMounted() bool }); !(ok && m.IsMounted()) {
			widget.MountTree(child, ctx)
		}
		widget.LayoutChild(child, ctx, geometry.Tight(size))
		if setter, ok := child.(interface{ SetBounds(geometry.Rect) }); ok {
			setter.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
		}
	}
	return size
}

func (w *contentHost) current() widget.Widget {
	if w.hub.selected >= 0 && w.hub.selected < len(w.hub.items) {
		return w.hub.items[w.hub.selected].widget
	}
	return nil
}

func (w *contentHost) Draw(ctx widget.Context, canvas widget.Canvas) {
	bounds := w.Bounds()
	if bounds.IsEmpty() {
		return
	}
	// The glass panel: painted once here, underneath every page — the
	// pages themselves no longer fill an opaque background, so the
	// panel stays the single translucent layer (Theme.GlassSurface,
	// near-opaque but still glass).
	canvas.PushTransform(bounds.Min)
	canvas.DrawRect(geometry.NewRect(0, 0, bounds.Width(), bounds.Height()), w.hub.th.GlassSurface)
	canvas.PopTransform()

	child := w.current()
	if child == nil {
		return
	}
	content := geometry.NewRect(0, 0, bounds.Width(), bounds.Height())
	canvas.PushTransform(bounds.Min)
	canvas.PushClip(content)
	widget.StampScreenOrigin(child, canvas)
	child.Draw(ctx, canvas)
	canvas.PopClip()
	canvas.PopTransform()
}

func (w *contentHost) Event(ctx widget.Context, e event.Event) bool {
	if me, ok := e.(*event.MouseEvent); ok {
		local := *me
		local.Position = me.Position.Sub(w.Bounds().Min)
		if child := w.current(); child != nil {
			return child.Event(ctx, &local)
		}
		return false
	}
	if we, ok := e.(*event.WheelEvent); ok {
		local := *we
		local.Position = we.Position.Sub(w.Bounds().Min)
		if child := w.current(); child != nil {
			return child.Event(ctx, &local)
		}
		return false
	}
	if child := w.current(); child != nil {
		return child.Event(ctx, e)
	}
	return false
}

// Mount binds the selection signal: switching tabs swaps the laid out
// child, so the layout must be invalidated.
func (w *contentHost) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil {
		return
	}
	w.AddBinding(state.BindToSchedulerLayout(w.hub.sel, w, sched))
}

// Unmount completes widget.Lifecycle (see sidebarWidget.Unmount for why
// the explicit method is mandatory: without it the framework never
// calls Mount and the sel binding stays dead — tab switches would
// never relayout the content host).
func (w *contentHost) Unmount() {}

// Children exposes ONLY the selected page. The framework's layer-tree
// builder walks Children() with no visibility check (app/layer_tree.go,
// updateLayerRecursive); every widget returned here has its repaint
// boundaries rendered into per-boundary textures and composited. Listing
// all tabs made every tab's list a live texture at the same screen rect,
// so a previously drawn page stayed visible over the new tab. Lifecycle
// is not lost: Layout mounts the selected page on first selection, and
// closing a tab unmounts its subtree in the hub.
func (w *contentHost) Children() []widget.Widget {
	if child := w.current(); child != nil {
		return []widget.Widget{child}
	}
	return nil
}

// honestUnavailable is the no-wiring honest state for a fixed tab. It
// paints no panel background: the content host's glass fill is the
// only layer there.
func honestUnavailable(th Theme, msg string) widget.Widget {
	inner := primitives.Box(
		primitives.Text(msg).FontSize(13).Color(th.TextSecondary),
	).
		Padding(th.SpaceLG).
		Background(th.Card).
		Rounded(th.RadiusCard)
	return primitives.Box(inner).
		Padding(th.SpaceMD).
		CrossAlign(primitives.CrossAxisCenter)
}
