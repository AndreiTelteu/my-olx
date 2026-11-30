package ui

// The app's icon set, drawn with canvas strokes on a 16px grid (the
// embedded Inter subset has no icon glyphs). One stroke weight, one
// optical size.

import (
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

const iconStroke float32 = 1.5

type iconKind int

const (
	iconChevronLeft iconKind = iota
	iconChevronRight
	iconChevronDown
	iconClose
	iconPlus
	iconSearch
	iconHeart
	iconHeartFilled
	iconUser
	iconAlert
)

// heartPath is a heart on a 16×16 view box; heartHolePath insets it so
// an outline can be painted as a fill minus a fill.
const (
	heartPath     = "M8 14 C8 14 1.5 10.2 1.5 5.8 C1.5 3.7 3.1 2.3 4.9 2.3 C6.2 2.3 7.4 3 8 4.2 C8.6 3 9.8 2.3 11.1 2.3 C12.9 2.3 14.5 3.7 14.5 5.8 C14.5 10.2 8 14 8 14 Z"
	heartHolePath = "M8 12.3 C6.4 11.2 3 8.6 3 5.8 C3 4.6 3.9 3.8 4.9 3.8 C6 3.8 7 4.7 7.4 5.9 L8.6 5.9 C9 4.7 10 3.8 11.1 3.8 C12.1 3.8 13 4.6 13 5.8 C13 8.6 9.6 11.2 8 12.3 Z"
)

// drawIcon paints one icon centered on c. bg is the surface under the
// icon (needed by outline shapes built from fills).
func drawIcon(canvas widget.Canvas, kind iconKind, c geometry.Point, color, bg widget.Color) {
	line := func(x1, y1, x2, y2 float32) {
		canvas.DrawLine(geometry.Pt(c.X+x1, c.Y+y1), geometry.Pt(c.X+x2, c.Y+y2), color, iconStroke)
	}
	switch kind {
	case iconChevronLeft:
		line(2, -4.5, -2.5, 0)
		line(-2.5, 0, 2, 4.5)
	case iconChevronRight:
		line(-2, -4.5, 2.5, 0)
		line(2.5, 0, -2, 4.5)
	case iconChevronDown:
		line(-4, -2, 0, 2)
		line(0, 2, 4, -2)
	case iconClose:
		line(-3.5, -3.5, 3.5, 3.5)
		line(-3.5, 3.5, 3.5, -3.5)
	case iconPlus:
		line(-5, 0, 5, 0)
		line(0, -5, 0, 5)
	case iconSearch:
		canvas.StrokeCircle(geometry.Pt(c.X-1.5, c.Y-1.5), 5, color, iconStroke)
		line(2.2, 2.2, 6.5, 6.5)
	case iconHeart, iconHeartFilled:
		filler, ok := canvas.(widget.SVGFiller)
		if !ok {
			return
		}
		box := geometry.NewRect(c.X-8, c.Y-8, 16, 16)
		filler.FillSVGPath(heartPath, 16, box, color)
		if kind == iconHeart {
			filler.FillSVGPath(heartHolePath, 16, box, bg)
		}
	case iconUser:
		canvas.StrokeCircle(geometry.Pt(c.X, c.Y-3), 3, color, iconStroke)
		line(-5.5, 6.5, -4, 3.5)
		line(-4, 3.5, -1.5, 2.5)
		line(-1.5, 2.5, 1.5, 2.5)
		line(1.5, 2.5, 4, 3.5)
		line(4, 3.5, 5.5, 6.5)
	case iconAlert:
		canvas.StrokeCircle(c, 7, color, iconStroke)
		line(0, -3.5, 0, 1)
		line(0, 3, 0, 4.5)
	}
}
