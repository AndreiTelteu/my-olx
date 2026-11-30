package ui

import (
	"fmt"

	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/core/listview"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/olx/models"
)

// favoritesPanel renders the remote account favorites ("Anunțuri
// favorite"). The list is remote account data: without a verified
// session the panel shows the honest login-required state, never an
// empty list pretending there are no favorites.
type favoritesPanel struct {
	fav    FavoritesWiring
	images ImageWiring

	status  state.Signal[string]
	items   state.Signal[[]models.ListingSummary]
	loading state.Signal[bool]
	rowCnt  state.Signal[int]
	scroll  state.Signal[float32]

	// removing is the ad whose removal awaits olx.ro; "" none.
	removing string
	// changed spreads an accepted removal to the open pages.
	changed func(l models.ListingSummary, favorited bool)
}

func newFavoritesPanel(f FavoritesWiring, images ImageWiring) *favoritesPanel {
	p := &favoritesPanel{
		fav:     f,
		images:  images,
		status:  state.NewSignal("Apasă „Reîmprospătează” pentru a încărca lista reală din contul tău OLX."),
		items:   state.NewSignal[[]models.ListingSummary](nil),
		loading: state.NewSignal(false),
		rowCnt:  state.NewSignal(0),
		scroll:  state.NewSignal[float32](0),
	}
	p.items.SubscribeForever(func([]models.ListingSummary) {
		p.rowCnt.Set(len(p.items.Get()))
	})
	return p
}

func (p *favoritesPanel) build(th Theme) widget.Widget {
	refresh := secondaryButton(
		button.TextSignal(refreshLabel(p.loading)),
		button.DisabledSignal(p.loading),
		button.SizeOpt(button.Medium),
		button.OnClick(func() { p.refresh() }),
	)
	head := primitives.HBox(
		primitives.Expanded(primitives.Box(
			staticWrappedText("Anunțuri favorite", wrappedTextOpts{fontSize: 17, color: th.TextPrimary, bold: true}),
		).PaddingTop(7)),
		refresh,
	).Gap(th.SpaceMD).PaddingXY(resultRowInset, 12).PaddingRight(resultEndInset)

	list := listview.New(
		listview.ItemCountSignal(p.rowCnt),
		listview.FixedItemHeight(resultRowHeight),
		listview.BuildItem(func(ctx listview.ItemContext) widget.Widget {
			items := p.items.Get()
			if ctx.Index < 0 || ctx.Index >= len(items) {
				return primitives.Box(primitives.Text(""))
			}
			row := newResultRowView(favThumbWidget(p, items[ctx.Index]), items[ctx.Index])
			row.removable = true
			return row
		}),
		listview.A11yLabel("Anunțuri favorite OLX"),
		listview.PainterOpt(darkListPainter{}),
		listview.Divider(true),
		listview.ScrollYSignal(p.scroll),
	)
	// The list caches its rows by index: rebuild them with the data.
	p.items.SubscribeForever(func([]models.ListingSummary) { list.InvalidateData() })
	surface := newScrollSurface(newFavoriteRemover(list, p), th.GlassSurface).
		withScrollThumb(p.scroll, func() float32 { return float32(p.rowCnt.Get()) * resultRowHeight })

	// With rows on screen the status is the list's provenance line;
	// without them it explains the empty area itself.
	loaded := primitives.VBox(
		pageColumn(primitives.Box(
			newWrappedText(p.status, wrappedTextOpts{fontSize: 12.5, color: th.TextSecondary, maxLines: 3}),
		).PaddingXY(resultRowInset, 12)),
		primitives.Expanded(newColumn(surface, pageMaxWidth, th.SpaceMD, true)),
	)
	empty := messagePanel(
		newIconBadge(iconHeart, th.TextSecondary),
		"Favoritele din contul OLX",
		newWrappedText(p.status, wrappedTextOpts{fontSize: 13, color: th.TextSecondary, center: true}),
	)
	area := newSwitchHost(func() widget.Widget {
		if p.rowCnt.Get() > 0 {
			return loaded
		}
		return empty
	}, relayoutOn[int](p.rowCnt))

	return primitives.Box(
		pageColumn(head),
		rule(),
		primitives.Expanded(area),
	)
	// No page background fill: the content host's glass panel
	// (Theme.GlassSurface) is the single translucent layer underneath.
}

// favThumbWidget builds one favorites-list thumbnail with the fixed
// singleton tab's image slot (Favoritele și Cont sunt tab-uri fixe cu
// slot propriu în wiring-ul de imagini).
func favThumbWidget(p *favoritesPanel, l models.ListingSummary) widget.Widget {
	v := newImageView(resultThumbW, resultThumbH, 0)
	if p.images == nil || l.ImageURL == "" {
		if l.ImageURL == "" {
			v.setEmpty()
		}
		return v
	}
	p.images.RequestImage(FixedFavoritesID, l.ImageURL, thumbTargetW, thumbTargetH, true, func(d ImageDelivery) {
		if d.Err != nil || d.Img == nil {
			v.fail()
			return
		}
		v.setImg(d.Img)
	})
	return v
}

func refreshLabel(busy state.Signal[bool]) state.Signal[string] {
	out := state.NewSignal("Reîmprospătează")
	busy.SubscribeForever(func(b bool) {
		if b {
			out.Set("Se încarcă…")
		} else {
			out.Set("Reîmprospătează")
		}
	})
	return out
}

// refresh loads one page of the real favorites list.
func (p *favoritesPanel) refresh() {
	if p.loading.Get() {
		return
	}
	p.loading.Set(true)
	p.status.Set("Se încarcă anunțurile favorite din contul OLX…")
	p.fav.FetchFavorites(func(d FavoritesDelivery) { p.deliver(d) })
}

// favoritesLoginRequiredCopy is the honest login-required message,
// shared by the refresh delivery and the logout reset.
const favoritesLoginRequiredCopy = "Favoritele tale OLX apar aici după conectare. " +
	"Aplicația nu afișează favorite locale false — intră în cont din fila „Cont”."

// onLoggedOut clears the remote account list after the protected
// session was deleted: keeping loaded account data on screen after
// logout would be stale authenticated UI. The honest login-required
// copy is the same one a fresh logged-out refresh shows.
func (p *favoritesPanel) onLoggedOut() {
	p.loading.Set(false)
	p.items.Set(nil)
	p.status.Set(favoritesLoginRequiredCopy)
}

func (p *favoritesPanel) deliver(d FavoritesDelivery) {
	p.loading.Set(false)
	if d.Err != nil {
		if d.Expired {
			// OLX rejected a session the app believed valid: honest
			// expiry, not a generic failure.
			p.status.Set("Sesiunea OLX a expirat sau nu mai e acceptată. " +
				"Sesiunea locală a fost ștearsă; autentifică-te din nou din fila „Cont”.")
			return
		}
		p.status.Set(describeDeliveryError(d.Err))
		return
	}
	r := d.Result
	switch {
	case r.LoginRequired:
		p.items.Set(nil)
		p.status.Set(favoritesLoginRequiredCopy)
	default:
		p.items.Set(r.Listings)
		p.status.Set(fmt.Sprintf("%d anunțuri favorite · preluat la %s.",
			len(r.Listings), d.FetchedAt.Format("15:04:05")))
	}
}

// remove asks olx.ro to drop the ad at index; the row leaves only once
// the change is accepted.
func (p *favoritesPanel) remove(index int) {
	items := p.items.Get()
	if p.removing != "" || index < 0 || index >= len(items) {
		return
	}
	l := items[index]
	p.removing = adID(l)
	p.status.Set("Se elimină din favorite…")
	p.fav.ToggleFavorite(p.removing, false, func(d ToggleDelivery) {
		p.removing = ""
		if d.Err != nil {
			p.status.Set(describeDeliveryError(d.Err))
			return
		}
		if p.changed != nil {
			p.changed(l, false)
		} else {
			p.apply(l, false)
		}
	})
}

// apply mirrors an accepted change in a loaded list. An unloaded list
// stays unloaded: one added ad is not the account's list.
func (p *favoritesPanel) apply(l models.ListingSummary, favorited bool) {
	items := p.items.Get()
	if len(items) == 0 {
		return
	}
	next := make([]models.ListingSummary, 0, len(items)+1)
	if favorited {
		next = append(next, l)
	}
	for _, it := range items {
		if adID(it) != adID(l) {
			next = append(next, it)
		}
	}
	p.items.Set(next)
	if len(next) == 0 {
		p.status.Set("Nu mai ai anunțuri favorite.")
		return
	}
	p.status.Set(favoritesCount(len(next)) + ".")
}

// favoritesCount is the Romanian count phrase of the saved ads.
func favoritesCount(n int) string {
	if n == 1 {
		return "1 anunț favorit"
	}
	return fmt.Sprintf("%d anunțuri favorite", n)
}

// favoriteRemover turns a press on a row's heart into a removal.
type favoriteRemover struct {
	widget.WidgetBase
	list  widget.Widget
	panel *favoritesPanel
}

func newFavoriteRemover(list widget.Widget, p *favoritesPanel) *favoriteRemover {
	r := &favoriteRemover{list: list, panel: p}
	r.SetVisible(true)
	r.SetEnabled(true)
	adoptChild(r, list)
	return r
}

func (r *favoriteRemover) Layout(ctx widget.Context, c geometry.Constraints) geometry.Size {
	size := c.Constrain(geometry.Sz(c.MaxWidth, c.MaxHeight))
	widget.LayoutChild(r.list, ctx, geometry.Tight(size))
	if b, ok := r.list.(boundsSetter); ok {
		b.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
	}
	r.SetBounds(geometry.FromPointSize(r.Position(), size))
	return size
}

func (r *favoriteRemover) Draw(ctx widget.Context, canvas widget.Canvas) {
	b := r.Bounds()
	if b.IsEmpty() {
		return
	}
	canvas.PushTransform(b.Min)
	widget.StampScreenOrigin(r.list, canvas)
	r.list.Draw(ctx, canvas)
	canvas.PopTransform()
}

func (r *favoriteRemover) Event(ctx widget.Context, e event.Event) bool {
	local := offsetEvent(e, r.Bounds().Min)
	if me, ok := local.(*event.MouseEvent); ok && me.MouseType == event.MousePress && me.Button == event.ButtonLeft {
		// the heart sits at the row's right edge, left of the scroll thumb
		right := r.Bounds().Width() - resultEndInset
		x, y := me.Position.X, me.Position.Y
		if x >= right-heartColumn && x <= right && y >= 0 && y < r.Bounds().Height() {
			index := int((y + r.panel.scroll.Get()) / resultRowHeight)
			if index < len(r.panel.items.Get()) {
				r.panel.remove(index)
				return true
			}
		}
	}
	return r.list.Event(ctx, local)
}

func (r *favoriteRemover) Children() []widget.Widget { return []widget.Widget{r.list} }
