import { batch, createEffect, createSignal, on, onCleanup } from "solid-js";
import { toCss } from "./zoom";

/** Must match the duration of --tab-slide in styles.css. */
const SETTLE_MS = 420;
/** Pointer travel before a press turns into a drag. */
const THRESHOLD_PX = 4;
/** Distance from the list edges at which a drag starts scrolling the list. */
const SCROLL_EDGE_PX = 28;
const SCROLL_SPEED_PX = 8;

interface Drag {
  id: string;
  /** Movable tab ids in the order they had when the drag started. */
  ids: string[];
  from: number;
  to: number;
  /** Distance between two neighbouring slots. */
  step: number;
  startY: number;
  startScroll: number;
  pointerY: number;
  /** Current vertical displacement of the dragged tab. */
  offset: number;
  phase: "pressed" | "dragging" | "settling";
}

interface Options {
  list: () => HTMLElement | undefined;
  button: (id: string) => HTMLElement | undefined;
  /** Movable tab ids, in display order. */
  ids: () => string[];
  /** Called after every visual change, so the tab shape can follow. */
  onMove: () => void;
  /** Apply the new order; `beforeId` is empty when moved to the end. */
  onCommit: (id: string, beforeId: string, order: string[]) => void;
}

const clamp = (v: number, min: number, max: number) => Math.min(Math.max(v, min), max);

/**
 * Pointer-driven tab reordering: the tab itself follows the pointer, looking
 * as it does at rest, while its neighbours slide out of the way.
 */
export function createTabReorder(options: Options) {
  const [drag, setDrag] = createSignal<Drag | null>(null);
  let frame = 0;
  let settleTimer: ReturnType<typeof setTimeout> | undefined;

  const stopTracking = () => {
    window.removeEventListener("pointermove", onPointerMove);
    window.removeEventListener("pointerup", onPointerUp);
    window.removeEventListener("pointercancel", cancel);
    window.removeEventListener("blur", cancel);
    window.removeEventListener("keydown", onKeyDown, true);
    cancelAnimationFrame(frame);
  };

  const update = () => {
    const d = drag();
    const list = options.list();
    if (!d || !list || d.phase !== "dragging") return;
    const travel = d.pointerY - d.startY + list.scrollTop - d.startScroll;
    const offset = clamp(travel, -d.from * d.step, (d.ids.length - 1 - d.from) * d.step);
    const to = d.from + Math.round(offset / d.step);
    if (offset === d.offset && to === d.to) return;
    setDrag({ ...d, offset, to });
    options.onMove();
  };

  const autoScroll = () => {
    const d = drag();
    const list = options.list();
    if (!d || !list || d.phase !== "dragging") return;
    const r = list.getBoundingClientRect();
    // The list rect is visual; pointerY and the scroll edge are CSS px.
    const above = toCss(r.top) + SCROLL_EDGE_PX - d.pointerY;
    const below = d.pointerY - (toCss(r.bottom) - SCROLL_EDGE_PX);
    const pull = above > 0 ? -above : Math.max(below, 0);
    if (pull !== 0) {
      list.scrollTop += clamp(pull / SCROLL_EDGE_PX, -1, 1) * SCROLL_SPEED_PX;
      update();
    }
    frame = requestAnimationFrame(autoScroll);
  };

  const finish = () => {
    clearTimeout(settleTimer);
    const d = drag();
    if (!d) return;
    batch(() => {
      if (d.to !== d.from) {
        const order = d.ids.filter((id) => id !== d.id);
        order.splice(d.to, 0, d.id);
        options.onCommit(d.id, order[d.to + 1] ?? "", order);
      }
      setDrag(null);
    });
    options.onMove();
  };

  /** Let go: glide into slot `to`, then commit. */
  const settle = (to: number) => {
    const d = drag();
    stopTracking();
    if (!d) return;
    if (d.phase === "pressed") {
      setDrag(null);
      return;
    }
    setDrag({ ...d, to, offset: (to - d.from) * d.step, phase: "settling" });
    options.onMove();
    const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    settleTimer = setTimeout(finish, still ? 0 : SETTLE_MS);
  };

  const cancel = () => {
    const d = drag();
    if (d) settle(d.from);
  };

  function onPointerMove(e: PointerEvent) {
    const d = drag();
    if (!d) return;
    // Pointer coordinates are visual pixels; drag travel is kept in CSS
    // px so it matches the slot step (offsetTop) and shift transforms.
    const y = toCss(e.clientY);
    if (d.phase === "pressed") {
      if (Math.abs(y - d.startY) < THRESHOLD_PX) return;
      setDrag({ ...d, pointerY: y, phase: "dragging" });
      frame = requestAnimationFrame(autoScroll);
    } else {
      setDrag({ ...d, pointerY: y });
    }
    update();
  }

  /** The release that ends a drag must not also count as a click on a tab. */
  const swallowClick = () => {
    const swallow = (e: MouseEvent) => {
      e.preventDefault();
      e.stopPropagation();
    };
    window.addEventListener("click", swallow, { capture: true, once: true });
    setTimeout(() => window.removeEventListener("click", swallow, true), 0);
  };

  function onPointerUp() {
    const d = drag();
    if (!d) return;
    if (d.phase === "dragging") swallowClick();
    settle(d.to);
  }

  function onKeyDown(e: KeyboardEvent) {
    if (e.key !== "Escape") return;
    e.preventDefault();
    // The button is still down: its release is yet to come.
    if (drag()?.phase === "dragging") {
      window.addEventListener("pointerup", swallowClick, { capture: true, once: true });
    }
    cancel();
  }

  const start = (e: PointerEvent, id: string) => {
    if (e.button !== 0) return;
    if (drag()?.phase === "settling") finish();
    const ids = options.ids();
    const from = ids.indexOf(id);
    const list = options.list();
    const first = options.button(ids[0] ?? "");
    const second = options.button(ids[1] ?? "");
    if (drag() || from < 0 || !list || !first || !second) return;
    setDrag({
      id,
      ids,
      from,
      to: from,
      step: second.offsetTop - first.offsetTop,
      startY: toCss(e.clientY),
      startScroll: list.scrollTop,
      pointerY: toCss(e.clientY),
      offset: 0,
      phase: "pressed",
    });
    window.addEventListener("pointermove", onPointerMove);
    window.addEventListener("pointerup", onPointerUp);
    window.addEventListener("pointercancel", cancel);
    window.addEventListener("blur", cancel);
    window.addEventListener("keydown", onKeyDown, true);
  };

  // Tabs opened, closed or moved elsewhere invalidate the slots: a released
  // drag is committed at once, a held one is dropped.
  createEffect(on(() => options.ids().join(), (joined) => {
    const d = drag();
    if (!d || d.ids.join() === joined) return;
    if (d.phase === "settling") {
      finish();
      return;
    }
    stopTracking();
    setDrag(null);
    options.onMove();
  }, { defer: true }));

  onCleanup(() => {
    stopTracking();
    clearTimeout(settleTimer);
  });

  return {
    start,
    /** A tab is being moved (held or gliding into place). */
    active: () => (drag()?.phase ?? "pressed") !== "pressed",
    /** This tab is off its slot, above the others. */
    isLifted: (id: string) => drag()?.id === id && drag()?.phase !== "pressed",
    /** This tab is stuck to the pointer. */
    isHeld: (id: string) => drag()?.id === id && drag()?.phase === "dragging",
    /** Vertical displacement of a tab from its slot, once motion ends. */
    shiftOf: (id: string): number => {
      const d = drag();
      if (!d || d.phase === "pressed") return 0;
      if (id === d.id) return d.offset;
      const i = d.ids.indexOf(id);
      if (i > d.from && i <= d.to) return -d.step;
      if (i >= d.to && i < d.from) return d.step;
      return 0;
    },
  };
}
