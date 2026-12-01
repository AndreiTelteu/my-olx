import { createSignal } from "solid-js";
import { toCss } from "../zoom";

/**
 * Shared mouse-swipe logic for a photo surface (the listing detail's main
 * photo and the lightbox): press and drag move the photo with the pointer,
 * releasing past the threshold slides to the neighbor photo (the caller
 * owns the index), anything under it snaps back, and a press without real
 * movement is a tap (opens the lightbox in the gallery, closes it there).
 *
 * The commit animates both layers at once: the outgoing photo keeps the
 * drag offset and slides out to the far side while the incoming photo
 * starts right next to it and eases to rest. Identical duration and easing
 * on both layers keep them visually locked together through the motion.
 */
export interface PhotoSwipe {
  /** Pointer is held on the surface (grabbing cursor, no transitions). */
  dragging: () => boolean;
  /** Live drag offset (CSS px) applied to the current photo while held. */
  dx: () => number;
  /** True while transitions must not run (dragging or a commit snapshot). */
  noTransition: () => boolean;
  /** The photo that is sliding out after a commit. */
  leave: () => { src: string; dir: number } | null;
  /** Current transform (CSS px) of the leaving layer. */
  leaveX: () => number;
  /** Start offset (CSS px) of the incoming photo, null when at rest. */
  enterFrom: () => number | null;
  /** A commit is sliding (or about to): external index changes that
   * arrive now were made by this swipe, so watchers skip them. */
  animating: () => boolean;
  /** Run the same out/in slide from outside a drag (keyboard arrows,
   * navigation buttons): the photo at leaveSrc slides out toward the far
   * side in `dir` direction while the current index slides in from the
   * adjacent side. */
  slide: (dir: number, leaveSrc: string) => void;
  handlers: {
    onPointerDown: (e: PointerEvent) => void;
    onPointerMove: (e: PointerEvent) => void;
    onPointerUp: (e: PointerEvent) => void;
    onPointerCancel: (e: PointerEvent) => void;
  };
}

export function createPhotoSwipe(opts: {
  /** Photo count. */
  count: () => number;
  /** Source URL of a photo by index (for the leaving layer). */
  src: (i: number) => string;
  index: () => number;
  /** Slide distance and threshold base; the surface's width in CSS px. */
  width: () => number;
  /** Press without movement (only fired for the primary button). */
  onTap?: () => void;
  /** Commit to the neighbor photo; the caller keeps the index cyclic. */
  onStep: (dir: number) => void;
}): PhotoSwipe {
  const SETTLE_MS = 320;
  const [dragging, setDragging] = createSignal(false);
  const [dx, setDx] = createSignal(0);
  const [snap, setSnap] = createSignal(false);
  const [leave, setLeave] = createSignal<{ src: string; dir: number } | null>(null);
  const [leaveX, setLeaveX] = createSignal(0);
  const [enterFrom, setEnterFrom] = createSignal<number | null>(null);

  let gesture: { id: number; startX: number; dx: number; moved: boolean } | null = null;
  let settleTimer: ReturnType<typeof setTimeout> | undefined;

  const clearSettle = () => {
    if (settleTimer) clearTimeout(settleTimer);
    settleTimer = undefined;
  };

  // Drop any in-flight commit: the current photo snaps into place and the
  // leaving layer is removed so a new gesture starts from a clean state.
  const resetCommit = () => {
    clearSettle();
    setLeave(null);
    setEnterFrom(null);
    setSnap(false);
  };

  const onPointerDown = (e: PointerEvent) => {
    if (e.button !== 0 || opts.count() === 0) return;
    resetCommit();
    // Pointer coordinates are visual pixels; drag offsets are CSS px,
    // so travel is converted (a no-op at 100% zoom).
    gesture = { id: e.pointerId, startX: toCss(e.clientX), dx: 0, moved: false };
    setDragging(true);
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    e.preventDefault();
  };

  const onPointerMove = (e: PointerEvent) => {
    if (!gesture || e.pointerId !== gesture.id) return;
    const raw = toCss(e.clientX) - gesture.startX;
    if (Math.abs(raw) > 4) gesture.moved = true;
    gesture.dx = raw;
    // A single photo only rubber-bands; there is nothing to slide to.
    setDx(opts.count() > 1 ? raw : raw * 0.3);
  };

  /** Shared commit animation: the photo at leaveSrc keeps `from` and
   * slides out to the far side; the incoming one mounts next to it and
   * both ease together. Transitions are off for the snapshot frame,
   * then on for the eased slide. */
  const slideFrom = (from: number, dir: number, leaveSrc: string) => {
    resetCommit();
    const W = Math.max(1, opts.width());
    setLeave({ src: leaveSrc, dir });
    setLeaveX(from);
    setEnterFrom(from + dir * W);
    setSnap(true);
    requestAnimationFrame(() =>
      requestAnimationFrame(() => {
        setSnap(false);
        setLeaveX(-dir * W);
        setEnterFrom(null);
      }),
    );
    clearSettle();
    settleTimer = setTimeout(resetCommit, SETTLE_MS);
  };

  const finish = (e: PointerEvent, cancelled: boolean) => {
    const st = gesture;
    gesture = null;
    if (!st || e.pointerId !== st.id) return;
    try {
      (e.currentTarget as HTMLElement).releasePointerCapture(st.id);
    } catch {
      // capture may already be gone; the gesture state is what matters
    }
    setDragging(false);
    if (!cancelled && !st.moved) {
      setDx(0);
      opts.onTap?.();
      return;
    }
    const W = Math.max(1, opts.width());
    const threshold = Math.max(56, W * 0.16);
    const raw = cancelled ? 0 : st.dx;
    if (!cancelled && Math.abs(raw) > threshold && opts.count() > 1) {
      const dir = raw < 0 ? 1 : -1;
      const from = opts.index();
      opts.onStep(dir);
      slideFrom(raw, dir, opts.src(from));
      setDx(0);
    } else {
      setDx(0);
    }
  };

  return {
    dragging,
    dx,
    noTransition: () => dragging() || snap(),
    leave,
    leaveX,
    enterFrom,
    animating: () => snap() || leave() !== null,
    slide: (dir: number, leaveSrc: string) => slideFrom(0, dir, leaveSrc),
    handlers: {
      onPointerDown,
      onPointerMove,
      onPointerUp: (e) => finish(e, false),
      onPointerCancel: (e) => finish(e, true),
    },
  };
}
