import { createEffect, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import type { JSX } from "solid-js";
import { activeTab, setActiveTab, shineTick, type TabId } from "../state";

/**
 * Glass tab bar — the centerpiece of the hybrid mock.
 *
 * ONE shared liquid-glass "pill" element is absolutely positioned inside the
 * tab strip and animated (translateX + width, CSS transitions) between the
 * measured positions of the tab buttons. Clicking a different tab moves the
 * glass treatment there; inactive tabs stay quiet translucent chips. The pill
 * carries the full liquid recipe (backdrop-filter blur+saturate+brightness,
 * masked gradient border, rim refraction, chromatic fringing) and fires a
 * one-shot shine sweep when it arrives at the new tab.
 *
 * Accessibility: ARIA tablist/tab/tabpanel roles with roving tabindex;
 * Arrow keys move focus + selection. prefers-reduced-motion removes the slide
 * and the sweep (instant swap, enforced in styles.css).
 */

const TABS: { id: TabId; label: string }[] = [
  { id: "acrylic", label: "Acrylic base" },
  { id: "liquid", label: "Liquid demo" },
  { id: "controls", label: "Controls" },
  { id: "about", label: "About" },
];

export default function TabShell(props: { panels: Record<TabId, JSX.Element> }) {
  let bar: HTMLDivElement | undefined;
  let pill: HTMLDivElement | undefined;
  const tabRefs: Partial<Record<TabId, HTMLButtonElement>> = {};

  // Counted so the alternating run-a/run-b classes restart the CSS animation
  // on every arrival (same trick as the previous puck's shine button).
  const [sweep, setSweep] = createSignal(0);

  /** Measure the active tab button and park the pill on it. */
  const place = (id: TabId) => {
    const btn = tabRefs[id];
    if (!btn || !pill || !bar) return;
    const br = bar.getBoundingClientRect();
    const tr = btn.getBoundingClientRect();
    pill.style.setProperty("--pill-x", `${tr.left - br.left}px`);
    pill.style.setProperty("--pill-w", `${tr.width}px`);
  };

  // Slide the pill whenever the active tab changes.
  createEffect(
    on(activeTab, (id) => {
      place(id);
      setSweep(sweep() + 1); // one-shot shine on arrival
    }),
  );

  // External replay request (Controls tab button).
  createEffect(on(shineTick, () => setSweep(sweep() + 1), { defer: true }));

  onMount(() => {
    // First placement must not slide from (0,0): start with transitions off.
    pill?.classList.add("tab-pill-still");
    place(activeTab());
    // Re-enable transitions after two frames, once the initial position painted.
    requestAnimationFrame(() => requestAnimationFrame(() => pill?.classList.remove("tab-pill-still")));

    // Keep the pill aligned when layout changes (resize, font load, zoom).
    const ro = new ResizeObserver(() => place(activeTab()));
    if (bar) ro.observe(bar);
    const onWinResize = () => place(activeTab());
    window.addEventListener("resize", onWinResize);
    onCleanup(() => {
      ro.disconnect();
      window.removeEventListener("resize", onWinResize);
    });
  });

  const onKey = (e: KeyboardEvent) => {
    const ids = TABS.map((t) => t.id);
    const idx = ids.indexOf(activeTab());
    let next: number;
    switch (e.key) {
      case "ArrowRight":
        next = (idx + 1) % ids.length;
        break;
      case "ArrowLeft":
        next = (idx + ids.length - 1) % ids.length;
        break;
      case "Home":
        next = 0;
        break;
      case "End":
        next = ids.length - 1;
        break;
      default:
        return;
    }
    e.preventDefault();
    const id = ids[next];
    setActiveTab(id);
    tabRefs[id]?.focus();
  };

  return (
    <>
      {/* Second titlebar row: the whole strip is a window drag surface; tabs
          and the pill opt out (pill is pointer-events:none anyway). */}
      <div
        ref={(el) => (bar = el)}
        class="tabbar"
        role="tablist"
        aria-label="Lab sections"
        onKeyDown={onKey}
      >
        <For each={TABS}>
          {(t) => (
            <button
              type="button"
              ref={(el) => (tabRefs[t.id] = el)}
              id={`tab-${t.id}`}
              role="tab"
              aria-selected={activeTab() === t.id}
              aria-controls={`panel-${t.id}`}
              tabindex={activeTab() === t.id ? 0 : -1}
              class="tab no-drag"
              classList={{ "is-active": activeTab() === t.id }}
              onClick={() => setActiveTab(t.id)}
            >
              {t.label}
            </button>
          )}
        </For>
        {/* The single shared glass pill; positioned via --pill-x/--pill-w. */}
        <div
          ref={pill}
          class="tab-pill no-drag"
          aria-hidden="true"
          style={{ "--wails-draggable": "no-drag" } as JSX.CSSProperties}
        >
          <span class="tab-pill-rim" aria-hidden="true" />
          <Show when={sweep() > 0}>
            <span
              class="tab-pill-shine"
              classList={{
                "run-a": sweep() % 2 === 1,
                "run-b": sweep() % 2 === 0,
              }}
            />
          </Show>
        </div>
      </div>

      <div class="tab-panels">
        <For each={TABS}>
          {(t) => (
            <Show when={activeTab() === t.id}>
              <div
                role="tabpanel"
                id={`panel-${t.id}`}
                aria-labelledby={`tab-${t.id}`}
                class="tab-panel"
              >
                {props.panels[t.id]}
              </div>
            </Show>
          )}
        </For>
      </div>
    </>
  );
}
