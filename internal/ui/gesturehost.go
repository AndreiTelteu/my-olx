package ui

// The gesture host of the results/detail list: intercepts the
// browser-like gestures the stock listview does not handle
// (right-click context menu, middle-click background tab, Ctrl+click
// foreground tab). Extracted from the search panel in stage 4b when
// the panel grew the filter/pagination controls; unchanged behavior
// from stage 4a (verified in ADR-006).

import (
	"github.com/gogpu/ui/core/menu"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

// gestureList wraps one tab's results/detail list and intercepts the
// browser-like gestures the stock listview does not handle: right-click
// (context menu), middle-click (open in background tab) and Ctrl+click
// (open in foreground tab). All other events pass through unchanged.
//
// Hit-testing works on the wrapper's own coordinates plus the list's
// scroll offset signal; both are UI-thread state.
type gestureList struct {
	widget.WidgetBase
	list widget.Widget
	pv   *pageView
}

// newGestureList wraps a listview for one page view.
func newGestureList(list widget.Widget, pv *pageView) *gestureList {
	g := &gestureList{list: list, pv: pv}
	g.SetVisible(true)
	g.SetEnabled(true)
	if ps, ok := list.(interface{ SetParent(widget.Widget) }); ok {
		ps.SetParent(g)
	}
	return g
}

func (g *gestureList) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(constraints.MaxWidth, constraints.MaxHeight))
	widget.LayoutChild(g.list, ctx, geometry.Tight(size))
	if setter, ok := g.list.(interface{ SetBounds(geometry.Rect) }); ok {
		setter.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
	}
	return size
}

func (g *gestureList) Draw(ctx widget.Context, canvas widget.Canvas) {
	bounds := g.Bounds()
	if bounds.IsEmpty() {
		return
	}
	canvas.PushTransform(bounds.Min)
	widget.StampScreenOrigin(g.list, canvas)
	g.list.Draw(ctx, canvas)
	canvas.PopTransform()
}

func (g *gestureList) Event(ctx widget.Context, e event.Event) bool {
	switch ev := e.(type) {
	case *event.MouseEvent:
		local := *ev
		local.Position = ev.Position.Sub(g.Bounds().Min)
		if ev.MouseType == event.MousePress && g.handleGesturePress(ctx, &local) {
			return true
		}
		return g.list.Event(ctx, &local)
	case *event.WheelEvent:
		local := *ev
		local.Position = ev.Position.Sub(g.Bounds().Min)
		return g.list.Event(ctx, &local)
	default:
		return g.list.Event(ctx, e)
	}
}

// handleGesturePress decides one press inside the list area. It
// returns true when the press was consumed as a gesture.
func (g *gestureList) handleGesturePress(ctx widget.Context, local *event.MouseEvent) bool {
	if local.Position.X < 0 || local.Position.Y < 0 ||
		local.Position.X >= g.Bounds().Width() || local.Position.Y >= g.Bounds().Height() {
		return false
	}
	switch classifyCardGesture(local.Button, local.Modifiers()) {
	case cardContextMenu:
		idx := g.indexAt(local.Position.Y)
		if target, ok := g.pv.gestureTarget(idx); ok {
			g.note("result context menu")
			g.showContextMenu(ctx, local.Position, target)
			return true
		}
		return false // empty area: ordinary handling, no fake menu
	case cardOpenBackground, cardNewTabForeground:
		idx := g.indexAt(local.Position.Y)
		target, ok := g.pv.gestureTarget(idx)
		if !ok || target.Summary == nil {
			return false // detail pages cannot open themselves again
		}
		if g.pv.hub != nil {
			g.pv.hub.openListingNewTab(*target.Summary, classifyCardGesture(local.Button, local.Modifiers()) == cardNewTabForeground)
		}
		return true
	default:
		return false
	}
}

// indexAt resolves the result row under local Y; -1 outside results
// mode or off the rows (the detail view uses its own target).
func (g *gestureList) indexAt(y float32) int {
	if !g.pv.inResultsMode() {
		return -1
	}
	return cardIndexAt(y, g.pv.scroll.Get(), resultRowHeight, len(g.pv.results.Get()))
}

// showContextMenu opens the honest card menu at the press position:
// result cards get "Deschide în tab nou", "Deschide în fundal" and
// "Copiază linkul"; an open detail page offers only the link copy.
// The link goes through the system clipboard (widget.ClipboardWrite,
// registered by the gogpu desktop layer).
func (g *gestureList) showContextMenu(ctx widget.Context, pos geometry.Point, target contextTarget) {
	var items []menu.MenuItem
	for _, a := range contextMenuItems(target) {
		action := a
		items = append(items, menu.Item(contextActionLabel(action), "", func() { g.runContextAction(action, target) }))
	}
	pos = pos.Add(g.ScreenBounds().Min) // wrapper-local → window coordinates
	darkContextMenu(items).Show(ctx, pos)
}

func (g *gestureList) runContextAction(a contextAction, target contextTarget) {
	switch a {
	case ctxActionOpenForeground:
		if target.Summary != nil && g.pv.hub != nil {
			g.pv.hub.openListingNewTab(*target.Summary, true)
		}
	case ctxActionOpenBackground:
		if target.Summary != nil && g.pv.hub != nil {
			g.pv.hub.openListingNewTab(*target.Summary, false)
		}
	default:
		g.note("copy listing link")
		widget.ClipboardWrite(target.URL)
	}
}

// note records a gesture action for the crash report (nil-safe: tests
// build page views without a hub).
func (g *gestureList) note(action string) {
	if g.pv.hub != nil {
		g.pv.hub.note("gesture: " + action)
	}
}

func (g *gestureList) Children() []widget.Widget {
	return []widget.Widget{g.list}
}
