package ui

import (
	"strings"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"
)

// wrappedText renders multi-line text with real word wrapping.
//
// The stock primitives.Text measures wrapped lines but paints through
// canvas.DrawText, which renders a single line — long honest copy (the
// account explanation, delivery errors, filter notes) overflowed its
// panel. This widget wraps by word at layout time and paints one
// canvas.DrawText per line, so the framework's own width estimate
// (primitives/text.go) and the paint stay consistent.
type wrappedText struct {
	widget.WidgetBase
	src      state.ReadonlySignal[string]
	fontSize float32
	color    widget.Color
	maxLines int // 0 = unlimited
	center   bool
	bold     bool
	// lineHeight is the line advance as a multiple of the font size.
	lineHeight float32

	// lines is the wrapped content of the current frame, refreshed in Layout.
	lines []string
}

// wrappedTextOpts tunes one wrappedText instance.
type wrappedTextOpts struct {
	fontSize float32
	color    widget.Color
	maxLines int
	center   bool
	bold     bool
	// lineHeight defaults to 1.35.
	lineHeight float32
}

// newWrappedText builds a wrapped label bound to a readonly signal.
func newWrappedText(src state.ReadonlySignal[string], o wrappedTextOpts) *wrappedText {
	w := &wrappedText{
		src:      src,
		fontSize: o.fontSize,
		color:    o.color,
		maxLines: o.maxLines,
		center:   o.center,
		bold:     o.bold,

		lineHeight: o.lineHeight,
	}
	if w.lineHeight <= 0 {
		w.lineHeight = 1.35
	}
	if w.fontSize <= 0 {
		w.fontSize = 13
	}
	w.SetVisible(true)
	w.SetEnabled(true)
	return w
}

// wrapWords is the greedy word wrapper over the estimated widths.
func wrapWords(text string, maxWidth, fontSize float32, bold bool) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if maxWidth <= 0 {
		return []string{text}
	}
	var out []string
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		cur := words[0]
		for _, w := range words[1:] {
			if cand := cur + " " + w; estimateTextWidth(cand, fontSize, bold) <= maxWidth {
				cur = cand
				continue
			}
			out = append(out, cur)
			cur = w
		}
		out = append(out, cur)
	}
	return out
}

func (w *wrappedText) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	w.lines = wrapWords(w.src.Get(), constraints.MaxWidth, w.fontSize, w.bold)
	if w.maxLines > 0 && len(w.lines) > w.maxLines {
		w.lines = w.lines[:w.maxLines]
		w.lines[w.maxLines-1] += "…"
	}
	lineH := w.fontSize * w.lineHeight
	size := constraints.Constrain(geometry.Sz(constraints.MaxWidth, lineH*float32(len(w.lines))))
	w.SetBounds(geometry.FromPointSize(w.Position(), size))
	return size
}

func (w *wrappedText) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !w.IsVisible() || len(w.lines) == 0 {
		return
	}
	bounds := w.Bounds()
	if bounds.IsEmpty() {
		return
	}
	lineH := w.fontSize * w.lineHeight
	align := widget.TextAlignLeft
	if w.center {
		align = widget.TextAlignCenter
	}
	row := geometry.NewRect(bounds.Min.X, bounds.Min.Y, bounds.Width(), lineH)
	for _, line := range w.lines {
		canvas.DrawText(line, row, w.fontSize, w.color, w.bold, align)
		row.Min.Y += lineH
		row.Max.Y += lineH
	}
}

func (w *wrappedText) Event(_ widget.Context, _ event.Event) bool { return false }

func (w *wrappedText) Children() []widget.Widget { return nil }

// Mount binds the source signal for push-based relayout+repaint.
func (w *wrappedText) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil {
		return
	}
	w.AddBinding(state.BindToSchedulerLayout(w.src, w, sched))
}

// Unmount completes widget.Lifecycle (full Lifecycle is required for
// Mount to run at all — ADR-008).
func (w *wrappedText) Unmount() {}

// staticWrappedText adapts a constant string to the signal-based widget.
func staticWrappedText(text string, o wrappedTextOpts) *wrappedText {
	return newWrappedText(state.NewSignal(text), o)
}
