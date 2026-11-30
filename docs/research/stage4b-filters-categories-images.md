# Stage 4b research — public filters, category URLs, images (2026-11-29)

All observations come from a bounded pass of ordinary plain GETs
against public olx.ro pages with the application's own honest client
(`OLXNative/…`, 3–4 s between requests, no cookies beyond the session
jar's public pages, no anti-bot probing of any kind — a page that
looked like a challenge was never pursued). Roughly 40 requests total,
listed below by conclusion. Everything here is sanitized: no cookies,
tokens or IPs.

## 1. Public URL filter keys — only the price range applies (re-verified)

The stage-2 finding was re-verified and extended to category pages:

| URL (shape) | Result |
|---|---|
| `/oferte/q-bicicleta/?search[filter_float_price:from]=500&…to]=2000` | 200, listings parse, **prices inside the range** |
| same on `/imobiliare/` and on the subcategory | 200, applied (e.g. `…price:to]=500` on apartments → 1 card at 150 €, while the unfiltered page shows 19 cards at ~10⁵ prices) |
| `/oferte/q-bicicleta/?search[filter_float_price:to]=1` | 200, 1 card, no numeric price (restrictive value truly filters) |
| `/oferte/q-…/?search[state]=used` | **404** |
| `/oferte/q-…/?search[brand]=rapid` | **404** |
| subcategory + `search[compartimentare]=decomandat` (value copied from the page's own filter options) | **404** |
| subcategory + `search[constructie]=…`, `search[floor]=…`, `search[state]=used` | **404** |
| subcategory + `search[compartimentare]=xyzzy` (bogus value of a real key) | **404** (the server validates) |
| subcategory + `search[photos]=false` / `=true` / `=xyzzy` | 200, **silently ignored** (result set byte-identical to the unfiltered page) |

Conclusion (unchanged from stage 2, now verified on category pages
too): **only `search[filter_float_price:from]` and
`search[filter_float_price:to]` can be applied honestly through
public server-rendered URLs.** Everything else is disabled in the UI
with the one-line Romanian explanation; the typed refusal for
non-working keys stays in `client.SearchURL`.

## 2. Sorting — honored server-side, unusable honestly

`search[order]=filter_float_price:asc` / `:desc` return 200 and do
change the result set (descending: organic prices sorted 11111111111,
3744060, 3204303…), **but the served markup no longer contains the
organic result list**: ascending rendered **0 organic cards** (only
promoted ones), descending rendered 3 of many. A parser built on the
server-rendered DOM cannot show a sorted page faithfully, so the
application does not offer sorting; documented here and in ADR-007.

## 3. Category URL shapes (verified live)

| Shape | Result |
|---|---|
| `/<top-slug>/` (e.g. `/imobiliare/`) | 200, parses (28 cards, category filters present) |
| `/<top-slug>/q-<text>/` (e.g. `/imobiliare/q-bicicleta/`) | 200 (also present verbatim in the stage-2 fixture) |
| `/<top>/<sub>/` (e.g. `/imobiliare/apartamente-garsoniere-de-vanzare/`) | 200, parses with the subcategory's filters |
| `/<top>/<sub>/q-<text>/` | 200 |
| `/<top>/<sub>/[...]` 3-level chain (`/piese-auto/componente-auto/`) | 200, parses (52 cards) |
| `/<top>/<sub>/?page=2` | 200 |

The `CategoryID` in `models.SearchQuery` (and in the persisted schema
v2 `QueryState.CategoryID`) therefore carries the **slug chain from
the root** (`"a/b"`), and `client.SearchURL` derives the path from it,
refusing unusable chains. The UI picker offers the two levels whose
URL shapes were verified; deeper chains work by the same rule but are
not reachable from the picker (honest capability matching).

## 4. Images — CDN hosts and policies (verified live)

Image hosts actually observed serving images in real pages (2026-11
fixtures + live fetches):

- `frankfurt.apollo.olxcdn.com` — result-card thumbnails and detail
  gallery images: `/v1/files/<id>-RO/image;s=WxH;q=Q` (URLs carry the
  explicit `:443`).
- `img-resizer.prd.01.eu-west-1.eu.olx.org` — resized variants
  `/img-eu-olxro-production/<id>_N_WxH_revNNN.jpg`.

`ireland.apollo.olxcdn.com` appears only as a `preconnect` hint on
live pages, never as an image URL — it stays out of the allowlist.
Both allowlisted hosts answered **HTTP 200 with honest User-Agent and
no Referer**, `image/webp` (thumbs) and `image/jpeg` (resizer), well
under 1 MB. The application's image client (`client.ImageClient`)
enforces exactly this host allowlist, https-only, no cookies, no
ad/tracking hosts — anything else is refused before connecting.

The sizing parameter `;s=WxH` is the CDN's own documented-in-markup
resizing mechanism; the app uses it to fetch display-sized gallery
variants (`s=720x450`) instead of the multi-megapixel originals.

## 5. Regression found and fixed during this pass

Fresh live pages now embed OLX's own reCAPTCHA **asset bundle**
(`https://www.gstatic.com/recaptcha/releases/…/recaptcha__ro.js`,
loaded by the site's normal phone-verification flow). The stage-2
block-page classifier treated the bare substring `recaptcha` as a
CAPTCHA marker and would have refused **every** legitimate page (the
stage-2 live smoke tool never exercised the classifier; the app path
does). The marker now requires a challenge construct
(`recaptcha/api.js`, `grecaptcha`, `data-sitekey`); a real challenge
page still stops the app honestly. Verified: the 4.1 MB live search
page parses end-to-end (51 cards) with the corrected classifier.
