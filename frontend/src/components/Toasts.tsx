import { For, createSignal } from "solid-js";
import Icon from "./icons";

export type ToastKind = "info" | "success" | "error";
interface ToastItem {
  id: number;
  kind: ToastKind;
  text: string;
}

const [items, setItems] = createSignal<ToastItem[]>([]);
let nextId = 1;

/** Show a transient message. Errors stay a little longer. */
export function toast(text: string, kind: ToastKind = "info"): void {
  const id = nextId++;
  setItems((l) => [...l.slice(-3), { id, kind, text }]);
  setTimeout(() => setItems((l) => l.filter((t) => t.id !== id)), kind === "error" ? 6000 : 3500);
}

export default function Toasts() {
  return (
    <div class="toasts">
      <For each={items()}>
        {(t) => (
          <div class="toast glass" data-kind={t.kind} role={t.kind === "error" ? "alert" : "status"}>
            <Icon name={t.kind === "error" ? "alert" : t.kind === "success" ? "check" : "info"} size={16} />
            <span class="toast-text">{t.text}</span>
          </div>
        )}
      </For>
    </div>
  );
}
