import { For, createSignal, onMount } from "solid-js";
import Icon, { type IconName } from "./icons";
import Shine from "./Shine";

export interface MenuItem {
  label: string;
  icon: IconName;
  onSelect: () => void;
}

/**
 * Glass context menu. Opens with the rail's shine sweep, keeps itself inside
 * the viewport, moves focus into the list and supports arrow keys.
 */
export default function ContextMenu(props: { x: number; y: number; items: MenuItem[]; label: string }) {
  let ref: HTMLDivElement | undefined;
  const [pos, setPos] = createSignal({ x: props.x, y: props.y });

  onMount(() => {
    if (!ref) return;
    const r = ref.getBoundingClientRect();
    setPos({
      x: Math.max(8, Math.min(props.x, window.innerWidth - r.width - 8)),
      y: Math.max(8, Math.min(props.y, window.innerHeight - r.height - 8)),
    });
    ref.querySelector<HTMLButtonElement>("button")?.focus();
  });

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    e.preventDefault();
    const btns = Array.from(ref?.querySelectorAll<HTMLButtonElement>("button") ?? []);
    const i = btns.indexOf(document.activeElement as HTMLButtonElement);
    const step = e.key === "ArrowDown" ? 1 : -1;
    btns[(i + step + btns.length) % btns.length]?.focus();
  };

  return (
    <div
      ref={(el) => (ref = el)}
      class="ctx-menu glass"
      role="menu"
      aria-label={props.label}
      style={{ top: `${pos().y}px`, left: `${pos().x}px` }}
      onKeyDown={onKeyDown}
      onContextMenu={(e) => e.preventDefault()}
    >
      <For each={props.items}>
        {(it) => (
          <button type="button" role="menuitem" onClick={() => it.onSelect()}>
            <Icon name={it.icon} size={16} />
            <span>{it.label}</span>
          </button>
        )}
      </For>
      <Shine n={1} />
    </div>
  );
}
