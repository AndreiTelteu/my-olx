package ui

import (
	"fmt"
	"image"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/state"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/olx/models"
)

// imageView is a custom leaf widget that paints a decoded image 1:1
// (gogpu/ui v0.1.55 canvas supports Canvas.DrawImage(img, at) with no
// scaling — verified in widget/canvas.go and
// internal/render/canvas.go), so the imgcache worker delivers images
// already sized for the display box.
//
// Honest states: a placeholder box while loading, a failed box with a
// Romanian explanation when loading failed, and nothing (empty area)
// when the ad carries no image at all. The image is bound through a
// signal so a late delivery marks only this widget dirty
// (state.BindToScheduler — the same push pattern primitives.Text
// uses); the signal is created per row, so an unmounted row simply
// stops being subscribed.
type imageView struct {
	widget.WidgetBase
	sig    state.Signal[imageState]
	fixed  [2]float32
	radius float32
	// framed paints a backdrop behind a letterboxed photo.
	framed bool
}

// imageState is one imageView's visual state.
type imageState struct {
	// img is the ready-to-draw image; nil while loading/empty/failed.
	img image.Image
	// failed marks the honest "loading failed" box.
	failed bool
	// empty marks "this ad has no image" (no box drawn at all).
	empty bool
}

func newImageView(w, h float32, radius float32) *imageView {
	v := &imageView{
		sig:    state.NewSignal(imageState{}),
		fixed:  [2]float32{w, h},
		radius: radius,
	}
	v.SetVisible(true)
	v.SetEnabled(true)
	return v
}

// fail shows the honest error box.
func (v *imageView) fail() { v.sig.Set(imageState{failed: true}) }

// setEmpty renders nothing (the ad has no image).
func (v *imageView) setEmpty() { v.sig.Set(imageState{empty: true}) }

// setImg delivers a loaded image.
func (v *imageView) setImg(img image.Image) { v.sig.Set(imageState{img: img}) }

// Mount binds the signal for push-based invalidation (lifecycle).
func (v *imageView) Mount(ctx widget.Context) {
	sched := ctx.Scheduler()
	if sched == nil {
		return
	}
	b := state.BindToScheduler(v.sig, v, sched)
	v.AddBinding(b)
}

// Unmount completes widget.Lifecycle (the binding is cleaned up
// automatically by WidgetBase before this runs). gogpu/ui v0.1.55 only
// calls Mount on widgets implementing the FULL Lifecycle interface
// (Mount AND Unmount); a Mount without Unmount silently never runs and
// late image deliveries would never repaint the row.
func (v *imageView) Unmount() {}

// Event returns false. imageView is a leaf that consumes nothing.
func (v *imageView) Event(_ widget.Context, _ event.Event) bool { return false }

// Children returns nil. imageView is a leaf widget.
func (v *imageView) Children() []widget.Widget { return nil }

func (v *imageView) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(v.fixed[0], v.fixed[1]))
	v.SetBounds(geometry.FromPointSize(v.Position(), size))
	return size
}

func (v *imageView) Draw(ctx widget.Context, canvas widget.Canvas) {
	if !v.IsVisible() {
		return
	}
	bounds := v.Bounds()
	if bounds.IsEmpty() {
		return
	}
	st := v.sig.Get()
	switch {
	case st.empty:
		// No source yet / none advertised: a quiet structural block, not
		// a broken-image glyph (the universal X reads as a failure).
		drawPlaceholder(canvas, bounds, v.radius)
	case st.img != nil:
		if v.framed {
			canvas.DrawRoundRect(bounds, darkScheme.FieldBg, v.radius)
			defer hairline(canvas, bounds, darkScheme.Border, v.radius)
		}
		ib := st.img.Bounds()
		off := geometry.Pt(
			bounds.Min.X+(bounds.Width()-float32(ib.Dx()))/2,
			bounds.Min.Y+(bounds.Height()-float32(ib.Dy()))/2,
		)
		if v.radius > 0 {
			canvas.PushClipRoundRect(bounds, v.radius)
		} else {
			canvas.PushClip(bounds)
		}
		canvas.DrawImage(st.img, off)
		canvas.PopClip()
	case st.failed:
		canvas.DrawRoundRect(bounds, darkScheme.Card, v.radius)
		if bounds.Width() > 40 && bounds.Height() > 24 {
			canvas.DrawText("Poza nu a putut fi încărcată", bounds, 11, darkScheme.TextSecondary, false, widget.TextAlignCenter)
		}
	default:
		drawPlaceholder(canvas, bounds, v.radius)
	}
}

// drawPlaceholder paints the neutral image slot in the dark world: a
// Card-tone block closed by a hairline. No cross and no icon — an X is
// the universal broken-image glyph, and calling a loading slot broken
// would be a lie the user pays for.
func drawPlaceholder(canvas widget.Canvas, bounds geometry.Rect, radius float32) {
	if radius > 0 {
		canvas.DrawRoundRect(bounds, darkScheme.Card, radius)
		hairline(canvas, bounds, darkScheme.Border, radius)
		return
	}
	canvas.DrawRect(bounds, darkScheme.Card)
	hairline(canvas, bounds, darkScheme.Border, 0)
}

// requestImage arms one async image load for a result card thumbnail
// or gallery row and wires the delivery into sig. The wiring layer
// drops deliveries for closed tabs; deliveries for rows that were
// unmounted in the meantime just set an unused signal.
func (p *pageView) requestImage(url string, w, h int, cover bool, sig state.Signal[imageState]) {
	if p.images == nil || url == "" {
		return
	}
	p.images.RequestImage(p.tabID, url, w, h, cover, func(d ImageDelivery) {
		if d.Err != nil || d.Img == nil {
			sig.Set(imageState{failed: true})
			return
		}
		sig.Set(imageState{img: d.Img})
	})
}

// Display boxes (DIP). Images are requested at exactly the box size:
// gogpu's Canvas.DrawImage maps one image pixel to one logical unit and
// offers no scaled draw, so a larger request would show a cropped zoom.
const (
	// resultThumbW/H is the 4:3 result thumbnail.
	resultThumbW float32 = 112
	resultThumbH float32 = 84
	// The detail gallery: one hero plus a strip of small thumbnails for
	// the remaining photos.
	galleryW      float32 = 576
	galleryHeroH  float32 = 408
	galleryThumbW float32 = 80
	galleryThumbH float32 = 60
	galleryStrip  int     = 6
)

const (
	thumbTargetW   = int(resultThumbW)
	thumbTargetH   = int(resultThumbH)
	galleryTargetW = int(galleryW)
	galleryTargetH = int(galleryHeroH)
	galleryThumbTW = int(galleryThumbW)
	galleryThumbTH = int(galleryThumbH)
)

// resultThumbWidget builds the thumbnail view of a result card. No
// ImageURL → an honest empty slot, never a fake placeholder image.
func resultThumbWidget(p *pageView, l models.ListingSummary) widget.Widget {
	v := newImageView(resultThumbW, resultThumbH, 0)
	if l.ImageURL == "" {
		v.setEmpty()
		return v
	}
	p.requestImage(l.ImageURL, thumbTargetW, thumbTargetH, true, v.sig)
	return v
}

// galleryWidget builds the detail gallery: the first photo large, on a
// framed backdrop (photos are letterboxed, never cropped), and a strip
// of the following ones with an honest count of those not shown.
func galleryWidget(p *pageView, srcs []string) widget.Widget {
	// Photos stay square-cornered: the GPU renderer does not clip an
	// image to a rounded rect, so a rounded frame would not match it.
	hero := newImageView(galleryW, galleryHeroH, 0)
	hero.framed = true
	if len(srcs) == 0 || srcs[0] == "" {
		hero.setEmpty()
	} else {
		p.requestImage(srcs[0], galleryTargetW, galleryTargetH, false, hero.sig)
	}
	parts := []widget.Widget{hero}

	if len(srcs) > 1 {
		var strip []widget.Widget
		shown := min(len(srcs)-1, galleryStrip)
		for i := 1; i <= shown; i++ {
			v := newImageView(galleryThumbW, galleryThumbH, 0)
			p.requestImage(srcs[i], galleryThumbTW, galleryThumbTH, true, v.sig)
			strip = append(strip, v)
		}
		if rest := len(srcs) - 1 - shown; rest > 0 {
			strip = append(strip, primitives.Box(
				primitives.Text(fmt.Sprintf("+%d", rest)).
					FontSize(13).Color(darkScheme.TextSecondary),
			).Width(40).PaddingTop((galleryThumbH-17)/2))
		}
		parts = append(parts, primitives.HBox(strip...).Gap(8))
	}
	return primitives.VBox(parts...).Gap(8)
}
