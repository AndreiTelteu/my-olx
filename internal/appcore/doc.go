// Package appcore holds the application's orchestration logic free of
// any UI framework — a headless, goroutine-safe core that the Wails
// service layer in cmd/my-olx drives (ADR-012).
//
// Why the name "appcore": it is the core of the application, kept
// independent of the host so tests (and any future frontend host) can
// drive it without Wails. Alternatives were rejected: "engine" and
// "orchestrator" say nothing about which application, "core" alone
// collides with too many conventions.
//
// What lives here:
//
//   - the tab model and its operations: open/close/select, singleton
//     non-closeable Favorites/Account tabs always last, the browser
//     close-selection rule, close-others, cycle (hub.go);
//   - per-tab page orchestration: navigation history with truncation
//     and entry identity, pagination as history entries, honest
//     loading/error/provenance states, title/kind derivation,
//     per-entry scroll (page.go);
//   - the fetch layer over internal/olx client/parser with per-tab
//     request slots: supersede, cancel on close, and the generation
//     guard that drops deliveries of closed or superseded requests
//     (slot.go, search.go);
//   - page memory across restarts (ADR-009) and the honest URL
//     reversal for URL-only history entries (pagememory.go, search.go);
//   - the favorites services: account favorites, app-local favorites
//     (localfavorites.go), the per-ad snapshot store behind the price
//     chart (listinghistory.go) and the change-history reduction
//     (listingchanges.go) — refetched periodically while the app is
//     open, politely and only for favorited ads (account.go).
//   - the persistence mapping between the tab mirror and the
//     workspace schema, and the restore mapping back (persist.go).
//
// What deliberately does NOT live here: HTTP (internal/olx/client),
// parsing (internal/olx/parser), the workspace schema and its atomic
// writer (internal/persistence), window APIs, and any frontend — the
// core publishes state snapshots through an EventSink and accepts
// operations through its goroutine-safe methods; the host (Wails
// services, tests) decides how they travel.
//
// Concurrency model: there is no UI thread (ADR-012 §5). The hub
// serializes all state mutation with one mutex; fetches run on
// worker goroutines (crash-guarded by the host) and deliver through
// the hub's delivery entry points, which re-check the per-tab
// generation under the lock — a superseded or closed tab's result can
// never be applied.
package appcore
