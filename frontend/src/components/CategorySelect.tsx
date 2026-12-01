import { For, Show, createEffect, createMemo, createSignal, onCleanup, onMount } from "solid-js";
import Icon from "./icons";
import { categories, catsState, ensureCategories, forceCategories } from "../categories";
import type { CategoryInfo } from "../../bindings/olxnative/internal/olx/models/models";

/**
 * CategorySelect — the always-visible category picker for the search
 * chrome. Replaces the plain <select>: type a fragment of the
 * category's name, fuzzy matching finds it, and the glass highlight
 * slides from option to option on hover, the same shared-element
 * gesture the result rows (RowSheen) and the tab pill use.
 *
 * The tree renders collapsed (roots only, chevron per expandable
 * category); while typing, collapse is ignored and every fuzzy match
 * is listed flat, best matches first.
 *
 * The value is the category's slug chain ("imobiliare",
 * "auto-masini-moto-ambarcatiuni/autoturisme"), exactly what the old
 * <select> fed TabService.SetCategory.
 */

export interface CategorySelectProps {
  /** Slug chain of the selected category, "" for "Toate". */
  value: string;
  /** Page-local tree (current search page); the global tree is the fallback. */
  categories: CategoryInfo[] | undefined;
  onChange: (categoryID: string) => void;
}

// Diacritic-insensitive fold so "ambarcatiuni" finds "ambarcațiuni".
const fold = (s: string): string =>
  s
    .toLowerCase()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/ș/g, "s")
    .replace(/ă/g, "a")
    .replace(/â/g, "a")
    .replace(/î/g, "i")
    .replace(/ț/g, "t");

/** Fuzzy subsequence score; -1 means "no match". Exact substrings,
 * word starts and tighter matches win; earlier hits break ties. */
function fuzzyScore(needle: string, haystack: string): number {
  if (!needle) return 0;
  const idx = haystack.indexOf(needle);
  if (idx >= 0) {
    // Full substring: earlier and word-initial positions score best.
    const wordStart = idx === 0 || /[\s,/»-]/.test(haystack[idx - 1]);
    return 1000 - idx * 2 - (wordStart ? 0 : 40);
  }
  let score = 0;
  let hi = 0;
  for (const ch of needle) {
    const found = haystack.indexOf(ch, hi);
    if (found < 0) return -1;
    score += Math.min(found - hi, 12); // gaps cost
    hi = found + 1;
  }
  return 500 - score;
}

interface CatOption {
  id: number;
  name: string;
  path: string; // ancestor display names, " › " joined ("" for roots)
  chain: string; // slug chain sent to SetCategory
  depth: number;
  hasChildren: boolean;
  /** Stable highlight key (ids are unique across the tree). */
  key: string;
}

const PAGE = 120; // options rendered initially, extended on scroll
const TOATE_KEY = "0";

export default function CategorySelect(props: CategorySelectProps) {
  let rootRef: HTMLDivElement | undefined;
  let inputRef: HTMLInputElement | undefined;
  let listRef: HTMLDivElement | undefined;
  let sheenRef: HTMLDivElement | undefined;

  const [open, setOpen] = createSignal(false);
  const [query, setQuery] = createSignal("");
  const [shown, setShown] = createSignal(PAGE);
  // The expanded category ids; the tree renders collapsed, so the
  // default is an empty set (rebuilt fresh on every menu open).
  const [expanded, setExpanded] = createSignal<ReadonlySet<number>>(new Set());
  // Keyboard/hover highlight, by option key (index shifts when the
  // tree expands, the key does not).
  const [hiKey, setHiKey] = createSignal(TOATE_KEY);

  // The tree: the current page's own copy first, the shared tree as the
  // fallback that keeps the picker populated on a fresh tab.
  const tree = createMemo<CategoryInfo[]>(() => {
    if (props.categories && props.categories.length > 0) return props.categories;
    return categories();
  });

  const byId = createMemo(() => {
    const m = new Map<number, CategoryInfo>();
    for (const c of tree()) m.set(c.ID, c);
    return m;
  });

  // Slug chain of one node, walking ParentID up the tree (same rule
  // the old <select> used, so SetCategory keeps its exact input).
  const chainOf = (c: CategoryInfo): string => {
    const by = byId();
    if (!by.has(c.ID)) return "";
    const segs: string[] = [];
    let cur: CategoryInfo | undefined = c;
    for (let depth = 0; depth < 8 && cur; depth++) {
      segs.unshift(cur.Slug);
      if (cur.ParentID === 0) break;
      const parent = by.get(cur.ParentID);
      if (!parent || parent.ID === cur.ID) return "";
      cur = parent;
    }
    return segs.join("/");
  };

  // Display path of one node ("Imobiliare › Apartamente - Garsoniere").
  const pathOf = (c: CategoryInfo): string => {
    const by = byId();
    const path: string[] = [];
    let cur = c;
    for (let d = 0; d < 8 && cur; d++) {
      if (cur.ParentID === 0) break;
      const parent = by.get(cur.ParentID);
      if (!parent || parent.ID === cur.ID) break;
      path.unshift(parent.Name);
      cur = parent;
    }
    return path.join(" › ");
  };

  const makeOption = (c: CategoryInfo, depth: number, hasChildren: boolean): CatOption => ({
    id: c.ID,
    name: c.Name,
    path: pathOf(c),
    chain: chainOf(c),
    depth,
    hasChildren,
    key: String(c.ID),
  });

  // Flat option list ("Toate" first), the source for fuzzy scoring and
  // for the children map.
  const flatAll = createMemo<CatOption[]>(() => {
    const by = byId();
    const all = tree();
    const children = new Map<number, CategoryInfo[]>();
    for (const c of all) {
      // Orphans (tree breaks) fall back to root level.
      const pid = c.ParentID !== 0 && by.has(c.ParentID) ? c.ParentID : 0;
      const list = children.get(pid);
      if (list) list.push(c);
      else children.set(pid, [c]);
    }
    const hasKids = (c: CategoryInfo): boolean => (children.get(c.ID)?.length ?? 0) > 0;
    const out: CatOption[] = [
      { id: 0, name: "Toate categoriile", path: "", chain: "", depth: 0, hasChildren: false, key: TOATE_KEY },
    ];
    const push = (c: CategoryInfo, depth: number) => {
      out.push(makeOption(c, depth, hasKids(c)));
      for (const child of children.get(c.ID) ?? []) push(child, depth + 1);
    };
    for (const root of children.get(0) ?? []) push(root, 0);
    return out;
  });

  // id -> parent id (0 for roots/orphans), for the tree keyboard moves.
  const parentOf = createMemo(() => {
    const by = byId();
    const m = new Map<number, number>();
    for (const c of tree()) {
      m.set(c.ID, c.ParentID !== 0 && by.has(c.ParentID) ? c.ParentID : 0);
    }
    return m;
  });

  const childrenMap = createMemo(() => {
    const by = byId();
    const children = new Map<number, CategoryInfo[]>();
    for (const c of tree()) {
      const pid = c.ParentID !== 0 && by.has(c.ParentID) ? c.ParentID : 0;
      const list = children.get(pid);
      if (list) list.push(c);
      else children.set(pid, [c]);
    }
    return children;
  });

  const querying = () => query().trim() !== "";

  // What the listbox shows: while typing, collapse is ignored and the
  // fuzzy matches are listed flat, best first; otherwise the collapsed
  // tree with the expanded branches walked open.
  const rendered = createMemo<CatOption[]>(() => {
    const opts = flatAll();
    const q = fold(query().trim());
    if (q) {
      const scored: { o: CatOption; s: number }[] = [];
      for (const o of opts) {
        const sName = fuzzyScore(q, fold(o.name));
        const sPath = o.path ? fuzzyScore(q, fold(o.path)) : -1;
        const s = Math.max(sName, sPath * 0.9);
        if (s >= 0) scored.push({ o, s });
      }
      scored.sort((a, b) => b.s - a.s || a.o.name.localeCompare(b.o.name));
      return scored.map((x) => x.o);
    }
    const openSet = expanded();
    const children = childrenMap();
    const out: CatOption[] = [opts[0]];
    const walk = (id: number, depth: number) => {
      for (const c of children.get(id) ?? []) {
        out.push(makeOption(c, depth, (children.get(c.ID)?.length ?? 0) > 0));
        if (openSet.has(c.ID)) walk(c.ID, depth + 1);
      }
    };
    walk(0, 0);
    return out;
  });

  const visible = createMemo(() => rendered().slice(0, shown()));
  const hiIdx = () => {
    const i = visible().findIndex((o) => o.key === hiKey());
    return i >= 0 ? i : 0;
  };

  const selectedChain = () => props.value ?? "";
  const selectedOption = createMemo(() => flatAll().find((o) => o.chain === selectedChain()));
  const triggerLabel = () => selectedOption()?.name ?? "Toate categoriile";

  // --- the sliding glass highlight -----------------------------------

  const placeSheen = (animate: boolean) => {
    const list = listRef;
    const sheen = sheenRef;
    const opt = list?.querySelectorAll<HTMLElement>(".cat-opt")[hiIdx()];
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

  const hoverOption = (o: CatOption) => {
    if (o.key === hiKey()) return;
    setHiKey(o.key);
    placeSheen(true);
  };

  // Keyboard navigation keeps the highlight glued to the list.
  const moveHi = (delta: number) => {
    const list = visible();
    if (list.length === 0) return;
    const next = (hiIdx() + delta + list.length) % list.length;
    setHiKey(list[next].key);
    placeSheen(true);
    listRef
      ?.querySelectorAll<HTMLElement>(".cat-opt")
      [next]?.scrollIntoView({ block: "nearest" });
  };

  /** Move the highlight to the option with this key and keep it in view. */
  const focusKey = (key: string) => {
    setHiKey(key);
    placeSheen(true);
    const i = visible().findIndex((o) => o.key === key);
    listRef
      ?.querySelectorAll<HTMLElement>(".cat-opt")
      [i]?.scrollIntoView({ block: "nearest" });
  };

  const toggleBranch = (o: CatOption) => {
    if (!o.hasChildren || querying()) return;
    const openSet = new Set<number>(expanded());
    if (openSet.has(o.id)) openSet.delete(o.id);
    else openSet.add(o.id);
    setExpanded(openSet);
    // The toggled row keeps the highlight; the sheen repositions
    // without sliding once the branch renders.
    setHiKey(o.key);
  };

  const choose = (o: CatOption | undefined) => {
    if (!o) return;
    props.onChange(o.chain);
    setOpen(false);
  };

  const openMenu = () => {
    setOpen(true);
    setQuery("");
    setExpanded(new Set<number>()); // every branch starts collapsed
    void ensureCategories();
    // First paint places the highlight on the selected row, no slide.
    requestAnimationFrame(() => {
      const sel = visible().find((o) => o.chain === selectedChain());
      setHiKey(sel?.key ?? TOATE_KEY);
      placeSheen(false);
      inputRef?.focus();
    });
  };

  const closeMenu = () => {
    setOpen(false);
    inputRef?.blur();
  };

  // Close on any click outside the picker.
  const onDocMouseDown = (e: MouseEvent) => {
    if (open() && rootRef && !rootRef.contains(e.target as Node)) closeMenu();
  };
  onMount(() => {
    document.addEventListener("mousedown", onDocMouseDown, true);
    void ensureCategories();
  });
  onCleanup(() => {
    document.removeEventListener("mousedown", onDocMouseDown, true);
  });

  // Filtering resets the visible window and the highlight.
  createEffect(() => {
    query();
    setShown(PAGE);
    setHiKey(TOATE_KEY);
  });
  // The rendered list may change under an open menu (tree arrives
  // late, branch toggled, filter typed): re-place the highlight
  // without sliding when that happens.
  createEffect(() => {
    rendered();
    shown();
    if (open()) requestAnimationFrame(() => placeSheen(false));
  });

  const onInputKeyDown = (e: KeyboardEvent) => {
    switch (e.key) {
      case "ArrowDown":
        e.preventDefault();
        moveHi(1);
        break;
      case "ArrowUp":
        e.preventDefault();
        moveHi(-1);
        break;
      case "ArrowRight": {
        // Tree walk (collapsed tree only; search mode is flat):
        // collapsed branch -> expand; expanded branch -> first child.
        e.preventDefault();
        const o = visible()[hiIdx()];
        if (!o || querying()) break;
        if (o.hasChildren && !expanded().has(o.id)) {
          toggleBranch(o);
        } else if (o.hasChildren) {
          const child = visible()[hiIdx() + 1];
          if (child && parentOf().get(child.id) === o.id) focusKey(child.key);
        }
        break;
      }
      case "ArrowLeft": {
        // Expanded branch -> collapse (stay); leaf or collapsed branch
        // -> step up to the parent.
        e.preventDefault();
        const o = visible()[hiIdx()];
        if (!o || querying()) break;
        if (o.hasChildren && expanded().has(o.id)) {
          toggleBranch(o);
        } else {
          const pid = parentOf().get(o.id);
          if (pid) {
            const parent = visible().find((x) => x.id === pid);
            if (parent) focusKey(parent.key);
          }
        }
        break;
      }
      case "Enter": {
        e.preventDefault();
        choose(visible()[hiIdx()]);
        break;
      }
      case "Escape":
        e.preventDefault();
        closeMenu();
        break;
    }
  };

  const onListScroll = () => {
    const list = listRef;
    if (!list) return;
    if (list.scrollTop + list.clientHeight >= list.scrollHeight - 24) {
      setShown((n) => Math.min(n + PAGE, rendered().length));
    }
  };

  const state = () => catsState();

  return (
    <div class="cat-select" ref={rootRef}>
      <button
        type="button"
        class="chip cat-trigger glass glass-quiet"
        aria-haspopup="listbox"
        aria-expanded={open()}
        aria-label="Categorie"
        onClick={() => (open() ? closeMenu() : openMenu())}
      >
        <Icon name="layers" />
        <span class="cat-value" classList={{ "is-placeholder": !selectedOption() }}>
          {triggerLabel()}
        </span>
        <Icon name="chevronDown" class="cat-chevron" />
      </button>

      <Show when={open()}>
        <div class="cat-menu glass" role="dialog" aria-label="Alege categoria">
          <div class="cat-search">
            <Icon name="search" />
            <input
              ref={inputRef}
              type="text"
              role="combobox"
              aria-expanded="true"
              aria-controls="cat-listbox"
              placeholder="Caută categoria…"
              value={query()}
              onInput={(e) => setQuery((e.currentTarget as HTMLInputElement).value)}
              onKeyDown={onInputKeyDown}
            />
          </div>
          <div class="cat-list" ref={listRef} onScroll={onListScroll} id="cat-listbox" role="listbox" aria-label="Categorii">
            <div class="cat-sheen" ref={sheenRef} aria-hidden="true" />
            <For each={visible()}>
              {(o) => (
                <div
                  class="cat-opt"
                  style={{ "padding-left": `${10 + o.depth * 16}px` }}
                  role="option"
                  tabindex={-1}
                  aria-selected={o.chain === selectedChain()}
                  data-selected={o.chain === selectedChain()}
                  aria-expanded={o.hasChildren && !querying() ? expanded().has(o.id) : undefined}
                  onMouseEnter={() => hoverOption(o)}
                  onClick={() => choose(o)}
                >
                  <span class="cat-opt-name">
                    <Show
                      when={o.hasChildren && !querying()}
                      fallback={o.depth > 0 ? <span class="cat-opt-twig" /> : <span class="cat-opt-nub" />}
                    >
                      <span
                        class="cat-arrow"
                        classList={{ "is-open": expanded().has(o.id) }}
                        role="button"
                        tabindex={-1}
                        aria-label={expanded().has(o.id) ? "Închide ramura" : "Deschide ramura"}
                        onClick={(e) => {
                          e.stopPropagation();
                          toggleBranch(o);
                        }}
                      >
                        <Icon name="chevronRight" size={16} />
                      </span>
                    </Show>
                    {o.name}
                  </span>
                  <Show when={o.path}>
                    <span class="cat-opt-path">{o.path}</span>
                  </Show>
                  <Show when={o.chain === selectedChain()}>
                    <Icon name="check" class="cat-opt-check" />
                  </Show>
                </div>
              )}
            </For>
            <Show when={rendered().length === 0}>
              <div class="cat-note">Nicio categorie pentru „{query()}”.</div>
            </Show>
            <Show when={rendered().length > shown()}>
              <div class="cat-note">Mai sunt {rendered().length - shown()} categorii — continuă să tastezi.</div>
            </Show>
          </div>
          <Show when={state() === "loading"}>
            <div class="cat-foot">
              <span class="spinner" /> Se încarcă arborele de categorii…
            </div>
          </Show>
          <Show when={state() === "error" && tree().length === 0}>
            <div class="cat-foot cat-foot-err">
              <Icon name="alert" />
              <span>Nu am putut încărca categoriile.</span>
              <button type="button" class="cat-retry" onClick={forceCategories}>
                Încearcă din nou
              </button>
            </div>
          </Show>
        </div>
      </Show>
    </div>
  );
}
