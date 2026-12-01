import { Show, type JSX } from "solid-js";
import Icon, { type IconName } from "./icons";

interface StateViewProps {
  icon: IconName;
  /** neutral: nothing wrong; warn: the site refused for now; error: failed. */
  tone?: "neutral" | "warn" | "error";
  title: string;
  /** Honest explanation, usually the core's own status copy. */
  body?: string;
  /** Recovery actions. */
  children?: JSX.Element;
}

/** A designed empty / refused / failed state with a recovery action. */
export default function StateView(props: StateViewProps) {
  return (
    <div
      class="state"
      data-tone={props.tone ?? "neutral"}
      role={props.tone === "warn" || props.tone === "error" ? "alert" : "status"}
    >
      <div class="state-mark">
        <Icon name={props.icon} size={24} />
      </div>
      <h2 class="state-title">{props.title}</h2>
      <Show when={props.body}>
        <p class="state-body">{props.body}</p>
      </Show>
      <Show when={props.children}>
        <div class="state-actions">{props.children}</div>
      </Show>
    </div>
  );
}
