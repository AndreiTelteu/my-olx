package ui

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
)

// scrollSurface wraps a scrollable child and replaces the framework's
// stock scrollbar chrome with the world's own: core/scrollview paints a
// light track through its DefaultPainter, which cannot be rethemed from
// the outside (the listview builds its internal scrollview with no
// painter option). The stock track is masked with the surrounding
// surface color (the glass panel fill since the glass redesign — the
// masked stripe keeps the panel's own translucency), and — when the
// wrapper knows the content height and the live scroll offset — an
// honest thin thumb is painted on top from those signals, so long
// lists keep a real scroll-position affordance.
type scrollSurface struct {
	widget.WidgetBase
	child widget.Widget
	mask  widget.Color
	width float32

	// scroll and contentH drive the overlay thumb; nil/0 = no thumb.
	scroll   state.ReadonlySignal[float32]
	contentH func() float32
}

// scrollMaskWidth covers the stock scrollbar track (8px) plus padding.
const (
	scrollMaskWidth float32 = 14
	scrollThumbW    float32 = 5
	scrollThumbMin  float32 = 28
)

func newScrollSurface(child widget.Widget, mask widget.Color) *scrollSurface {
	m := &scrollSurface{child: child, mask: mask, width: scrollMaskWidth}
	m.SetVisible(true)
	m.SetEnabled(true)
	if ps, ok := child.(interface{ SetParent(widget.Widget) }); ok {
		ps.SetParent(m)
	}
	return m
}

// clampScroll pulls an offset that lies beyond the content (a restored
// position on a page that came back shorter) to the real end, instead
// of showing a blank list. Unknown content height leaves it alone.
func (m *scrollSurface) clampScroll(viewH float32) {
	sig, ok := m.scroll.(state.Signal[float32])
	if !ok || m.contentH == nil {
		return
	}
	if content := m.contentH(); content > 0 {
		if limit := max(content-viewH, 0); sig.Get() > limit {
			sig.Set(limit)
		}
	}
}

// withScrollThumb arms the honest overlay thumb for this surface.
func (m *scrollSurface) withScrollThumb(scroll state.ReadonlySignal[float32], contentH func() float32) *scrollSurface {
	m.scroll = scroll
	m.contentH = contentH
	return m
}

func (m *scrollSurface) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(constraints.MaxWidth, constraints.MaxHeight))
	m.clampScroll(size.Height)
	widget.LayoutChild(m.child, ctx, geometry.Tight(size))
	if setter, ok := m.child.(interface{ SetBounds(geometry.Rect) }); ok {
		setter.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
	}
	m.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
	return size
}

func (m *scrollSurface) Draw(ctx widget.Context, canvas widget.Canvas) {
	bounds := m.Bounds()
	if bounds.IsEmpty() {
		return
	}
	canvas.PushTransform(bounds.Min)
	widget.StampScreenOrigin(m.child, canvas)
	m.child.Draw(ctx, canvas)

	// Mask the stock light track so the surface stays continuous (the
	// child is drawn at local (0,0), so local coordinates map directly).
	maskRect := geometry.NewRect(bounds.Width()-m.width, 0, m.width, bounds.Height())
	canvas.DrawRect(maskRect, m.mask)

	// Honest overlay thumb, painted from the live scroll state.
	if m.scroll != nil && m.contentH != nil {
		viewH := bounds.Height()
		content := m.contentH()
		if max := content - viewH; max > 0 {
			trackH := viewH - 8
			thumbH := viewH * viewH / content
			if thumbH < scrollThumbMin {
				thumbH = scrollThumbMin
			}
			if thumbH > trackH {
				thumbH = trackH
			}
			y := 4 + (m.scroll.Get()/max)*(trackH-thumbH)
			thumb := geometry.NewRect(bounds.Width()-m.width+4, y, scrollThumbW, thumbH)
			canvas.DrawRoundRect(thumb, darkScheme.BorderStrong, 2.5)
		}
	}
	canvas.PopTransform()
}

func (m *scrollSurface) Event(ctx widget.Context, e event.Event) bool {
	if me, ok := e.(*event.MouseEvent); ok {
		local := *me
		local.Position = me.Position.Sub(m.Bounds().Min)
		return m.child.Event(ctx, &local)
	}
	if we, ok := e.(*event.WheelEvent); ok {
		local := *we
		local.Position = we.Position.Sub(m.Bounds().Min)
		return m.child.Event(ctx, &local)
	}
	return m.child.Event(ctx, e)
}

func (m *scrollSurface) Children() []widget.Widget { return []widget.Widget{m.child} }

// Mount binds the scroll signal so scrolling repaints the thumb.
func (m *scrollSurface) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil || m.scroll == nil {
		return
	}
	m.AddBinding(state.BindToScheduler(m.scroll, m, sched))
}

// Unmount completes widget.Lifecycle (full Lifecycle is required for
// Mount to run at all — ADR-008).
func (m *scrollSurface) Unmount() {}
