import { Show } from "solid-js";

export interface TabShapeSize {
  /** Width of the tab button, up to the content panel. */
  width: number;
  /** Height of the tab button, without the concave corners. */
  height: number;
  /** Radius of both the rounded and the inverted corners. */
  radius: number;
}

/**
 * SVG path of a left-side tab joined to the panel on its right: rounded on
 * the left, with inverted (concave) corners above and below the junction.
 * The box is `height + 2 * radius` tall.
 */
function fillPath({ width: w, height: h, radius: r }: TabShapeSize): string {
  return [
    `M ${w} 0`,
    `A ${r} ${r} 0 0 1 ${w - r} ${r}`,
    `L ${r} ${r}`,
    `A ${r} ${r} 0 0 0 0 ${2 * r}`,
    `L 0 ${h}`,
    `A ${r} ${r} 0 0 0 ${r} ${h + r}`,
    `L ${w - r} ${h + r}`,
    `A ${r} ${r} 0 0 1 ${w} ${h + 2 * r}`,
    "Z",
  ].join(" ");
}

/** The same outline on pixel centres, left open towards the panel. */
function rimPath({ width: w, height: h, radius: r }: TabShapeSize): string {
  const c = r + 0.5;
  const top = r + 0.5;
  const bottom = r + h - 0.5;
  const end = w - 0.5;
  return [
    `M ${end} 0`,
    `A ${c} ${c} 0 0 1 ${end - c} ${top}`,
    `L ${c} ${top}`,
    `A ${r} ${r} 0 0 0 0.5 ${top + r}`,
    `L 0.5 ${bottom - r}`,
    `A ${r} ${r} 0 0 0 ${c} ${bottom}`,
    `L ${end - c} ${bottom}`,
    `A ${c} ${c} 0 0 1 ${end} ${h + 2 * r}`,
  ].join(" ");
}

/**
 * Liquid-glass material for the active tab. The glass runs up to the content
 * panel and stops there, with a hard edge.
 */
export default function TabShape(props: { size: TabShapeSize | null; sweep: number }) {
  return (
    <Show when={props.size}>
      {(size) => (
        <>
          <div class="tab-pill-fill" style={{ "clip-path": `path("${fillPath(size())}")` }}>
            <div class="tab-pill-glass">
              <Show when={props.sweep > 0}>
                <span
                  class="tab-pill-shine"
                  classList={{
                    "run-a": props.sweep % 2 === 1,
                    "run-b": props.sweep % 2 === 0,
                  }}
                />
              </Show>
            </div>
          </div>
          <svg
            class="tab-pill-rim"
            width={size().width}
            height={size().height + 2 * size().radius}
          >
            <defs>
              {/* Chromatic fringes of the glass, gone before the panel. */}
              <linearGradient id="tab-fringe-cool" x1="0" y1="0" x2="1" y2="0">
                <stop offset="0" stop-color="#78dcff" stop-opacity="0.32" />
                <stop offset="0.75" stop-color="#78dcff" stop-opacity="0" />
              </linearGradient>
              <linearGradient id="tab-fringe-warm" x1="0" y1="0" x2="1" y2="0">
                <stop offset="0" stop-color="#ff82dc" stop-opacity="0.22" />
                <stop offset="0.75" stop-color="#ff82dc" stop-opacity="0" />
              </linearGradient>
            </defs>
            <path d={rimPath(size())} stroke="url(#tab-fringe-cool)" transform="translate(1 1)" />
            <path d={rimPath(size())} stroke="url(#tab-fringe-warm)" transform="translate(1 -1)" />
            {/* Same colour as the sidebar seam, which it continues. */}
            <path d={rimPath(size())} style={{ stroke: "var(--tab-seam)" }} />
          </svg>
        </>
      )}
    </Show>
  );
}
