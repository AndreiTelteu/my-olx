# Wails v3 migration — feature inventory

- **Date:** 2026-12 (research task, approved by the user)
- **Status:** research only; no implementation. Companion decision draft:
  `docs/decisions/ADR-012-wails3-migration.md`.
- **Design reference:** `remake-wails/` (Wails v3.1.0 + SolidJS design mock,
  verified working: frameless window, `BackgroundTypeTranslucent` +
  Windows `BackdropType: Acrylic` (creation-time-only), custom glass
  titlebar via `--wails-draggable`, liquid-glass CSS incl. SVG
  `feDisplacementMap` refraction, moving tab-highlight pill). Do not
  modify it.

## How to read this document

Every feature below carries four fields:

- **Today** — where the behavior lives now (package/file).
- **Fate** — one of:
  - **reuse as-is** — leaf package, compiles and behaves identically in
    the Wails binary (no CGO, no gogpu, no UI imports);
  - **service** — stays Go, is exposed to the frontend through a Wails
    service/binding (method calls + events), code mostly preserved;
  - **frontend** — reimplemented as SolidJS state/components over real
    data delivered by services;
  - **deleted** — exists only because of gogpu; dies with it.
- **Target** — the concrete new location (Go service or frontend store/component).
- **Risks** — what can go wrong or needs a decision.

The split below is the summary; the features are the evidence.

## Package fate map

| Package | Role today | Fate |
|---|---|---|
| `internal/olx/client` | HTTP politicos, URL builder, image client, token/auth probes, typed errors | **reuse as-is** (untouched; AGENTS.md forbids scraping changes) |
| `internal/olx/parser` | DOM/JSON-LD parsing, golden fixtures | **reuse as-is** (golden tests unaffected) |
| `internal/olx/models` | data contracts | **reuse as-is** |
| `internal/cache` | TTL/LRU page cache | **reuse as-is** |
| `internal/persistence` | `workspace.json` v2, atomic save, recovery | **reuse as-is** (leaf; schema unchanged; callers change) |
| `internal/session` | DPAPI cookie jar, renewal token, import, logout | **reuse as-is** |
| `internal/session/browser` | ADR-011 Edge/Chrome DevTools sign-in | **reuse as-is** |
| `internal/imgcache` | dedup/decode/scale + LRU memory + disk cache | **reuse as-is**; delivery shape changes (Go `image.Image` is not webview-consumable — see F1) |
| `internal/crash` | crash reports, action trace, guarded goroutines | **reuse as-is**; trace sources change |
| `internal/winbounds` | Win32 window read/set, monitors, pure `ClampPosition` | **deleted at cutover**; window APIs move to Wails runtime; the pure clamp function is relocated (no OS code) |
| `internal/app` | bootstrap, `uiRunner`, tab mirror, services (search/account/images), window state mapping | **service layer** — `searchService`, `accountService`, `imageService`, `pageMemory`, `tabMirror` logic preserved nearly verbatim; `app.go` gogpu bootstrap and `uiRunner` deleted/replaced |
| `internal/ui` | all gogpu widgets (shell, tabs, pages, panels, gestures, theme, painters) | **deleted at cutover**; replaced by the SolidJS frontend |
| `cmd/olx-native` | gogpu binary (blank `gg/gpu` import) | **stays untouched until cutover** (parallel run), then replaced |
| `cmd/olx-native-wails` | — | **new** parallel binary (M1..M4), becomes the only binary at M5 |
| `internal/ui` tests (dispatch harness, screenshots, redesign/stage tests) | offline gogpu harnesses | **deleted with the package**; replaced by offline frontend tests (mocked bindings) + service-level Go tests |
| `tools` (rsrc icon) | PE icon resource attempt (documented impossible with gogpu) | **obsolete**: Wails build embeds `appicon` properly |

`CGO_ENABLED=0` stays mandatory and is verified for Wails v3.1.0
(`remake-wails` builds and runs with it — purego, no cgo).

---

## A. Window & shell

### A1. Native window, dark-only design, real transparency (glass)

- **Today:** `internal/app/app.go` (`gogpu.NewApp` with `WithTransparent(true)`,
  `transparentRootTheme()`); glass fills painted in `internal/ui/theme.go` +
  `internal/ui/painters.go` (`GlassRail` α 0.72, `GlassSurface` α 0.94).
  Honest upstream block: `gg` clears the swapchain opaque, so alpha reaches
  DWM as 1 — the see-through never composites today (DESIGN.md "Glass").
- **Fate:** frontend (CSS) + Wails window options.
- **Target:** `BackgroundTypeTranslucent` + `Windows.BackdropType: Acrylic`
  set once at creation in `cmd/olx-native-wails/main.go` (v3.1.0:
  creation-time-only, verified in remake-wails); liquid-glass CSS recipes
  ported from `remake-wails/frontend`. Theme tokens (`internal/ui/theme.go`,
  DESIGN.md frontmatter) become CSS custom properties in the frontend.
- **Risks:** Windows older than build 22621 silently degrade (accent
  blur-behind) — must be disclosed honestly in the UI like remake-wails
  does; the DESIGN.md upstream-block note becomes obsolete (rewrite that
  section when cutover lands).

### A2. Window geometry: persist / restore / clamp to monitors

- **Today:** `internal/app/app.go` (`restorePlacement`, `watchBounds`
  500 ms poll, final direct read after `desktop.Run`),
  `internal/app/windowstate.go` (`restoredSize`, `clampSize`,
  `windowStateFromBounds`), `internal/winbounds` (`Read` by title+PID via
  EnumWindows, `SetPosition`, `Monitors`, pure `ClampPosition`), schema
  `persistence.WindowState` (`position_set/x/y/width/height/maximized/scale`,
  DIP units).
- **Fate:** service + Wails runtime APIs; schema **unchanged**.
- **Target:** startup restore sets size in `WebviewWindowOptions`
  (`Width/Height/MinWidth/MinHeight`), then position via
  `window.SetPosition`, maximize via `window.Maximise`/`SetFullscreen-free`
  maximized state; live geometry from Wails events (`WindowDidMove`,
  `WindowDidResize`, `WindowDidMaximise/Restore` — pushed to a Go listener
  or polled on save); final read in the app shutdown hook
  (`application.OnShutdown` / window close hook) replaces the post-`Run`
  direct read. `ClampPosition` (pure, in `internal/winbounds/winbounds.go`,
  no build tag) moves to a small OS-free package (e.g. `internal/app` or
  `internal/geometry`); monitor enumeration uses Wails screen APIs.
- **Risks:** (1) Wails size/position units vs the DIP convention in the
  schema — must be verified in M1 and mapped so **old v2 documents restore
  identically** (this is the one place the schema is at risk; the fields do
  not change, the *semantics of the producer* do); (2) frameless windows
  report client-area geometry (no OS titlebar) — sizes saved by the old
  binary include the titlebar height; verify and, if needed, compensate on
  restore (one-time, honest); (3) maximized-state read + "restored
  geometry" semantics of `GetWindowPlacement` must be reproduced
  (Wails exposes `IsMaximised` and position/size separately — verify the
  maximized window's saved x/y still match the restore flow); (4) save
  timing: `OnShutdown` must run while the window handle is still valid.

### A3. Window chrome: titlebar, min/max/close, min size

- **Today:** OS titlebar with the app title (`opts.Title`, the winbounds
  matching contract); min size 640×640 DIP (`internal/app/app.go`
  `minWindowSize`, also `windowstate.go`).
- **Fate:** frontend + Wails window API.
- **Target:** `Frameless: true`; custom glass titlebar ported from
  remake-wails (`--wails-draggable: drag` regions, `no-drag` on buttons;
  min/max/close call the real `Window` API). `MinWidth/MinHeight` options
  carry 640×640 forward.
- **Risks:** the window title stops being a matching contract (winbounds is
  deleted) — rename freedom, but keep the product name for logs/data dir;
  double-click-to-maximize and Aero Snap on a frameless window must be
  verified in M1.

### A4. Keyboard shortcuts Ctrl+T / Ctrl+W / Alt+←/→ (and Ctrl+Tab)

- **Today:** `internal/ui/shortcuts.go` (`classifyAppShortcut`,
  `shortcutHost` root interceptor); Ctrl+Tab/Ctrl+Shift+Tab is a documented
  framework limitation (ADR-007 Decision 4; `tabHub.cycleTab` exists but is
  unreachable).
- **Fate:** frontend.
- **Target:** DOM `keydown` handlers in the SolidJS shell (same
  classification logic reimplemented); **Ctrl+Tab cycle becomes
  implementable** — the ADR-007 limitation and its honest report line are
  retired (manager decision whether to enable it, see open questions).
- **Risks:** browser-level shortcuts inside the webview (e.g. Ctrl+W is
  normally not consumed by WebView2, but verify each key on the real
  webview; text inputs must not swallow Alt+arrows for history).

### A5. GPU renderer knob (gg/gpu blank import, software fallback)

- **Today:** `cmd/olx-native/main.go` blank import of `github.com/gogpu/gg/gpu`;
  software fallback documented (`GOGPU_GRAPHICS_API=software`).
- **Fate:** deleted.
- **Target:** rendering is WebView2's; no Go renderer knob exists anymore.
  The old binary keeps its behavior until cutover.
- **Risks:** none (README "Known limitations" section must be rewritten in
  Romanian at cutover).

---

## B. Tabs

### B1. Tab strip: open/close/select, "+", active state, spinner

- **Today:** `internal/ui/tabstrip.go` (custom painted strip — stock
  `tabview` cannot host dynamic tabs, ADR-006), `internal/ui/tabhub.go`
  (state machine: `insertItem`, `closeTab`, `closeOthers`, `selectItem`,
  `cycleTab`, browser close-selection rule).
- **Fate:** frontend.
- **Target:** SolidJS tab strip component + store; the moving glass pill
  from remake-wails replaces the painted active row. Strip context menu
  ("Închide fila", "Închide celelalte file" — browsable tabs only).
- **Risks:** none conceptual; the state machine must be ported exactly
  (selection-shift rule, fixed-tabs-always-last, non-closeable singletons)
  and pinned by offline store tests.

### B2. Singleton fixed tabs: Favorites ("Favorite") and Account ("Cont")

- **Today:** `internal/ui/tabhub.go` (`FixedFavoritesID`/`FixedAccountID`,
  `newFixedItem`, non-closeable, always last, honest-unavailable fallback
  when wiring is nil), kinds `"favorites"`/`"account"` in persistence.
- **Fate:** frontend, semantics preserved.
- **Target:** same singleton rule in the frontend store; restore mapping
  (`internal/app/tabs.go` `restoreTabs` maps persisted fixed-tab ids onto
  reserved ids) stays in Go.
- **Risks:** logout reset chain (`onLoggedOut` clears favorites panel and
  detail hearts) must move to a reactive frontend effect driven by the
  login-state event.

### B3. Per-tab request slots: supersede, cancel on close, delivery guard

- **Today:** `internal/app/search.go` (`tabSlot`, `begin`, `CloseTab`,
  `deliverable`, `deliver`), wired into `internal/ui/wiring.go`
  (`TabWiring` contract), app-lifetime ctx (`stop()` at exit),
  `imageService.CancelTab` chained via `onCloseTab`.
- **Fate:** service (unchanged semantics; delivery mechanism changes).
- **Target:** the slot logic stays verbatim in the Go service layer. The
  `uiRunner` (UI-thread queue) is deleted: under Wails a binding call
  returns its result as a promise, so a superseded/closed tab's result is
  dropped **inside the service** (the generation guard `deliverable` runs
  before the response is returned) — no stale cross-tab data can reach the
  frontend. A late response for a closed tab resolves as dropped/aborted.
- **Risks:** promise-based delivery changes the failure shape (an aborted
  request must be distinguishable from an error so the frontend does not
  flash an honest-error state on supersede); the per-tab tests in
  `internal/app` need updating to the new delivery signature (behavioral
  assertions preserved).

### B4. TabsSnapshot → tabMirror → save at exit

- **Today:** `internal/ui/tabhub.go` `publish()` on every change;
  `internal/app/tabs.go` `tabMirror` (mutex) + `tabStatesFromSnapshot`;
  written once at exit with the final geometry.
- **Fate:** frontend is the source of truth; Go keeps the mirror.
- **Target:** the frontend store calls a workspace-service binding
  (`Workspace.UpdateTabs(snapshot)`) on every change (debounced or on
  change — same events as `publish()`); the service stores the latest
  snapshot under a mutex and the shutdown hook writes it atomically with
  the final geometry. `tabStatesFromSnapshot`/`restoreTabs`/
  `queryFromPersisted` mapping code is reused as-is.
- **Risks:** a frontend that fails to publish (crash before first publish)
  keeps the loaded document as-is — same fallback as today
  (`mirror.current()` miss); test it.

---

## C. Pages, navigation & honest states

### C1. Per-tab history (back/forward), truncation, seq identity

- **Today:** `internal/ui/page.go` (`pageView.history`, `goBack`,
  `goForward`, `step`, `updateEntryURL`, per-entry `seq` from stage-5
  corrections), persistence `history[]` + `history_index`.
- **Fate:** frontend state.
- **Target:** the history stack (URLs + descriptors + seq) moves into the
  SolidJS store per tab; fetches go through the tab service. Restore
  staging (`stageRestore`) logic moves to the store's hydration path using
  the same `TabRestore` data from Go.
- **Risks:** subtle stage-5 fixes (unique entry identity, URL-less current
  search entry, honest reversal errors arming the slot) must be reproduced
  and tested offline in the store.

### C2. Per-tab scroll: save, restore after first delivery, clamp

- **Today:** `internal/ui/page.go` (`rememberScroll`, `applyPendingScroll`,
  `onScrollChanged`), snapshot in `TabsSnapshot.Scroll`, applied clamped to
  freshly measured content.
- **Fate:** frontend.
- **Target:** `scrollTop` of the results container captured in the store;
  applied after the first delivery for a restored tab (data from the
  page-memory path first, then the polite re-fetch); clamping is natural in
  the DOM (browser clamps scrollTop to content height).
- **Risks:** virtualization (if adopted for long result lists) changes
  scroll-offset semantics — either keep natural scroll or account for the
  virtual window when restoring (honest behavior required either way).

### C3. Search page: organic results, promoted markers, provenance line

- **Today:** parse `internal/olx/parser` (`isPromotedHref` — promoted is
  marked, never reordered, `models.ListingSummary.Promoted`); render
  `internal/ui/results.go` + `internal/ui/page.go` (status line: count +
  provenance dot — loading Accent / cache Warning / error Danger;
  `fetchedLabel`); first-page panel with three real example searches.
- **Fate:** data reuse as-is; render frontend.
- **Target:** results become a SolidJS list fed by the search binding;
  promoted capsule, "Negociabil", tabular price column per DESIGN.md;
  provenance line shows count + dot + "din cache" + fetch time.
- **Risks:** visual fidelity to DESIGN.md is a craft task, not a risk;
  keep the honest no-reorder rule visible (promoted capsule, never
  re-sorted).

### C4. Listing detail: gallery, description, parameters, decision panel

- **Today:** `internal/ui/detailview.go` (two-column ≥988px, gallery strip,
  `paramTable`, side decision panel, honest image placeholders), heart
  button (`heartButton`) wired to `FavoriteState`/`ToggleFavorite`.
- **Fate:** frontend; data/images via services.
- **Target:** SolidJS detail view; gallery images through the image
  service (variant URLs unchanged); heart states
  (unverified / verified / busy / failed) as real states.
- **Risks:** image aspect handling moves from pre-scaled boxes to CSS
  (cover/contain) — pre-scaling in `imgcache` stays (politeness/bytes),
  see F1.

### C5. Honest error and loading states (all pages)

- **Today:** `ui.DeliveryErrorKind`
  (`ErrKindCaptcha/AntiBot/RateLimit/NotFound/LoginRequired/FeatureUnavailable/Other`),
  mapped by `mapClientError` (`internal/app/search.go`); rendered as
  honest Romanian messages with recovery actions ("Reîncearcă"),
  restored-tab errors arm the slot (no stuck "Se încarcă…"), loading
  skeletons without fake numbers.
- **Fate:** mapping **reuse as-is** (Go); rendering frontend.
- **Target:** `mapClientError` stays in the service; the frontend maps
  kinds to Romanian copy/components (same texts as today).
- **Risks:** none if the kinds contract is carried over verbatim; the
  result of a superseded request must not render as an error (B3).

### C6. CAPTCHA / anti-bot honest reporting

- **Today:** `internal/olx/client/errors.go` (`CaptchaDetected`,
  `AntiBotDetected`, `classifyStatus`, `ClassifyBody` — block pages served
  with 200), surfaced as honest states; app never bypasses (ADR-002/005).
- **Fate:** **reuse as-is.**
- **Target:** untouched; frontend only renders the kinds.
- **Risks:** none (do not touch the client).

### C7. Filters: price interval via verified URL keys, disabled groups honesty

- **Today:** panel `internal/ui/filters.go` (`buildFilterQuery` —
  `search[filter_float_price:from|to]`, page reset to 1), honest disabled
  groups line, "Șterge filtrele" only when filters exist, sync from
  `SearchDelivery.Filters`; typed refusal of unverified keys in
  `client.SearchURL`; persistence in `QueryState.Filters`.
- **Fate:** logic reuse as-is (Go URL build + validation); form frontend.
- **Target:** `SearchQuery.Filters` built by the frontend from form
  fields? No — keep `buildFilterQuery` semantics in the frontend store
  (pure function, testable) and let `client.SearchURL` keep refusing
  unverified keys; the honest disabled line stays.
- **Risks:** the frontend must keep sending only the price keys; a server
  404 on a future key must render honestly (the refusal path already
  exists in Go — do not reimplement filters in a way that bypasses it).

### C8. Categories: slug-chain picker

- **Today:** `internal/ui/categories.go` (`buildCategoryTree` two levels,
  `categorySelection`), picker as context-menu path (ADR-006);
  `SearchQuery.CategoryID` slug chain; verified URL shapes
  (`/<a>/`, `/<a>/<b>/`, `/<a>/<b>/q-<text>/`, `?page=N`).
- **Fate:** picker frontend; URL build reuse as-is.
- **Target:** category picker as a frontend dropdown/context menu fed by
  `SearchFilters` category data; `client.SearchURL` refusals unchanged.
- **Risks:** none beyond fidelity; the honest "exactly two levels" line
  stays.

### C9. Pagination

- **Today:** `internal/ui/searchpanel.go` (`paginationRow`, `pageButton`,
  window of pages, clamp), `page.go` `gotoPage`; "pagina X din Y" only
  when OLX publishes it; hidden in detail view.
- **Fate:** frontend.
- **Target:** SolidJS pagination footer; `SearchQuery.Page` through the
  store; integrated with per-tab history (each page is a history entry).
- **Risks:** none.

### C10. URL reversal for URL-only history entries (v1 restore path)

- **Today:** `internal/app/search.go` `queryFromSearchURL` (q-slug reversal,
  category chains, refusals), honest error delivered synchronously with
  the slot armed.
- **Fate:** **reuse as-is** in the service.
- **Target:** identical function, exposed via the tab service
  (`SearchFromURL`).
- **Risks:** none; tests exist and carry over.

### C11. Page memory (ADR-009) — remembered pages for restored tabs

- **Today:** `internal/app/pagememory.go` (`<data>/pages/<sha256>.json`,
  max 100, atomic, public data only — `Favorited` stripped), synchronous
  recall via `ui.PageMemory` (`RememberedSearch`/`RememberedListing`);
  shown with provenance, then polite re-fetch.
- **Fate:** **reuse as-is** (Go).
- **Target:** same package; the store calls the service binding at tab
  activation before issuing the polite re-fetch.
- **Risks:** recall must remain synchronous-feeling in the UI (one fast
  local call — fine over Wails bindings).

### C12. Context menu on result cards + copy link

- **Today:** `internal/ui/gesture.go` (`classifyCardGesture`,
  `cardIndexAt` — pure functions, tested offline), `gesturehost.go`
  (delivery into gogpu events), menu entries "Deschide în tab nou" /
  "Deschide în fundal" / "Copiază linkul" (detail page: copy link only —
  honest rule), clipboard via `widget.ClipboardWrite`.
- **Fate:** frontend.
- **Target:** DOM events (`contextmenu`, `auxclick` button=1,
  `click`+`ctrlKey`) on result rows; custom context menu component
  (overlay); clipboard via `navigator.clipboard.writeText` (webview has
  real system clipboard access) — no Go clipboard service needed.
- **Risks:** middle-click default behaviors in the webview (autoscroll)
  must be suppressed for rows; pure-function gesture tests are replaced by
  simpler DOM-based logic (no hit-test math needed — DOM gives the row).

---

## D. Images

### D1. Async image pipeline: dedup, decode, scale, LRU memory + disk cache

- **Today:** `internal/imgcache` (Fetcher seam, worker pool, LRU memory,
  disk cache `<data>/images` 128 MB cap, LRU-by-mtime cleanup, 30-day max
  age, atomic writes, corrupt-file refetch, throttle), `internal/app/images.go`
  (`imageService`, per-tab open-slot guard, gallery variant rewrite,
  `uiRunner` delivery).
- **Fate:** **reuse as-is** (Go) except the delivery payload.
- **Target:** the store keeps dedup/caching/scaling. The delivery changes
  from `image.Image` on the UI thread to webview-consumable bytes: encode
  the scaled image to PNG/JPEG and deliver as base64 data-URL (or a custom
  asset-handler URL keyed by request hash) rendered by `<img>`. The
  per-tab guard (`open` map + `CancelTab`) stays in the service.
- **Risks:** (1) transport decision — base64 is simple, +33% size; a custom
  asset protocol is leaner but more code; needs a decision (open question);
  (2) `imgcache`'s memory LRU holds decoded `image.Image` — still useful
  (re-encode on repeat request) but the frontend will also cache decoded
  bitmaps in the DOM; acceptable; (3) the `deliver func(func())` seam
  (currently `runner.RunOnUI`) becomes a no-arg callback — small seam
  change, tests carry over.

### D2. Gallery variant URLs (CDN `;s=WxH` rewrite, 720×450)

- **Today:** `internal/olx/client/image.go` `GalleryVariantURL`;
  `internal/app/images.go` constants.
- **Fate:** **reuse as-is.**
- **Target:** unchanged in the service.
- **Risks:** none.

### D3. Honest image states (placeholder / failed / absent)

- **Today:** rendered in `internal/ui/detailview.go`, `results.go`,
  `internal/ui/images.go` (ui side).
- **Fate:** frontend.
- **Target:** SolidJS image component with loading/error/empty states and
  Romanian failure line, identical honesty.
- **Risks:** none.

---

## E. Favorites, account & session

### E1. Favorites panel: remote account list, "necesită cont" honesty

- **Today:** `internal/ui/favoritespanel.go` + `internal/app/account.go`
  `FetchFavorites` (token path via `observedAds`, else cookie path via
  `ParseFavorites`; `LoginRequired` + `Expired` honest expiry marking
  `SetAuthenticated(false)`; heart column removal only after olx.ro
  accepted).
- **Fate:** service reuse; panel frontend.
- **Target:** `accountService.FetchFavorites` unchanged; SolidJS favorites
  panel with rows, heart, honest login-required state.
- **Risks:** none (logic preserved).

### E2. Heart state & toggle (ADR-010): verified mutation, one renewal retry

- **Today:** `internal/app/favorites.go` (`FavoriteState` — unknown stays
  unknown; `ToggleFavorite` — success only after server acceptance, token
  renewal retry once, in-memory token only), `client.SetFavorite` REST
  calls, cross-tab propagation via `tabHub.favoriteChanged`.
- **Fate:** service reuse; propagation frontend.
- **Target:** identical service code; the toggle becomes a binding call;
  propagation becomes an event or direct store call from the detail view
  (both tabs' hearts + favorites list react).
- **Risks:** none (ADR-010 constraints: memory-only token, no redirect
  following, honest refusal — all in Go already).

### E3. Login honestly blocked (ADR-005): probe + DataDome message

- **Today:** `internal/app/account.go` `AttemptLogin` (`client.ProbeLogin`,
  credentials never transmitted), honest DataDome message; legacy
  credential form still exists in the account panel.
- **Fate:** **reuse as-is** (service); form frontend.
- **Target:** unchanged behavior; the account panel keeps the honest
  copy. (ADR-011 replaced the form with browser sign-in; the panel
  retains the imported-headers alternative — keep both as today.)
- **Risks:** none.

### E4. Browser sign-in (ADR-011): Edge/Chrome DevTools window, renewal token

- **Today:** `internal/session/browser` (`SignIn`, port file, CDP capture
  of access + refresh token, localStorage scan), `internal/app/signin.go`
  (`SignIn` 10-min window, `currentToken` renewal with margin,
  `forgetSignIn` wipes profile + session), `session.Store.SetRenewal`.
- **Fate:** **reuse as-is.**
- **Target:** triggered from the frontend via a binding; the browser
  window opens exactly as today (separate Edge/Chrome process, own
  profile) — nothing about the webview changes this.
- **Risks:** none technical; keep the honest never-verified-on-real-OLX
  disclosure.

### E5. Session import (paste cookie/authorization headers)

- **Today:** `internal/app/account.go` `ImportSession` + `session/import.go`
  (skip anti-bot/analytics cookies, DPAPI persist, verify against
  favorites page or `verifyToken` for bearer; reject unrecognized
  cookies honestly).
- **Fate:** **reuse as-is** (service); form frontend.
- **Target:** textarea in the account panel → binding call.
- **Risks:** none.

### E6. Logout consistency: favorites + hearts reset, session + profile wiped

- **Today:** `accountService.Logout` → `forgetSignIn` (store.Logout +
  `os.RemoveAll(browser-profile)`); `tabHub.onLoggedOut` clears favorites
  panel and all hearts; account button enabled only on verified
  `LoginLoggedIn` (stage-6 fix).
- **Fate:** service reuse; reactive reset frontend.
- **Target:** logout binding unchanged; the login-state delivery/event
  triggers the frontend reset effect (favorites → "necesită cont", hearts
  → unverified).
- **Risks:** ensure the reset is event-driven (no stale authenticated UI)
  — same invariant, new mechanism.

### E7. DPAPI session store (`session.bin`)

- **Today:** `internal/session` (jar RFC6265 subset, DPAPI Windows,
  memory-only elsewhere honestly, corrupt/future backup, versioned format).
- **Fate:** **reuse as-is.**
- **Target:** untouched; owned by the service layer; never in
  workspace.json (ADR-003).
- **Risks:** none.

### E8. Account panel: sign-in card, import form, logout, build facts

- **Today:** `internal/ui/accountpanel.go` (440px column, "Conectează-te"
  primary, disabled logout unless verified, version/stage/data-dir from
  `BuildInfo`).
- **Fate:** frontend.
- **Target:** SolidJS account panel; build facts delivered by a
  workspace-service binding.
- **Risks:** button enable/disable rules must match the verified-state
  logic exactly (stage-6 regression).

---

## F. Persistence (ADR-004 invariants)

### F1. workspace.json schema v2 — compatibility

- **Today:** `internal/persistence/workspace.go` (`Workspace`,
  `WindowState`, `TabState`, `QueryState`, `CurrentVersion = 2`); v1→v2
  migration; corrupt/future-version backups.
- **Fate:** **reuse as-is. No schema change. No version bump.**
- **Target:** identical document produced by the Wails binary. `QueryState`
  fields mirror `models.SearchQuery`; the mapping code in
  `internal/app/tabs.go` is reused.
- **Risks:** only the window-geometry *producer* changes (A2). Acceptance:
  the same v2 fixture loads and re-saves identically through the new
  wiring (existing fixture tests extended to the new mapping path).

### F2. Single atomic save at exit

- **Today:** `internal/app/app.go` end of `Run` (mirror + geometry →
  `store.Save`).
- **Fate:** service; hook moves.
- **Target:** Wails shutdown hook (`application.OnShutdown` or window
  close event, whichever runs before teardown — verify in M1) performs the
  one atomic save; temp-file + rename stays in `persistence.Store`.
- **Risks:** Wails teardown order (window destroyed before/after hook?) —
  if the hook cannot read final geometry, keep the last event-pushed
  observation (equivalent of today's watcher). Must be proven in M1.

### F3. Startup restore: tabs, active tab, polite first-activation fetch

- **Today:** `restoreTabs` + `BuildShell(ShellOptions)` + tabHub
  `setup/restoreActive/activateInitial`; restored tabs re-fetch politely
  on first activation, remembered page shown first (ADR-009).
- **Fate:** Go mapping reuse; hydration frontend.
- **Target:** the service exposes the loaded workspace (`Workspace.Load`
  result mapped to `TabRestore[]` + active id) as a binding the frontend
  calls at boot; first-activation fetch behavior lives in the store.
- **Risks:** the "never N fetches at launch" rule (only the active tab
  fetches immediately) must be explicit in the store logic.

---

## G. Diagnostics, ops & build

### G1. Crash reports + action trace

- **Today:** `internal/crash` (reporter, `Guard` on main, `Go` for
  workers, `Trace` notes — plain actions, never URLs/credentials); wired
  via `crash.NewReporter` + `Wiring.Trace`.
- **Fate:** **reuse as-is** (Go); trace sources change.
- **Target:** services call `reporter.Note` for tab/gesture-relevant
  operations received via bindings (same "plain actions" rule); worker
  goroutines keep `Reporter.Go`. Frontend JS exceptions: route
  `window.onerror`/`unhandledrejection` into a trace binding so a dead
  webview still leaves a report (new, honest surface — see open
  questions).
- **Risks:** don't let the trace capture page URLs or query text (same
  privacy rule as ADR-008).

### G2. CLI flags & data dir

- **Today:** `-data-dir`, `-version` (`cmd/olx-native/main.go`,
  `internal/app/options.go` `ResolveDataDir` → `%APPDATA%/OLX Native`).
- **Fate:** **reuse as-is.**
- **Target:** identical flags in `cmd/olx-native-wails`; data dir
  unchanged so the migration transparently adopts an existing
  workspace.json + session.bin + images cache.
- **Risks:** none. (Sharing one data dir between the parallel binaries is
  intentional for migration fidelity — document that they must not run
  simultaneously, or accept last-writer-wins like today's single instance.)

### G3. Build, version stamping, icon, portable exe

- **Today:** `scripts/build.ps1` (`-ldflags -X app.Version`), portable
  single exe, rsrc icon attempt documented impossible with gogpu.
- **Fate:** amended.
- **Target:** Wails build pipeline (Taskfile or extended `build.ps1`) with
  embedded frontend dist (`go:embed`), version stamping kept, app icon
  from `appicon.png` (real icon finally possible).
- **Risks:** WebView2 runtime dependency is new for end-user machines
  (Evergreen runtime — present on updated Win10/11); must be disclosed in
  README (Romanian) and ideally checked at startup with an honest message.
  Single-exe embedding verified in remake-wails (`bin/remake-wails.exe`
  with no DLL alongside).

### G4. Headless test harnesses (gogpu uitest, screenshots, dispatch)

- **Today:** `internal/ui/*_test.go` (dispatch harness, `OLXNATIVE_SHOTS`
  PNG states, redesign/stage regression tests), `internal/app/*_test.go`
  (services, integration scenarios).
- **Fate:** `internal/app` tests adapt; `internal/ui` tests die at
  cutover.
- **Target:** service-level Go tests keep their assertions (per-tab
  semantics, cache labels, URL reversal, favorites honesty, persistence
  scenarios — with the delivery seam updated); the frontend gets offline
  component/store tests (Vitest) with mocked bindings, replacing the
  screenshot/dispatch harnesses.
- **Risks:** parity evidence for gesture/shortcut behavior moves from Go
  pure-function tests to frontend tests + manual manager checks (as
  today's gates already do for real-mouse behavior).

### G5. Threading model (replaces ADR-008's UI-thread rules)

- **Today:** `app.Run` blocks the OS main thread; widget mutation only on
  the UI thread (`uiRunner` queue drained by the frame loop); worker
  goroutines with contexts.
- **Fate:** replaced.
- **Target:** no UI thread in Go — services run on Wails binding
  goroutines; every mutation rule from ADR-008 (full `Lifecycle`,
  no sync layout in dispatch, mount-on-first-layout) becomes moot. The
  invariants that *do* survive: per-tab contexts cancelled at exit and on
  tab close; no unbounded background work; panic → crash report, never
  recover-and-continue; deliveries guarded by the generation check.
- **Risks:** the crash `Guard` semantics change (no gogpu main loop); the
  reporter still wraps the Wails `app.Run` call and worker goroutines —
  verify a panic in a binding goroutine produces a report.

---

## Reuse / rewrite split (summary)

- **Reuse as-is, untouched:** `internal/olx` (client/parser/models),
  `internal/cache`, `internal/persistence`, `internal/session(+browser)`,
  `internal/imgcache`, `internal/crash`, `pageMemory`, plus the
  `searchService`/`accountService`/`imageService` logic bodies and the
  `tabs.go` mapping helpers.
- **Service (small adaptation, same behavior):** delivery mechanism
  (`uiRunner` → binding return values/events), per-tab guards' seam, save
  timing hook, window-geometry producer, image transport payload.
- **Frontend (rewritten in SolidJS):** everything gogpu-rendered — shell,
  tab strip, pages (results/detail/favorites/account), filters, category
  picker, pagination, gestures/context menus, shortcuts, theme/glass,
  titlebar.
- **Deleted:** `internal/ui`, `internal/winbounds`, `uiRunner`,
  `gg/gpu` import, gogpu deps, rsrc tool usage.

Feature count in this inventory: **32 tracked behaviors**
(A1–A5, B1–B4, C1–C12, D1–D3, E1–E8, F1–F3, G1–G5).

## Open questions / decisions needed

1. **Window geometry semantics** (A2/F1): Wails logical-vs-physical units,
   frameless client area vs old titlebar-inclusive sizes, maximized-state
   read, screen enumeration for the clamp. One M1 spike decides the
   mapping; the schema must not change.
2. **Image transport** (D1): base64 data-URL vs custom asset-handler URL.
3. **Ctrl+Tab cycle** (A4): implement now that it is possible (retires an
   ADR-007 honest limitation) or keep reporting it as not offered.
4. **Save-at-exit hook** (F2): verify `OnShutdown` ordering; fallback =
   last event observation.
5. **Frontend JS exceptions → crash trace** (G1): include or not.
6. **WebView2 runtime requirement** (G3): disclosure + startup check;
   acceptance on machines without it.
7. **Simultaneous runs** of the legacy and Wails binaries over one data
   dir (G2): allow (documented) or lock.
8. **Toolchain** (G3): Node/Vite enters the build (CI + build script
   changes).
