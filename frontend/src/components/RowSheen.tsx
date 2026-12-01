import { onCleanup, onMount } from "solid-js";
import { toCss } from "../zoom";

/**
 * RowSheen — the one shared hover "glass" element for every result list
 * (search results and favorites). Instead of each `.result-row` painting
 * its own hover background/border, a single fixed element slides to the
 * hovered row: it fades in/out quickly and animates between rows.
 *
 * CSS side: `.row-sheen` in app.css (same glass recipe the rows used).
 */

/** Rows that carry the sheen: link rows (favorites) and plain rows
 * (search). Action-only rows (no link) keep the quiet cursor + hairline. */
const qualifies = (row: HTMLElement): boolean =>
  row.classList.contains("is-link") || !row.classList.contains("has-action");

let el: HTMLDivElement | null = null;
let target: HTMLElement | null = null;
let raf = 0;

/** Position the sheen over `target`; `animate` keeps the slide transition. */
const place = (animate: boolean) => {
  if (!el) return;
  if (!target || !target.isConnected) {
    hide();
    return;
  }
  const r = target.getBoundingClientRect();
  if (r.width === 0 && r.height === 0) {
    hide();
    return;
  }
  if (!animate) el.classList.add("no-anim");
  // The row rect is in visual pixels; the fixed sheen is positioned in
  // CSS px, so it is converted (a no-op at 100% zoom).
  const left = toCss(r.left);
  const top = toCss(r.top);
  const width = toCss(r.width);
  const height = toCss(r.height);
  el.style.left = `${left}px`;
  el.style.top = `${top}px`;
  el.style.width = `${width}px`;
  el.style.height = `${height}px`;
  // Clip to the list's viewport when the row is (partly) scrolled out,
  // the same way the tab pill is clipped to the tab list.
  const list = target.closest(".scroll-container") as HTMLElement | null;
  if (list) {
    const lr = list.getBoundingClientRect();
    const cutTop = Math.max(0, toCss(lr.top) - top);
    const cutBottom = Math.max(0, top + height - toCss(lr.bottom));
    el.style.clipPath =
      cutTop > 0.5 || cutBottom > 0.5
        ? `inset(${cutTop}px 0 ${cutBottom}px 0)`
        : "none";
  } else {
    el.style.clipPath = "none";
  }
  if (!animate) {
    void el.offsetWidth; // commit the jump before re-enabling transitions
    el.classList.remove("no-anim");
  }
};

const show = (row: HTMLElement) => {
  if (!el) return;
  if (row === target) return; // refired from within the same row
  const fresh = target === null;
  target = row;
  place(!fresh); // first appearance: jump in place, then fade in
  el.classList.add("is-on");
};

const hide = () => {
  target = null;
  el?.classList.remove("is-on");
};

export default function RowSheen() {
  onMount(() => {
    const onOver = (e: MouseEvent) => {
      const row = (e.target as HTMLElement | null)?.closest?.(
        ".result-row",
      ) as HTMLElement | null;
      if (row && qualifies(row)) show(row);
      else hide();
    };
    // Scrolling must keep the sheen glued to its row, without easing.
    const onScroll = () => {
      if (!target) return;
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(() => place(false));
    };
    const onResize = () => {
      if (target) place(false);
    };
    const onLeave = () => hide();

    document.addEventListener("mouseover", onOver, true);
    document.addEventListener("scroll", onScroll, true);
    window.addEventListener("resize", onResize);
    document.documentElement.addEventListener("mouseleave", onLeave);
    onCleanup(() => {
      cancelAnimationFrame(raf);
      document.removeEventListener("mouseover", onOver, true);
      document.removeEventListener("scroll", onScroll, true);
      window.removeEventListener("resize", onResize);
      document.documentElement.removeEventListener("mouseleave", onLeave);
      target = null;
    });
  });

  return <div class="row-sheen" aria-hidden="true" ref={(e) => (el = e)} />;
}
