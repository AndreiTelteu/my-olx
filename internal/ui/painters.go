package ui

import (
	"sort"
	"strings"

	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/core/listview"
	"github.com/gogpu/ui/core/menu"
	"github.com/gogpu/ui/core/textfield"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

// This file adapts the stock gogpu/ui widgets to the committed dark
// world (DESIGN.md): one set of painters reads the Theme tokens and
// paints every button, text field, list and context menu. No widget in
// this package may hard-code a color; everything flows through Theme.

// hairline strokes a 1px border on the pixel grid.
//
// A stroke centered on an integer coordinate splits across two pixels
// and renders at half alpha — every control edge in the app looked
// soft, while the solid list rules did not. Insetting the path by 0.5
// puts the stroke on pixel centers, so a hairline is a hairline.
func hairline(canvas widget.Canvas, r geometry.Rect, color widget.Color, radius float32) {
	if r.IsEmpty() {
		return
	}
	inner := geometry.NewRect(r.Min.X+0.5, r.Min.Y+0.5, r.Width()-1, r.Height()-1)
	if radius > 0 {
		canvas.StrokeRoundRect(inner, color, radius, 1)
		return
	}
	canvas.StrokeRect(inner, color, 1)
}

// darkScheme is the shared Theme of the painters. It is set once from
// BuildShell's theme (setPaintTheme); every painter instance reads the
// same tokens, so all screens stay in lockstep.
var darkScheme = DefaultTheme()

// setPaintTheme installs th as the painters' token source. Called once
// at shell construction, before any widget is built.
func setPaintTheme(th Theme) { darkScheme = th }

// --- buttons ---

// darkButtonPainter paints every button variant of the app from Theme.
// It also supplies LayoutMetrics so the framework lays buttons out with
// our heights, padding and radius (Small 32 — the app's control size).
type darkButtonPainter struct{}

var _ button.Painter = darkButtonPainter{}
var _ button.LayoutMetrics = darkButtonPainter{}

func (darkButtonPainter) ButtonHeight(size button.Size) float32 {
	switch size {
	case button.Small:
		return darkScheme.ControlH
	case button.Large:
		return 44
	default:
		return darkScheme.ControlH
	}
}

func (darkButtonPainter) ButtonPadding(size button.Size) (paddingX, paddingY float32) {
	switch size {
	case button.Small:
		return 10, 4
	default:
		return 14, 7
	}
}

func (darkButtonPainter) ButtonFontSize(size button.Size) float32 {
	switch size {
	case button.Small:
		return 13
	default:
		return 14
	}
}

func (darkButtonPainter) ButtonRadius() float32 { return darkScheme.RadiusControl }

// PaintButton renders one button state. Variants:
//   - Filled: Accent fill, OnAccent text (the primary action)
//   - Outlined: hairline BorderStrong border, TextPrimary text
//   - TextOnly: no chrome, TextSecondary text
//   - Tonal: AccentSoft fill, text derived from the accent
//
// Hover/pressed adjust the fill (state modifier), disabled reduces
// presence without recoloring, focus draws the accent ring.
func (p darkButtonPainter) PaintButton(canvas widget.Canvas, st button.PaintState) {
	if st.Bounds.IsEmpty() {
		return
	}
	radius := darkScheme.RadiusControl
	if st.Radius != nil {
		radius = *st.Radius
	}

	var fill, textColor widget.Color
	var bordered bool
	switch st.Variant {
	case button.Outlined:
		bordered = true
		fill, textColor = darkScheme.Card, darkScheme.TextPrimary
	case button.TextOnly:
		fill, textColor = darkScheme.Surface, darkScheme.TextSecondary
	case button.Tonal:
		fill, textColor = darkScheme.AccentSoft, darkScheme.TextPrimary
	default: // Filled
		fill, textColor = darkScheme.Accent, darkScheme.OnAccent
	}
	// A widget-level override wins (rare; used for custom fills).
	if st.Background != nil {
		fill = *st.Background
	}

	switch {
	case st.Disabled:
		// Disabled keeps the variant's shape: the fill stays, only the
		// text dims and the hairline drops to a whisper (no shape
		// change, no muddy repaint — DESIGN.md contract).
		textColor = darkScheme.TextMuted
		if st.Variant == button.Filled && st.Background == nil {
			fill = darkScheme.Raised
		} else if st.Variant == button.Outlined {
			fill = darkScheme.Surface
		}
	case st.Pressed:
		fill = fill.Lerp(widget.ColorBlack, 0.22)
	case st.Hovered:
		if st.Variant == button.Filled && st.Background == nil {
			fill = darkScheme.AccentHover
		} else if st.Variant == button.Tonal {
			fill = darkScheme.AccentSoft.Lerp(darkScheme.Accent, 0.10)
		} else {
			fill = darkScheme.Raised
			textColor = darkScheme.TextPrimary
		}
	}

	if st.Variant != button.TextOnly || st.Hovered {
		canvas.DrawRoundRect(st.Bounds, fill, radius)
	}
	if bordered {
		line := darkScheme.BorderStrong
		if st.Disabled {
			// A disabled control keeps its hairline (a vanished border
			// reads as a different, broken control); it just drops to
			// the quiet border tone.
			line = darkScheme.Border
		}
		hairline(canvas, st.Bounds, line, radius)
	}
	if st.Focused && !st.Disabled {
		canvas.StrokeRoundRect(st.Bounds.Expand(2), darkScheme.FocusRing, radius+2, 1.5)
	}

	if st.Variant == button.TextOnly && !st.Hovered {
		fill = darkScheme.Surface
	}
	paintButtonLabel(canvas, st, p.ButtonFontSize(st.Size), textColor, fill)
}

// buttonIcons maps a label's leading symbol to the drawn icon that
// replaces it. The label itself stays the accessible name.
var buttonIcons = map[string]iconKind{
	"←": iconChevronLeft,
	"→": iconChevronRight,
	"♡": iconHeart,
	"♥": iconHeartFilled,
}

// paintButtonLabel centers the label, with its icon when it has one.
func paintButtonLabel(canvas widget.Canvas, st button.PaintState, size float32, color, fill widget.Color) {
	bold := st.Variant == button.Filled && !st.Disabled
	symbol, rest, _ := strings.Cut(st.Text, " ")
	kind, ok := buttonIcons[symbol]
	if !ok {
		canvas.DrawText(st.Text, st.Bounds, size, color, bold, widget.TextAlignCenter)
		return
	}
	center := st.Bounds.Center()
	iconColor := color
	if kind == iconHeartFilled && !st.Disabled {
		iconColor = darkScheme.Accent
	}
	if rest == "" {
		drawIcon(canvas, kind, center, iconColor, fill)
		return
	}
	tw := canvas.MeasureText(rest, size, bold)
	const iconW, space = 16, 8
	x := center.X - (iconW+space+tw)/2
	drawIcon(canvas, kind, geometry.Pt(x+iconW/2, center.Y), iconColor, fill)
	canvas.DrawText(rest, geometry.NewRect(x+iconW+space, st.Bounds.Min.Y, tw+2, st.Bounds.Height()),
		size, color, bold, widget.TextAlignLeft)
}

// primaryButton is the app's primary action (Accent fill).
func primaryButton(opts ...button.Option) *button.Widget {
	all := append([]button.Option{button.VariantOpt(button.Filled), button.PainterOpt(darkButtonPainter{}), button.SizeOpt(button.Small)}, opts...)
	return button.New(all...)
}

// secondaryButton is a quiet outlined action.
func secondaryButton(opts ...button.Option) *button.Widget {
	all := append([]button.Option{button.VariantOpt(button.Outlined), button.PainterOpt(darkButtonPainter{}), button.SizeOpt(button.Small)}, opts...)
	return button.New(all...)
}

// ghostButton is a text-only quiet action.
func ghostButton(opts ...button.Option) *button.Widget {
	all := append([]button.Option{button.VariantOpt(button.TextOnly), button.PainterOpt(darkButtonPainter{}), button.SizeOpt(button.Small)}, opts...)
	return button.New(all...)
}

// --- text fields ---

// darkTextFieldPainter injects the dark TextFieldColorScheme into the
// paint state, then delegates to the framework's DefaultPainter so all
// the caret/selection/scroll logic keeps working unchanged.
type darkTextFieldPainter struct{}

var _ textfield.Painter = darkTextFieldPainter{}

func (p darkTextFieldPainter) PaintTextField(canvas widget.Canvas, st *textfield.PaintState) {
	// The framework strokes its outline on half-pixel boundaries (so it
	// renders at ~50% alpha) and switches it to TextColor on hover.
	// This painter owns the outline: suppress the framework's pass,
	// then draw one hairline on the pixel grid in the state's color.
	hovered := st.Hovered
	st.Hovered = false
	st.ColorScheme = textfield.TextFieldColorScheme{
		Background:  darkScheme.FieldBg,
		Border:      widget.ColorTransparent,
		FocusBorder: widget.ColorTransparent,
		ErrorBorder: widget.ColorTransparent,
		TextColor:   darkScheme.TextPrimary,
		Placeholder: darkScheme.TextMuted,
		CursorColor: darkScheme.Accent,
		DisabledBg:  darkScheme.Raised,
		DisabledFg:  darkScheme.TextMuted,
		SelectionBg: darkScheme.AccentSoft,
		ErrorText:   darkScheme.Danger,
	}
	// Only the visible part of the value is drawn: the GPU text path
	// renders a very long single string invisibly (a pasted header).
	full, textRect := st.DisplayText, st.TextRect
	st.DisplayText, st.TextRect = visibleText(canvas, full, textRect, st.ContentRect, p.TextFieldFontSize())
	textfield.DefaultPainter{}.PaintTextField(canvas, st)
	st.DisplayText, st.TextRect = full, textRect
	st.Hovered = hovered

	border := darkScheme.BorderStrong
	switch {
	case st.Disabled:
		border = darkScheme.Border
	case st.HasError:
		border = darkScheme.Danger
	case st.Focused:
		border = darkScheme.Accent
	case hovered:
		border = darkScheme.TextSecondary
	}
	hairline(canvas, st.Bounds, border, darkScheme.RadiusControl)
}

// visibleText returns the slice of a single-line value that falls inside
// clip, with the text rect moved to where that slice starts. Line breaks
// of pasted text show as spaces.
func visibleText(canvas widget.Canvas, text string, textRect, clip geometry.Rect, size float32) (string, geometry.Rect) {
	if text == "" {
		return text, textRect
	}
	flat := []rune(strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(text))
	// The same caret offsets the field scrolls by (textmetrics): measuring
	// prefixes another way drifts over thousands of characters.
	var offsets []float32
	if cp, ok := canvas.(widget.TextCaretPositioner); ok {
		offsets = cp.CaretOffsets(text, size, false)
	}
	if len(offsets) != len(flat)+1 {
		offsets = make([]float32, len(flat)+1)
		for n := range offsets {
			offsets[n] = canvas.MeasureText(string(flat[:n]), size, false)
		}
	}
	// first is the rune that straddles the visible left edge, end the
	// first one that starts past the right edge.
	hidden := clip.Min.X - textRect.Min.X
	first := min(sort.Search(len(flat), func(n int) bool { return offsets[n+1] > hidden }), len(flat)-1)
	limit := clip.Max.X - textRect.Min.X
	end := sort.Search(len(flat), func(n int) bool { return offsets[n] > limit })
	out := textRect
	out.Min.X += offsets[first]
	out.Max.X = clip.Max.X
	return string(flat[first:max(end, first+1)]), out
}

// darkTextFieldPainter also supplies LayoutMetrics so fields get the
// committed padding, font size and corner radius.
var _ textfield.LayoutMetrics = darkTextFieldPainter{}

func (darkTextFieldPainter) ContentPadding() (float32, float32) { return 11, 7 }
func (darkTextFieldPainter) TextFieldFontSize() float32         { return 14 }
func (darkTextFieldPainter) TextFieldCursorWidth() float32      { return 1.5 }
func (darkTextFieldPainter) TextFieldCornerRadius() float32     { return darkScheme.RadiusControl }

// darkField is the standard input of the app.
func darkField(opts ...textfield.Option) *textfield.Widget {
	all := append([]textfield.Option{textfield.PainterOpt(darkTextFieldPainter{})}, opts...)
	return textfield.New(all...)
}

// --- lists ---

// darkListPainter paints list chrome (hover, dividers, empty state)
// from Theme. Rows themselves are painted by the page widgets; the
// painter only adds the interaction layer and the honest empty state.
type darkListPainter struct{}

var _ listview.Painter = darkListPainter{}

func (p darkListPainter) PaintDivider(canvas widget.Canvas, st listview.DividerState) {
	if st.Bounds.IsEmpty() {
		return
	}
	color := darkScheme.Border
	if st.ColorScheme != (listview.ListColorScheme{}) {
		color = st.ColorScheme.DividerColor
	}
	canvas.DrawRect(st.Bounds, color)
}

func (p darkListPainter) PaintEmptyState(canvas widget.Canvas, bounds geometry.Rect) {
	// No-op on purpose: every screen that hosts a list owns its own
	// honest empty-state copy (status line / login-required panel); a
	// generic "no items" here would duplicate that voice.
}

func (p darkListPainter) PaintItemBackground(canvas widget.Canvas, st listview.ItemPaintState) {
	if st.Bounds.IsEmpty() || st.Disabled {
		return
	}
	if st.Hovered {
		canvas.DrawRect(st.Bounds, darkScheme.Raised)
	}
}

func (p darkListPainter) PaintSelection(canvas widget.Canvas, st listview.ItemPaintState) {
	if st.Bounds.IsEmpty() || !st.Selected {
		return
	}
	canvas.DrawRect(st.Bounds, darkScheme.AccentSoft)
}

// --- menus ---

// darkMenuPainter paints context menus and the category picker's popup
// from Theme. The framework's DefaultPainter hard-codes a light panel,
// so the popup chrome is drawn here completely.
type darkMenuPainter struct{}

var _ menu.Painter = darkMenuPainter{}

// Menu metrics shared with the framework's item hit-testing. The
// framework lays items out with its own default ItemHeight (check
// menu.go); the painter keeps its metrics in step with it.
const (
	menuFontSize     float32 = 13
	menuItemPadH     float32 = 12
	menuRadius       float32 = 8
	menuBorderWidth  float32 = 1
	menuShadowOffset float32 = 5
)

func (p darkMenuPainter) PaintMenuBar(canvas widget.Canvas, st *menu.MenuBarPaintState) {
	// The app has no menu bar; the honest fallback paints the bar in
	// the shell voice in case a future stage mounts one.
	if st.Bounds.IsEmpty() {
		return
	}
	canvas.DrawRect(st.Bounds, darkScheme.Root)
	canvas.DrawRect(geometry.Rect{Min: geometry.Pt(st.Bounds.Min.X, st.Bounds.Max.Y-1), Max: st.Bounds.Max}, darkScheme.Border)
	for i, m := range st.Menus {
		if i >= len(st.MenuRects) {
			break
		}
		r := st.MenuRects[i]
		switch i {
		case st.OpenIndex:
			canvas.DrawRect(r, darkScheme.Raised)
		case st.HoveredIndex:
			canvas.DrawRect(r, darkScheme.Raised)
		}
		color := darkScheme.TextSecondary
		if i == st.OpenIndex {
			color = darkScheme.TextPrimary
		}
		textRect := geometry.Rect{Min: geometry.Pt(r.Min.X+menuItemPadH, r.Min.Y), Max: geometry.Pt(r.Max.X-menuItemPadH, r.Max.Y)}
		canvas.DrawText(m.Label, textRect, menuFontSize, color, false, widget.TextAlignCenter)
	}
}

func (p darkMenuPainter) PaintMenu(canvas widget.Canvas, st *menu.MenuPaintState) {
	if st.Bounds.IsEmpty() {
		return
	}
	// Elevation once: a soft offset shadow, then the hairline border.
	shadow := st.Bounds
	shadow.Min.X += menuShadowOffset
	shadow.Min.Y += menuShadowOffset
	shadow.Max.X += menuShadowOffset
	shadow.Max.Y += menuShadowOffset
	canvas.DrawRoundRect(shadow, darkScheme.MenuShadow, menuRadius)
	canvas.DrawRoundRect(st.Bounds, darkScheme.Overlay, menuRadius)
	canvas.StrokeRoundRect(st.Bounds, darkScheme.BorderStrong, menuRadius, menuBorderWidth)

	canvas.PushClip(st.Bounds)
	defer canvas.PopClip()

	y := st.Bounds.Min.Y + menuPanelPaddingV
	for i, item := range st.Items {
		if item.IsSeparator() {
			sep := geometry.Rect{Min: geometry.Pt(st.Bounds.Min.X, y+3), Max: geometry.Pt(st.Bounds.Max.X, y+4)}
			canvas.DrawRect(sep, darkScheme.Border)
			y += st.SeparatorHeight
			continue
		}
		itemRect := geometry.Rect{
			Min: geometry.Pt(st.Bounds.Min.X, y),
			Max: geometry.Pt(st.Bounds.Max.X, y+st.ItemHeight),
		}
		if i == st.HighlightedIndex && !item.Disabled {
			canvas.DrawRect(itemRect, darkScheme.Raised)
		}
		labelRect := geometry.Rect{
			Min: geometry.Pt(itemRect.Min.X+menuItemPadH, itemRect.Min.Y),
			Max: geometry.Pt(itemRect.Max.X-menuItemPadH, itemRect.Max.Y),
		}
		color := darkScheme.TextPrimary
		if item.Disabled {
			color = darkScheme.TextMuted
		}
		canvas.DrawText(item.Label, labelRect, menuFontSize, color, false, widget.TextAlignLeft)

		if len(item.Children) > 0 {
			at := geometry.Pt(itemRect.Max.X-menuItemPadH-4, itemRect.Min.Y+itemRect.Height()/2)
			drawIcon(canvas, iconChevronRight, at, darkScheme.TextSecondary, darkScheme.Overlay)
		}
		y += st.ItemHeight
	}
}

// menuPanelPaddingV keeps the first/last item off the rounded corners.
const menuPanelPaddingV float32 = 6

// darkContextMenu opens a context menu painted in the dark world.
func darkContextMenu(items []menu.MenuItem) *menu.ContextMenu {
	return menu.NewContextMenu(items, menu.ContextPainterOpt(darkMenuPainter{}))
}
