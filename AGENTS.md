# AGENTS.md — contributor & subagent instructions

Durable instructions for any human or AI agent contributing to My OLX.
Read this file before your first change; the manager relies on it.

## Project identity

- Module path is `myolx`; the repository lives at
  `github.com/AndreiTelteu/my-olx`. If the repository ever moves, rename
  the module in `go.mod` with `go mod edit -module <new-path>` and fix
  imports in one pass.
- Target: Windows first. All OS-specific code lives behind build tags,
  currently only in `internal/winbounds`. Never call Win32/OS APIs from
  application packages.
- `CGO_ENABLED=0` always. The gogpu ecosystem is pure Go; do not enable
  CGO, do not add CGO-dependent dependencies.
- The UI framework is **Wails v3.1.0** with a **SolidJS** frontend (see
  ADR-012). The Go side exposes services/bindings; the frontend is built
  with Vite and embedded via `go:embed`. Before touching Wails APIs, read
  the pinned module sources/examples.

## Architecture boundaries

- `internal/olx` may not import `cmd/my-olx` or frontend packages.
- HTTP lives only in `internal/olx/client` and `internal/session`
  (including `session/browser`, the local DevTools connection).
  The frontend never performs HTTP requests; all data comes through Go
  service bindings.
- `internal/persistence` is a leaf package: no Wails, no HTTP, no OS APIs.
- Window geometry is owned by `cmd/my-olx` (Wails window APIs).

## Threading model

- Wails v3 has no Go UI thread: service methods run on binding goroutines
  and DOM updates happen in the frontend. Worker goroutines (scraping,
  session refresh, file IO) must accept a `context.Context` cancelled on
  exit or tab discard. No unbounded background work.
- Window geometry is observed through Wails window events/APIs in
  `cmd/my-olx`; do not call OS window APIs elsewhere.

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

## UI lifecycle (ADR-012)

- The gogpu widget lifecycle rules are retired. State changes go through
  the Go service methods and are published to the frontend as Wails events.
- Panics must leave a crash report (`internal/crash`, written to the app
  data dir before exiting with the panic exit code), including frontend
  exceptions routed via `TraceNote`; never recover-and-continue.

## Tests

- Every parser change needs golden fixtures under `testdata/` captured
  from real OLX HTML, with a test that parses them byte-for-byte.
- No live/network tests in the default test run. Anything touching
  olx.ro requires an explicit opt-in build tag or env flag and must be
  documented in its own package docs.
- Persistence changes must extend `internal/persistence` tests and, when
  the schema changes, bump `persistence.CurrentVersion`, add a migration
  and a `testdata` fixture for the previous version.
- Frontend changes must pass `npm run build` / `tsc --noEmit` and the
  Wails binding generation.
- Run before declaring done: `gofmt -l .` (empty output), `go vet ./...`,
  `go test ./...`, `go build ./...`, `wails3 task build` — all with
  `CGO_ENABLED=0`.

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
