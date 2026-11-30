# ADR-007: Stage 4b — public filters honesty, image pipeline, keyboard shortcuts

- **Status:** accepted
- **Date:** 2026-11-29
- **Stage:** 4b (extends ADR-002/ADR-006; supersedes nothing)

## Context

Stage 4b adds the filter panel, category browsing, real thumbnails and
galleries, pagination and keyboard shortcuts to the tab workspace of
4a. Three of its decisions are constrained by live-verified facts and
one by a framework limitation; they are recorded here because they
look like "missing features" to a reader who has not seen the
evidence.

## Decision 1 — filters: only the verified price range is applied

A bounded live pass (2026-11-29, ~40 plain GETs, see
`docs/research/stage4b-filters-categories-images.md`) re-verified
stage 2's finding and extended it to category pages:

- `search[filter_float_price:from|to]` genuinely applies (restrictive
  values shrink the result set) on text searches, top-level category
  pages and subcategory pages.
- Every other filter key — even with values copied from the page's own
  filter options — answers HTTP 404 (or is silently ignored), because
  the site applies those filters through its internal GraphQL gateway,
  which this application deliberately does not use (ADR-002).

Therefore the filter panel renders: working price-range inputs
(applied through the verified URL keys, page reset to 1, integrated
with per-tab history and the persisted `QueryState.Filters`), and one
honest Romanian line listing every other group as unavailable. The
typed refusal in `client.SearchURL` for unverified keys stays. The UI
never claims "all filters complete".

**Sorting** (`search[order]`) was also probed: the server honors it,
but the served markup then no longer contains the organic result list
(ascending rendered 0 organic cards), so it cannot be shown honestly
and is not offered.

## Decision 2 — categories: slug-chain identity, verified URL shapes

`SearchQuery.CategoryID` (and the persisted `QueryState.CategoryID`
from schema v2 — no schema change needed) carries the category's slug
chain from the root (`"imobiliare/apartamente-garsoniere-de-vanzare"`);
`client.SearchURL` derives the URL and refuses unusable chains. The
shapes verified live are `/<top>/`, `/<top>/<sub>/`, `/<chain>/q-<text>/`
and `/<chain>/?page=N`; the picker UI (context-menu path verified in
ADR-006) offers exactly those two levels and says so honestly.

## Decision 3 — images: own client, own policy, pre-scaled delivery

Real thumbnails and galleries are required for a faithful UI, and HTTP
must stay in `internal/olx/client` (AGENTS.md). The verified facts:

- Image hosts observed serving images in real pages:
  `frankfurt.apollo.olxcdn.com` and
  `img-resizer.prd.01.eu-west-1.eu.olx.org`. (`ireland.apollo…`
  appears only as a preconnect hint; it stays out of the allowlist.)
- Both answer an honest User-Agent with no Referer and no cookies.
- `widget.Canvas.DrawImage` in gogpu/ui v0.1.55 draws 1:1 only (no
  scale parameter; verified in `widget/canvas.go` and
  `internal/render/canvas.go`), so images must be pre-scaled.

Therefore: `client.ImageClient` (https-only, explicit host allowlist,
no cookie jar, honest UA, separate conservative limiter at 300 ms,
8 MB body cap) fetches; `internal/imgcache` deduplicates, decodes
(std `image` + `golang.org/x/image` webp — no new dependency), scales
to the display box with `x/image/draw`, and keeps an LRU memory cache
plus a disk cache under `<data dir>/images` (128 MB cap, LRU-by-mtime
cleanup, 30-day max age, atomic writes, corrupt-file re-fetch). A
bounded worker pool (4) serves per-request-context jobs; deliveries
run on the UI thread through the app's runner; tab-scoped delivery
guards mirror the page wiring (a closed tab receives nothing; a shared
in-flight fetch finishes into the shared cache — bounded, small and
useful to every other viewer). Gallery requests are rewritten to the
CDN's own `;s=WxH` sizing parameter to fetch display-sized variants
instead of multi-megapixel originals. Loading/failed/absent image
states are honest (placeholder box, Romanian error line, empty area).

## Decision 4 — keyboard shortcuts: what v0.1.55 can and cannot do

Verified in the pinned sources (ui v0.1.55):

- Unconsumed key events reach the root widget
  (`app/window.go HandleEvent` → `w.root.Event`); the stock textfield
  consumes only its editing keys (`core/textfield/event.go` —
  Rune==0 presses fall through), so **Ctrl+T (new tab), Ctrl+W (close
  tab), Alt+Left / Alt+Right (back/forward) are implemented** via a
  root-level interceptor.
- **Ctrl+Tab / Ctrl+Shift+Tab (cycle tabs) is not implementable in
  v0.1.55**: the focus manager consumes every Tab press for traversal
  before the widget tree sees it (`internal/focus/manager.go
  HandleKeyEvent` → `handleTab`, no modifier distinction), the public
  API offers no window-level shortcut registration
  (`Window.FocusManager()` returns an `internal/focus` manager whose
  shortcut types cannot be constructed outside the module), and the
  only escape hatch (`widget.KeyGrabber`) requires the *focused*
  widget to implement it, which the stock textfield does not. The hub
  keeps a `cycleTab` action ready; the shortcut is reported as a
  framework limitation, not silently dropped.

## Consequences

- The honest limit of public filtering is user-visible, one line, in
  Romanian, on every page that offers more than the price range.
- The image disk cache is the first on-disk data under the app data
  dir besides the workspace and session files; it is name-spaced in
  its own `images/` subdirectory and self-prunes.
- A future gogpu/ui that exposes shortcut registration (or a
  modifier-aware focus manager) enables Ctrl+Tab cycling by wiring
  `tabHub.cycleTab` — no other change needed.
