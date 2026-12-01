import { createSignal } from "solid-js";
import { toCss } from "../zoom";

/** Same bounds as appcore.MinSidebarWidth / MaxSidebarWidth. */
export const SIDEBAR_MIN = 160;
export const SIDEBAR_MAX = 420;
export const SIDEBAR_DEFAULT = 208;
/** The sidebar never leaves the content panel narrower than this. */
const CONTENT_MIN = 360;
const KEY_STEP = 8;

const clamp = (v: number, min: number, max: number) => Math.min(Math.max(v, min), max);

/** Widest sidebar that fits a window of the given width. */
export const sidebarLimit = (windowWidth: number) =>
  clamp(windowWidth - CONTENT_MIN, SIDEBAR_MIN, SIDEBAR_MAX);

interface Props {
  /** Width currently on screen. */
  width: number;
  max: number;
  /** Live width while the user is resizing. */
  onResize: (width: number) => void;
  /** The user settled on a width; 0 asks for the default again. */
  onCommit: (width: number) => void;
}

/** The grab strip on the seam between the tab sidebar and the content. */
export default function SidebarResizer(props: Props) {
  const [dragging, setDragging] = createSignal(false);
  let startX = 0;
  let startWidth = 0;

  const apply = (width: number) => {
    const next = Math.round(clamp(width, SIDEBAR_MIN, props.max));
    props.onResize(next);
    return next;
  };

  const end = () => {
    if (!dragging()) return;
    setDragging(false);
    if (props.width !== startWidth) props.onCommit(props.width);
  };

  const onKeyDown = (e: KeyboardEvent) => {
    const targets: Record<string, number> = {
      ArrowLeft: props.width - KEY_STEP,
      ArrowRight: props.width + KEY_STEP,
      Home: SIDEBAR_MIN,
      End: props.max,
    };
    const target = targets[e.key];
    // Alt+arrows stay history navigation.
    if (target === undefined || e.altKey || e.ctrlKey) return;
    e.preventDefault();
    props.onCommit(apply(target));
  };

  return (
    <div
      class="sidebar-resizer no-drag"
      classList={{ "is-dragging": dragging() }}
      role="separator"
      aria-orientation="vertical"
      aria-label="Lățimea barei de file"
      aria-valuenow={props.width}
      aria-valuemin={SIDEBAR_MIN}
      aria-valuemax={props.max}
      tabindex={0}
      title="Trage pentru a redimensiona; dublu click revine la lățimea inițială"
      onPointerDown={(e) => {
        if (e.button !== 0) return;
        e.preventDefault();
        e.currentTarget.setPointerCapture(e.pointerId);
        // Pointer coordinates are visual pixels; widths are CSS px.
        startX = toCss(e.clientX);
        startWidth = props.width;
        setDragging(true);
      }}
      onPointerMove={(e) => {
        if (dragging()) apply(startWidth + toCss(e.clientX) - startX);
      }}
      onPointerUp={end}
      onLostPointerCapture={end}
      onDblClick={() => props.onCommit(0)}
      onKeyDown={onKeyDown}
    />
  );
}
