import { Show, type JSX } from "solid-js";
import type { ListingSummary } from "../../bindings/olxnative/internal/olx/models/models";
import type { PricePoint } from "../../bindings/olxnative/internal/appcore/models";
import Icon from "./icons";
import SafeImg from "./SafeImg";
import PriceChart from "./PriceChart";

interface ResultRowProps {
  listing: ListingSummary;
  /** Event handlers / attributes for an interactive row. */
  rowProps?: JSX.HTMLAttributes<HTMLDivElement>;
  /** Extra badge next to the row's own (e.g. the favorites source). */
  badge?: JSX.Element;
  /** Thumbnail override: when present it replaces the plain <img> that
   * would load the CDN URL directly (favorites rows use it to load
   * through the app's disk-cached image service instead). */
  thumb?: JSX.Element;
  /** Recorded price history; with two or more points the row gets a
   * chart column on the right of the current values, otherwise the
   * row renders exactly as before (zero-width history column). */
  priceHistory?: PricePoint[] | null;
  /** Trailing control (favorites: remove). */
  action?: () => JSX.Element;
  /** Marks the row itself as a link (pointer cursor + search-list hover
   * sheen) even when it carries a trailing action control. */
  interactive?: boolean;
}

/** One result: thumb, two-line title with quiet meta, right-aligned price. */
export default function ResultRow(props: ResultRowProps) {
  const l = () => props.listing;
  const chart = () => (props.priceHistory ?? []).filter((p) => p.price > 0);
  const hasHistory = () => chart().length >= 2;
  return (
    <div
      class="result-row"
      classList={{
        "has-action": props.action !== undefined,
        "has-history": hasHistory(),
        "is-link": props.interactive,
      }}
      {...props.rowProps}
    >
      <div class="result-thumb">
        <Show when={props.thumb !== undefined} fallback={
          <SafeImg
            src={l().ImageURL}
            lazy
            fallback={
              <div class="result-thumb-placeholder">
                <Icon name="image" size={20} />
              </div>
            }
          />
        }>
          {props.thumb}
        </Show>
      </div>
      <div class="result-body">
        <div class="result-title">
          {l().Title}
          <Show when={l().Promoted}>
            <span class="badge">Promovat</span>
          </Show>
          {props.badge}
        </div>
        <div class="result-meta">
          <span>{l().Location}</span>
          <Show when={l().PublishedAt}>
            <span> · {l().PublishedAt}</span>
          </Show>
        </div>
      </div>
      <div class="result-price">
        <div class="price">{l().PriceDisplay}</div>
        <Show when={l().PriceNegotiable}>
          <div class="price-neg">Negociabil</div>
        </Show>
      </div>
      <Show when={hasHistory()}>
        <div class="result-history">
          <PriceChart points={chart()} />
        </div>
      </Show>
      {props.action?.()}
    </div>
  );
}
