import { Show, type JSX } from "solid-js";
import type { ListingSummary } from "../../bindings/olxnative/internal/olx/models/models";
import Icon from "./icons";
import SafeImg from "./SafeImg";

interface ResultRowProps {
  listing: ListingSummary;
  /** Event handlers / attributes for an interactive row. */
  rowProps?: JSX.HTMLAttributes<HTMLDivElement>;
  /** Trailing control (favorites: remove). */
  action?: () => JSX.Element;
}

/** One result: thumb, two-line title with quiet meta, right-aligned price. */
export default function ResultRow(props: ResultRowProps) {
  const l = () => props.listing;
  return (
    <div class="result-row" classList={{ "has-action": props.action !== undefined }} {...props.rowProps}>
      <div class="result-thumb">
        <SafeImg
          src={l().ImageURL}
          lazy
          fallback={
            <div class="result-thumb-placeholder">
              <Icon name="image" size={20} />
            </div>
          }
        />
      </div>
      <div class="result-body">
        <div class="result-title">
          {l().Title}
          <Show when={l().Promoted}>
            <span class="badge">Promovat</span>
          </Show>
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
      {props.action?.()}
    </div>
  );
}
