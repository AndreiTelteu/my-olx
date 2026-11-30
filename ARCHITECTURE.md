# Arhitectură OLX Native

Document de referință pentru structura aplicației. Concis; deciziile
detaliate sunt în `docs/decisions/`.

## Privire de ansamblu

```
┌────────────────────────────────────────────────────────────┐
│  cmd/olx-native (main: flags, logging, apel app.Run)       │
├────────────────────────────────────────────────────────────┤
│  internal/app — bootstrap & orchestrare                    │
│    • încarcă workspace-ul (internal/persistence)           │
│    • creează fereastra nativă (gogpu + desktop.Run)        │
│    • restaurează/salvează geometria prin internal/winbounds│
│    • conectează futurele etape: scraping → models → UI     │
├──────────────────────┬─────────────────────────────────────┤
│  internal/ui         │  internal/olx                       │
│  shell + ecrane      │  models — contracte de date         │
│  căut/fav/cont       │  client/parser/cache — scraping real│
├──────────────────────┴─────────────────────────────────────┤
│  internal/session (cookie-jar protejat)  internal/cache    │
├────────────────────────────────────────────────────────────┤
│  internal/persistence — workspace.json (schema, atomic,    │
│  recuperare)            internal/winbounds — Win32 izolat  │
└────────────────────────────────────────────────────────────┘
```

## Fluxul de date (real, din etapa 4a)

1. UI trimite un `models.SearchQuery` (sau un URL de detaliu) către
   wiring-ul din `internal/app`, pe contractul `ui.TabWiring` — mereu
   cu id-ul filei (`tabID`).
2. `searchService` construiește URL-ul cu `internal/olx/client`, verifică
   cache-ul `internal/cache` (TTL/LRU, livrat etichetat „din cache”) și
   obține HTML politicos (interval între cereri, User-Agent onest).
3. `internal/olx/parser` transformă HTML în `models.SearchResult` /
   `models.ListingDetail` / `models.SearchFilters`; DOM-ul (marker-e
   `data-testid`) e sursa principală, starea pre-randată și JSON-LD
   doar surse secundare. Fixture-uri golden în `testdata/`.
4. `internal/app` livrează rezultatul pe UI-thread: workerul pune
   livrarea într-o coadă (`uiRunner`), scursă de bucla de cadre gogpu
   (`OnUpdate`); semnalele `ui/state` actualizează widget-urile. UI-ul
   nu face HTTP niciodată.
5. Anularea per filă: fiecare filă deține propriul context de cerere
   (`tabSlot`). O cerere nouă în aceeași filă o suprascrie (anulează)
   pe cea anterioară; cererile din alte file nu sunt afectate;
   `CloseTab` anulează tot ce e în zbor pentru filă; `stop()` anulează
   totul la ieșire. Livrările către file închise sau suprascrise sunt
   refuzate de garda din wiring (verificare la livrare pe UI-thread) —
   nu există corupție între file și nici livrare spre filă închisă.
6. Cache-ul rămâne partajat între file (cheie = URL, pagini imutabile);
   ceea ce e per filă e semantica de anulare/suprascriere. Pacer-ul și
   oprirea onestă rămân neschimbate.

## Filtre, categorii, imagini (etapa 4b)

- **Filtre**: formularul public al paginii (`models.SearchFilters`,
  parsat din același HTML) ajunge la UI odată cu rezultatul
  (`SearchDelivery.Filters`). Panoul aplică doar ce s-a demonstrat
  live că merge — intervalul de preț (`search[filter_float_price:…]`)
  — prin `SearchQuery.Filters`, care persistă în schema v2; orice
  alt grup e afișat dezactivat cu o explicație onestă de o linie
  (clientul refuză tipizat cheile neverificate). Decizie și
  constatări: ADR-007, `docs/research/stage4b-filters-categories-images.md`.
- **Categorii**: `SearchQuery.CategoryID` ține lanțul de slug-uri
  („a/b"); URL-ul e valoare derivată în `client.SearchURL` (refuză
  lanțurile inutilizabile). Picker-ul folosește traseul de meniu
  contextual verificat în 4a; forme URL verificate: `/<a>/`,
  `/<a>/<b>/`, `/<a>/<b>/q-<text>/`, `/<…>/?page=N`.
- **Imagini**: HTTP-ul pentru imagini rămâne în `internal/olx/client`
  (`ImageClient`: https, allowlist explicit cu CDN-urile observate în
  paginile reale, fără cookie-uri, limitator separat conservator, cap
  de corp). `internal/imgcache` deduplifică cererile, decodează,
  scalează la cutia de afișare (canvas-ul gogpu v0.1.55 desenează
  1:1 — `Canvas.DrawImage` nu are scalare; verificat în surse) și
  ține cache LRU în memorie + cache pe disc în
  `<data dir>/images` (cap 128 MB, curățare LRU pe mtime, vârstă
  maximă 30 zile, scrieri atomice, refetch la fișier corupt). Un pool
  mărginit de workeri cu context per cerere alimentează livrările pe
  UI-thread prin runner; garda per filă (deschis/închis) e în
  wiring-ul din `internal/app` — o filă închisă nu primește nimic.
- **Paginare**: controale proprii (prev/next + fereastră de pagini),
  integrate cu istoricul per filă prin `SearchQuery.Page`;
  „pagina X din Y" apare doar când OLX îl publică.
- **Scurtături**: Ctrl+T / Ctrl+W / Alt+←/→ interceptate la rădăcina
  shell-ului; Ctrl+Tab rămâne limitare documentată a gogpu/ui v0.1.55
  (managerul de focus consumă Tab înaintea arborelui; ADR-007).
- **Randarea GPU**: `cmd/olx-native` importă blank
  `github.com/gogpu/gg/gpu` — fără acest import acceleratorul GPU din
  gg nu se înregistrează și desktop render loop randa totul pe CPU
  (mesaj „gg: falling back to CPU rendering”); importul e obligatoriu
  pentru orice binar al aplicației. Pe mașini fără Vulkan/DX12 (sau cu
  `GOGPU_GRAPHICS_API=software`) randarea CPU e fallback-ul onest
  intenționat al acceleratorului.

## Integrare și consolidare (etapa 5)

- **Rotunjirea workspace-ului** e verificată pe scenarii automate (nu
  doar la nivel de schemă): un document cu căutare filtrată, categorie,
  detaliu cu istoric adânc și tab-urile fixe se restaurează cu tab-urile,
  tab-ul activ, istoricul înapoi/înainte, interogarea exactă
  (`QueryState`: filtre/categorie/pagină) și scroll-ul, apoi se
  rescrie identic prin oglinda UI. Migrarea v1→v2 și recuperarea
  corupt/viitor funcționează pe același lanț.
- **Ieșire**: după `desktop.Run`, o **citire finală directă** a
  geometriei (peste watcher-ul de 500 ms, care poate fi întârziat)
  alimentează salvarea — un singur `Save` atomic cu limitele exacte
  lăsate de utilizator. Cererile în zbor sunt anulate (defer-urile
  `stop()`), livrările târzii sunt refuzate de garda per filă, iar
  ultima oglindă publicată de UI determină documentul salvat.
- **Erori oneste în tab-uri restaurate**: CAPTCHA-la-200, 429, 404,
  eșec de rețea, markup nesuportat și inversarea de URL eșuată ajung
  toate ca livrare în filă (mesaj românesc onest, stare de încărcare
  terminată, filă navigabilă). Corecție 5: eroarea sincronă de inversare
  își armează acum slotul filei — o filă restaurată nu mai rămâne
  blocată în „Se încarcă…”.
- **Corecții de fidelitate**: intrările restaurate primesc identități
  unice (`seq`) — livrarea curentă nu mai poate rescrie URL-ul unei
  alte intrări de istoric; o pagină restabilită doar din URL arată
  „pagina N” reală și categoria derivată display-only din URL.
- **Logout consistent**: la confirmarea ștergerii sesiunii, hub-ul
  resetează stările care au presupus-o — lista de favorite (date de
  cont remote) e golită cu mesajul onest „necesită cont”, iar inimile
  din detaliile deschise revin la neverificat; nu există UI
  autentificat învechit după logout.
- **Cache-ul de imagini pe disc** (`<data dir>/images`) este
  continuu între rulări: același URL este deservit din disc înaintea
  rețelei; curățarea (cap/vârstă) se execută sub același lacăt cu
  scrierile și nu intră în cursă cu închiderea aplicației.

## Tab-uri native (etapa 4a)

- `internal/ui` are un workspace de tab-uri stil browser: bară proprie
  (widget personalizat — stock `tabview` nu suportă tab-uri dinamice,
  click-mijloc sau meniu contextual, verificat în sursele v0.1.55),
  buton „+”, stare activă din token-urile de design.
- Fila browsabilă (kinds `"search"`/`"listing"`) deține un istoric
  propriu (stivă de pagini: căutare/detaliu) cu butoane înapoi/înainte;
  navigarea nouă trunchiază istoricul înainte, ca într-un browser.
- Favoritele și ecranul de cont sunt **tab-uri singleton fixe,
  neînchidabile** la capătul barei (`"favorites"`, `"account"`): sunt
  ecrane de cont fără istoric OLX; o singură instanță păstrează onest
  starea lor de încărcare și le ține mereu accesibile. Decizie în
  ADR-006.
- Gesturi pe cardurile de rezultat: click dreapta → meniu contextual
  („Deschide în tab nou” / „Deschide în fundal” / „Copiază linkul” —
  prin clipboard-ul sistemului `widget.ClipboardWrite`), click mijloc →
  tab în fundal, Ctrl+click → tab activat. Pe pagina de detaliu:
  doar „Copiază linkul”. Clasificarea și hit-test-ul sunt funcții pure
  testate offline; capabilitățile gogpu verificate sunt în ADR-006.
- Copie de persistență: bara publică un `ui.TabsSnapshot` la fiecare
  schimbare; `internal/app` îl păstrează sub mutex (`tabMirror`) și îl
  scrie la ieșire în `persistence.TabState` (schema v2: kinds, titluri,
  istoric URL, index, scroll și interogarea exactă a paginii curente).

## Sesiunea (etapa 3)

- `internal/session` deține cookie-jar-ul persistent (implementare
  RFC 6265 submulțime, enumerabilă pentru salvare), criptat cu DPAPI
  pe Windows (`CryptProtectData`, Go pur, tag `windows`; pe alte OS-uri
  persistarea e refuzată onest — sesiune doar în memorie, niciodată
  plaintext), format versionat, salvare atomică, recuperare corupt/
  versiune viitoare prin backup, logout care șterge fișierul.
- Jar-ul e injectat în `internal/olx/client` prin opțiunea `Jar`
  (seam-ul planificat în etapa 2); cookie-urile sunt acceptate doar
  pentru domeniile olx.ro.
- HTTP-ul pentru fluxul de autentificare există doar în
  `internal/olx/client` (`ProbeLogin`), care poate atinge `auth.olx.ro`
  doar în acest sondaj; politica publică de `Get` rămâne neschimbată.
- Constatare live (noiembrie 2026): pagina de login OLX e protejată de
  CAPTCHA DataDome; aplicația se oprește onest, nu transmite
  credențiale. Detalii: ADR-005 și `docs/research/stage3-auth-favorites.md`.
- Favoritele sunt date de cont remote: ecranul „Favorite” le încarcă
  din `/anunturi-salvate/search/` prin `internal/app`; starea
  „necesită cont” e reală (marker-e `observed-log-in`), niciodată
  înlocuită cu o listă goală falsă. Inima pe detaliu efectuează mutarea
  doar cu succes verificat de server; altfel revine onest.

## Limite de arhitectură (aplicate)

- `internal/olx` nu importă `internal/ui` / `internal/app`.
- `internal/ui` consumă doar tipuri din `internal/olx/models`; nu
  importă `internal/persistence` — oglinda tab-urilor e dată structurată
  (`ui.TabsSnapshot` / `ui.TabRestore`) mapată în `internal/app`.
- `internal/persistence` e pachet-frunză: fără gogpu, fără HTTP, fără OS.
- API-urile Win32 există doar în `internal/winbounds` (build tag
  `windows`; stub pe celelalte OS).
- `CGO_ENABLED=0` obligatoriu; framework-ul este Go pur (ADR-001).

## Thread-uri și contexte

- Bucla UI deține OS main thread (`app.Run` blochează).
- Mutările de widget-uri se fac prin mecanismele gogpu (semnale,
  callback-uri), nu direct din gorutine de lucru.
- Gorutinele de lucru (scraping, IO) primesc `context.Context` anulat la
  ieșirea din aplicație sau la renunțarea la starea care le-a declanșat.

## Invariantul ciclului de viață al widget-urilor custom (hotfix ADR-008)

- gogpu/ui v0.1.55 apelează `Mount` **doar** pe widget-uri care
  satisfac interfața completă `widget.Lifecycle` (`Mount` **și**
  `Unmount`); `WidgetBase` nu oferă un `Unmount` implicit. Un widget
  custom cu `Mount` fără `Unmount` rămâne **fără binding-uri**: le
  semnalele sale nu declanșează niciodată rerandare/re-layout.
  Aceasta a fost cauza reală a crash-ului de middle-click (deschiderea
  unui anunț în tab de fundal nu relayouta strip-ul; draw-ul indexa
  geometrie veche → index out of range → proces mort, tăcut).
  Regula: orice widget custom cu `Mount` definește și `Unmount`, și un
  test care parcurge arborele construit o impune mecanic.
- Widget-urile adoptate după pornire (tab-uri noi) sunt montate la
  primul lor layout în `contentHost`; un tab închis își demontează
  subarborele (binding-urile nu supraviețuiesc tab-ului).
- Mutările structurale de tab-uri (deschidere/închidere/selecție)
  pornite din handler-e de evenimente sunt permise și corecte atâta
  timp cât trec prin operațiile `tabHub` care actualizează semnalele
  `rev`/`sel`: re-layout-ul rulează pe frame-ul următor, după dispatch.
  Ce e interzis e să forțezi layout/draw sincron în mijlocul
  dispatch-ului.

## Rapoarte de crash

La orice panică, aplicația scrie un raport marcat cu timp în
`<director date>/crash/crash-*.log` (valoarea panicii, stack complet,
ultimele acțiuni ale utilizatorului) înainte de a ieși cu codul de
ieșire al panicii (2). Nimic nu e înghițit: procesul se oprește onest
(pachetul `internal/crash`, ADR-008).

## Persistența

Un singur document `workspace.json`, schema versionată (v2 din etapa
4a; migrarea v1→v2 e aditivă): starea ferestrei + tab-uri (ID, tip,
titlu, istoric URL, index, scroll și `query` — interogarea exactă a
curentă). Salvare atomică (fișier temporar + rename), recuperare din
fișiere corupte sau din versiuni viitoare prin backup
`.corrupt-*.json` (`workspace.json.corrupt-<ts>.json` pentru documente
corupte, `workspace.json.corrupt-future-<ts>.json` pentru versiuni
viitoare), fără suprascriere tăcută. La restaurare, poziția
salvată este limitată (clamp) la monitoarele existente la pornire.
Tab-urile restaurate (kinds `search`/`listing`) își reconstruiesc
istoricul din URL-uri și reîncarcă politicos pagina curentă la prima
activare; până la activare își păstrează titlul persistat în bară
(decizia etapei 6), iar după ea titlul se derivă din starea curentă.
Scroll-ul se aplică după prima livrare, limitat de conținutul
proaspăt măsurat (onest: lista e re-descărcată, nu snapshotuită).
Detalii: ADR-004 și ADR-006.

## Contul (etapa 6)

Butonul „Ieși din cont” e activ doar pe starea verificată
`LoginLoggedIn` (livrată de wiring după o verificare reală). La pornire
starea live nu poate fi cunoscută: butonul rămâne dezactivat, iar dacă
exista o sesiune protejată pe disc (`SessionAuthenticated` — flag onest,
setat doar de rezultate verificate), ecranul explică onest situația
fără a activa o presupunere. Sesiunea poate fi totuși ștearsă din
directorul de date (`session.bin`).

## Stare etape (rezumat)

| Etapă | Conținut | Stare |
|-------|----------|-------|
| 1 | Fundație: shell nativ, persistență fereastră, docs | **finalizată** |
| 2 | Scraping: client, parser, fixture-uri, cache + prima căutare reală | **finalizată** |
| 3 | Sesiune: login OLX, cookie-jar protejat, favorite | implementată, cu limitări oneste (login blocat de CAPTCHA DataDome — vezi ADR-005) |
| 4 | UI complet: tab-uri (4a), filtre/categorii/imagini/paginare/scurtături (4b) | 4a și 4b implementate (limitările publice oneste documentate în ADR-007) |
| 5 | Integrare + persistență tab-uri complete | implementată (rotunjire pe scenarii automate + fum real; monitorul/fereastra rămân verificări manuale) |
| 6 | QA, performanță, packaging Windows | implementată (randare GPU corectată prin importul `gg/gpu`, build portabil + script, benchmark-uri offline; semnarea exe și pornirea fizică pe mașină curată rămân reziduale — vezi ROADMAP) |
| hotfix | Crash middle-click (binding-uri ciclului de viață) + rapoarte de crash | **finalizată** (ADR-008) |

Vezi `ROADMAP.md` pentru porțile de acceptare ale fiecărei etape.
