import { For, Show, createEffect, createSignal, on, onCleanup, onMount } from "solid-js";
import Icon from "./icons";

/**
 * Pager for the results mode. When OLX publishes a total page count,
 * the numbers are shown as buttons and a liquid-glass chip (the same
 * material family as the tab rail's active pill) slides animated across
 * the numbers to the page just clicked; hovering a number highlights it
 * softly. When the total is unknown, the honest "Pagina X din ?" label
 * is kept instead.
 */

export interface PagerProps {
  pageCurrent: number;
  pageTotal: number;
  pageHasNext: boolean;
  goto: (n: number) => void;
}

/**
 * Which page numbers to show. Small lists in full; big ones windowed
 * around the current page, with gaps rendered as "…".
 */
function pageItems(current: number, total: number): (number | null)[] {
  const items = (from: number, to: number): number[] => {
    const a: number[] = [];
    for (let n = from; n <= to; n++) a.push(n);
    return a;
  };
  if (total <= 9) return items(1, total);
  if (current <= 4) return [...items(1, 5), null, total];
  if (current >= total - 3) return [1, null, ...items(total - 4, total)];
  return [1, null, current - 1, current, current + 1, null, total];
}

export default function Pager(props: PagerProps) {
  const unknown = () => props.pageTotal <= 0;
  const total = () => Math.max(1, props.pageTotal);
  const items = () =>
    props.pageCurrent > 0 ? pageItems(Math.min(props.pageCurrent, total()), total()) : [];

  // The chip follows a click immediately (pending), then the delivered
  // state reconciles it; if the navigation never lands, the chip stays
  // on the requested page and the honest status line tells the rest.
  const [pending, setPending] = createSignal(0);
  const active = () => pending() || props.pageCurrent;
  createEffect(
    on(
      () => props.pageCurrent,
      () => setPending(0),
    ),
  );

  // One shared glass chip, positioned over the active page button.
  // offsetLeft/offsetWidth are layout coordinates, so CSS zoom does not
  // skew them (same reasoning as the tab pill).
  let trackRef: HTMLDivElement | undefined;
  const refs = new Map<number, HTMLButtonElement>();
  const [pill, setPill] = createSignal<{ x: number; y: number; w: number; h: number } | null>(null);

  const place = () => {
    const btn = refs.get(active());
    if (!btn || !trackRef) {
      // Never blank the chip mid-flight: while the pages window shifts
      // under it, the target button can be momentarily detached (the
      // For rows swap first, refs settle after). Keeping the last
      // geometry lets the chip glide on and land once remeasured.
      return;
    }
    setPill({ x: btn.offsetLeft, y: btn.offsetTop, w: btn.offsetWidth, h: btn.offsetHeight });
  };

  createEffect(() => {
    // Track active page + window layout: any of these moves the chip.
    active();
    items();
    place();
  });

  onMount(() => {
    if (!trackRef) return;
    const track = trackRef;
    const ro = new ResizeObserver(() => place());
    const watch = () => {
      ro.disconnect();
      ro.observe(track);
      for (const el of track.querySelectorAll("button")) ro.observe(el);
      place();
    };
    watch();
    // The paged window (numbers + gaps) changes as pages load.
    const mo = new MutationObserver(watch);
    mo.observe(track, { childList: true });
    onCleanup(() => {
      ro.disconnect();
      mo.disconnect();
    });
  });

  const click = (n: number) => {
    if (n === active()) return;
    setPending(n);
    place();
    props.goto(n);
  };

  return (
    <nav class="pager glass glass-quiet" aria-label="Paginare">
      <button
        type="button"
        class="icon-btn"
        aria-label="Pagina anterioară"
        title="Pagina anterioară"
        onClick={() => props.goto(props.pageCurrent - 1)}
        disabled={props.pageCurrent <= 1}
      >
        <Icon name="chevronLeft" />
      </button>
      <Show
        when={!unknown()}
        fallback={
          <span class="pager-label" aria-live="polite">
            Pagina <b>{props.pageCurrent}</b> din ?
          </span>
        }
      >
        <div class="pager-pages" ref={trackRef} aria-live="polite">
          <div
            class="pager-pill"
            style={
              pill()
                ? {
                    transform: `translate(${pill()!.x}px, ${pill()!.y}px)`,
                    width: `${pill()!.w}px`,
                    height: `${pill()!.h}px`,
                  }
                : { opacity: "0" }
            }
          />
          <For each={items()}>
            {(it) => (
              <Show when={it !== null} fallback={<span class="pager-gap">…</span>}>
                <button
                  type="button"
                  class="pager-page"
                  classList={{ "is-active": it === props.pageCurrent }}
                  aria-label={`Pagina ${it}`}
                  aria-current={it === props.pageCurrent ? "page" : undefined}
                  ref={(el) => refs.set(it!, el)}
                  onClick={() => click(it!)}
                >
                  {it}
                </button>
              </Show>
            )}
          </For>
        </div>
      </Show>
      <span class="pager-total" aria-hidden="true">
        din {total()}
      </span>
      <button
        type="button"
        class="icon-btn"
        aria-label="Pagina următoare"
        title="Pagina următoare"
        onClick={() => props.goto(props.pageCurrent + 1)}
        disabled={!props.pageHasNext}
      >
        <Icon name="chevronRight" />
      </button>
    </nav>
  );
}
