# ADR-008: Hotfix — middle-click crash: custom widgets must implement the full widget.Lifecycle

- **Status:** accepted
- **Date:** 2026-12-02
- **Stage:** post-6 hotfix (extends ADR-006; supersedes nothing)

## Context

A user crash report: middle-click (mouse wheel button) on a result
card killed the whole application. No Windows Error Reporting entry
was captured and no console output was seen — the app runs as a
windowed exe, so a Go panic prints to stderr nobody captures and the
runtime exits with code 2, which Windows records as a normal exit (no
WER entry). The first suspicion (structural tab mutation re-entering
the widget tree mid-dispatch) turned out to be wrong.

## Root cause (verified by a dispatch harness, not by assumption)

The hotfix built an offline harness that replays real pointer
sequences through the real shell tree with the same dispatch order the
framework window uses (`app.Window.HandlePointerEvent`: gesture-arena
hit-test → derived MouseEvent → `HandleEvent` → widget tree), followed
by full frames (layout + draw) via `Window.Frame` / `Window.DrawTo`
(headless window, mock canvas). The crash reproduced exactly:

```
panic: runtime error: index out of range [3] with length 3
olxnative/internal/ui.(*stripWidget).Draw  tabstrip.go:103
```

Mechanism, from the framework source (gogpu/ui v0.1.55):

1. `widget/lifecycle.go` type-asserts the **full**
   `widget.Lifecycle` interface (`Mount` **and** `Unmount`);
   `WidgetBase` provides no default `Unmount`. A widget that defines
   only `Mount` silently never gets `Mount` called.
2. The custom widgets `stripWidget`, `contentHost`, `paginationRow`
   and `imageView` defined `Mount` without `Unmount`. Their signal
   bindings (`hub.rev` → strip relayout, `hub.sel` → content-host
   relayout, page counts, image deliveries) were **never installed**.
3. The hub's structural operations (open/close/select) update the
   `rev`/`sel` signals; with dead bindings nothing marked the strip
   dirty or scheduled a relayout. `Window.needsLayout` stayed false
   (probed in the harness).
4. `stripWidget.Draw` iterates `hub.items` but indexes
   `tabRects[i]`, which is computed only in `Layout`. After the first
   structural change (the user's middle-click background open:
   `tabHub.insertItem` grew `hub.items` 3 → 4) the next draw indexed
   the stale 3-entry `tabRects` — index out of range, process gone.

The mutation during event dispatch itself is **not** the problem:
with live bindings, `rev.Set` inside a dispatch only marks the strip
dirty and invalidates its layout cache; the relayout happens on the
next frame, after dispatch. That is the normal push pattern every
framework widget uses.

## Decision

1. **Full Lifecycle is mandatory.** Every custom widget that defines
   `Mount` must also define `Unmount` (empty body; `WidgetBase`
   cleans the bindings automatically), so the framework actually
   calls `Mount`. Pinned by
   `TestHotfixCustomWidgetsImplementFullLifecycle`, which walks the
   built shell tree and fails on any `Mount`-without-`Unmount`.
2. **Mount-on-first-layout.** Tabs created after startup are adopted
   outside the initial `MountTree` of `SetRoot`; `contentHost.Layout`
   mounts the selected child's subtree on its first layout so its
   bindings come alive (no re-build, no fake state).
3. **Unmount-on-close.** `tabHub.closeTab` / `closeOthers` unmount
   the removed tab's widget subtree so its subscriptions are released
   (a closed tab's deliveries can no longer mark orphaned widgets).
4. **Defense in depth in the strip.** `stripWidget.syncHitGeometry`
   recomputes the hit rectangles when the tab count changed without a
   completed relayout: a missed scheduler flush degrades to a stale
   frame, never to an index-out-of-range crash. Pinned by
   `TestHotfixStripDrawSurvivesStaleHitGeometry`.
5. **Crash reports, not swallowing.** `internal/crash` (leaf package)
   writes a timestamped report (`<data dir>/crash/crash-*.log`:
   panic value, full stack, last user-visible actions) before the
   process exits with the panic exit code. The main-goroutine guard
   re-panics after writing (the runtime still prints and exits 2);
   worker goroutines exit with code 2 after writing. The UI records
   plain-text actions (gestures, tab operations — never URLs,
   never credentials) through the `ui.Wiring.Trace` seam.

## Consequences

- Structural tab changes render on the next frame like every other
  signal-driven change; behavior and selection semantics are
  unchanged (regression-pinned by the dispatch tests:
  middle-click background open keeps the selection, Ctrl+click
  selects the new tab, strip gestures close/select/open).
- Every future custom widget must satisfy the full
  `widget.Lifecycle` when it uses Mount-scoped bindings; the tree-walk
  test enforces it mechanically.
- A silent crash now leaves a report the user can send back; the
  panic exit code (2) is preserved.

Evidence harness and regression tests: `internal/ui/hotfix_dispatch_test.go`.
