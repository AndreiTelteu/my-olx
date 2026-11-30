# AGENTS.md — contributor & subagent instructions

Durable instructions for any human or AI agent contributing to OLX Native.
Read this file before your first change; the manager relies on it.

## Project identity

- Module path is `olxnative` (local, deliberately ownerless). If a remote
  repository is chosen later, rename it in `go.mod` with
  `go mod edit -module <new-path>` and fix imports in one pass.
- Target: Windows first. All OS-specific code lives behind build tags,
  currently only in `internal/winbounds`. Never call Win32/OS APIs from
  application packages.
- `CGO_ENABLED=0` always. The gogpu ecosystem is pure Go; do not enable
  CGO, do not add CGO-dependent dependencies.
- The UI framework is `github.com/gogpu/ui` (pinned in `go.mod`, currently
  v0.1.55 with its matched `gogpu`/`gg` versions). Before touching gogpu
  APIs, read the actual docs/examples of the pinned version — do not
  trust snippets from older releases or from memory.
- `cmd/olx-native` carries a blank import of `github.com/gogpu/gg/gpu`
  that registers the GPU accelerator. Never remove it: without it the
  whole UI renders on the CPU and the desktop render loop logs
  `gg: falling back to CPU rendering` on every frame (stage-6 finding,
  `docs/research/stage6-performance-packaging.md`).

## Architecture boundaries

- `internal/olx` may not import `internal/ui` or `internal/app`.
- `internal/ui` may not import `internal/olx/client` or `internal/olx/parser`
  directly; it consumes data through `internal/olx/models` types delivered
  by `internal/app`-owned wiring.
- `internal/persistence` is a leaf package: no gogpu, no HTTP, no OS APIs.
- `internal/winbounds` is the only package allowed to touch the OS window
  APIs (Win32 on Windows; stubs elsewhere).
- HTTP lives only in `internal/olx/client` and `internal/session`
  (including `session/browser`, the local DevTools connection).
  The UI never performs HTTP requests.

## Threading model

- `app.Run` blocks the OS main thread for the window lifetime. Code that
  mutates widgets must run via gogpu UI-thread mechanisms (signals,
  callbacks registered with the app), never from worker goroutines.
- Worker goroutines (scraping, session refresh, file IO) must accept a
  `context.Context` that is cancelled when the app exits or when the
  originating tab/navigation state is discarded. No unbounded background
  work.
- Reading the OS window geometry via `internal/winbounds` is safe from
  worker goroutines (Win32 posting semantics); everything else about the
  window goes through gogpu's public API.

## Behavior honesty

- Never ship fake, simulated or placeholder behavior presented as real:
  no fake listings, no fake login, no fake favorites. If a feature is not
  implemented, the UI says so (like the stage-1 shell does).
- Never bypass CAPTCHA, anti-bot pages, rate limits; never rotate proxies.
  A scraping stage that hits an anti-bot wall stops and reports it.
- Never log or store user passwords. Session cookies and the renewal
  token of a browser sign-in (ADR-011) are the only credential material
  ever persisted, and they must be stored protected (DPAPI on Windows),
  never in plaintext, never in logs. Access tokens stay in memory.

## Widget lifecycle & event dispatch (ADR-008)

- gogpu/ui v0.1.55 calls `Mount` only on widgets implementing the FULL
  `widget.Lifecycle` interface (`Mount` AND `Unmount`); `WidgetBase`
  provides no default `Unmount`. A custom widget that defines `Mount`
  without `Unmount` silently never gets its bindings installed — this
  was the root cause of the stage-6 middle-click crash. Every custom
  widget with `Mount` must define `Unmount`; the tree-walk test
  (`TestHotfixCustomWidgetsImplementFullLifecycle`) enforces it.
- Never force layout/draw synchronously inside an event dispatch.
  Structural tab/widget changes from handlers go through the `tabHub`
  operations that bump the `rev`/`sel` signals; relayout happens on the
  next frame, after dispatch. Tabs adopted after startup are mounted on
  their first layout by `contentHost`; closing a tab unmounts its
  widget subtree.
- Panics must leave a crash report (`internal/crash`, written to the
  app data dir before exiting with the panic exit code) — never
  recover-and-continue of UI panics.

## Tests

- Every parser change needs golden fixtures under `testdata/` captured
  from real OLX HTML, with a test that parses them byte-for-byte.
- No live/network tests in the default test run. Anything touching
  olx.ro requires an explicit opt-in build tag or env flag and must be
  documented in its own package docs.
- Persistence changes must extend `internal/persistence` tests and, when
  the schema changes, bump `persistence.CurrentVersion`, add a migration
  and a `testdata` fixture for the previous version.
- Run before declaring done: `gofmt -l .` (empty output), `go vet ./...`,
  `go test ./...`, `go build ./...` — all with `CGO_ENABLED=0`.

## Persistence invariants (ADR-004)

- One workspace document (`workspace.json`), one atomic write at exit:
  temp file + rename, never partial state on disk.
- Corrupt or future-version documents are backed up (`.corrupt-*.json`)
  and never overwritten silently; defaults are used instead.
- All open tabs, the active tab, per-tab history/scroll AND the window
  position/size/maximized state must survive restart. A change that
  drops any of these is a bug, not a trade-off.

## Documentation conventions

- User-facing docs (README, ROADMAP summaries) are in **Romanian**.
- Code, comments, identifiers, AGENTS.md and ADRs are in **English**
  (precision for tooling and agents), with Romanian allowed for user
  stories quoted inside them.
- Docs are concise. ADRs live in `docs/decisions/`, numbered, immutable
  once accepted; supersede instead of editing.

## Escalation to the manager

Record a specific question instead of guessing when:

- a product decision is ambiguous (scope, naming, UX behavior);
- an external API (gogpu, OLX) lacks the capability the plan assumes —
  report what was verified and what the options are;
- a dependency upgrade changes behavior in ways tests cannot cover;
- you would have to weaken an invariant above to proceed.

Do not silently widen scope, add features, or introduce new dependencies
without stating them in your result summary.
