import { For, Show, createEffect, createSignal, on, onCleanup, onMount } from "solid-js";
import { Portal } from "solid-js/web";
import { Events } from "@wailsio/runtime";
import Titlebar from "./components/Titlebar";
import Icon, { type IconName } from "./components/icons";
import Shine from "./components/Shine";
import StateView from "./components/StateView";
import ResultRow from "./components/ResultRow";
import RowSheen from "./components/RowSheen";
import CachedImg from "./components/CachedImg";
import PriceChart from "./components/PriceChart";
import SafeImg from "./components/SafeImg";
import ContextMenu from "./components/ContextMenu";
import CategorySelect from "./components/CategorySelect";
import SortSelect from "./components/SortSelect";
import SellerSection from "./components/SellerReviews";
import ChangeHistoryPopup from "./components/ChangeHistory";
import Lightbox from "./components/Lightbox";
import Toasts, { toast } from "./components/Toasts";
import TabShape, { type TabShapeSize } from "./components/TabShape";
import { createPhotoSwipe } from "./components/photoSwipe";
import { createTabReorder } from "./tabReorder";
import SidebarResizer, { SIDEBAR_DEFAULT, SIDEBAR_MIN, sidebarLimit } from "./components/SidebarResizer";
import * as TabService from "../bindings/myolx/cmd/my-olx/tabservice";
import { setCssZoom, toCss } from "./zoom";
import { tabs, setTabs, activeTabId, setActiveTabId, pages, setPages, upsertPage } from "./state";
import { DeliveryErrorKind } from "../bindings/myolx/internal/appcore/models";
import type { TabSnapshot, PageState, FavoriteRow, PricePoint, ChangeGroup } from "../bindings/myolx/internal/appcore/models";
import type { ListingSummary } from "../bindings/myolx/internal/olx/models/models";
import type { ListingDetail } from "../bindings/myolx/internal/olx/models/models";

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
  // App-wide zoom (Ctrl + / Ctrl -, Ctrl 0 to reset), applied as CSS zoom
  // on the document root so every page scales the same, whatever is open.
  // The factor lives in localStorage so it survives a restart. Visual
  // coordinates under zoom are scaled; zoom.ts's toCss() converts them
  // everywhere the frontend mixes them with CSS lengths (tab pill, drag
  // reorder, sidebar resizer, menus, swipes).
  const ZOOM_MIN = 0.5;
  const ZOOM_MAX = 2;
  const ZOOM_STEP = 0.1;
  const clampZoom = (z: number) => Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, z));
  const readZoom = () => {
    const v = parseFloat(localStorage.getItem("olx.zoom") ?? "");
    return Number.isFinite(v) ? clampZoom(v) : 1;
  };
  const [zoom, setZoom] = createSignal(readZoom());
  const bumpZoom = (dir: number) => setZoom((z) => clampZoom(z + dir * ZOOM_STEP));
  // The viewport in CSS px: CSS zoom scales every rendered pixel, so
  // 100vh/100dvh (which resolve against the unzoomed viewport) overflow
  // the window above 100% and leave an empty band below the app under
  // it. The app is sized to the viewport divided by the zoom instead.
  const applyViewportVars = () => {
    const z = zoom();
    const root = document.documentElement.style;
    root.setProperty("--vp-h", `${Math.round(window.innerHeight / z)}px`);
    root.setProperty("--vp-w", `${Math.round(window.innerWidth / z)}px`);
  };
  createEffect(() => {
    const z = zoom();
    document.documentElement.style.zoom = z === 1 ? "" : String(z);
    setCssZoom(z);
    applyViewportVars();
    localStorage.setItem("olx.zoom", String(z));
  });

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
    // Rects are in visual pixels; under CSS zoom everything here is
    // converted to CSS px, matching the transform (m42) and shift values
    // and the CSS custom properties the pill is positioned with.
    const rectIn = (el: HTMLElement) => {
      const r = el.getBoundingClientRect();
      return new DOMRect(toCss(r.x), toCss(r.y), toCss(r.width), toCss(r.height));
    };
    const br = rectIn(tabBarRef);
    const now = rectIn(btn);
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
    const lr = tabListRef?.contains(btn) ? rectIn(tabListRef) : undefined;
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
      // Zoom shortcuts; "=" is the unshifted plus on most layouts.
      if (e.ctrlKey && (e.key === "+" || e.key === "=")) {
        e.preventDefault();
        bumpZoom(1);
        return;
      }
      if (e.ctrlKey && (e.key === "-" || e.key === "_")) {
        e.preventDefault();
        bumpZoom(-1);
        return;
      }
      if (e.ctrlKey && e.key === "0") {
        e.preventDefault();
        setZoom(1);
        return;
      }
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

  // Context menus are positioned in CSS px; the pointer coordinates are
  // visual pixels, so they are converted for any zoom other than 100%.
  const showCardMenu = (e: MouseEvent, listing: ListingSummary) => {
    e.preventDefault();
    e.stopPropagation();
    setTabMenu(null);
    setCardMenu({ x: toCss(e.clientX), y: toCss(e.clientY), listing });
  };

  const showTabMenu = (e: MouseEvent, tabId: string) => {
    e.preventDefault();
    setCardMenu(null);
    setTabMenu({ x: toCss(e.clientX), y: toCss(e.clientY), tabId });
  };

  const copyLink = async (url: string) => {
    try {
      await navigator.clipboard.writeText(url);
      toast("Linkul a fost copiat.", "success");
    } catch (e) {
      console.error(e);
      toast("Nu s-a putut copia linkul.", "error");
    }
    closeMenus();
  };

  const toggleListingFavorite = async (l: ListingSummary) => {
    closeMenus();
    try {
      const id = String(l.NumericID ?? l.ID);
      const [favorited] = await TabService.FavoriteState(id);
      const res = await TabService.ToggleFavorite(l, !favorited);
      if (res.err) {
        setAcctStatus(res.err.msg ?? "Eroare");
        toast(res.err.msg ?? "Eroare", "error");
      } else {
        toast(res.favorited ? "Adăugat la favorite." : "Eliminat din favorite.", "success");
      }
    } catch (e) {
      setAcctStatus(String(e));
      toast(String(e), "error");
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
  // Which account action is in flight (spinner on its button only).
  const [acctBusy, setAcctBusy] = createSignal("");
  let queryRef: HTMLInputElement | undefined;

  const refreshAccountFlags = async () => {
    try {
      setImportedFlag(await TabService.ImportedSession());
      setSavedFlag(await TabService.SavedSignIn());
    } catch (e) {
      console.error(e);
    }
  };

  const doLogin = async () => {
    setAcctBusy("login");
    setAcctStatus("Se verifică…");
    try {
      const d = await TabService.AttemptLogin(acctUser(), acctPass());
      setAcctState(d.state);
      setAcctStatus(d.msg);
    } catch (e) {
      setAcctStatus(String(e));
    }
    await refreshAccountFlags();
    setAcctBusy("");
  };

  const doSignIn = async () => {
    setAcctBusy("signin");
    setAcctStatus("Se deschide browserul…");
    try {
      const d = await TabService.SignIn();
      setAcctState(d.state);
      setAcctStatus(d.msg);
    } catch (e) {
      setAcctStatus(String(e));
    }
    await refreshAccountFlags();
    setAcctBusy("");
  };

  const doImport = async () => {
    setAcctBusy("import");
    try {
      const d = await TabService.ImportSession(importRaw());
      setAcctState(d.state);
      setAcctStatus(d.msg);
    } catch (e) {
      setAcctStatus(String(e));
    }
    await refreshAccountFlags();
    setAcctBusy("");
  };

  const doLogout = async () => {
    setAcctBusy("logout");
    try {
      const d = await TabService.Logout();
      setAcctState(d.state);
      setAcctStatus(d.msg);
    } catch (e) {
      setAcctStatus(String(e));
    }
    await refreshAccountFlags();
    setAcctBusy("");
  };

  // favorites: the merged list (account rows + app-local rows), each
  // carrying its honest source. Local favorites exist with or without
  // a signed-in account; the account failure is a notice, never fatal.
  const [favRows, setFavRows] = createSignal<FavoriteRow[] | null>(null);
  const [favLoading, setFavLoading] = createSignal(false);
  const [favStatus, setFavStatus] = createSignal("");

  const loadFavorites = async () => {
    setFavLoading(true);
    setFavStatus("");
    try {
      const d = await TabService.FetchFavorites();
      setFavRows(d.rows ?? []);
      if (d.accountErr) {
        setFavStatus(d.accountErr.msg ?? "Eroare");
      }
    } catch (e) {
      setFavStatus(String(e));
    } finally {
      setFavLoading(false);
    }
  };

  const removeFavorite = (row: FavoriteRow) => {
    // optimistic removal, restored if the store refuses
    const snapshot = favRows();
    setFavRows((p) => (p ?? []).filter((r) => r.listing.ID !== row.listing.ID));
    void (async () => {
      const d = await TabService.ToggleFavorite(row.listing, false);
      if (d.err) {
        setFavRows(snapshot);
        setFavStatus(d.err.msg ?? "Eroare");
        toast(d.err.msg ?? "Eroare", "error");
      }
    })();
  };

  const openAccountTab = () => {
    const t = tabs().find((x) => x.kind === "account");
    if (t) selectTab(t.id);
  };

  const retryPage = () => {
    const id = activeTabId();
    if (id) void TabService.Retry(id);
  };

  const clearPriceFilter = () => {
    const id = activeTabId();
    if (id) void TabService.ApplyFilter(id, "", "");
  };

  // gallery: the selected photo, back to the first one for every listing
  const [galleryIdx, setGalleryIdx] = createSignal(0);
  createEffect(on(() => activePage()?.detail?.ID, () => setGalleryIdx(0)));

  // detail favorite state + recorded price history for the side chart
  // + the recorded field changes behind the change-history popup
  const [detailFav, setDetailFav] = createSignal<boolean | null>(null);
  const [detailHistory, setDetailHistory] = createSignal<PricePoint[] | null>(null);
  const [detailChanges, setDetailChanges] = createSignal<ChangeGroup[] | null>(null);
  const [historyOpen, setHistoryOpen] = createSignal(false);
  // Bumps when a favorite is confirmed on: plays the rail's shine sweep once.
  const [favSweep, setFavSweep] = createSignal(0);

  const loadDetailFavorite = async (id: string) => {
    setDetailFav(null);
    setDetailHistory(null);
    setDetailChanges(null);
    setHistoryOpen(false);
    if (!id) return;
    try {
      const [f] = await TabService.FavoriteState(id);
      setDetailFav(f);
    } catch (e) {
      console.error(e);
    }
    try {
      setDetailHistory((await TabService.PriceHistory(id)) ?? null);
    } catch (e) {
      console.error(e);
    }
    try {
      setDetailChanges((await TabService.ChangeHistory(id)).groups ?? []);
    } catch (e) {
      console.error(e);
    }
  };

  const toggleDetailFavorite = async () => {
    const p = activePage();
    const d = p?.detail;
    if (!d) return;
    const currently = detailFav() === true;
    const next = !currently;
    // optimistic
    setDetailFav(next);
    try {
      const res = await TabService.ToggleFavorite(d, next);
      if (res.err) {
        setDetailFav(currently);
        setAcctStatus(res.err.msg ?? "Eroare");
        toast(res.err.msg ?? "Eroare", "error");
      } else {
        setDetailFav(res.favorited);
        if (res.favorited) setFavSweep((n) => n + 1);
      }
    } catch (e) {
      setDetailFav(currently);
      toast(String(e), "error");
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
      // The history store is keyed by the stable short code; the
      // numeric id is only a fallback for a page without one.
      void loadDetailFavorite(String(d.ID || d.NumericID || ""));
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

  const onSortChange = (value: string) => {
    const id = activeTabId();
    if (id) void TabService.SetSort(id, value);
  };


  // scroll
  let scrollRef: HTMLDivElement | undefined;
  let scrollTimer: ReturnType<typeof setTimeout> | undefined;

  // The fade above the pager shows only while more content is below.
  const updateMore = () => {
    if (!scrollRef) return;
    scrollRef.classList.toggle(
      "has-more",
      scrollRef.scrollTop + scrollRef.clientHeight < scrollRef.scrollHeight - 4,
    );
  };
  let scrollObs: { ro: ResizeObserver; mo: MutationObserver } | undefined;
  const attachScroll = (el: HTMLDivElement) => {
    scrollRef = el;
    scrollObs?.ro.disconnect();
    scrollObs?.mo.disconnect();
    const ro = new ResizeObserver(updateMore);
    const mo = new MutationObserver(updateMore);
    ro.observe(el);
    mo.observe(el, { childList: true, subtree: true });
    scrollObs = { ro, mo };
    requestAnimationFrame(updateMore);
  };
  onCleanup(() => {
    scrollObs?.ro.disconnect();
    scrollObs?.mo.disconnect();
  });

  const handleScroll = () => {
    updateMore();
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
    <div class="skeleton-list" role="status" aria-label="Se încarcă…">
      <For each={[0, 1, 2, 3, 4, 5]}>
        {() => (
          <div class="skeleton-row" aria-hidden="true">
            <div class="sk sk-thumb" />
            <div class="sk-lines">
              <div class="sk sk-line" style={{ width: "72%" }} />
              <div class="sk sk-line" style={{ width: "46%" }} />
              <div class="sk sk-line" style={{ width: "28%" }} />
            </div>
            <div class="sk sk-price" />
          </div>
        )}
      </For>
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
      applyViewportVars();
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
          <svg viewBox="0 0 12 12" width="10" height="10" aria-hidden="true">
            <path d="M2.2 2.2 L9.8 9.8 M9.8 2.2 L2.2 9.8" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" />
          </svg>
        </span>
      </Show>
    </button>
  );

  // Which designed state replaces the list, if any. Derived from the core's
  // own fields (kind, delivered, started) — never from parsing copy.
  const stateOf = (p: PageState): "error" | "empty" | "first" | null => {
    if (p.mode !== "results" || p.loading || (p.results ?? []).length > 0) return null;
    if (p.statusKind === "error") return "error";
    if (!p.started) return "first";
    if (p.delivered) return "empty";
    return null;
  };

  const ErrorState = (props: { p: PageState }) => {
    const kind = () => props.p.error?.kind;
    const spec = (): { icon: IconName; tone: "warn" | "error" | "neutral"; title: string } => {
      switch (kind()) {
        case DeliveryErrorKind.ErrKindCaptcha:
          return { icon: "shield", tone: "warn", title: "olx.ro a cerut un CAPTCHA" };
        case DeliveryErrorKind.ErrKindAntiBot:
          return { icon: "shield", tone: "warn", title: "Protecție anti-bot activă" };
        case DeliveryErrorKind.ErrKindRateLimit:
          return { icon: "clock", tone: "warn", title: "Prea multe cereri" };
        case DeliveryErrorKind.ErrKindNotFound:
          return { icon: "search", tone: "neutral", title: "Anunțul nu mai este disponibil" };
        case DeliveryErrorKind.ErrKindLoginRequired:
          return { icon: "lock", tone: "neutral", title: "Ai nevoie de un cont conectat" };
        default:
          return { icon: "alert", tone: "error", title: "Cererea către olx.ro a eșuat" };
      }
    };
    const refused = () =>
      kind() === DeliveryErrorKind.ErrKindCaptcha ||
      kind() === DeliveryErrorKind.ErrKindAntiBot ||
      kind() === DeliveryErrorKind.ErrKindRateLimit;
    return (
      <StateView icon={spec().icon} tone={spec().tone} title={spec().title} body={props.p.status}>
        <Show when={kind() === DeliveryErrorKind.ErrKindLoginRequired}>
          <button type="button" class="btn btn-primary" onClick={openAccountTab}>
            <Icon name="user" /> Deschide Cont
          </button>
        </Show>
        <Show when={kind() === DeliveryErrorKind.ErrKindNotFound && props.p.backEnabled}>
          <button type="button" class="btn" onClick={goBack}>
            <Icon name="back" /> Înapoi
          </button>
        </Show>
        <Show when={kind() !== DeliveryErrorKind.ErrKindNotFound && kind() !== DeliveryErrorKind.ErrKindLoginRequired}>
          <button type="button" class="btn" classList={{ "btn-primary": !refused() }} onClick={retryPage}>
            <Icon name="refresh" /> Reîncearcă
          </button>
        </Show>
      </StateView>
    );
  };

  const Pager = (props: { p: PageState }) => (
    <Show when={(props.p.results ?? []).length > 0 || props.p.pageCurrent > 1}>
      <div class="pager-dock">
      <nav class="pager glass glass-quiet" aria-label="Paginare">
        <button
          type="button"
          class="icon-btn"
          aria-label="Pagina anterioară"
          title="Pagina anterioară"
          onClick={() => gotoPage(props.p.pageCurrent - 1)}
          disabled={props.p.pageCurrent <= 1}
        >
          <Icon name="chevronLeft" />
        </button>
        <span class="pager-label" aria-live="polite">
          Pagina <b>{props.p.pageCurrent}</b> din {props.p.pageTotal || "?"}
        </span>
        <button
          type="button"
          class="icon-btn"
          aria-label="Pagina următoare"
          title="Pagina următoare"
          onClick={() => gotoPage(props.p.pageCurrent + 1)}
          disabled={!props.p.pageHasNext}
        >
          <Icon name="chevronRight" />
        </button>
      </nav>
      </div>
    </Show>
  );

  const DetailView = (props: { d: ListingDetail; history: PricePoint[] | null }) => {
    const d = () => props.d;
    const history = () => (props.history ?? []).filter((p) => p.price > 0);
    const hasHistory = () => history().length >= 2;
    const images = () => d().Images ?? [];
    const params = () => d().Parameters ?? [];

    // Mouse swipe on the main photo (shared with the lightbox): drag
    // follows the pointer, release past the threshold slides to the
    // neighbor photo (cyclic) while the old one slides out at the same
    // time, anything under the threshold snaps back, and a press without
    // real movement is a click that opens the lightbox.
    const [lightboxOpen, setLightboxOpen] = createSignal(false);
    createEffect(on(() => d().ID, () => setLightboxOpen(false)));
    let mainRef: HTMLDivElement | undefined;
    const swipe = createPhotoSwipe({
      count: () => images().length,
      src: (i) => images()[i] ?? "",
      index: () => galleryIdx(),
      width: () => mainRef?.clientWidth ?? 800,
      onTap: () => setLightboxOpen(true),
      onStep: (dir) => {
        const n = images().length;
        setGalleryIdx((i) => (i + dir + n) % n);
      },
    });
    const mainStyle = () => {
      if (swipe.dragging())
        return swipe.dx() === 0 ? undefined : `translateX(${swipe.dx()}px)`;
      const from = swipe.enterFrom();
      return from === null ? undefined : `translateX(${from}px)`;
    };

    const noImage = (
      <>
        <Icon name="image" size={24} />
        <span>Fără imagine</span>
      </>
    );
    return (
      <div class="detail">
        <div class="detail-gallery">
          <Show
            when={images().length > 0}
            fallback={
              <div class="gallery-main gallery-placeholder">
                <SafeImg src={d().ImageURL} fallback={noImage} />
              </div>
            }
          >
            <div
              ref={(el) => (mainRef = el)}
              class="gallery-main"
              classList={{ "is-grabbing": swipe.dragging() }}
              {...swipe.handlers}
            >
              <div
                class="gallery-drag"
                classList={{ "is-dragging": swipe.noTransition() }}
                style={{ transform: mainStyle() }}
              >
                <SafeImg src={images()[galleryIdx()] ?? images()[0]} fallback={noImage} />
              </div>
              <Show when={swipe.leave()} keyed>
                {(l) => (
                  <div
                    class="gallery-leave"
                    classList={{ "is-dragging": swipe.noTransition() }}
                    style={{ transform: `translateX(${swipe.leaveX()}px)` }}
                  >
                    <SafeImg src={l.src} fallback={noImage} />
                  </div>
                )}
              </Show>
            </div>
            <Show when={images().length > 1}>
              <div class="gallery-strip">
                <For each={images()}>
                  {(u, i) => (
                    <button
                      type="button"
                      class="gallery-thumb"
                      aria-label={`Fotografia ${i() + 1} din ${images().length}`}
                      aria-current={galleryIdx() === i()}
                      onClick={() => setGalleryIdx(i())}
                    >
                      <SafeImg src={u} lazy fallback={<Icon name="image" />} />
                    </button>
                  )}
                </For>
              </div>
            </Show>
          </Show>
        </div>

        <aside class="detail-panel glass" aria-label="Detalii anunț">
          <div class="detail-panel-body">
            <h1 class="detail-title">{d().Title}</h1>
            <div class="detail-facts" classList={{ "has-history": hasHistory() }}>
              <div class="detail-facts-cur">
                <div class="detail-price">{d().PriceDisplay}</div>
                <Show when={d().PriceNegotiable}>
                  <div class="price-neg">Prețul e negociabil</div>
                </Show>
                <div class="detail-meta">
                  {d().Location}
                  <Show when={d().PublishedAt}>{" · " + d().PublishedAt}</Show>
                </div>
              </div>
              <Show when={hasHistory()}>
                <div class="detail-history">
                  <PriceChart points={history()} />
                </div>
              </Show>
            </div>
            <div class="detail-fav">
              <button
                type="button"
                class="btn fav-btn"
                aria-pressed={detailFav() === true}
                onClick={() => void toggleDetailFavorite()}
              >
                <Icon name="heart" filled={detailFav() === true} />
                {detailFav() ? "Elimină din favorite" : "Adaugă la favorite"}
                <Shine n={favSweep()} />
              </button>
            </div>
            <Show when={params().length > 0}>
              <div class="detail-sec">
                <div class="detail-params">
                  <For each={params()}>
                    {(param) => (
                      <div class="param-row">
                        <span class="param-key">{param.Key || "—"}</span>
                        <span class="param-val">{param.Value}</span>
                      </div>
                    )}
                  </For>
                </div>
              </div>
            </Show>
            <Show when={d().SellerName}>
              <SellerSection detail={d()} />
            </Show>
          </div>
        </aside>

        <Show when={d().Description}>
          <section class="detail-about">
            <h2>Descriere</h2>
            <p class="detail-desc">{d().Description}</p>
          </section>
        </Show>

        {/* Portal la body: panoul .glass al detaliului poartă
            backdrop-filter, iar fixed inset-0 montat în interiorul lui ar
            fi prins în chenarul panoului (vezi SellerSection). */}
        <Show when={lightboxOpen() && images().length > 0}>
          <Lightbox
            images={images()}
            index={galleryIdx()}
            onIndex={setGalleryIdx}
            onClose={() => setLightboxOpen(false)}
          />
        </Show>
        <Show when={historyOpen() && (detailChanges()?.length ?? 0) > 0}>
          <Portal>
            <ChangeHistoryPopup
              label={String(d().ID || "").replace(/^ID/, "")}
              groups={detailChanges() ?? []}
              onClose={() => setHistoryOpen(false)}
            />
          </Portal>
        </Show>
      </div>
    );
  };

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
            <div class="ambient" aria-hidden="true" />
            {/* Favorites */}
            <Show when={activeTab()?.kind === "favorites"}>
              <div class="page">
                <div class="page-header">
                  <h1 class="page-title">
                    Favorite
                    <Show when={favRows()}>
                      <span class="page-count">{(favRows() ?? []).length}</span>
                    </Show>
                  </h1>
                  <Show when={favLoading() && favRows()}>
                    <span class="spinner" role="status" aria-label="Se încarcă…" />
                  </Show>
                </div>
                <div class="scroll-container">
                  <Show when={favLoading() && !favRows() && !favStatus()}>
                    <Skeleton />
                  </Show>
                  <Show when={favStatus() && !favRows()}>
                    <StateView icon="alert" tone="error" title="Nu s-au putut încărca favoritele" body={favStatus()}>
                      <button type="button" class="btn btn-primary" onClick={() => void loadFavorites()}>
                        <Icon name="refresh" /> Reîncearcă
                      </button>
                      <button type="button" class="btn" onClick={openAccountTab}>
                        <Icon name="user" /> Deschide Cont
                      </button>
                    </StateView>
                  </Show>
                  <Show when={favStatus() && favRows()}>
                    <div class="notice" data-kind="error" role="alert">
                      <Icon name="alert" />
                      <span>{favStatus()}</span>
                    </div>
                  </Show>
                  <Show when={favRows()}>
                    {(rows) => (
                      <Show
                        when={rows().length > 0}
                        fallback={
                          <Show when={!favStatus()}>
                            <StateView
                              icon="heart"
                              title="Nicio favorită încă"
                              body="Anunțurile salvate în aplicație rămân aici, chiar și fără cont OLX. Conectează-te din fila „Cont” pentru favoritele contului tău."
                            />
                          </Show>
                        }
                      >
                        <div class="results">
                          <For each={rows()}>
                            {(row) => (
                              <ResultRow
                                listing={row.listing}
                                priceHistory={row.priceHistory ?? null}
                                interactive
                                thumb={
                                  // Favorites rows load through the Go image
                                  // store's disk cache: after the first view the
                                  // pictures are local, no CDN refetch on reopen.
                                  <CachedImg
                                    tabId={activeTabId()}
                                    url={row.listing.ImageURL}
                                    w={240}
                                    h={180}
                                    fallback={
                                      <div class="result-thumb-placeholder">
                                        <Icon name="image" size={20} />
                                      </div>
                                    }
                                  />
                                }
                                rowProps={{
                                  tabindex: 0,
                                  role: "link",
                                  onClick: () => openListingNewTab(row.listing, true),
                                  onKeyDown: (e) => {
                                    if (e.target !== e.currentTarget) return;
                                    if (e.key === "Enter") {
                                      e.preventDefault();
                                      openListingNewTab(row.listing, true);
                                    }
                                  },
                                  onMouseDown: (e) => {
                                    if (e.button === 1) e.preventDefault();
                                  },
                                  onAuxClick: (e) => {
                                    if (e.button === 1) {
                                      e.preventDefault();
                                      e.stopPropagation();
                                      openListingNewTab(row.listing, false);
                                    }
                                  },
                                  onContextMenu: (e) => showCardMenu(e, row.listing),
                                }}
                                badge={
                                  <span class="badge badge-source" data-source={row.source}>
                                    {row.source === "local" ? "salvat local" : "cont OLX"}
                                  </span>
                                }
                                action={() => (
                                  <button
                                    type="button"
                                    class="icon-btn fav-remove"
                                    aria-label="Elimină din favorite"
                                    title="Elimină din favorite"
                                    onClick={(e) => {
                                      e.stopPropagation();
                                      removeFavorite(row);
                                    }}
                                  >
                                    <Icon name="heart" filled />
                                  </button>
                                )}
                              />
                            )}
                          </For>
                        </div>
                      </Show>
                    )}
                  </Show>
                </div>
              </div>
            </Show>

            {/* Account */}
            <Show when={activeTab()?.kind === "account"}>
              <div class="page">
                <div class="page-header">
                  <h1 class="page-title">Cont</h1>
                </div>
                <div class="scroll-container">
                  <div class="account">
                    <section class="acct-panel acct-connect glass glass-quiet" aria-labelledby="acct-connect">
                      <h2 id="acct-connect">Conectare</h2>
                      <div class="acct-actions">
                        <button
                          type="button"
                          class="btn btn-primary btn-lg"
                          aria-busy={acctBusy() === "signin"}
                          disabled={acctBusy() === "signin"}
                          onClick={() => void doSignIn()}
                        >
                          <Show when={acctBusy() === "signin"} fallback={<Icon name="globe" />}>
                            <span class="spinner" />
                          </Show>
                          Conectează-te (browser)
                        </button>
                      </div>
                      <form
                        class="field-grid"
                        onSubmit={(e) => {
                          e.preventDefault();
                          void doLogin();
                        }}
                      >
                        <label class="field">
                          Utilizator
                          <input
                            class="input"
                            type="text"
                            autocomplete="username"
                            value={acctUser()}
                            onInput={(e) => setAcctUser((e.currentTarget as HTMLInputElement).value)}
                          />
                        </label>
                        <label class="field">
                          Parolă
                          <input
                            class="input"
                            type="password"
                            autocomplete="current-password"
                            value={acctPass()}
                            onInput={(e) => setAcctPass((e.currentTarget as HTMLInputElement).value)}
                          />
                        </label>
                        <div class="acct-actions">
                          <button
                            type="submit"
                            class="btn"
                            aria-busy={acctBusy() === "login"}
                            disabled={acctBusy() === "login"}
                          >
                            <Show when={acctBusy() === "login"}>
                              <span class="spinner" />
                            </Show>
                            Autentificare
                          </button>
                        </div>
                      </form>
                      <Show when={acctStatus()}>
                        <div class="notice" data-kind={acctState() === 2 ? "error" : "neutral"} role="status">
                          <Icon name={acctState() === 2 ? "alert" : "info"} />
                          <span>{acctStatus()}</span>
                        </div>
                      </Show>
                    </section>

                    <section class="acct-panel acct-session glass glass-quiet" aria-labelledby="acct-session">
                      <h2 id="acct-session">Sesiune</h2>
                      <div class="flags">
                        <span class="flag" data-on={importedFlag()}>
                          <Show when={importedFlag()} fallback={<span class="flag-off" />}>
                            <Icon name="check" />
                          </Show>
                          Importat: {importedFlag() ? "da" : "nu"}
                        </span>
                        <span class="flag" data-on={savedFlag()}>
                          <Show when={savedFlag()} fallback={<span class="flag-off" />}>
                            <Icon name="check" />
                          </Show>
                          Salvat: {savedFlag() ? "da" : "nu"}
                        </span>
                      </div>
                      <div class="acct-actions">
                        <button
                          type="button"
                          class="btn btn-danger"
                          aria-busy={acctBusy() === "logout"}
                          disabled={acctBusy() === "logout"}
                          onClick={() => void doLogout()}
                        >
                          <Show when={acctBusy() === "logout"} fallback={<Icon name="logout" />}>
                            <span class="spinner" />
                          </Show>
                          Deconectare
                        </button>
                      </div>
                    </section>

                    <section class="acct-panel acct-import glass glass-quiet" aria-labelledby="acct-import">
                      <h2 id="acct-import">Import</h2>
                      <textarea
                        class="input"
                        aria-labelledby="acct-import"
                        spellcheck={false}
                        value={importRaw()}
                        onInput={(e) => setImportRaw((e.currentTarget as HTMLTextAreaElement).value)}
                        rows={4}
                      />
                      <div class="acct-actions">
                        <button
                          type="button"
                          class="btn"
                          aria-busy={acctBusy() === "import"}
                          disabled={acctBusy() === "import"}
                          onClick={() => void doImport()}
                        >
                          <Show when={acctBusy() === "import"}>
                            <span class="spinner" />
                          </Show>
                          Importă sesiune
                        </button>
                      </div>
                    </section>
                  </div>
                </div>
              </div>
            </Show>

            {/* Search and listing */}
            <Show when={activeTab()?.kind === "search" || activeTab()?.kind === "listing"}>
              <Show
                when={activePage()}
                fallback={
                  <StateView
                    icon="search"
                    title="Caută pe olx.ro"
                    body="Scrie ce cauți sau alege o categorie, sau lipește un link de anunț OLX."
                  />
                }
              >
                {(p) => (
                  <div class="page">
                    <div class="page-head">
                      <div class="cmdbar glass glass-quiet" role="search">
                        <div class="cmdbar-nav">
                          <button
                            type="button"
                            class="icon-btn"
                            aria-label="Înapoi"
                            title="Înapoi (Alt+←)"
                            onClick={goBack}
                            disabled={!p().backEnabled}
                          >
                            <Icon name="back" />
                          </button>
                          <button
                            type="button"
                            class="icon-btn"
                            aria-label="Înainte"
                            title="Înainte (Alt+→)"
                            onClick={goForward}
                            disabled={!p().forwardEnabled}
                          >
                            <Icon name="forward" />
                          </button>
                        </div>
                        <label class="search-field">
                          <Icon name="search" />
                          <input
                            ref={(el) => (queryRef = el)}
                            type="text"
                            aria-label="Căutare"
                            placeholder="Ce cauți?"
                            value={p().queryText}
                            onKeyDown={(e) => {
                              if (e.key === "Enter") doSearch((e.currentTarget as HTMLInputElement).value);
                            }}
                          />
                        </label>
                        <button
                          type="button"
                          class="btn btn-primary btn-lg"
                          onClick={() => doSearch(queryRef?.value ?? p().queryText)}
                        >
                          Caută
                        </button>
                      </div>

                      <div class="chips" role="group" aria-label="Filtre">
                        <label class="chip glass glass-quiet">
                          <span class="chip-label">Preț de la</span>
                          <input
                            type="text"
                            inputmode="numeric"
                            value={priceFrom()}
                            onInput={(e) => setPriceFrom((e.currentTarget as HTMLInputElement).value)}
                            onKeyDown={(e) => {
                              if (e.key === "Enter") applyFilter();
                            }}
                          />
                        </label>
                        <label class="chip glass glass-quiet">
                          <span class="chip-label">până la</span>
                          <input
                            type="text"
                            inputmode="numeric"
                            value={priceTo()}
                            onInput={(e) => setPriceTo((e.currentTarget as HTMLInputElement).value)}
                            onKeyDown={(e) => {
                              if (e.key === "Enter") applyFilter();
                            }}
                          />
                        </label>
                        {/* Always visible: the category picker keeps its
                            own tree supply (TabService.Categories), so a
                            fresh tab can search by category too. */}
                        <CategorySelect
                          value={p().categoryId ?? ""}
                          categories={p().filters?.Categories ?? undefined}
                          onChange={onCategoryChange}
                        />
                        <SortSelect
                          value={p().sort ?? ""}
                          onChange={onSortChange}
                        />
                        <button type="button" class="chip chip-btn glass glass-quiet" onClick={applyFilter}>
                          Aplică
                        </button>
                      </div>
                      <Show when={p().filterNote}>
                        <div class="filter-note">
                          <Icon name="info" />
                          <span>{p().filterNote}</span>
                        </div>
                      </Show>

                      <Show when={(p().status && !stateOf(p())) || p().meta}>
                        <div class="summary" data-kind={p().statusKind}>
                          <span class="summary-text">
                            <Show when={p().statusKind === "loading" || p().refreshing}>
                              <span class="spinner" />
                            </Show>
                            <Show when={p().statusKind === "error" && !stateOf(p())}>
                              <Icon name="alert" />
                            </Show>
                            <Show when={p().statusKind === "cache"}>
                              <Icon name="clock" />
                            </Show>
                            <Show when={p().status && !stateOf(p())}>
                              <span role={p().statusKind === "error" ? "alert" : "status"}>{p().status}</span>
                            </Show>
                          </span>
                          <Show when={p().meta}>
                            <span class="summary-meta">
                              {p().meta}
                              {/* The change-history link exists only when
                                  the local history actually recorded this
                                  ad — never a dead link. */}
                              <Show when={p().mode === "detail" && p().detail && (detailChanges()?.length ?? 0) > 0}>
                                <button
                                  type="button"
                                  class="chg-link"
                                  title="Vezi istoricul modificărilor anunțului"
                                  onClick={() => setHistoryOpen(true)}
                                >
                                  istoric modificări
                                </button>
                              </Show>
                            </span>
                          </Show>
                        </div>
                      </Show>
                    </div>

                    <div class="scroll-container" ref={attachScroll} onScroll={handleScroll}>
                      <Show when={p().loading}>
                        <Skeleton />
                      </Show>

                      <Show when={p().mode === "results" && !p().loading}>
                        <Show when={stateOf(p()) === "error"}>
                          <ErrorState p={p()} />
                        </Show>
                        <Show when={stateOf(p()) === "first"}>
                          <StateView
                            icon="search"
                            title="Caută pe olx.ro"
                            body={p().status || "Scrie ce cauți sau alege o categorie."}
                          />
                        </Show>
                        <Show when={stateOf(p()) === "empty"}>
                          <StateView
                            icon="inbox"
                            title="Fără rezultate"
                            body={p().status || "Niciun rezultat pentru această căutare."}
                          >
                            <Show when={p().priceFrom || p().priceTo}>
                              <button type="button" class="btn" onClick={clearPriceFilter}>
                                Șterge filtrul de preț
                              </button>
                            </Show>
                          </StateView>
                        </Show>
                        <Show when={(p().results ?? []).length > 0}>
                          <div class="results">
                            <For each={p().results ?? []}>
                              {(l) => (
                                <ResultRow
                                  listing={l}
                                  rowProps={{
                                    tabindex: 0,
                                    role: "link",
                                    onClick: (e) => {
                                      if (e.ctrlKey) openListingNewTab(l, true);
                                      else openListing(l);
                                    },
                                    onKeyDown: (e) => {
                                      if (e.target !== e.currentTarget) return;
                                      if (e.key === "Enter") {
                                        e.preventDefault();
                                        if (e.ctrlKey) openListingNewTab(l, true);
                                        else openListing(l);
                                      }
                                    },
                                    onMouseDown: (e) => {
                                      if (e.button === 1) e.preventDefault();
                                    },
                                    onAuxClick: (e) => {
                                      if (e.button === 1) {
                                        e.preventDefault();
                                        e.stopPropagation();
                                        openListingNewTab(l, false);
                                      }
                                    },
                                    onContextMenu: (e) => showCardMenu(e, l),
                                  }}
                                />
                              )}
                            </For>
                          </div>
                        </Show>
                        <Pager p={p()} />
                      </Show>

                      <Show when={p().mode === "detail" && p().detail}>
                        {(d) => (
                          <Show when={!p().loading} fallback={<Skeleton />}>
                            <DetailView d={d() as ListingDetail} history={detailHistory()} />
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
          <ContextMenu
            x={m().x}
            y={m().y}
            label="Acțiuni anunț"
            items={[
              {
                label: "Deschide în tab nou în fundal",
                icon: "newTab",
                onSelect: () => {
                  openListingNewTab(m().listing, false);
                  closeMenus();
                },
              },
              { label: "Favorite", icon: "heart", onSelect: () => void toggleListingFavorite(m().listing) },
              { label: "Copiază linkul", icon: "link", onSelect: () => void copyLink(m().listing.URL) },
            ]}
          />
        )}
      </Show>

      {/* tab context menu */}
      <Show when={tabMenu()}>
        {(m) => (
          <ContextMenu
            x={m().x}
            y={m().y}
            label="Acțiuni filă"
            items={[
              {
                label: "Închide celelalte file",
                icon: "close",
                onSelect: () => {
                  void TabService.CloseOthers(m().tabId);
                  closeMenus();
                },
              },
            ]}
          />
        )}
      </Show>

      {/* The single shared hover-glass element for result/favorites lists. */}
      <RowSheen />

      <Toasts />
    </>
  );
}
