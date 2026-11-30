# Stage 3 research — OLX login, session and favorites (2026-11-29)

All observations below were made with bounded, ordinary public requests
(same-day): one automated-browser session and a handful of plain
`curl`/Go-client GETs against public pages. No credentials, OTPs,
CAPTCHAs or account actions were attempted, and no anti-bot control was
probed beyond an ordinary first request to the publicly documented
login URL. Everything is sanitized: no cookies, tokens, IPs or account
identifiers appear here.

## 1. The ordinary web login flow (verified live)

1. The homepage header sign-in link is
   `https://www.olx.ro/myaccount?backUrl=%2Fmyaccount`
   (`data-testid="myolx-link"`).
2. `https://www.olx.ro/myaccount/` (trailing slash) serves HTTP 200 to
   a plain client: it is the public SPA shell. The sign-in state is
   decided client-side, not by the server HTML.
3. In a browser, the SPA performs a **silent session check** through an
   iframe to `https://login.olx.ro/oauth2/authorize` with
   `prompt=none`, `response_mode=web_message`, `response_type=code`,
   `code_challenge_method=S256` (a Cognito-style OIDC endpoint with
   PKCE, public `client_id` visible in the page's own JS).
4. When the silent check finds no session, the SPA starts the visible
   login: `https://auth.olx.ro/authorize?...` (an Auth0-style OIDC
   authorization endpoint, public `client_id`
   `dw3D30a6jvixBTU9DbLG5zMEaXvsLBoO`, `scope=openid profile email
   offline_access`, `redirect_uri=https://www.olx.ro/d/callback/`,
   `response_type=code`, `code_challenge_method=S256`).
5. `auth.olx.ro/authorize` answers **302 → `/u/login/identifier?state=...`**
   (Auth0 Universal Login; the `state` parameter is the CSRF-style
   opaque value Auth0 uses for its login forms). Redirect verified with
   a plain non-browser client as well.

## 2. The blocker: auth.olx.ro is behind DataDome (verified)

Requesting `https://auth.olx.ro/u/login/identifier?state=...` with an
ordinary non-browser client returns:

- **HTTP 403**, header `x-datadome: protected`, served via CloudFront;
- a body that is the DataDome JS challenge: "Please enable JS and
  disable any ad blocker", `geo.captcha-delivery.com`, interactive
  slider/audio verification.

The same wall appeared in a real Chromium-based browser in our
environment ("Verification Required", "Slide right to secure your
access") — the login host challenges automation-like environments
before any login form is even rendered.

**Conclusion:** plain-HTTP login is not feasible without defeating
DataDome, which the project prohibits (ADR-002, ADR-003). The
implemented `client.ProbeLogin` walks exactly this ordinary flow and
stops honestly at the wall (`CaptchaDetected`); it never sends
credentials.

Public content pages (`www.olx.ro` search/detail/favorites shell) were
NOT DataDome-walled to the plain client on this day (consistent with
stage-2 live verifications).

## 3. Favorites ("Anunțuri favorite") (partially verified)

- Header link: `/anunturi-salvate/search/`
  (`data-testid="observed-page-link"`).
- The page is served from `www.olx.ro` (200 to a plain client, no
  redirect) but the favorites **data is client-rendered**: the served
  HTML's embedded `window.__PRERENDERED_STATE__` contains only the
  category tree — no ads, no observed entries.
- Logged-out DOM (verified in browser): `data-testid="observed-page"`
  and `observed-log-in`, `observed-log-in-title`
  ("Păstrează-ți favoritele la îndemână"), `observed-log-in-button`
  ("Intră în cont / Cont nou"). No cards.
- Logged-in rendering (NOT verifiable without an account): the lazy
  chunk `olxeuweb.observed` shows the favorites app uses a context
  provider (`ads`, `searches`, `totalAds` capped at 150, `totalSearches`
  capped at 50, `refreshAds`/`refreshSearches`) — i.e. the list is
  fetched at runtime, not server-rendered. The exact fetch shape
  (endpoint + response) is unknown without a session.

## 4. The heart / observe mutation (investigated, unverified)

- The detail page heart is
  `<button data-cy="observe-ad" data-testid="observe-ad"
  aria-label="Salvează ca favorit" aria-disabled="false">` — verified
  in the stage-2 real capture AND live.
- The logged-in favorited-state markup could not be verified without an
  account (assumption documented in the parser: `aria-pressed` or a
  removal label such as "Elimină din favorite").
- Clicking the heart unauthenticated performs a silent-auth check
  first; the actual mutation never fires. The web app's own first-party
  mutation traffic goes through `https://www.olx.ro/apigateway/...`
  (REST families `/api/v1`, `/api/v2`, `booking/api/v3`,
  `apigateway/<service>/api/v1` observed in the site's own JS) and a
  shared `https://production-graphql.eu-sharedservices.olxcdn.com/graphql`.
  The **exact** observe/unobserve operation could not be captured
  unauthenticated. No CSRF token was observed in page markup;
  authentication rides on session cookies.

Per the manager transport decision, no guessed mutation endpoint was
implemented. The authenticated toggle path reports an honest
feature-unavailable state until the endpoint is verified with an
account.

## 5. What remains unverified (needs a real account)

- The logged-in favorites list markup or response shape.
- The favorited-state variant of the `observe-ad` button.
- The exact favorites mutation (URL, method, payload, CSRF/origin
  requirements) used by the ordinary web app.
- Which cookies constitute the authenticated session
  (`www.olx.ro`-scoped) and their lifetime/renewal semantics.
