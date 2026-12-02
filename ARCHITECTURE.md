# Arhitectură My OLX

Document de referință pentru structura aplicației. Concis; deciziile
detaliate sunt în `docs/decisions/` (migrarea la Wails v3: ADR-012).

## Privire de ansamblu

```
┌─────────────────────────────────────────────────────────────────┐
│  cmd/my-olx — binarul Wails                                     │
│    • fereastra (frameless, acrylic, dark, WebView2)             │
│    • AppService  (info: versiune, etapă, director de date)      │
│    • TabService  (serviciul principal; publika evenimente       │
│      „tabs:changed" / „page:changed" către frontend)            │
│    • geometry observer (clamp, restaurare, salvare la ieșire)   │
│    • crash reporter (internal/crash)                            │
├─────────────────────────────────────────────────────────────────┤
│  frontend/ — SolidJS (Vite, embedded în exe prin go:embed)      │
│    • shell de tab-uri, pagini, panouri de filtre, favorite,     │
│      grafic de preț, istoric modificări, reviewuri, lightbox    │
│    • binding-uri generate (frontend/bindings); frontend-ul      │
│      NU face HTTP niciodată — toate datele vin din serviciile Go│
├─────────────────────────────────────────────────────────────────┤
│  internal/appcore — nucleul de orchestrare (fără UI framework)  │
│    • hub: modelul de tab-uri (deschidere/închidere/selecție/    │
│      reordonare/ciclu), serializat pe un mutex                  │
│    • page/slot/search/filters/categories: orchestrarea per filă │
│      (istoric înapoi/înainte, anulare izolată per cerere)       │
│    • account: favorite de cont + favorite locale + ciclul de    │
│      re-verificare a anunțurilor favorite (snapshot-uri)        │
│    • listinghistory / listingchanges: istoricul de preț și      │
│      modificări; rating: reviewuri de vânzător                  │
├─────────────────────────────────────────────────────────────────┤
│  internal/olx                                                   │
│    • models — contractele de date OLX                           │
│    • client — HTTP politicos (pacer, domenii, erori tipizate)   │
│      + ImageClient (allowlist explicit de CDN-uri)              │
│    • parser — HTML real → models; fixture-uri golden            │
├─────────────────────────────────────────────────────────────────┤
│  internal/session (token refresh criptat DPAPI; session/browser │
│    = login prin fereastra de browser, ADR-011)                  │
│  internal/imgcache (LRU memorie + disc)   internal/cache (TTL)  │
├─────────────────────────────────────────────────────────────────┤
│  internal/persistence — workspace.json, favorites.json,         │
│    listing-history.json (scheme versionate, scriere atomică,    │
│    recuperare cu backup)            internal/crash (rapoarte)   │
└─────────────────────────────────────────────────────────────────┘
```

## Fluxul de date

1. Frontend-ul apelează metodele `TabService` (binding-uri generate:
   `OpenSearchTab`, `StartSearch`, `OpenListingTab`, `Back`, `Forward`,
   `ApplyFilter`, `SetCategory`, `GotoPage`…), mereu cu id-ul filei.
2. `TabService` le transmite nucleului `internal/appcore` (`Hub`), care
   validează și mută starea sub mutex-ul său.
3. Fiecare filă deține propriul slot de cerere (`slot.go`): o cerere
   nouă în aceeași filă o suprascrie (anulează) pe cea anterioară;
   cererile din alte file nu sunt afectate; închiderea filei anulează
   tot ce e în zbor. Livrările către file închise sau suprascrise sunt
   refuzate de garda de generație, verificată sub lacăt la livrare.
4. Preluarea datelor merge prin `internal/olx/client` (cache TTL/LRU în
   `internal/cache`, livrat etichetat „din cache") și `parser` →
   `models.SearchResult` / `ListingDetail` / `SearchFilters`. DOM-ul
   (marker-e `data-testid`) e sursa principală; starea pre-randată și
   JSON-LD sunt surse secundare. Fixture-uri golden în `testdata/`.
5. Nucleul publică starea prin `EventSink`: `TabService` emite
   `tabs:changed` (bară de tab-uri) și `page:changed` (pagina activă)
   ca evenimente Wails; frontend-ul re-randează. Mutările de stare nu
   traversază niciodată frontend-ul către backend altfel decât prin
   metodele serviciului.

## Filtre, categorii, imagini, paginare

- **Filtre**: panoul aplică doar ce s-a demonstrat live că merge —
  intervalul de preț (`search[filter_float_price:…]`) — prin
  `SearchQuery.Filters`, care persistă în schema v2. Orice alt grup e
  afișat dezactivat cu o explicație de o linie (clientul refuză tipizat
  cheile neverificate). Decizie și constatări: ADR-007,
  `docs/research/stage4b-filters-categories-images.md`.
- **Categorii**: `SearchQuery.CategoryID` ține lanțul de slug-uri
  („a/b"); URL-ul e derivat în `client.SearchURL` (refuză lanțurile
  inutilizabile). Forme URL verificate live: `/<a>/`, `/<a>/<b>/`,
  `/<a>/<b>/q-<text>/`, `/<…>/?page=N`.
- **Imagini**: HTTP pentru imagini doar în `internal/olx/client`
  (`ImageClient`: https, allowlist explicit cu CDN-urile observate în
  paginile reale, fără cookie-uri și fără Referer, limitator separat
  conservator, cap de corp, dimensiuni cerute prin parametrul CDN
  `;s=WxH`). `internal/imgcache` deduplifică cererile, decodează și
  scalează la cutia de afișare, cu cache LRU în memorie + disc în
  `<data dir>/images` (cap 128 MB, curățare LRU pe mtime, vârstă max
  30 zile, scrieri atomice, refetch la fișier corupt).
- **Paginare**: integrate cu istoricul per filă prin `SearchQuery.Page`;
  „pagina X din Y" apare doar când OLX îl publică.

## Favorite, urmărirea anunțurilor, reviewuri

- **Favorite de cont**: încărcate din contul OLX autentificat; starea
  „necesită cont" e reală, niciodată înlocuită cu o listă goală falsă.
- **Favorite locale** (`localfavorites.go`): salvate în aplicație
  independent de cont, persistate în `favorites.json`, marcate onest
  ca „local"; salvarea eșuată se raportează și starea în memorie
  revine (rollback), ca ecranul să nu arate un favorit pierdut pe disc.
- **Istoric de preț și modificări** (`listinghistory.go`,
  `listingchanges.go`): cât timp aplicația e deschisă, anunțurile
  favorite sunt re-verificate periodic (prima la ~20 s, apoi la fiecare
  30 min, cu pauze politicoase între cereri); fiecare schimbare
  observată devine un snapshot. Doar schimbările se înregistrează — o
  reverificare neschimbată nu adaugă nimic. Documentul
  `listing-history.json` e scris atomic la fiecare schimbare, cu
  aceeași politică de recuperare ca workspace-ul; istoricul rămâne
  după scoaterea din favorite (continuitatea graficului) și e limitat
  per anunț. Snapshot-urile conțin doar date publice de anunț —
  niciodată credențiale. Pagina de detaliu a oricărui anunț deschis
  alimentează istoricul prin `Hub.SetDetailSink → SnapshotDetail`.
- **Reviewuri de vânzător** (`rating.go`, `client.NewRatingClient`):
  date reale din serviciul public de ratinguri OLX; click pe rating
  deschide lista completă.

## Sesiunea și loginul prin browser (ADR-011)

- Pagina de login OLX (auth.olx.ro) e protejată de CAPTCHA DataDome;
  un formular în aplicație nu poate funcționa fără ocolire (interzisă).
  Decizia: autentificare printr-o fereastră reală de browser.
- `internal/session/browser` deschide Edge (sau Chrome) cu profil
  propriu în `<data dir>/browser-profile` și o conexiune DevTools
  locală (CDP). Utilizatorul se autentifică singur — aplicația nu
  tastează, nu apasă și nu rezolvă nimic — și citește doar token-ul de
  acces trimis de site către OLX și token-ul de reînnoire.
- Token-ul de reînnoire stă criptat în `session.bin` (DPAPI, Go pur,
  tag `windows`; pe alte OS-uri persistarea e refuzată onest); token-ul
  de acces rămâne doar în memorie. Reînnoirea e un grant standard
  `refresh_token` către `login.olx.ro`/`auth.olx.ro`, fără
  redirecționări, cu User-Agent onest; refuzul (`invalid_grant`)
  șterge token-ul. „Ieși din cont" șterge sesiunea și profilul de
  browser. Token-urile nu sunt niciodată logate.

## Interfața (frontend SolidJS)

- Shell de tab-uri stil browser: drag-reordonare (`tabReorder.ts`),
  tab-uri singleton fixe Favorite/Cont neînchidabile la capăt (ADR-006),
  meniu contextual („Deschide în tab nou" / „Deschide în fundal" /
  „Copiază linkul"), click mijloc, Ctrl+click.
- Scurtăturile sunt gestionate în frontend (`keydown` pe fereastră):
  Ctrl+T / Ctrl+W, Alt+←/→, Ctrl+Tab / Ctrl+Shift+Tab, zoom
  Ctrl+`+`/`-`/`0` — limitarea Ctrl+Tab din era gogpu a dispărut odată
  cu framework-ul respectiv.
- Componentele de date: `PriceChart` (graficul istoric de preț din
  lista de favorite), `ChangeHistory` (istoricul modificărilor anunțului),
  `SellerReviews`, `Lightbox`, `CachedImg`/`SafeImg` (imagini prin
  cache, cu stări de eroare oneste).
- Tema: tokeni și contracte în `DESIGN.md` (dark-only, sticlă liquid
  glass pe titlbar, foaie de conținut calmă).

## Limite de arhitectură (aplicate)

- `internal/olx` nu importă `cmd/*`, `internal/appcore` sau pachete
  frontend.
- HTTP există doar în `internal/olx/client` și `internal/session`
  (inclusiv `session/browser`); frontend-ul nu face cereri de rețea.
- `internal/persistence` e pachet-frunză: fără Wails, fără HTTP, fără
  OS APIs.
- `internal/appcore` nu cunoște Wails: publică starea prin `EventSink`
  și acceptă operații prin metode goroutine-safe; gazda (serviciile
  Wails, testele) decide transportul.
- `CGO_ENABLED=0` obligatoriu; stiva Wails v3 pe Windows e purego.

## Thread-uri și contexte

- Wails v3 nu are fir Go de UI: metodele serviciilor rulează pe
  goroutine de binding, iar DOM-ul e actualizat în frontend prin
  evenimente.
- Nucleul serializează orice mutare de stare pe mutex-ul `Hub`-ului;
  preluările rulează pe goroutine de lucru (crash-guarded de gazdă,
  `internal/crash`) și livrează prin punctele de livrare ale `Hub`-ului,
  care re-verifică generația filei sub lacăt — rezultatul unei file
  închise sau suprascrise nu poate fi aplicat niciodată.
- Goroutinele de lucru (scraping, IO, reîmprospătarea favorite) primesc
  `context.Context` anulat la ieșire sau la renunțarea stării
  declanșatoare; nimic nelimitat pe fundal.

## Rapoarte de crash

La orice panică, aplicația scrie un raport marcat cu timp în
`<director date>/crash/crash-*.log` (valoarea panicii, stack complet,
ultimele acțiuni ale utilizatorului, inclusiv note din frontend) înainte
de a ieși cu codul de ieșire al panicii. Nimic nu e înghițit: procesul
se oprește onest (`internal/crash`, ADR-008).

## Persistența

Trei documente, toate versionate, cu scriere atomică (fișier temporar +
rename) și recuperare din fișiere corupte sau versiuni viitoare prin
backup `.corrupt-*.json`, fără suprascriere tăcută:

- `workspace.json` (schema v2; migrarea v1→v2 aditivă): starea
  ferestrei + tab-uri (ID, tip, titlu, istoric URL, index, scroll și
  interogarea exactă — filtre/categorie/pagină). La restaurare,
  poziția e limitată (clamp) la monitoarele existente; tab-urile
  restaurate își reconstruiesc istoricul din URL-uri și reîncarcă
  politicos pagina curentă la prima activare, păstrând titlul
  persistat până atunci; scroll-ul se aplică după prima livrare.
  Detalii: ADR-004 și ADR-006.
- `favorites.json`: favoritele locale + starea inimilor.
- `listing-history.json`: snapshot-urile de preț/modificări per anunț
  (cap per anunț; istoricul supraviețuiește scoaterii din favorite).

## Fereastra și geometria

Geometria e deținută de `cmd/my-olx`: observator propriu de dimensiune/
poziție (debounce 100 ms), clamp la monitoarele reale la restaurare
(timeout 5 s), citire finală directă la ieșire și un singur `Save`
atomic cu valorile exacte lăsate de utilizator. Fereastra e frameless
cu titlbar din sticlă și fundal acrylic (estompare DWM); pe Windows
fără compoziție activă, fundalul cade onest pe solid.

## Stare etape (rezumat)

| Etapă | Conținut | Stare |
|-------|----------|-------|
| 1–6 | fundație, scraping, sesiune/favorite, UI complet, integrare, QA/packaging | implementate (detalii și porți în `ROADMAP.md`) |
| hotfix | crash middle-click + rapoarte de crash (era gogpu) | finalizată (ADR-008) |
| login browser | autentificare prin fereastra Edge/Chrome, token refresh DPAPI | implementată (ADR-011) |
| M1–M5 | migrarea la Wails v3 + SolidJS: un singur binar, nucleul `appcore`, cutover | finalizată (ADR-012) |
| urmărirea anunțurilor | favorite locale, grafic de preț, istoric modificări | implementate |

Vezi `ROADMAP.md` pentru porțile de acceptare ale fiecărei etape.
