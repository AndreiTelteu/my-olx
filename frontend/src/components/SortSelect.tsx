import { For, Show, createSignal, onCleanup, onMount } from "solid-js";
import Icon from "./icons";

/**
 * SortSelect — the always-visible sort picker for the search chrome,
 * next to the category picker. It reuses the CategorySelect dropdown
 * design: a chip trigger, the glass menu, the sliding shared-element
 * highlight (.cat-sheen) and the selected-row check.
 *
 * The value is an olx.ro "search[order]" value (verified live on
 * 2026-12-02, read from the site's own "Sortează după" control):
 * empty/"relevance:desc" — Oferte pentru tine (site default, no key),
 * "created_at:desc" — Noi,
 * "filter_float_price:asc" — Ieftine,
 * "filter_float_price:desc" — Scumpe.
 */

export interface SortSelectProps {
  /** Current olx.ro sort value; "" is oferte pentru tine. */
  value: string;
  onChange: (sort: string) => void;
}

interface SortOption {
  id: string; // "" for the site default, keeping cache/history clean
  label: string;
}

const OPTIONS: SortOption[] = [
  { id: "", label: "Oferte pentru tine" },
  { id: "created_at:desc", label: "Noi" },
  { id: "filter_float_price:asc", label: "Ieftine" },
  { id: "filter_float_price:desc", label: "Scumpe" },
];

export default function SortSelect(props: SortSelectProps) {
  let rootRef: HTMLDivElement | undefined;
  let listRef: HTMLDivElement | undefined;
  let sheenRef: HTMLDivElement | undefined;

  const [open, setOpen] = createSignal(false);
  // Keyboard/hover highlight, by option id.
  const [hiKey, setHiKey] = createSignal("");

  const norm = (v: string) => (v === "relevance:desc" ? "" : v);
  const selected = () => norm(props.value ?? "");
  const selectedOption = () => OPTIONS.find((o) => o.id === selected()) ?? OPTIONS[0];

  // --- the sliding glass highlight (same gesture as the categories) ---

  const placeSheen = (animate: boolean) => {
    const list = listRef;
    const sheen = sheenRef;
    const idx = Math.max(
      0,
      OPTIONS.findIndex((o) => o.id === hiKey()),
    );
    const opt = list?.querySelectorAll<HTMLElement>(".cat-opt")[idx];
    if (!list || !sheen) return;
    if (!opt) {
      sheen.classList.remove("is-on");
      return;
    }
    if (!animate) sheen.classList.add("no-anim");
    sheen.style.top = `${opt.offsetTop}px`;
    sheen.style.height = `${opt.offsetHeight}px`;
    if (!animate) {
      void sheen.offsetWidth; // commit the jump before re-enabling
      sheen.classList.remove("no-anim");
    }
    sheen.classList.add("is-on");
  };

  const hover = (o: SortOption) => {
    if (o.id === hiKey()) return;
    setHiKey(o.id);
    placeSheen(true);
  };

  const moveHi = (delta: number) => {
    const idx = Math.max(0, OPTIONS.findIndex((o) => o.id === hiKey()));
    const next = (idx + delta + OPTIONS.length) % OPTIONS.length;
    setHiKey(OPTIONS[next].id);
    placeSheen(true);
    listRef
      ?.querySelectorAll<HTMLElement>(".cat-opt")
      [next]?.scrollIntoView({ block: "nearest" });
  };

  const choose = (o: SortOption) => {
    props.onChange(o.id);
    setOpen(false);
  };

  const openMenu = () => {
    setOpen(true);
    setHiKey(selected());
    // First paint places the highlight on the selected row, no slide.
    requestAnimationFrame(() => {
      setHiKey(selected());
      placeSheen(false);
    });
  };

  const closeMenu = () => setOpen(false);

  // Close on any click outside the picker.
  const onDocMouseDown = (e: MouseEvent) => {
    if (open() && rootRef && !rootRef.contains(e.target as Node)) closeMenu();
  };
  onMount(() => {
    document.addEventListener("mousedown", onDocMouseDown, true);
  });
  onCleanup(() => {
    document.removeEventListener("mousedown", onDocMouseDown, true);
  });

  return (
    <div class="cat-select sort-select" ref={rootRef}>
      <button
        type="button"
        class="chip cat-trigger glass glass-quiet"
        aria-haspopup="listbox"
        aria-expanded={open()}
        aria-label="Sortare"
        onClick={() => (open() ? closeMenu() : openMenu())}
        onKeyDown={(e) => {
          if (!open()) return;
          switch (e.key) {
            case "ArrowDown":
              e.preventDefault();
              moveHi(1);
              break;
            case "ArrowUp":
              e.preventDefault();
              moveHi(-1);
              break;
            case "Enter":
              e.preventDefault();
              choose(OPTIONS.find((o) => o.id === hiKey()) ?? selectedOption());
              break;
            case "Escape":
              e.preventDefault();
              closeMenu();
              break;
          }
        }}
      >
        <Icon name="sort" />
        <span class="cat-value">{selectedOption().label}</span>
        <Icon name="chevronDown" class="cat-chevron" />
      </button>

      <Show when={open()}>
        <div class="cat-menu glass" role="dialog" aria-label="Sortează după">
          <div class="sort-menu-head">
            <Icon name="sort" />
            <span>Sortează după:</span>
          </div>
          <div class="cat-list" role="listbox" aria-label="Opțiuni de sortare">
            <div class="cat-sheen" ref={sheenRef} aria-hidden="true" />
            <For each={OPTIONS}>
              {(o) => (
                <div
                  class="cat-opt"
                  role="option"
                  tabindex={-1}
                  aria-selected={o.id === selected()}
                  data-selected={o.id === selected()}
                  onMouseEnter={() => hover(o)}
                  onClick={() => choose(o)}
                >
                  <span class="cat-opt-name">
                    <span class="cat-opt-nub" />
                    {o.label}
                  </span>
                  <Show when={o.id === selected()}>
                    <Icon name="check" class="cat-opt-check" />
                  </Show>
                </div>
              )}
            </For>
          </div>
        </div>
      </Show>
    </div>
  );
}
