import { Show, createEffect, createSignal, on, onCleanup } from "solid-js";
import { Portal } from "solid-js/web";
import Icon from "./icons";
import { createPhotoSwipe } from "./photoSwipe";
import { toCss } from "../zoom";

/**
 * Full-screen photo viewer opened by clicking a photo in the listing
 * detail gallery. Portal-ed to <body> so it floats above the detail
 * panel's backdrop-filter, above the reviews/change popups (1050),
 * below the toasts. The parent owns the index signal, so the main
 * gallery and the lightbox always show the same photo.
 *
 * The same mouse swipe as the main gallery applies here: drag moves the
 * photo, release past the threshold slides to the neighbor photo while
 * the old one slides out at the same time, a shorter drag snaps back.
 * A tap (press without movement) on the surface closes the viewer.
 *
 * The mouse wheel zooms the photo itself (every notch ×1.2, no upper
 * limit, anchored at the cursor). While the photo is zoomed the swipe
 * gesture is suspended and dragging pans the enlarged photo instead;
 * wheeling back out to 100% (or navigating to another photo, or opening
 * the viewer again) restores the fit and the swipe.
 */
export default function Lightbox(props: {
  images: string[];
  index: number;
  onIndex: (i: number) => void;
  onClose: () => void;
}) {
  const n = () => props.images.length;
  const swipe = createPhotoSwipe({
    count: n,
    src: (i) => props.images[i] ?? "",
    index: () => props.index,
    width: () => window.innerWidth,
    onTap: props.onClose,
    onStep: (dir) => props.onIndex((props.index + dir + n()) % n()),
  });
  const mainStyle = () => {
    if (swipe.dragging())
      return swipe.dx() === 0 ? undefined : `translateX(${swipe.dx()}px)`;
    const from = swipe.enterFrom();
    return from === null ? undefined : `translateX(${from}px)`;
  };

  // Wheel zoom on the photo. Scale is unbounded upward and never goes
  // below 1 (the fit); back at 1 the pan offsets are meaningless and are
  // dropped, which also re-enables the swipe gesture.
  const [scale, setScale] = createSignal(1);
  const [ox, setOx] = createSignal(0);
  const [oy, setOy] = createSignal(0);
  const zoomed = () => scale() > 1.0001;
  const resetZoom = () => {
    setScale(1);
    setOx(0);
    setOy(0);
  };
  const imgStyle = () => {
    const s = scale();
    if (s === 1 && ox() === 0 && oy() === 0) return undefined;
    return `translate(${ox()}px, ${oy()}px) scale(${s})`;
  };

  const zoomAt = (e: WheelEvent) => {
    e.preventDefault();
    const dy = e.deltaMode === 1 ? e.deltaY * 33 : e.deltaY;
    const next = Math.max(1, scale() * Math.exp(-dy * 0.0018));
    if (next <= 1.0001) {
      if (zoomed()) resetZoom();
      return;
    }
    // Keep the point under the cursor stationary: the cursor (relative
    // to the stage's center, in CSS px) must map to the same content
    // point before and after the scale change.
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const qx = toCss(e.clientX - (r.left + r.width / 2));
    const qy = toCss(e.clientY - (r.top + r.height / 2));
    const k = next / scale();
    setOx(qx - k * (qx - ox()));
    setOy(qy - k * (qy - oy()));
    setScale(next);
  };

  // While zoomed, dragging pans the photo instead of swiping.
  const [panning, setPanning] = createSignal(false);
  let pan: { id: number; lastX: number; lastY: number } | null = null;
  const startPan = (e: PointerEvent) => {
    e.preventDefault();
    pan = { id: e.pointerId, lastX: toCss(e.clientX), lastY: toCss(e.clientY) };
    setPanning(true);
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  };
  const movePan = (e: PointerEvent) => {
    if (!pan || e.pointerId !== pan.id) return;
    setOx((o) => o + toCss(e.clientX) - pan!.lastX);
    setOy((o) => o + toCss(e.clientY) - pan!.lastY);
    pan.lastX = toCss(e.clientX);
    pan.lastY = toCss(e.clientY);
  };
  const endPan = (e: PointerEvent) => {
    if (!pan || e.pointerId !== pan.id) return;
    try {
      (e.currentTarget as HTMLElement).releasePointerCapture(e.pointerId);
    } catch {
      // capture may already be gone
    }
    pan = null;
    setPanning(false);
  };
  const stageHandlers = {
    onPointerDown: (e: PointerEvent) => {
      if (zoomed()) startPan(e);
      else swipe.handlers.onPointerDown(e);
    },
    onPointerMove: (e: PointerEvent) => {
      if (pan) movePan(e);
      else swipe.handlers.onPointerMove(e);
    },
    onPointerUp: (e: PointerEvent) => {
      if (pan) endPan(e);
      else swipe.handlers.onPointerUp(e);
    },
    onPointerCancel: (e: PointerEvent) => {
      if (pan) endPan(e);
      else swipe.handlers.onPointerCancel(e);
    },
    onWheel: zoomAt,
  };

  const mainCursor = () =>
    zoomed() ? "lightbox-stage is-zoomed" : "lightbox-stage";

  // Navigation from outside a drag (arrows, buttons) gets the same
  // out/in slide: when the index changes and no swipe is animating,
  // the previous photo slides toward the far side in the change's
  // direction. Swipe-made changes are already animated and skipped.
  // Either way the wheel zoom is specific to the photo it was made on.
  let lastIndex = props.index;
  createEffect(
    on(
      () => props.index,
      (idx) => {
        const prev = lastIndex;
        lastIndex = idx;
        resetZoom();
        if (prev === idx || swipe.animating()) return;
        swipe.slide(idx > prev ? 1 : -1, props.images[prev] ?? "");
      },
    ),
  );

  createEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        props.onClose();
      } else if (e.key === "ArrowLeft") {
        e.preventDefault();
        props.onIndex((props.index - 1 + n()) % n());
      } else if (e.key === "ArrowRight") {
        e.preventDefault();
        props.onIndex((props.index + 1) % n());
      }
    };
    window.addEventListener("keydown", onKey);
    onCleanup(() => window.removeEventListener("keydown", onKey));
  });

  return (
    <Portal>
      <div class="lightbox" role="dialog" aria-modal="true" aria-label="Fotografie mărită">
        {/* Full-surface stage: swipes, pans, wheel zooms and taps land
            here; the floating controls below are later siblings, so they
            win the hit test. A tap (press without movement) closes. */}
        <div class={mainCursor()} classList={{ "is-panning": panning() }} {...stageHandlers}>
          <div
            class="lightbox-drag"
            classList={{ "is-dragging": swipe.noTransition() }}
            style={{ transform: mainStyle() }}
          >
            <img
              class="lightbox-img"
              src={props.images[props.index]}
              alt=""
              draggable={false}
              style={{ transform: imgStyle() }}
            />
          </div>
          <Show when={swipe.leave()} keyed>
            {(l) => (
              <div
                class="lightbox-drag lightbox-leave"
                classList={{ "is-dragging": swipe.noTransition() }}
                style={{ transform: `translateX(${swipe.leaveX()}px)` }}
              >
                <img class="lightbox-img" src={l.src} alt="" draggable={false} />
              </div>
            )}
          </Show>
        </div>
        <Show when={n() > 1}>
          <button
            type="button"
            class="lightbox-btn lightbox-prev"
            aria-label="Fotografia anterioară"
            title="Fotografia anterioară (←)"
            onClick={() => props.onIndex((props.index - 1 + n()) % n())}
          >
            <Icon name="chevronLeft" size={24} />
          </button>
          <button
            type="button"
            class="lightbox-btn lightbox-next"
            aria-label="Fotografia următoare"
            title="Fotografia următoare (→)"
            onClick={() => props.onIndex((props.index + 1) % n())}
          >
            <Icon name="chevronRight" size={24} />
          </button>
          <div class="lightbox-count" aria-live="polite">
            {props.index + 1} / {n()}
          </div>
        </Show>
        <button
          type="button"
          class="lightbox-btn lightbox-close"
          aria-label="Închide"
          title="Închide (Esc)"
          onClick={props.onClose}
        >
          <Icon name="close" size={20} />
        </button>
      </div>
    </Portal>
  );
}
