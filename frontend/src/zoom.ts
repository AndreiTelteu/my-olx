import { createSignal } from "solid-js";

/**
 * The CSS zoom factor applied to the document root (1 = none).
 *
 * CSS zoom scales every rendered pixel: visual coordinates reported by
 * the browser (getBoundingClientRect, clientX/clientY) are in visual
 * pixels = CSS px * zoom, while layout values (clientWidth, offsetTop,
 * scrollTop, window.innerWidth) and CSS lengths stay in CSS px. Whenever
 * the two are mixed — placing a fixed element under the pointer, pill
 * math, drag deltas — the visual side must be divided with toCss().
 */
const [cssZoom, setCssZoom] = createSignal(1);
const toCss = (visual: number) => visual / cssZoom();
export { cssZoom, setCssZoom, toCss };
