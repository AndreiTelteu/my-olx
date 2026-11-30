# ADR-006: Native tabs, per-tab wiring and open-in-new-tab gestures

- **Status:** accepted
- **Date:** 2026-11-29
- **Stage:** 4a (supersedes the single-search-slot design of stage 2/3)

## Context

Stage 4a turns the three fixed screens into a browser-like tab
workspace: every tab navigates olx.ro independently, opens in the
background or foreground from the result cards, and the whole
workspace survives restart (ADR-004 invariant). Two constraints shaped
the design: the UI must never touch HTTP (AGENTS.md), and stage 2's
one shared search slot (one active request for the whole app) must be
replaced without weakening the politeness policy.

## Verified gogpu capabilities (ui v0.1.55, gogpu v0.56.0)

Read from the pinned sources, not from older documentation:

- **Stock `tabview` cannot host dynamic tabs.** `cfg.tabs` is a
  private slice fixed at construction; there is no add/remove/relabel
  API and `handleGestureClick` reacts only to `ButtonLeft`.
- **Right/middle/Ctrl input is fully delivered.** The Win32 platform
  maps `WM_RBUTTON*`/`WM_MBUTTON*` into pointer events, and the
  event bridge translates them to `event.ButtonRight` /
  `event.ButtonMiddle` with `Modifiers` (Ctrl) intact. The stock
  listview consumes only left-button presses, so a wrapping widget
  receives the other gestures (and can intercept Ctrl+left before the
  list's own click handling).
- **Context menu** (`core/menu.ContextMenu.Show`) positions through
  the window overlay manager in window coordinates and clamps to the
  viewport; it needs a `widget.Context`, which every `Event` receives.
- **System clipboard** is reachable via `widget.ClipboardWrite`; the
  desktop layer registers the platform provider during
  `desktop.Run`. No new dependency was needed.
- **Scroll offsets are obtainable**: `listview.ScrollYSignal` is a
  two-way binding, so the per-tab scroll can be both read (snapshot)
  and restored (set after content arrives).

## Decisions

### Per-tab wiring (`ui.TabWiring`)

One `searchService` remains the only HTTP owner, but every tab id owns
a cancellation slot (`tabSlot`): a new request in a tab supersedes that
tab's previous request, and `CloseTab` cancels all of the tab's work.
Deliveries are guarded twice: superseded fetches are dropped by
context cancellation, and each queued delivery re-checks (on the UI
thread) that its tab is still open and its generation is current —
no cross-tab corruption and no leaked delivery into a closed tab.

The TTL cache stays shared across tabs (it is URL-keyed and holds
immutable fetched pages); what is per-tab is the supersede/cancel
semantics. The politeness pacer and honest-stop policy are unchanged.

### Tab strip and content host are custom widgets

Because the stock tabview cannot do it, `internal/ui` ships two small
retained widgets of its own: a painted strip (select / close × /
middle-click close / right-click tab menu / "+" new-tab button, theme
tokens for the active state) and a content host that lays out, draws
and forwards events to the selected tab's content only, while
reporting all tabs' widgets as children (so lifecycle mounts run).

### Singleton screens

Favorites and Account are **fixed, non-closeable singleton tabs** at
the end of the strip (schema kinds `"favorites"`/`"account"`, reserved
ids `tab-favorites`/`tab-account`). Rationale: they are account-scoped
screens without OLX navigation history; a single instance keeps their
load state honest and the stage-3 features permanently reachable.
Browsable tabs (kinds `"search"`/`"listing"`, one tab = one history
stack) are freely openable and closeable. A tab's kind follows its
current history entry, not its view mode — a failed detail fetch must
not relabel the tab.

### Gestures

On result cards: right-click → context menu
("Deschide în tab nou" / "Deschide în fundal" / "Copiază linkul"),
middle-click → background tab, Ctrl+click → foreground tab. On the
open detail page: right-click → "Copiază linkul" only — "open in a new
tab" for the page already on screen would be a fake gesture.
Classification and row hit-testing are pure functions in
`internal/ui/gesture.go` (tested without a window); the menu itself
uses the verified overlay mechanism.

### Restore fidelity

Schema v2 adds `TabState.Query` (the exact search of the current
page); the URL slug is one-way, so restoring a query from it would
lose diacritics — the schema carries the truth instead. Older history
entries have only URLs; re-fetching them after restart reverses the
URL honestly (SearchFromURL), and unrecognized URLs report an honest
error. Restored tabs re-fetch politely on first activation (the active
tab immediately), never N fetches at launch; a restored-but-never-
activated tab keeps its persisted scroll in the mirror.

## Consequences

- Stage 2/3 regression surface: the wiring interface changed from
  `SearchWiring` to `TabWiring` (tab-id first argument); all offline
  tests were updated with the per-tab semantics added.
- Scroll restore applies after the first delivery and is clamped by
  the freshly measured content (the list is re-fetched, not snapshot);
  this is reported honestly rather than faked.
- Window-title contract (winbounds matching, ADR-004) is untouched.
