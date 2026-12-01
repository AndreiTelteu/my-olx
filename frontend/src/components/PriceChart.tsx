import { For, Show, createMemo } from "solid-js";
import type { PricePoint } from "../../bindings/olxnative/internal/appcore/models";

interface PriceChartProps {
  points: PricePoint[];
}

const W = 168;
const H = 90;
const PAD_X = 3;
const PAD_Y = 16;

const fmt = (v: number) =>
  new Intl.NumberFormat("ro-RO", { maximumFractionDigits: 0 }).format(v);
const when = (at: string | undefined) => {
  if (!at) return "";
  const d = new Date(at);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleDateString("ro-RO", { day: "numeric", month: "short" });
};

interface ChartGeo {
  xy: { x: number; y: number; p: PricePoint }[];
  line: string;
  area: string;
  min: number;
  max: number;
  flat: boolean;
  lo: { x: number; y: number };
  hi: { x: number; y: number };
}

/** The favorites price-history sparkline: one line, its soft area and
 * the min/max anchors. Points come from the core's recorded snapshots
 * (only ads with at least two recorded prices get a chart). */
export default function PriceChart(props: PriceChartProps) {
  const geo = createMemo<ChartGeo | null>(() => {
    const pts = props.points;
    if (pts.length < 2) return null;
    const prices = pts.map((p) => p.price).filter((p) => p > 0);
    if (prices.length < 2) return null;
    const min = Math.min(...prices);
    const max = Math.max(...prices);
    const span = max - min || 1;
    const innerW = W - 2 * PAD_X;
    const innerH = H - 2 * PAD_Y;
    const xy = pts.map((p, i) => ({
      x: PAD_X + (i * innerW) / (pts.length - 1),
      y: PAD_Y + (1 - (p.price - min) / span) * innerH,
      p,
    }));
    const line = xy
      .map((q, i) => `${i === 0 ? "M" : "L"}${q.x.toFixed(1)} ${q.y.toFixed(1)}`)
      .join(" ");
    const last = xy[xy.length - 1];
    const area = `${line} L${last.x.toFixed(1)} ${H - 2} L${xy[0].x.toFixed(1)} ${H - 2} Z`;
    const lo = xy.reduce((a, b) => (b.y > a.y ? b : a));
    const hi = xy.reduce((a, b) => (b.y < a.y ? b : a));
    return { xy, line, area, min, max, flat: min === max, lo, hi };
  });

  return (
    <div class="price-chart" title="Istoric de preț înregistrat de aplicație">
      <Show when={geo()}>
        {(g) => (
          <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label="Grafic istoric de preț">
            <defs>
              <linearGradient id="price-chart-fill" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stop-color="var(--accent)" stop-opacity="0.35" />
                <stop offset="100%" stop-color="var(--accent)" stop-opacity="0.02" />
              </linearGradient>
            </defs>
            <path d={g().area} fill="url(#price-chart-fill)" stroke="none" />
            <path
              d={g().line}
              fill="none"
              stroke="var(--accent)"
              stroke-width="1.8"
              stroke-linejoin="round"
              stroke-linecap="round"
            />
            <For each={g().xy}>
              {(q) => (
                <circle cx={q.x} cy={q.y} r="2.6" class="price-chart-dot">
                  <title>{`${when(q.p.at)} — ${fmt(q.p.price)}`}</title>
                </circle>
              )}
            </For>
            <Show
              when={!g().flat}
              fallback={
                <text x={W - 4} y={g().hi.y - 5} text-anchor="end" class="price-chart-label">
                  {fmt(g().min)}
                </text>
              }
            >
              <text
                x={g().lo.x < W / 2 ? W - 4 : 4}
                y={g().lo.y + 11}
                text-anchor={g().lo.x < W / 2 ? "end" : "start"}
                class="price-chart-label"
              >
                {fmt(g().min)}
              </text>
              <text
                x={g().hi.x < W / 2 ? W - 4 : 4}
                y={g().hi.y - 5}
                text-anchor={g().hi.x < W / 2 ? "end" : "start"}
                class="price-chart-label"
              >
                {fmt(g().max)}
              </text>
            </Show>
          </svg>
        )}
      </Show>
      <Show when={geo()}>
        <div class="price-chart-when">
          {when(props.points[0]?.at)} → {when(props.points[props.points.length - 1]?.at)}
        </div>
      </Show>
    </div>
  );
}
