# ADR-012: Migration from gogpu/ui to Wails v3 + SolidJS

- **Stare:** Accepted (2026-12, cutover complete)
- **Data:** 2026-12
- **Înlocuiește:** ADR-001 (UI framework decision); parts of ADR-008
  (widget lifecycle & dispatch rules); the window-geometry source of
  ADR-004 (invariants kept)
- **Extinde:** ADR-002, ADR-003, ADR-004, ADR-005, ADR-006, ADR-007,
  ADR-009, ADR-010, ADR-011 (all of their decisions survive; see
  "Affected ADRs")
- **Evidence:** `docs/research/wails-migration-inventory.md` (feature
  inventory, package fate map, per-feature risks); `remake-wails/`
  (verified Wails v3.1.0 design mock — do not modify)

## Context

### Why the current stack must go

The application today is a pure-Go desktop app on **gogpu/ui v0.1.55**
(ADR-001). The stack works, but it carries real, documented pain:

1. **The glass design cannot exist.** DESIGN.md's core visual move — a
   translucent window showing the desktop through a glass tab rail — is
   blocked upstream: `gg` clears the swapchain opaque, so per-pixel alpha
   never composites at DWM (verified empirically; documented in
   DESIGN.md "Glass" and the stage-6 research). The window renders opaque
   and the design is still "waiting for upstream".
2. **Window integration is hand-rolled.** gogpu cannot read the window
   position, so `internal/winbounds` re-implements window discovery by
   EnumWindows, placement polling at 500 ms, and a final direct read at
   exit just to persist geometry (ADR-004).
3. **Framework limitations are user-visible.** Ctrl+Tab cycling is
   impossible (focus manager consumes Tab, ADR-007); setting a taskbar
   icon was impossible (stage-6, documented in README); every capability
   (right/middle/Ctrl buttons, context menus, clipboard) had to be
   verified against pinned framework sources before use (ADR-006/007/008).
4. **The custom-widget lifecycle is fragile.** ADR-008 exists because a
   custom widget with `Mount` but no `Unmount` silently never mounted,
   which killed the process on a middle-click. A mechanical tree-walk test
   has to keep enforcing the rule.

### What changed

The user approved a redesign and verified it: **`remake-wails/`** proves
**Wails v3.1.0 + SolidJS** running with `CGO_ENABLED=0` on this machine —
frameless window, `BackgroundTypeTranslucent` + `Windows.BackdropType:
Acrylic` (creation-time-only), custom glass titlebar via
`--wails-draggable`, liquid-glass CSS including real SVG
`feDisplacementMap` refraction through `backdrop-filter: url(#liquid)`,
and the moving tab-highlight pill. The acrylic OS backdrop blurs the real
desktop — not a simulation. This is the approved design direction for the
product (PRODUCT.md direction brief; dark-only, industry standard,
`#2563EB` accent, honest Romanian copy).

## Decision

1. **Framework:** Wails **v3.1.0** (pinned) with a **SolidJS** frontend
   (TypeScript, Vite build, embedded via `go:embed` into a single exe).
   `CGO_ENABLED=0` remains mandatory (verified in remake-wails: Wails v3
   uses purego on Windows).
2. **Hybrid window:** acrylic OS backdrop (`BackgroundTypeTranslucent` +
   `BackdropType: Acrylic`, set exactly once at creation) as the base
   layer + liquid-glass CSS layers refracting in-page content, per the
   verified remake-wails recipe. Frameless window with a custom glass
   titlebar (`--wails-draggable` drag surfaces; min/max/close call the
   real Wails Window API). Older Windows builds that degrade acrylic are
   disclosed honestly in the UI (never presented as full glass).
3. **Architecture mapping — the frontend never does HTTP.** All scraping,
   caching, session and persistence logic stays in Go. The current
   `internal/app` services (`searchService`, `accountService`,
   `imageService`, `pageMemory`, `tabMirror` + mapping helpers) survive
   nearly verbatim as **Wails services/bindings**:
   - **Wails service:** `internal/olx` (client/parser/models),
     `internal/cache`, `internal/session(+browser)`, `internal/imgcache`,
     `internal/crash`, `pageMemory` — leaf packages consumed by the
     service layer exactly as today.
   - **Wails services/bindings (thin adaptation):** tab search/listing
     fetches with per-tab cancellation slots; image requests (payload
     becomes webview-consumable bytes instead of `image.Image`); account
     (login probe, browser sign-in, import, logout, favorites, heart
     toggle); workspace (load, tab-snapshot mirror, save at exit).
   - **Frontend (SolidJS) state:** tab model and selection, per-tab
     history stacks, scroll offsets, page renders (results, detail,
     favorites, account), filters/category forms, pagination, gestures
     (right-click menu, middle-click, Ctrl+click), clipboard, keyboard
     shortcuts, theme tokens as CSS variables, honest loading/error
     states.
   - **Deleted:** `internal/ui` (all gogpu widgets and tests),
     `internal/winbounds` (window APIs come from the Wails runtime;
     the pure `ClampPosition` function is relocated to an OS-free
     package and reused), `uiRunner` (the UI-thread queue), the
     `gg/gpu` blank import, and the gogpu dependency set.
4. **Persistence unchanged.** `internal/persistence` stays a leaf
   package; the schema stays **v2 with no field changes and no version
   bump**. Existing `workspace.json` documents (tabs, history, scroll,
   exact `QueryState`, active tab) and the window geometry fields load
   as-is. Only the geometry *producer* changes: `internal/winbounds`
   (Win32 read/set/poll + EnumWindows) is replaced by Wails window APIs
   (`SetPosition`, `Maximise`, resize/move events or a final read in the
   shutdown hook, screen enumeration for the monitor clamp). Acceptance
   for the mapping spike is: a v2 document saved by the **old** binary
   restores **identically** in the new one and vice versa.
5. **Threading model (replaces ADR-008's rules).** There is no Go UI
   thread anymore: service methods run on Wails binding goroutines, HTTP
   workers keep their `context.Context`s, and DOM updates happen in the
   frontend. What survives unchanged: per-tab cancellation (a new request
   in a tab supersedes the previous one; closing a tab cancels its work;
   a closed/superseded tab's result is dropped **inside the service** by
   the existing generation guard — no stale cross-tab delivery can reach
   the frontend), app-lifetime context cancellation, no unbounded
   background work, panics → crash report (never recover-and-continue),
   and the politeness pacer. The gogpu-specific rules of ADR-008 (full
   `widget.Lifecycle`, no synchronous layout during dispatch,
   mount-on-first-layout, signal binding) have no counterpart under
   Wails and are retired with the framework.
6. **Behavior honesty is untouched.** No fake features, no fake login
   (ADR-005: login stays honestly blocked; ADR-011 browser sign-in and
   the header-import alternative carry over verbatim), no bypass of
   CAPTCHA/anti-bot (ADR-002/005), remote-only favorites with honest
   "necesită cont" (ADR-010), honest cache labels and provenance lines,
   honest disabled filter groups (ADR-007), honest tab-title/kind rules
   (ADR-006).
7. **No scraping changes.** `internal/olx/client` and `internal/olx/parser`
   are not modified (wiring only). Golden fixture tests are unaffected.
8. **Staged rollout:** a parallel binary `cmd/olx-native-wails` is built
   next to `cmd/olx-native` until feature parity is verified; cutover
   (single binary, gogpu removal, docs) happens at the end. Both binaries
   share the same data dir and read/write the same v2 schema, so a user
   can switch back and forth without losing their workspace — they must
   not run simultaneously (single-writer convention like today).

## Affected ADRs

| ADR | Effect |
|---|---|
| ADR-001 (gogpu/ui, CGO) | **Superseded** by this ADR (framework + design direction). CGO_ENABLED=0 unchanged. |
| ADR-002 (scraper isolation, anti-bot honesty) | Unaffected — restated: HTTP stays in `internal/olx`; the frontend never performs HTTP. |
| ADR-003 (DPAPI session policy) | Unaffected — session stays a separate leaf package and out of workspace.json. |
| ADR-004 (workspace persistence) | **Amended**: schema and invariants unchanged; geometry source moves winbounds → Wails window APIs (and the winbounds EnumWindows/watcher machinery is retired at cutover). |
| ADR-005 (login blocked by DataDome) | Unaffected — the honest block and its copy carry over verbatim. |
| ADR-006 (native tabs, per-tab wiring, gestures) | **Partially affected**: decisions (per-tab slots, singleton tabs, gesture semantics, restore fidelity) all survive; the gogpu capability evidence and custom-widget implementation are replaced by webview equivalents. Gesture pure-function tests move to frontend tests. |
| ADR-007 (filters, images, shortcuts) | **Partially affected**: Decisions 1–3 (price-only filters, slug chains, image pipeline) unchanged; Decision 4's Ctrl+Tab framework limitation becomes obsolete (cycle now implementable — enable it unless the manager says otherwise). |
| ADR-008 (widget lifecycle hotfix) | **Superseded in part**: the widget-lifecycle/dispatch rules die with gogpu; the crash-report decision (reports on panic, exit code preserved, plain-text trace without URLs/credentials) continues under Wails. |
| ADR-009 (remembered pages) | Unaffected — same package, same behavior; recall becomes a binding call. |
| ADR-010 (in-memory favorite token) | Unaffected. |
| ADR-011 (browser sign-in) | Unaffected — the separate Edge/Chrome profile window works identically. |

## Phased plan (M1..M5)

Each gate is testable offline: `gofmt -l .` (empty), `go vet ./...`,
`go test ./...`, `go build ./...` with `CGO_ENABLED=0`, plus the
frontend's offline test suite. The ADR-004 persistence invariants
(single atomic save; corrupt/future-version backup without silent
overwrite; tabs + active tab + history/scroll + window geometry survive
restart) must hold in every phase that touches the workspace path.

### M1 — Window & shell spike (parallel binary)

`cmd/olx-native-wails` + Wails services skeleton: acrylic frameless
window per remake-wails, SolidJS shell (titlebar, glass tab strip with
singleton Favorites/Account, honest empty/first page), workspace load +
save-at-shutdown wired, window geometry restore/save/clamp through Wails
APIs (schema v2 read/write proven against existing fixtures).

**Gate:** module-wide offline suite green (`CGO_ENABLED=0`); both
binaries build; wails binary launches with acrylic + draggable titlebar;
**v2 geometry roundtrip: a document saved by the old binary restores
identically in the new one and vice versa** (automated on the mapping +
manual smoke); corrupt/future-version recovery still backs up; no
network request without user action.

### M2 — Data path & pages

Tab service bindings live: per-tab slots (supersede/cancel/generation
guard) over binding calls; search page (organic results + promoted
markers + provenance), listing detail, pagination, honest error kinds
(CAPTCHA/anti-bot/rate-limit/404/other) rendered from the existing Go
mapping; page-memory recall on restored tabs; image service with the
chosen transport (decision from the inventory) + disk cache continuity.

**Gate:** existing offline service tests updated to the new delivery
seam keep their behavioral assertions (per-tab isolation, cache labels,
URL reversal, page memory); parser golden fixtures untouched and green;
frontend store/component tests (mocked bindings) offline; smoke: real
search → results → detail on the new binary; a closed tab never receives
a delivery (regression test).

### M3 — Full feature parity

Everything the inventory lists: per-tab history with truncation and seq
identity, scroll save/restore, gestures (context menu, middle-click,
Ctrl+click), tab strip menu ("Închide celelalte file"), shortcuts
(Ctrl+T/W, Alt+←/→; Ctrl+Tab per the decision), filters (price interval
+ honest disabled line), category picker, favorites panel + heart
toggle, account panel (browser sign-in, header import, logout
consistency), crash reporting wired (services + frontend exception
trace), honest loading skeletons.

**Gate:** full offline suite green; persistence scenario tests (mixed
tabs, active tab, deep history, QueryState exact restore, image cache
continuity) green through the new wiring; honest-state checklist reviewed
against the inventory; smoke restart cycle: 5 tabs incl. filters/category/
detail + singletons → identical restore.

### M4 — Design fidelity & hardening

Liquid-glass fidelity vs remake-wails (rail α 0.72 glass feel, moving
pill, glass buttons, SVG refraction with labeled fallback), DESIGN.md
craft rules (tabular numerals, magnitude hierarchy, one-accent rule),
reduced-motion support, a11y (roving tabindex, focus-visible), startup
performance, crash-report drill (induced panic → report written, exit
code preserved).

**Gate:** offline suite green; fidelity review against remake-wails +
DESIGN.md by the manager; crash drill passes; old and new binaries both
pass the M3 smoke on the real machine.

### M5 — Cutover

`cmd/olx-native-wails` becomes `cmd/olx-native` (old binary retired);
delete `internal/ui`, `internal/winbounds`, `uiRunner`, gogpu deps from
`go.mod`; relocate pure `ClampPosition`; rewrite user-facing docs
(**Romanian**: README incl. "Limitări cunoscute" — new WebView2 runtime
requirement, acrylic degradation, icon now real; ROADMAP stage summary;
ARCHITECTURE.md diagram and threading section); revise AGENTS.md;
final build script (Wails pipeline, version stamping, icon).

**Gate:** single binary builds with `CGO_ENABLED=0`; `go.mod` contains no
gogpu modules; all offline tests green; manual restart-geometry check on
the real machine (incl. maximized and monitor-move cases); Romanian docs
updated; `-version` and `-data-dir` flags work; the legacy binary is gone.

## Consequences

**Positive**

- The glass design finally renders (acrylic OS backdrop is real DWM
  compositing), plus the full remake-wails visual language.
- Window geometry, maximized state, screens and window events come from
  the framework; `winbounds`' EnumWindows/polling workaround disappears.
- Ctrl+Tab, taskbar icon, and drag-region needs are solved by the
  platform instead of fought at the widget layer.
- The entire data/session/persistence stack survives unchanged — the
  honesty, politeness and durability work is preserved, not rewritten.

**Negative / new costs**

- The UI rewrite is the largest code displacement in the project:
  ~15k lines of gogpu UI and its test harnesses are replaced by a
  SolidJS frontend and offline frontend tests; gesture/shortcut parity
  evidence moves from Go pure-function tests to frontend tests plus the
  existing manual manager checks.
- New system requirement: WebView2 Evergreen runtime (present on
  current Windows, but must be disclosed and checked honestly).
- New toolchain in the build: Node/Vite (frontend dist embedded in the
  single exe).
- Window-geometry semantics (units, frameless client area, maximized
  read) must be re-proven in M1; the schema must not change, so any
  mismatch is absorbed in the mapping.
- Two binaries share a data dir during M1..M4 (documented
  last-writer-wins; not run simultaneously).

**Alternatives rejected**

- Stay on gogpu/ui and wait for upstream alpha compositing: the glass
  design remains blocked indefinitely; the user approved Wails instead.
- Electron/Tauri or other wrappers: new runtime/language without the
  Go-core reuse story; Wails keeps all Go packages working as-is.
- Porting gogpu widgets to a different Go UI toolkit: repeats the
  custom-widget fragility and none of them provide the acrylic/glass
  window stack.
