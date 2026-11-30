# ADR-005: Login HTTP pur blocat de DataDome — sondaj onest, fără bypass (etapa 3)

- **Status:** accepted
- **Date:** 2026-11-29
- **Stage:** 3 (implementation)
- **Supersedes:** nothing (ADR-003 remains in force; this record
  documents its stage-3 implementation outcome)

## Context

Stage 3 required real OLX login from the native app. Live research
(2026-11-29, see `docs/research/stage3-auth-favorites.md`) established:

1. The ordinary web login is an OIDC Authorization Code + PKCE flow:
   `www.olx.ro/myaccount/` (public SPA shell) → silent check via
   `login.olx.ro` (Cognito-style, `prompt=none`) → visible login via
   `auth.olx.ro/authorize` (Auth0-style, public `client_id`,
   `redirect_uri=https://www.olx.ro/d/callback/`) →
   `auth.olx.ro/u/login/identifier?state=...`.
2. The login host `auth.olx.ro` is protected by **DataDome**: a plain
   non-browser client gets HTTP 403 with `x-datadome: protected` and a
   JS-only interactive challenge (`geo.captcha-delivery.com`). A real
   browser was also challenged in our environment.

Bypassing CAPTCHA/anti-bot controls is prohibited (ADR-002, ADR-003).

## Decision

1. **No credential transmission without a verified feasible flow.**
   The implemented `client.ProbeLogin` performs only the ordinary GETs
   of the flow up to the wall and reports the honest outcome. The login
   UI accepts credentials in transient text-field memory, never logs
   or stores them, and (with no feasible flow) never sends them.
2. **Session infrastructure is real and complete regardless of the
   wall.** `internal/session` provides a persistent, DPAPI-encrypted
   (Windows), versioned, atomically written cookie store implementing
   `http.CookieJar`, with corrupt/future-version recovery, logout
   deletion and a memory-only policy on other platforms (no plaintext
   fallback). It is wired into the client as the jar seam planned in
   stage 2.
3. **Favorites are remote account data only.** The favorites screen
   parses the real `/anunturi-salvate/search/` page; the observed
   logged-out panel is surfaced as `LoginRequired`, never as an empty
   list. An unauthenticated or expired session disables the heart
   honestly.
4. **No guessed mutation endpoint.** The ordinary web app's favorites
   mutation could not be verified without an account (it goes through
   first-party `www.olx.ro/apigateway/...` traffic behind the session).
   The authenticated toggle path reports feature-unavailable until the
   endpoint is verified with a real account; the manager transport
   decision remains available once verified.

## Consequences

- Stage-3 gates that depend on a live authenticated session remain
  unproven and must be marked unverified in the roadmap.
- A future stage with a real account must verify: the logged-in
  favorites markup/response, the favorited-state variant of the
  `observe-ad` button, the exact mutation endpoint (then apply this
  decision's narrowly-scoped implementation clause), and the session
  cookie set's lifetime.
- Non-Windows persistence requires a keychain/secret-service
  implementation behind the `session.protector` seam before shipping
  there (plaintext is never a fallback).
