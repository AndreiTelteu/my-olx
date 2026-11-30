import { For, Show, createEffect, createSignal, on, onCleanup, onMount } from "solid-js";
import { Events } from "@wailsio/runtime";
import Titlebar from "./components/Titlebar";
import TabShape, { type TabShapeSize } from "./components/TabShape";
import { createTabReorder } from "./tabReorder";
import SidebarResizer, { SIDEBAR_DEFAULT, SIDEBAR_MIN, sidebarLimit } from "./components/SidebarResizer";
import * as TabService from "../bindings/olxnative/cmd/olx-native/tabservice";
import { tabs, setTabs, activeTabId, setActiveTabId, pages, setPages, upsertPage } from "./state";
import type { TabSnapshot, PageState } from "../bindings/olxnative/internal/appcore/models";
import type { ListingSummary } from "../bindings/olxnative/internal/olx/models/models";
import type { ListingDetail } from "../bindings/olxnative/internal/olx/models/models";
import type { CategoryInfo } from "../bindings/olxnative/internal/olx/models/models";

const LiquidFilter = () => (
  <svg class="lg-defs" aria-hidden="true">
    <filter
      id="liquid"
      x="-20%"
      y="-20%"
      width="140%"
      height="140%"
      color-interpolation-filters="sRGB"
    >
      <feTurbulence
        type="fractalNoise"
        baseFrequency="0.009 0.014"
        numOctaves="2"
        seed="7"
        result="noise"
      />
      <feGaussianBlur in="noise" stdDeviation="2" result="soft" />
      <feDisplacementMap
        in="SourceGraphic"
        in2="soft"
        scale="34"
        xChannelSelector="R"
        yChannelSelector="G"
      />
    </filter>
  </svg>
);

export default function App() {
  // Shared liquid-glass tab shape, measured from the active tab inside the sidebar.
  let tabBarRef: HTMLDivElement | undefined;
  let tabPillRef: HTMLDivElement | undefined;
  let tabListRef: HTMLDivElement | undefined;
  const tabButtonRefs = new Map<string, HTMLButtonElement>();
  const [shapeSize, setShapeSize] = createSignal<TabShapeSize | null>(null);
  const [sweep, setSweep] = createSignal(0);

  // The chosen width is kept as is; a small window only narrows what is shown.
  const [chosenWidth, setChosenWidth] = createSignal(0); // 0 = default
  const [windowWidth, setWindowWidth] = createSignal(window.innerWidth);
  const sidebarWidth = () =>
    Math.min(
      Math.max(chosenWidth() || SIDEBAR_DEFAULT, SIDEBAR_MIN),
      sidebarLimit(windowWidth()),
    );
  const commitSidebarWidth = (width: number) => {
    setChosenWidth(width);
    void TabService.SetSidebarWidth(width);
  };

  const placePill = (id: string) => {
    const btn = tabButtonRefs.get(id);
    if (!btn || !tabPillRef || !tabBarRef) return;
    const br = tabBarRef.getBoundingClientRect();
    const now = btn.getBoundingClientRect();
    const sliding = new DOMMatrixReadOnly(getComputedStyle(btn).transform).m42;
    const tr = new DOMRect(now.x, now.y - sliding + reorder.shiftOf(id), now.width, now.height);
    tabPillRef.style.setProperty("--pill-x", `${tr.left - br.left}px`);
    tabPillRef.style.setProperty("--pill-y", `${tr.top - br.top}px`);
    tabPillRef.style.setProperty("--pill-w", `${tr.width}px`);
    tabPillRef.style.setProperty("--pill-h", `${tr.height}px`);
    const radius = parseFloat(getComputedStyle(tabPillRef).getPropertyValue("--tab-radius")) || 0;
    setShapeSize({ width: tr.width, height: tr.height, radius });
    // The shape lives outside the scrolling list, so clip it to the list's
    // visible area when its tab is (partly) scrolled out of view. No clip
    // otherwise: a clipped ancestor narrows what backdrop-filter can see.
    const lr = tabListRef?.contains(btn) ? tabListRef.getBoundingClientRect() : undefined;
    const cutTop = lr ? lr.top - (tr.top - radius) : 0;
    const cutBottom = lr ? tr.bottom + radius - lr.bottom : 0;
    tabPillRef.style.clipPath =
      cutTop > 0.5 || cutBottom > 0.5 ? `inset(${cutTop}px 0 ${cutBottom}px 0)` : "none";
    // Interrupt the sidebar seam exactly where the visible shape takes over.
    const gapTop = Math.max(tr.top - radius, lr?.top ?? -Infinity) - br.top;
    const gapBottom = Math.min(tr.bottom + radius, lr?.bottom ?? Infinity) - br.top;
    tabBarRef.style.setProperty("--seam-gap-top", `${gapTop}px`);
    tabBarRef.style.setProperty("--seam-gap-bottom", `${Math.max(gapTop, gapBottom)}px`);
  };

  // The shape and the gap in the seam always move (or jump) together.
  const setStill = (still: boolean) => {
    tabPillRef?.classList.toggle("tab-pill-still", still);
    tabBarRef?.classList.toggle("tab-pill-still", still);
  };

  // While scrolling, the shape must stick to its tab without easing behind it.
  const followScroll = () => {
    setStill(true);
    placePill(activeTabId());
    void tabPillRef?.offsetWidth;
    setStill(reorder.isHeld(activeTabId()));
  };

  onMount(async () => {
    try {
      setChosenWidth(await TabService.SidebarWidth());
      const setup = await TabService.Setup();
      setTabs(setup.tabs ?? []);
      setActiveTabId(setup.activeId ?? "");
      if (setup.pages) {
        const next: Record<string, PageState> = {};
        for (const k of Object.keys(setup.pages)) {
          const v = setup.pages[k];
          if (v) next[k] = v;
        }
        setPages(next);
      }
      await TabService.ActivateInitial();
    } catch (e) {
      console.error(e);
    }
    const offTabs = Events.On("tabs:changed", (ev: any) => {
      const s = ev?.data;
      if (!s) return;
      setTabs(s.tabs ?? []);
      setActiveTabId(s.activeId ?? "");
    });
    const offPage = Events.On("page:changed", (ev: any) => {
      const p = ev?.data as PageState | undefined;
      if (p) upsertPage(p);
    });
    onCleanup(() => {
      offTabs();
      offPage();
    });
  });

  const activeTab = (): TabSnapshot | undefined =>
    tabs().find((t) => t.id === activeTabId());

  const activePage = (): PageState | undefined => pages()[activeTabId()];

  const isPinnedTab = (t: TabSnapshot): boolean =>
    !t.closeable || t.kind === "favorites" || t.kind === "account";

  const regularTabs = (): TabSnapshot[] => tabs().filter((t) => !isPinnedTab(t));
  const pinnedTabs = (): TabSnapshot[] => tabs().filter(isPinnedTab);
  const orderedTabs = (): TabSnapshot[] => [...regularTabs(), ...pinnedTabs()];

  const reorder = createTabReorder({
    list: () => tabListRef,
    button: (id) => tabButtonRefs.get(id),
    ids: () => regularTabs().map((t) => t.id),
    onMove: () => {
      setStill(reorder.isHeld(activeTabId()));
      placePill(activeTabId());
    },
    onCommit: (id, beforeId, order) => {
      // Show the new order right away; the service confirms and persists it.
      const byId = new Map(tabs().map((t) => [t.id, t]));
      setTabs([...order.map((i) => byId.get(i)!), ...pinnedTabs()]);
      void TabService.ReorderTab(id, beforeId);
    },
  });

  const selectTab = (id: string) => {
    setActiveTabId(id);
    void TabService.SelectTab(id);
  };

  const closeTab = (id: string) => {
    void TabService.CloseTab(id);
  };

  const openSearchTab = () => {
    void TabService.OpenSearchTab();
  };

  const closeSelected = () => {
    void TabService.CloseSelected();
  };

  const cycleTab = (delta: number) => {
    void TabService.CycleTab(delta);
  };

  const goBack = () => {
    const id = activeTabId();
    if (id) void TabService.Back(id);
  };

  const goForward = () => {
    const id = activeTabId();
    if (id) void TabService.Forward(id);
  };

  const doSearch = (text: string) => {
    const id = activeTabId();
    if (id) void TabService.StartSearch(id, text);
  };

  const gotoPage = (n: number) => {
    const id = activeTabId();
    if (id) void TabService.GotoPage(id, n);
  };

  const openListing = (l: ListingSummary) => {
    const id = activeTabId();
    if (id) void TabService.OpenListing(id, l);
  };

  const openListingNewTab = (l: ListingSummary, focus: boolean) => {
    void TabService.OpenListingTab(l, focus);
  };

  // keyboard shortcuts
  onMount(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.ctrlKey && !e.shiftKey && (e.key === "t" || e.key === "T")) {
        e.preventDefault();
        openSearchTab();
        return;
      }
      if (e.ctrlKey && (e.key === "w" || e.key === "W")) {
        e.preventDefault();
        closeSelected();
        return;
      }
      if (e.altKey && e.key === "ArrowLeft") {
        e.preventDefault();
        goBack();
        return;
      }
      if (e.altKey && e.key === "ArrowRight") {
        e.preventDefault();
        goForward();
        return;
      }
      if (e.ctrlKey && e.key === "Tab") {
        e.preventDefault();
        cycleTab(e.shiftKey ? -1 : 1);
        return;
      }
    };
    window.addEventListener("keydown", onKey);
    onCleanup(() => window.removeEventListener("keydown", onKey));
  });

  // context menus
  const [cardMenu, setCardMenu] = createSignal<{ x: number; y: number; listing: ListingSummary } | null>(null);
  const [tabMenu, setTabMenu] = createSignal<{ x: number; y: number; tabId: string } | null>(null);

  const closeMenus = () => {
    setCardMenu(null);
    setTabMenu(null);
  };

  onMount(() => {
    const onClick = () => closeMenus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") closeMenus();
    };
    window.addEventListener("click", onClick);
    window.addEventListener("keydown", onKey);
    onCleanup(() => {
      window.removeEventListener("click", onClick);
      window.removeEventListener("keydown", onKey);
    });
  });

  const showCardMenu = (e: MouseEvent, listing: ListingSummary) => {
    e.preventDefault();
    e.stopPropagation();
    setTabMenu(null);
    setCardMenu({ x: e.clientX, y: e.clientY, listing });
  };

  const showTabMenu = (e: MouseEvent, tabId: string) => {
    e.preventDefault();
    setCardMenu(null);
    setTabMenu({ x: e.clientX, y: e.clientY, tabId });
  };

  const copyLink = async (url: string) => {
    try {
      await navigator.clipboard.writeText(url);
    } catch (e) {
      console.error(e);
    }
    closeMenus();
  };

  const toggleListingFavorite = async (l: ListingSummary) => {
    closeMenus();
    const id = String(l.NumericID ?? l.ID);
    try {
      const [favorited, known] = await TabService.FavoriteState(id);
      if (!known) {
        setAcctStatus("Nu se poate verifica starea favoritelor.");
        return;
      }
      const res = await TabService.ToggleFavorite(id, !favorited);
      if (res.err) setAcctStatus(res.err.msg ?? "Eroare");
    } catch (e) {
      setAcctStatus(String(e));
    }
  };

  // filters
  const [priceFrom, setPriceFrom] = createSignal("");
  const [priceTo, setPriceTo] = createSignal("");

  // account
  const [acctUser, setAcctUser] = createSignal("");
  const [acctPass, setAcctPass] = createSignal("");
  const [acctStatus, setAcctStatus] = createSignal("");
  const [acctState, setAcctState] = createSignal(0);
  const [importRaw, setImportRaw] = createSignal("");
  const [importedFlag, setImportedFlag] = createSignal(false);
  const [savedFlag, setSavedFlag] = createSignal(false);

  const refreshAccountFlags = async () => {
    try {
      setImportedFlag(await TabService.ImportedSession());
      setSavedFlag(await TabService.SavedSignIn());
    } catch (e) {
      console.error(e);
    }
  };

  const doLogin = async () => {
    setAcctStatus("Se verifică…");
    try {
      const d = await TabService.AttemptLogin(acctUser(), acctPass());
      setAcctState(d.state);
      setAcctStatus(d.msg);
    } catch (e) {
      setAcctStatus(String(e));
    }
    await refreshAccountFlags();
  };

  const doSignIn = async () => {
    setAcctStatus("Se deschide browserul…");
    try {
      const d = await TabService.SignIn();
      setAcctState(d.state);
      setAcctStatus(d.msg);
    } catch (e) {
      setAcctStatus(String(e));
    }
    await refreshAccountFlags();
  };

  const doImport = async () => {
    try {
      const d = await TabService.ImportSession(importRaw());
      setAcctState(d.state);
      setAcctStatus(d.msg);
    } catch (e) {
      setAcctStatus(String(e));
    }
    await refreshAccountFlags();
  };

  const doLogout = async () => {
    try {
      const d = await TabService.Logout();
      setAcctState(d.state);
      setAcctStatus(d.msg);
    } catch (e) {
      setAcctStatus(String(e));
    }
    await refreshAccountFlags();
  };

  // favorites
  const [favPage, setFavPage] = createSignal<any>(null);
  const [favLoading, setFavLoading] = createSignal(false);
  const [favStatus, setFavStatus] = createSignal("");

  const loadFavorites = async () => {
    setFavLoading(true);
    setFavStatus("");
    try {
      const d = await TabService.FetchFavorites();
      if (d.err) {
        setFavStatus(d.err.msg ?? "Eroare");
        setFavPage(null);
      } else {
        setFavPage(d.result);
      }
    } catch (e) {
      setFavStatus(String(e));
    } finally {
      setFavLoading(false);
    }
  };

  // detail favorite state
  const [detailFav, setDetailFav] = createSignal<boolean | null>(null);
  const [detailFavKnown, setDetailFavKnown] = createSignal(false);

  const loadDetailFavorite = async (numericId: number) => {
    setDetailFav(null);
    setDetailFavKnown(false);
    if (!numericId) return;
    try {
      const [f, k] = await TabService.FavoriteState(String(numericId));
      setDetailFav(f);
      setDetailFavKnown(k);
    } catch (e) {
      console.error(e);
    }
  };

  const toggleDetailFavorite = async () => {
    const p = activePage();
    const d = p?.detail;
    if (!d) return;
    const id = String(d.NumericID ?? d.ID);
    const currently = detailFav() === true;
    const next = !currently;
    // optimistic
    setDetailFav(next);
    try {
      const res = await TabService.ToggleFavorite(id, next);
      if (res.err) {
        setDetailFav(currently);
        setAcctStatus(res.err.msg ?? "Eroare");
      } else {
        setDetailFav(res.favorited);
      }
    } catch (e) {
      setDetailFav(currently);
    }
  };

  onMount(() => {
    void refreshAccountFlags();
  });

  createEffect(() => {
    const t = activeTab();
    if (t?.kind === "favorites") void loadFavorites();
  });

  createEffect(() => {
    const p = activePage();
    const d = p?.detail;
    if (p?.mode === "detail" && d) {
      void loadDetailFavorite(Number(d.NumericID ?? 0));
    }
  });

  createEffect(on(() => activePage()?.deliverySeq, () => {
    const p = activePage();
    if (p) {
      setPriceFrom(p.priceFrom ?? "");
      setPriceTo(p.priceTo ?? "");
    }
  }));

  const applyFilter = () => {
    const id = activeTabId();
    if (id) void TabService.ApplyFilter(id, priceFrom(), priceTo());
  };

  const onCategoryChange = (value: string) => {
    const id = activeTabId();
    if (id) void TabService.SetCategory(id, value);
  };

  function categoryChain(cats: CategoryInfo[], cat: CategoryInfo): string {
    const byId = new Map(cats.map((c) => [c.ID, c]));
    if (!byId.has(cat.ID)) return "";
    const segs: string[] = [];
    let cur: CategoryInfo | undefined = cat;
    for (let depth = 0; depth < 8 && cur; depth++) {
      segs.unshift(cur.Slug);
      if (cur.ParentID === 0) break;
      const parent = byId.get(cur.ParentID);
      if (!parent || parent.ID === cur.ID) return "";
      cur = parent;
    }
    return segs.join("/");
  }

  // scroll
  let scrollRef: HTMLDivElement | undefined;
  let scrollTimer: ReturnType<typeof setTimeout> | undefined;

  const handleScroll = () => {
    const id = activeTabId();
    if (!id || !scrollRef) return;
    if (scrollTimer) clearTimeout(scrollTimer);
    scrollTimer = setTimeout(() => {
      if (scrollRef) void TabService.SetScroll(id, scrollRef.scrollTop);
    }, 150);
  };

  createEffect(on(() => activePage()?.deliverySeq, () => {
    const p = activePage();
    if (!p || !scrollRef) return;
    setTimeout(() => {
      if (scrollRef) scrollRef.scrollTop = p.scroll;
    }, 0);
  }));

  // skeletons
  const Skeleton = () => (
    <div class="skeleton-list">
      <div class="skeleton-card" />
      <div class="skeleton-card" />
      <div class="skeleton-card" />
    </div>
  );

  // Slide the shared glass shape whenever the active tab changes.
  createEffect(on(activeTabId, (id) => {
    if (!id) return;
    requestAnimationFrame(() => {
      tabButtonRefs.get(id)?.scrollIntoView({ block: "nearest" });
      placePill(id);
    });
    setSweep((s) => s + 1);
  }));

  // Keep the shape aligned when tabs are inserted, removed or reordered.
  createEffect(on(() => orderedTabs().map((t) => t.id).join(), () => {
    const id = activeTabId();
    if (id) requestAnimationFrame(() => placePill(id));
  }));

  onMount(() => {
    setStill(true);
    if (activeTabId()) placePill(activeTabId());
    requestAnimationFrame(() => requestAnimationFrame(() => setStill(false)));
    const ro = new ResizeObserver(() => placePill(activeTabId()));
    if (tabBarRef) ro.observe(tabBarRef);
    const onResize = () => {
      setWindowWidth(window.innerWidth);
      placePill(activeTabId());
    };
    window.addEventListener("resize", onResize);
    onCleanup(() => {
      ro.disconnect();
      window.removeEventListener("resize", onResize);
    });
  });

  const onTabKeyDown = (e: KeyboardEvent) => {
    const ids = orderedTabs().map((t) => t.id);
    if (ids.length === 0) return;
    const idx = ids.indexOf(activeTabId());
    let next = idx < 0 ? 0 : idx;
    switch (e.key) {
      case "ArrowDown":
      case "ArrowRight":
        next = (idx + 1) % ids.length;
        break;
      case "ArrowUp":
      case "ArrowLeft":
        next = (idx - 1 + ids.length) % ids.length;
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
    if (id) {
      selectTab(id);
      tabButtonRefs.get(id)?.focus();
    }
  };

  const renderTab = (t: TabSnapshot) => (
    <button
      type="button"
      ref={(el) => { tabButtonRefs.set(t.id, el); }}
      id={`tab-${t.id}`}
      role="tab"
      aria-selected={activeTabId() === t.id}
      aria-controls={`panel-${t.id}`}
      tabindex={activeTabId() === t.id ? 0 : -1}
      class="tab no-drag"
      classList={{
        "is-active": activeTabId() === t.id,
        "is-movable": t.closeable,
        "is-lifted": reorder.isLifted(t.id),
        "is-held": reorder.isHeld(t.id),
      }}
      style={{
        transform: reorder.shiftOf(t.id) ? `translateY(${reorder.shiftOf(t.id)}px)` : "none",
      }}
      onPointerDown={(e) => {
        if (t.closeable && !(e.target as Element).closest(".tab-close")) reorder.start(e, t.id);
      }}
      onClick={() => selectTab(t.id)}
      onContextMenu={(e) => showTabMenu(e, t.id)}
      onAuxClick={(e) => {
        if (e.button === 1 && t.closeable) closeTab(t.id);
      }}
    >
      <span class="tab-title">{t.title}</span>
      <Show when={t.closeable}>
        <span
          class="tab-close no-drag"
          role="button"
          tabindex={-1}
          aria-label="Închide fila"
          onClick={(e) => { e.stopPropagation(); closeTab(t.id); }}
        >
          ×
        </span>
      </Show>
    </button>
  );

  return (
    <>
      <LiquidFilter />
      <div class="scene" aria-hidden="true">
        <div class="blob blob-teal" />
        <div class="blob blob-violet" />
        <div class="blob blob-blue" />
      </div>
      <div class="grid-overlay" aria-hidden="true" />
      <div class="noise-overlay" aria-hidden="true" />

      <div class="app">
        <Titlebar onNewTab={openSearchTab} />

        <div class="app-body">
          <div
            ref={(el) => (tabBarRef = el)}
            class="tabbar tabs-sidebar"
            style={{ width: `${sidebarWidth()}px` }}
            classList={{
              "is-reordering": reorder.active(),
              "is-holding-active": reorder.isLifted(activeTabId()),
            }}
            role="tablist"
            aria-label="File deschise"
            aria-orientation="vertical"
            onKeyDown={onTabKeyDown}
          >
            <div
              ref={(el) => (tabListRef = el)}
              class="tab-list"
              onScroll={followScroll}
            >
              <For each={regularTabs()}>
                {(t) => renderTab(t)}
              </For>
            </div>
            <div class="tab-pinned">
              <For each={pinnedTabs()}>
                {(t) => renderTab(t)}
              </For>
            </div>
            <div
              ref={(el) => (tabPillRef = el)}
              class="tab-pill no-drag"
              aria-hidden="true"
              style={{ "--wails-draggable": "no-drag" } as any}
            >
              <TabShape size={shapeSize()} sweep={sweep()} />
            </div>
          </div>

          <SidebarResizer
            width={sidebarWidth()}
            max={sidebarLimit(windowWidth())}
            onResize={setChosenWidth}
            onCommit={commitSidebarWidth}
          />

          <div
            class="content"
            role="tabpanel"
            id={`panel-${activeTabId()}`}
            aria-labelledby={`tab-${activeTabId()}`}
            tabindex={-1}
          >
            <Show when={activeTab()?.kind === "favorites"}>
            <div class="page">
              <h2>Favorite</h2>
              <Show when={favLoading()}>
                <div class="placeholder">Se încarcă…</div>
              </Show>
              <Show when={favStatus()}>
                <div class="status" data-kind="error">{favStatus()}</div>
              </Show>
              <Show when={favPage()}>
                {(pg) => (
                  <div class="results">
                    <For each={pg().listings ?? []}>
                      {(l) => (
                        <div class="result-row">
                          <div class="result-thumb">
                            <Show when={l.ImageURL} fallback={<div class="result-thumb-placeholder" />}>
                              <img src={l.ImageURL} alt="" loading="lazy" />
                            </Show>
                          </div>
                          <div class="result-body">
                            <div class="result-title">{l.Title}</div>
                            <div class="result-meta">{l.Location}</div>
                          </div>
                          <div class="result-price">
                            <div class="price">{l.PriceDisplay}</div>
                          </div>
                          <button onClick={() => {
                            // optimistic removal
                            const snapshot = favPage();
                            setFavPage((p: any) => p ? { ...p, listings: (p.listings ?? []).filter((x: any) => String(x.NumericID) !== String(l.NumericID)) } : p);
                            void (async () => {
                              const d = await TabService.ToggleFavorite(String(l.NumericID), false);
                              if (d.err) {
                                setFavPage(snapshot);
                                setFavStatus(d.err.msg ?? "Eroare");
                              }
                            })();
                          }}>♥</button>
                        </div>
                      )}
                    </For>
                  </div>
                )}
              </Show>
            </div>
          </Show>
          <Show when={activeTab()?.kind === "account"}>
            <div class="page">
              <h2>Cont</h2>
              <div class="filters">
                <label>Utilizator<input type="text" value={acctUser()} onInput={(e) => setAcctUser((e.currentTarget as HTMLInputElement).value)} /></label>
                <label>Parolă<input type="password" value={acctPass()} onInput={(e) => setAcctPass((e.currentTarget as HTMLInputElement).value)} /></label>
              </div>
              <div class="page-toolbar">
                <button onClick={() => void doLogin()}>Autentificare</button>
                <button onClick={() => void doSignIn()}>Conectează-te (browser)</button>
                <button onClick={() => void doLogout()}>Deconectare</button>
              </div>
              <Show when={acctStatus()}>
                <div class="status" data-kind={acctState() === 2 ? "error" : "neutral"}>{acctStatus()}</div>
              </Show>
              <div class="meta">Importat: {importedFlag() ? "da" : "nu"} · Salvat: {savedFlag() ? "da" : "nu"}</div>
              <textarea value={importRaw()} onInput={(e) => setImportRaw((e.currentTarget as HTMLTextAreaElement).value)} rows={6} style={{ width: "100%" }} />
              <button onClick={() => void doImport()}>Importă sesiune</button>
            </div>
          </Show>
          <Show when={activeTab()?.kind === "search" || activeTab()?.kind === "listing"}>
            <Show when={activePage()} fallback={<div class="placeholder">Se încarcă…</div>}>
              {(p) => (
                <div class="page">
                  <div class="page-toolbar">
                    <button onClick={goBack} disabled={!p().backEnabled}>←</button>
                    <button onClick={goForward} disabled={!p().forwardEnabled}>→</button>
                    <input
                      type="text"
                      value={p().queryText}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") doSearch((e.currentTarget as HTMLInputElement).value);
                      }}
                    />
                    <button onClick={() => doSearch(p().queryText)}>Caută</button>
                  </div>

                  {/* Filters */}
                  <div class="filters">
                    <label>
                      Preț de la
                      <input
                        type="text"
                        value={priceFrom()}
                        onInput={(e) => setPriceFrom((e.currentTarget as HTMLInputElement).value)}
                      />
                    </label>
                    <label>
                      până la
                      <input
                        type="text"
                        value={priceTo()}
                        onInput={(e) => setPriceTo((e.currentTarget as HTMLInputElement).value)}
                      />
                    </label>
                    <button onClick={applyFilter}>Aplică</button>
                    <Show when={(p().filters?.Categories?.length ?? 0) > 0}>
                      <select
                        value={p().categoryId ?? ""}
                        onChange={(e) => onCategoryChange((e.currentTarget as HTMLSelectElement).value)}
                      >
                        <option value="">Toate</option>
                        <For each={p().filters!.Categories}>
                          {(c) => (
                            <option value={categoryChain(p().filters!.Categories ?? [], c)}>
                              {c.Name}
                            </option>
                          )}
                        </For>
                      </select>
                    </Show>
                  </div>
                  <Show when={p().filterNote}>
                    <div class="filter-note">{p().filterNote}</div>
                  </Show>

                  <div class="status" data-kind={p().statusKind}>{p().status}</div>
                  <Show when={p().meta}>
                    <div class="meta">{p().meta}</div>
                  </Show>
                  <div
                    class="scroll-container"
                    ref={(el) => (scrollRef = el)}
                    onScroll={handleScroll}
                  >
                    <Show when={p().loading}>
                      <Skeleton />
                    </Show>
                    <Show when={p().mode === "results" && !p().loading}>
                      <div class="results">
                        <For each={p().results ?? []}>
                          {(l) => (
                            <div
                              class="result-row"
                              onClick={(e) => {
                                if (e.ctrlKey) openListingNewTab(l, true);
                                else openListing(l);
                              }}
                              onMouseDown={(e) => {
                                if (e.button === 1) e.preventDefault();
                              }}
                              onAuxClick={(e) => {
                                if (e.button === 1) {
                                  e.preventDefault();
                                  e.stopPropagation();
                                  openListingNewTab(l, false);
                                }
                              }}
                              onContextMenu={(e) => showCardMenu(e, l)}
                            >
                              <div class="result-thumb">
                                <Show when={l.ImageURL} fallback={<div class="result-thumb-placeholder" />}>
                                  <img src={l.ImageURL} alt="" loading="lazy" />
                                </Show>
                              </div>
                              <div class="result-body">
                                <div class="result-title">
                                  {l.Title}
                                  <Show when={l.Promoted}>
                                    <span class="badge">Promovat</span>
                                  </Show>
                                </div>
                                <div class="result-meta">
                                  <span>{l.Location}</span>
                                  <Show when={l.PublishedAt}>
                                    <span> · {l.PublishedAt}</span>
                                  </Show>
                                </div>
                              </div>
                              <div class="result-price">
                                <div class="price">{l.PriceDisplay}</div>
                                <Show when={l.PriceNegotiable}>
                                  <div class="price-neg">Negociabil</div>
                                </Show>
                              </div>
                            </div>
                          )}
                        </For>
                      </div>
                      <div class="pager">
                        <button onClick={() => gotoPage(p().pageCurrent - 1)} disabled={p().pageCurrent <= 1}>Prev</button>
                        <span>Pagina {p().pageCurrent} din {p().pageTotal || "?"}</span>
                        <button onClick={() => gotoPage(p().pageCurrent + 1)} disabled={!p().pageHasNext}>Next</button>
                      </div>
                    </Show>
                    <Show when={p().mode === "detail" && p().detail}>
                      {(d) => (
                        <Show when={!p().loading} fallback={<Skeleton />}>
                          <div class="detail">
                            <div class="detail-photos">
                              <Show
                                when={(d() as ListingDetail).Images && (d() as ListingDetail).Images!.length > 0}
                                fallback={
                                  <div class="gallery-main gallery-placeholder">
                                    <Show when={(d() as ListingDetail).ImageURL} fallback={<span>Fără imagine</span>}>
                                      <img src={(d() as ListingDetail).ImageURL} alt="" />
                                    </Show>
                                  </div>
                                }
                              >
                                <div class="gallery-main">
                                  <img src={(d() as ListingDetail).Images![0]} alt="" />
                                </div>
                                <div class="gallery-strip">
                                  <For each={(d() as ListingDetail).Images ?? []}>
                                    {(u) => (
                                      <div class="gallery-thumb">
                                        <img src={u} alt="" loading="lazy" />
                                      </div>
                                    )}
                                  </For>
                                </div>
                              </Show>
                            </div>
                            <div class="detail-panel">
                              <h1 class="detail-title">{(d() as ListingDetail).Title}</h1>
                              <div class="detail-price">{(d() as ListingDetail).PriceDisplay}</div>
                              <Show when={(d() as ListingDetail).PriceNegotiable}>
                                <div class="price-neg">Prețul e negociabil</div>
                              </Show>
                              <div class="detail-meta">
                                {(d() as ListingDetail).Location}
                                <Show when={(d() as ListingDetail).PublishedAt}>
                                  {" · " + (d() as ListingDetail).PublishedAt}
                                </Show>
                              </div>
                              <Show when={detailFavKnown()}>
                                <button class="btn" onClick={() => void toggleDetailFavorite()}>
                                  {detailFav() ? "♥ Elimină din favorite" : "♡ Adaugă la favorite"}
                                </button>
                              </Show>
                              <Show when={(d() as ListingDetail).Parameters && (d() as ListingDetail).Parameters!.length > 0}>
                                <div class="detail-params">
                                  <For each={(d() as ListingDetail).Parameters ?? []}>
                                    {(param) => (
                                      <div class="param-row">
                                        <span class="param-key">{param.Key || "—"}</span>
                                        <span class="param-val">{param.Value}</span>
                                      </div>
                                    )}
                                  </For>
                                </div>
                              </Show>
                              <Show when={(d() as ListingDetail).Description}>
                                <p class="detail-desc">{(d() as ListingDetail).Description}</p>
                              </Show>
                              <Show when={(d() as ListingDetail).SellerName}>
                                <div class="detail-seller">
                                  <div class="seller-name">{(d() as ListingDetail).SellerName}</div>
                                  <Show when={(d() as ListingDetail).SellerSince}>
                                    <div class="seller-since">{(d() as ListingDetail).SellerSince}</div>
                                  </Show>
                                </div>
                              </Show>
                            </div>
                          </div>
                        </Show>
                      )}
                    </Show>
                  </div>
                </div>
              )}
            </Show>
          </Show>
        </div>
        </div>
      </div>

      {/* card context menu */}
      <Show when={cardMenu()}>
        {(m) => (
          <div
            class="ctx-menu liquid-context-menu"
            role="menu"
            style={{ top: `${m().y}px`, left: `${m().x}px` }}
          >
            <button
              type="button"
              role="menuitem"
              onClick={() => { openListingNewTab(m().listing, false); closeMenus(); }}
            >
              Deschide în tab nou în fundal
            </button>
            <button
              type="button"
              role="menuitem"
              onClick={() => { void toggleListingFavorite(m().listing); }}
            >
              Favorite
            </button>
            <button type="button" role="menuitem" onClick={() => { void copyLink(m().listing.URL); }}>
              Copiază linkul
            </button>
          </div>
        )}
      </Show>

      {/* tab context menu */}
      <Show when={tabMenu()}>
        {(m) => (
          <div class="ctx-menu" style={{ top: `${m().y}px`, left: `${m().x}px` }}>
            <button onClick={() => { void TabService.CloseOthers(m().tabId); closeMenus(); }}>Închide celelalte file</button>
          </div>
        )}
      </Show>
    </>
  );
}
