import { Show, type JSX } from "solid-js";

interface PanelProps {
  title: string;
  hint?: string;
  children: JSX.Element;
}

/** Glass panel: header + body + optional footnote hint. */
export default function Panel(props: PanelProps) {
  return (
    <section class="panel">
      <span class="panel-shine" aria-hidden="true" />
      <h2 class="panel-title">{props.title}</h2>
      <div class="panel-body">{props.children}</div>
      <Show when={props.hint}>
        <p class="panel-hint">{props.hint}</p>
      </Show>
    </section>
  );
}

/** Row of small key/value readouts. */
export function DataRow(props: { label: string; value: JSX.Element }) {
  return (
    <div class="data-row">
      <span class="data-label">{props.label}</span>
      <span class="data-value">{props.value}</span>
    </div>
  );
}
