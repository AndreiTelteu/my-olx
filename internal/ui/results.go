package ui

// The results screen below the filter bar: the summary line (count and
// provenance), the state switcher and the result rows.

import (
	"strings"

	"github.com/gogpu/ui/a11y"
	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/core/listview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/olx/models"
)

// Result row geometry (DIP).
const (
	resultRowHeight float32 = 108
	resultRowPad    float32 = 12 // above and below the thumbnail
	resultRowInset  float32 = 8  // left and right of the row content
	resultTextGap   float32 = 16
	// resultEndInset keeps page controls flush with the row hairlines,
	// which stop short of the scroll thumb.
	resultEndInset float32 = 14
	// resultPriceCol is the fixed money column: prices end on the same
	// vertical line in every row.
	resultPriceCol float32 = 144

	resultTitleSize float32 = 15
	resultTitleLine float32 = 21
	resultPriceSize float32 = 17
	resultPriceLine float32 = 22
	resultMetaSize  float32 = 12.5
	resultMetaLine  float32 = 18
	promotedChipH   float32 = 18
	// heartColumn is the remove control of a favorites row.
	heartColumn float32 = 44
)

// --- state switcher ---

// needsErrorPanel reports a failed page with nothing older to show: the
// whole area explains it. With older rows on screen the failure stays
// on the summary line above them.
func (p *pageView) needsErrorPanel() bool {
	return p.mode.Get() == modeResults && p.statusKind.Get() == statusError && len(p.results.Get()) == 0
}

// newResultsArea picks what the area under the filter bar shows. Before
// the first real navigation it explains the product; afterwards it is
// exactly one of loading, detail, error, zero results or the list.
func newResultsArea(p *pageView, list, detail widget.Widget) widget.Widget {
	empty := newFirstRun(p)
	loading := newSkeleton()
	failed := newErrorPanel(p)
	zero := newZeroResults(p)
	return newSwitchHost(func() widget.Widget {
		switch {
		case !p.started.Get():
			return empty
		case p.mode.Get() == modeLoading:
			return loading
		case p.mode.Get() == modeDetail:
			return detail
		case p.needsErrorPanel():
			return failed
		case p.delivered.Get() && len(p.results.Get()) == 0:
			return zero
		}
		return list
	},
		relayoutOn[bool](p.started),
		relayoutOn[viewMode](p.mode),
		relayoutOn[statusKind](p.statusKind),
		relayoutOn[[]models.ListingSummary](p.results),
		relayoutOn[bool](p.delivered),
	)
}

// newFirstRun is the surface before any real delivery: there is nothing
// honest to list, so it explains the product in one breath and offers
// three example searches that run for real.
func newFirstRun(p *pageView) widget.Widget {
	example := func(q string) widget.Widget {
		return secondaryButton(
			button.Text(q),
			button.OnClick(func() {
				p.query.Set(q)
				p.startSearch()
			}),
		)
	}
	return messagePanel(
		newIconBadge(iconSearch, darkScheme.TextSecondary),
		"Caută pe olx.ro",
		staticWrappedText(
			"Rezultatele reale apar aici: prețul, locația și momentul preluării, fără conținut simulat.",
			wrappedTextOpts{fontSize: 13, color: darkScheme.TextSecondary, maxLines: 3, center: true},
		),
		example("bicicletă"),
		example("apartament 2 camere"),
		example("iPhone 13"),
	)
}

// newErrorPanel explains a failed page with its real reason and offers
// the one recovery the app has: asking again.
func newErrorPanel(p *pageView) widget.Widget {
	return messagePanel(
		newIconBadge(iconAlert, darkScheme.Danger),
		"Pagina nu a putut fi încărcată",
		newWrappedText(p.status, wrappedTextOpts{fontSize: 13, color: darkScheme.TextSecondary, center: true}),
		secondaryButton(
			button.Text("Reîncearcă"),
			button.DisabledSignal(p.loading),
			button.OnClick(func() { p.retry() }),
		),
	)
}

// noResultsStatus is the status copy of an empty delivery.
const noResultsStatus = "Niciun rezultat pentru această căutare."

// newZeroResults is the honest empty delivery. The clear-filters
// recovery is offered only when the search actually carries filters.
func newZeroResults(p *pageView) widget.Widget {
	panel := func(actions ...widget.Widget) widget.Widget {
		return messagePanel(
			newIconBadge(iconSearch, darkScheme.TextSecondary),
			"Niciun rezultat",
			staticWrappedText(
				"olx.ro nu a returnat anunțuri. Încearcă alte cuvinte, altă categorie sau un interval de preț mai larg.",
				wrappedTextOpts{fontSize: 13, color: darkScheme.TextSecondary, maxLines: 3, center: true},
			),
			actions...,
		)
	}
	plain := panel()
	filtered := panel(secondaryButton(
		button.Text("Șterge filtrele"),
		button.OnClick(func() { p.clearFilters() }),
	))
	return newSwitchHost(func() widget.Widget {
		if p.filtersActive.Get() {
			return filtered
		}
		return plain
	}, relayoutOn[bool](p.filtersActive))
}

// newResultsList is the virtualized result list plus its gestures and
// scroll thumb, on the shared content rail.
func newResultsList(p *pageView) widget.Widget {
	list := listview.New(
		listview.ItemCountSignal(p.rowCount),
		listview.FixedItemHeight(resultRowHeight),
		listview.BuildItem(func(ctx listview.ItemContext) widget.Widget {
			return p.buildItem(ctx.Index)
		}),
		listview.OnItemClick(func(index int) { p.onItemClick(index) }),
		listview.ScrollYSignal(p.scroll),
		listview.OnScroll(p.onScrollChanged),
		listview.A11yLabel("Rezultate OLX"),
		listview.PainterOpt(darkListPainter{}),
		listview.Divider(true),
	)
	// The list caches its rows by index: new data of the same length
	// would otherwise keep the old rows on screen.
	p.results.SubscribeForever(func([]models.ListingSummary) { list.InvalidateData() })
	surface := newScrollSurface(newGestureList(list, p), darkScheme.GlassSurface).
		withScrollThumb(p.scroll, p.contentHeight)
	return newColumn(surface, pageMaxWidth, darkScheme.SpaceMD, true)
}

// --- summary line ---

// summaryLine is the one place the page states what it is showing: the
// count (or the live state) followed by the provenance of the fetch.
// The dot paints the state: accent while loading, warning for cache,
// danger for a failure over older rows.
type summaryLine struct {
	widget.WidgetBase
	pv *pageView
}

const summaryHeight float32 = 40

func newSummaryLine(p *pageView) *summaryLine {
	s := &summaryLine{pv: p}
	s.SetVisible(true)
	s.SetEnabled(true)
	return s
}

// texts returns the strong part and the supporting part of the line.
func (s *summaryLine) texts() (head, tail string) {
	p := s.pv
	if !p.started.Get() || p.needsErrorPanel() {
		return "", ""
	}
	head = strings.TrimSuffix(p.status.Get(), ".")
	if p.status.Get() == noResultsStatus {
		head = "" // the zero-results panel already says it
	}
	tail = p.meta.Get()
	return head, tail
}

// dot returns the state color, or false when the line has no state.
func (s *summaryLine) dot() (widget.Color, bool) {
	kind := s.pv.statusKind.Get()
	if kind == statusNeutral {
		return widget.Color{}, false
	}
	return statusDotColor(kind, darkScheme), true
}

func (s *summaryLine) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil {
		return
	}
	s.AddBinding(state.BindToSchedulerLayout(s.pv.status, s, sched))
	s.AddBinding(state.BindToSchedulerLayout(s.pv.meta, s, sched))
	s.AddBinding(state.BindToSchedulerLayout(s.pv.statusKind, s, sched))
	s.AddBinding(state.BindToSchedulerLayout(s.pv.mode, s, sched))
}

// Unmount completes widget.Lifecycle (ADR-008).
func (s *summaryLine) Unmount() {}

func (s *summaryLine) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	h := summaryHeight
	if head, tail := s.texts(); head == "" && tail == "" {
		h = 0
	}
	size := c.Constrain(geometry.Sz(c.MaxWidth, h))
	s.SetBounds(geometry.FromPointSize(s.Position(), size))
	return size
}

func (s *summaryLine) Draw(_ widget.Context, canvas widget.Canvas) {
	b := s.Bounds()
	head, tail := s.texts()
	if b.IsEmpty() || (head == "" && tail == "") {
		return
	}
	x := b.Min.X + resultRowInset
	right := b.Max.X - resultRowInset
	if color, ok := s.dot(); ok {
		canvas.DrawRoundRect(geometry.NewRect(x, b.Min.Y+b.Height()/2-4, 8, 8), color, 4)
		x += 16
	}
	if head != "" {
		// A failure sentence is long: it reads in the regular weight.
		bold := s.pv.statusKind.Get() != statusError
		text := ellipsizeText(canvas, head, 13, bold, right-x)
		w := canvas.MeasureText(text, 13, bold)
		canvas.DrawText(text, geometry.NewRect(x, b.Min.Y, w+2, b.Height()), 13, darkScheme.TextPrimary, bold, widget.TextAlignLeft)
		x += w + 12
	}
	if tail != "" && right-x > 40 {
		text := ellipsizeText(canvas, tail, 12.5, false, right-x)
		canvas.DrawText(text, geometry.NewRect(x, b.Min.Y, right-x, b.Height()), 12.5, darkScheme.TextSecondary, false, widget.TextAlignLeft)
	}
}

func (s *summaryLine) Event(widget.Context, event.Event) bool { return false }
func (s *summaryLine) Children() []widget.Widget              { return nil }

func (s *summaryLine) AccessibilityRole() a11y.Role { return a11y.RoleLabel }
func (s *summaryLine) AccessibilityLabel() string {
	head, tail := s.texts()
	return strings.TrimSpace(head + " " + tail)
}
func (s *summaryLine) AccessibilityHint() string  { return "" }
func (s *summaryLine) AccessibilityValue() string { return "" }
func (s *summaryLine) AccessibilityState() a11y.State {
	return a11y.State{Hidden: !s.IsVisible()}
}
func (s *summaryLine) AccessibilityActions() []a11y.Action { return nil }

// statusDotColor maps the typed status kind to the painted state
// (DESIGN.md: stări pictate). The kind is carried by pageView, set
// wherever the status copy is set — never parsed from the copy.
func statusDotColor(kind statusKind, th Theme) widget.Color {
	switch kind {
	case statusLoading:
		return th.Accent
	case statusError:
		return th.Danger
	case statusCache:
		return th.Warning
	default:
		return th.TextMuted
	}
}

// --- result rows ---

// buildResultRow renders one listing summary row.
func buildResultRow(thumb widget.Widget, l models.ListingSummary) widget.Widget {
	return newResultRowView(thumb, l)
}

// resultRowView paints one row: thumbnail, title over its meta line,
// and the price in a right-aligned column. It is custom-drawn because
// gogpu/ui v0.1.55 boxes cannot center or right-align their children.
type resultRowView struct {
	widget.WidgetBase
	thumb widget.Widget
	item  models.ListingSummary
	// removable draws the filled heart that removes a favorite.
	removable bool
}

func newResultRowView(thumb widget.Widget, l models.ListingSummary) *resultRowView {
	r := &resultRowView{thumb: thumb, item: l}
	r.SetVisible(true)
	r.SetEnabled(true)
	adoptChild(r, thumb)
	return r
}

func (r *resultRowView) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(constraints.MaxWidth, resultRowHeight))
	r.SetBounds(geometry.FromPointSize(r.Position(), size))
	if r.thumb != nil {
		widget.LayoutChild(r.thumb, ctx, geometry.Tight(geometry.Sz(resultThumbW, resultThumbH)))
		if setter, ok := r.thumb.(boundsSetter); ok {
			setter.SetBounds(geometry.NewRect(resultRowInset, resultRowPad, resultThumbW, resultThumbH))
		}
	}
	return size
}

func (r *resultRowView) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !r.IsVisible() {
		return
	}
	b := r.Bounds()
	if b.IsEmpty() {
		return
	}
	canvas.PushTransform(b.Min)
	defer canvas.PopTransform()
	if r.thumb != nil {
		widget.StampScreenOrigin(r.thumb, canvas)
		r.thumb.Draw(ctx, canvas)
	}

	x := resultRowInset + resultThumbW + resultTextGap
	priceCol := resultPriceCol
	if b.Width() < 760 {
		priceCol = 112
	}
	priceX := b.Width() - 5 - priceCol
	if r.removable {
		priceX -= heartColumn
		center := geometry.Pt(b.Width()-heartColumn/2, resultRowHeight/2)
		drawIcon(canvas, iconHeartFilled, center, darkScheme.Accent, darkScheme.Surface)
	}
	width := priceX - x - resultTextGap
	if width < 40 {
		return
	}
	// Title and meta form one block, centered on the thumbnail; the
	// price shares the title's first line.
	lines := wrapTitle(canvas, r.item.Title, resultTitleSize, width, 2)
	const metaGap = 6
	block := float32(len(lines))*resultTitleLine + metaGap + resultMetaLine
	top := resultRowPad + (resultThumbH-block)/2
	for i, ln := range lines {
		canvas.DrawText(ln, geometry.NewRect(x, top+float32(i)*resultTitleLine, width, resultTitleLine),
			resultTitleSize, darkScheme.TextPrimary, false, widget.TextAlignLeft)
	}

	metaY := top + float32(len(lines))*resultTitleLine + metaGap
	metaX := x
	if r.item.Promoted {
		chipW := canvas.MeasureText("Promovat", 11, false) + 16
		chip := geometry.NewRect(metaX, metaY, chipW, promotedChipH)
		hairline(canvas, chip, darkScheme.BorderStrong, promotedChipH/2)
		canvas.DrawText("Promovat", chip, 11, darkScheme.TextSecondary, false, widget.TextAlignCenter)
		metaX += chipW + 8
	}
	if locW := x + width - metaX; locW > 0 {
		loc := ellipsizeText(canvas, locationLabel(r.item), resultMetaSize, false, locW)
		canvas.DrawText(loc, geometry.NewRect(metaX, metaY, locW, resultMetaLine),
			resultMetaSize, darkScheme.TextSecondary, false, widget.TextAlignLeft)
	}

	price := priceLabel(r.item)
	size, color, bold := resultPriceSize, darkScheme.TextPrimary, true
	if r.item.PriceDisplay == "" && (r.item.Price <= 0 || r.item.Currency == "") {
		// A missing price is not the row's strongest datum.
		size, color, bold = 13, darkScheme.TextSecondary, false
	}
	price, negotiable := splitPrice(price, r.item.PriceNegotiable)
	price = ellipsizeText(canvas, price, size, bold, priceCol)
	canvas.DrawText(price, geometry.NewRect(priceX, top, priceCol, resultPriceLine),
		size, color, bold, widget.TextAlignRight)
	if negotiable {
		canvas.DrawText("Negociabil", geometry.NewRect(priceX, top+resultPriceLine+2, priceCol, resultMetaLine),
			resultMetaSize, darkScheme.TextSecondary, false, widget.TextAlignRight)
	}
}

// negotiableSuffix is how olx.ro appends negotiability to the price
// text of some pages.
const negotiableSuffix = "Prețul e negociabil"

// splitPrice separates the amount from the negotiability note so the
// note can take the supporting voice. Nothing is dropped: a stripped
// suffix is reported through the boolean.
func splitPrice(display string, negotiable bool) (string, bool) {
	if rest, ok := strings.CutSuffix(display, negotiableSuffix); ok && strings.TrimSpace(rest) != "" {
		return strings.TrimSpace(rest), true
	}
	return display, negotiable
}

func (r *resultRowView) Children() []widget.Widget {
	if r.thumb == nil {
		return nil
	}
	return []widget.Widget{r.thumb}
}

func (r *resultRowView) Event(widget.Context, event.Event) bool { return false }

func (r *resultRowView) AccessibilityRole() a11y.Role { return a11y.RoleListItem }
func (r *resultRowView) AccessibilityLabel() string {
	return r.item.Title + ", " + priceLabel(r.item) + ", " + locationLabel(r.item)
}
func (r *resultRowView) AccessibilityHint() string {
	if r.removable {
		return "Inima elimină anunțul din favorite"
	}
	return "Deschide anunțul"
}
func (r *resultRowView) AccessibilityValue() string { return "" }
func (r *resultRowView) AccessibilityState() a11y.State {
	return a11y.State{Hidden: !r.IsVisible()}
}
func (r *resultRowView) AccessibilityActions() []a11y.Action { return nil }

// wrapTitle breaks the title into at most maxLines measured lines and
// ellipsizes the last one when the copy does not fit. Honest: it never
// invents or reorders words, it only truncates visibly.
func wrapTitle(c widget.Canvas, text string, size, width float32, maxLines int) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	cur := ""
	for i, w := range words {
		cand := w
		if cur != "" {
			cand = cur + " " + w
		}
		if c.MeasureText(cand, size, false) <= width || cur == "" {
			cur = cand
			continue
		}
		if len(lines) == maxLines-1 {
			// Out of lines: the last one carries the rest, cut visibly.
			cur = cur + " " + strings.Join(words[i:], " ")
			break
		}
		lines = append(lines, cur)
		cur = w
	}
	lines = append(lines, cur)
	last := len(lines) - 1
	lines[last] = ellipsizeText(c, lines[last], size, false, width)
	return lines
}

// ellipsizeText trims the copy to fit width, ending in "…" when cut.
func ellipsizeText(c widget.Canvas, text string, size float32, bold bool, width float32) string {
	if c.MeasureText(text, size, bold) <= width {
		return text
	}
	runes := []rune(text)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		cand := strings.TrimRight(string(runes), " ") + "…"
		if c.MeasureText(cand, size, bold) <= width {
			return cand
		}
	}
	return "…"
}
