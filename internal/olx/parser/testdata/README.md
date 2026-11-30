# Fixture-uri golden (parser)

Capturate pe 2026-11-29 din pagini publice reale ale olx.ro, cu cereri
GET obișnuite (fără login, fără cookie-uri, conform ADR-002). Nu
conțin cookie-uri, token-uri sau date de cont.

## Fixture-uri reale (capturate, minimizate)

- `search_page.html` — pagina de rezultate pentru `q-bicicleta`, pagina
  1. Sunt păstrate verbatim regiunile citite de parser: blocul de
  filtre (`listing-filters`), mesajul de numărare (`listing-count-msg`),
  grila cu toate cele 52 de carduri (12 promovate, 40 organice, în
  ordinea live) și paginarea. Scriptul `window.__PRERENDERED_STATE__`
  este minimizat din captura reală: totaluri/params/requestParams,
  primele 8 anunțuri reale și arborele real de categorii până la
  adâncimea 2, fiecare intrare redusă la câmpurile id/label/parentId/
  name/normalizedName/position. Tot restul paginii (head, third-party
  scripturi, footer) a fost eliminat pentru că parserul nu îl citește.
- `detail_page.html` — pagina de detaliu a anunțului
  `bicicleta-canyon-spectral-al6-2024-xl-IDl6Z2n`. Păstrate verbatim:
  scriptul JSON-LD și regiunile DOM citite de parser (breadcrumbs,
  galerie, posted-at, titlu, preț, parametri, descriere, vânzător,
  member-since, secțiunea de localitate).

## Fixture-uri sintetice (marcate clar în fișier)

- `malformed_search.html` — pagină structural stricată; parserul trebuie
  să eșueze cu `ErrUnsupportedMarkup`, nu să fabrice date.
- `state_without_cards.html` — grilă fără carduri, cu stare pre-randată
  care publică anunțuri; parserul nu trebuie să substituie anunțuri din
  stare (sursa secundară nu inventează date).
- `detail_removed.html` — forma observată a paginii de anunț șters
  (shell SPA fără conținut; capturile live ale anunțurilor șterse au
  răspuns HTTP 404 cu acest DOM).

## Fixture-uri etapa 3 (favorite)

- `favorites_page.synthetic.html` — SINTETIC (marcat în antet): învelișul
  paginii `/anunturi-salvate/` reproduce structura observată live pe
  2026-11-29, iar cele 4 carduri sunt markup real capturat (identice cu
  cardurile din `search_page.html`). Pagina cu sesiune activă nu a putut
  fi capturată (nicio înregistrare de cont în fixtures, conform politicii);
  grila standard `l-card` este structura asumată. Golden:
  `favorites_page.golden.json`.
- `favorites_loggedout.synthetic.html` — SINTETIC: starea de
  neautentificat a paginii de favorite, reconstruită din DOM-ul observat
  live (marker-e `observed-log-in-*`, text real). Golden:
  `favorites_loggedout.golden.json` (`LoginRequired: true`).

## Golden files

`*.golden.json` sunt ieșirile parserului, comparate byte-for-byte.
Regenerare intenționată: `go test ./internal/olx/parser/ -update-golden`
(urmată de review al diff-ului). Orice schimbare neintenționată e o
regresie sau o schimbare de markup la OLX.
