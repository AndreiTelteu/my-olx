# ROADMAP My OLX

Etape secvențiale — fiecare începe doar după ce etapa precedentă își
îndeplinește poarta de acceptare. Managerul orquestrează; un agent pe
etapă, fără implementare paralelă.

## Etapa 1 — Fundație (finalizată)

Conținut: inițializare proiect, shell nativ gogpu/ui funcțional,
`internal/persistence` cu salvare atomică și recuperare, persistența
poziției/dimensiunii/stării ferestrei, token-uri de design proprii,
documentație (README, AGENTS, ADR-uri), CI, teste de unit.

**Poartă de acceptare:**
- [x] `go build ./...`, `go vet ./...`, `go test ./...` trec cu
      `CGO_ENABLED=0`
- [x] aplicația pornește, fereastra nativă se deschide și se închide curat
- [x] geometria ferestrei supraviețuiește restart (verificat manual)
- [x] nu există cod stub „token”; fiecare pachet are conținut real folosit

## Etapa 2 — Motor de scraping (finalizată)

Rezultat: prima căutare reală funcționează cap-coadă (căutare nativă →
worker → parsare → afișare rezultate organice reale + detaliu anunț).
Fixture-uri golden capturate din HTML real (noiembrie 2026).

Limitare documentată: formularul de filtre este parsat, dar aplicarea
filtrelor non-preț prin URL-uri publice răspunde 404 pe olx.ro-ul
actual (doar intervalul de preț e acceptat); vezi rezumatul etapei.

Conținut: `internal/olx/client` (HTTP politicos, rate limit, User-Agent
onest, fără bypass anti-bot), `internal/olx/parser` (listă anunțuri,
detaliu anunț, filtre per categorie), `internal/cache` (memorie, TTL),
fixture-uri golden în `testdata/` capturate din HTML real.

**Poartă de acceptare:**
- [x] parsarea fixture-urilor golden este deterministă și testată byte-for-byte
- [x] zero cereri live în `go test ./...`
- [x] comportament la CAPTCHA/anti-bot: oprire onestă + mesaj, documentat
- [x] interfața afișează primele rezultate reale de căutare într-un panou prototip

## Etapa 3 — Sesiune și favorite (implementată, cu limitări oneste)

Conținut: `internal/session` (cookie-jar persistent protejat DPAPI,
fără parole stocate), UI nativ de login/logout onest, ecran de favorite
remote + inimă pe detaliu. Cercetare live (noiembrie 2026): fluxul real
web de login e OIDC (auth.olx.ro) și pagina de login e protejată de
CAPTCHA DataDome (HTTP 403, JS obligatoriu) — aplicația se oprește onest
și nu transmite credențiale; detaliile în
`docs/research/stage3-auth-favorites.md` și ADR-005.

**Poartă de acceptare (doar porțile verificate):**
- [x] sesiunea persistă criptat (DPAPI) și supraviețuiește restart
      (testat; blob DPAPI real pe disc); parola nu există nicăieri pe disc
- [x] fișier corupt/versiune viitoare → backup + sesiune nouă, fără
      suprascriere tăcută (testat)
- [x] logout șterge materialul protejat (testat)
- [x] favoritele fără cont afișează onest „necesită cont” (fixture
      sintetic din structură reală observată + structura live verificată)
- [x] expirarea sesiunii e marcată onest (testat)
- [ ] favoritele reflectă starea reală a contului OLX — **neverificat**
      (necesită cont real; de asemenea mutarea de favorit e onest
      „indisponibilă” până se verifică endpoint-ul)
- [ ] login efectiv din aplicație — **blocat onest de CAPTCHA DataDome**
      (nu se ocolește; opțiuni de discutat cu managerul în etapa 4)

## Etapa 4 — UI complet

### Etapa 4a — tab-uri native (implementată, decembrie 2026)

Conținut: workspace de tab-uri stil browser (bară de tab-uri proprie,
deschidere/închidere/selecție), per-tab istoric înapoi/înainte,
per-tab cereri proprii cu anulare izolată, gesturi de deschidere în
tab nou (click dreapta / mijloc / Ctrl+click), meniu contextual,
persistența tab-urilor (kinds, titluri, istoric, index, scroll,
interogarea exactă) și a tab-ului activ, migrarea schemei v1→v2,
tab-uri singleton fixe Favorite/Cont. Detalii în ADR-006.

**Poartă de acceptare (4a, doar porțile verificate):**
- [x] per-tab anulare izolată (testat: o cerere nouă într-o filă nu
      anulează cererea din alta; închiderea filei anulează și refuză
      livrările ei — testat)
- [x] persistența tab-urilor: rotunjire schemei v2 pe fixture-uri,
      migrare v1→v2, recuperare fișier corupt (testat); fum real:
      două cicluri de restart cu 2 tab-uri browsabile + 2 fixe —
      tab-uri, istoric, tab activ și scroll salvate/restaurate
- [x] gesturi clasificate și hit-test testate offline (funcții pure);
      capabilitățile gogpu (click mijloc/dreapta/Ctrl, meniu context,
      clipboard, scroll) verificate în sursele v0.1.55 și documentate
      în ADR-006
- [x] toate testele offline trec cu `CGO_ENABLED=0` (vet/test/build)
- [ ] gesturi confirmate manual de manager pe mașină cu mouse real —
      fumul automatizat a confirmat lansarea, restaurarea și salvarea;
      interacțiunea cu fereastra reală nu a fost automatizabilă din
      harness (raportat onest)
- [x] toate filtrele publice **care se pot aplica onest** au fost
      verificate live în 4b (doar intervalul de preț; restul sunt 404
      la server și afișate onest dezactivate — ADR-007)
- fără ad module; fără mesagerie/publicare/plăți (exclus prin definiție)

### Etapa 4b — filtre, categorii, imagini, paginare, scurtături (implementată, noiembrie 2026)

Conținut: panou de filtre aplicat onest (intervalul de preț prin
cheile URL verificate live; restul grupurilor afișate dezactivate cu
explicație), răsfoire pe categorii (slug-chain în `SearchQuery`,
forme URL verificate live), imagini reale asincrone (thumbnails +
galerie, pool de workeri, cache LRU memorie + disc cu cap și curățare,
allowlist explicit CDN), paginare integrată cu istoricul per filă,
scurtături Ctrl+T / Ctrl+W / Alt+←/→ (Ctrl+Tab raportat ca limitare a
framework-ului). Cercetare live mărginită (2026-11-29): doar intervalul
de preț se aplică prin URL-uri publice; sortarea rupe lista organică
server-rendered — nu e oferită. Corecție de regresie: clasificatorul
CAPTCHA nu mai dă fals pozitiv pe paginile reale (care încarcă acum
pachetul JS reCAPTCHA al site-ului). Detalii: ADR-007 și
`docs/research/stage4b-filters-categories-images.md`.

**Poartă de acceptare (4b, doar porțile verificate):**
- [x] filtru → URL: preț aplicat pe text, categorie și subcategorie;
      cheile neverificate sunt refuzate tipizat, nu ignorate (testat)
- [x] categorii: lanț de slug-uri → URL (forme verificate live:
      `/<a>/`, `/<a>/<b>/`, `/<a>/<b>/q-<text>/`, `?page=N`), refuz
      onest pentru lanțuri inutilizabile (testat)
- [x] imagini: pipeline-ul live a livrat o thumbnail reală scalată
      prin ImageClient + imgcache (smoke `-filters`); LRU/disk/curățare/
      dedup/gardă per filă testate offline (httptest, fără live în
      `go test`)
- [x] paginare: fereastră de pagini, clamp, istoric per filă (testat)
- [x] scurtături: clasificare pură testată; limitarea Ctrl+Tab
      documentată cu dovezi din sursele v0.1.55 (ADR-007)
- [x] persistența tab-urilor (schema v2) a rămas verde: `go test
      ./...` cu fixture-uri pe rotunjire/migrare nu a fost modificat
- [x] `gofmt` curat, `go vet ./...`, `go build ./...`,
      `go test -count=1 ./...` cu `CGO_ENABLED=0`
- [ ] gesturile și scurtăturile confirmate manual de manager pe
      mașină cu mouse/tastatură reale — fumul automatizat a confirmat
      pornirea binarului real și pipeline-ul live; interacțiunea cu
      fereastra reală nu a fost automatizabilă din harness (raportat
      onest, ca în 4a)

## Etapa 5 — Integrare și persistență completă (implementată, noiembrie 2026)

Conținut rămas (persistența de bază a tab-urilor, gesturile și meniul
contextual au intrat în 4a): validarea finală pe scenarii combinate
(multe tab-uri, monitor schimbat, fișier corpus manual),
deduplicarea/restaurarea exactă a workspace-ului complet.

Implementat: scenarii automate de integrare offline pentru rotunjirea
completă a workspace-ului (set mixt de tab-uri, tab activ, istoric
înapoi/înainte, filtre/categorie/pagină prin `QueryState`, scroll,
recuperare corupt/viitor cu backup, migrarea v1→v2 pe fixture-urile
golden), continuitatea cache-ului de imagini pe disc între rulări,
sesiunea în fluxul de pornire + logout consistent (favorite/inimi
resete, fără UI autentificat învechit), citirea finală a geometriei la
salvare, erorile oneste în tab-uri restaurate rămânând navigabile,
curățarea cache-ului de imagini fără curse. Corecții reale găsite de
scenarii: eroarea de inversare a URL-ului unei file restaurate nu ajungea
niciodată în UI (filă blocată în „Se încarcă…”); identități unice pentru
intrările de istoric restaurate (o livrare putea rescrie URL-ul altei
intrări); „pagina 0” și categoria pierdută pentru paginile restabilite
doar din URL; geometria finală poate fi citită direct la salvare
(watcher-ul de 500 ms putea salva o valoare veche).

**Poartă de acceptare (doar porțile verificate):**
- [x] Închide aplicația cu 5 tab-uri → redeschidere → exact aceleași
      tab-uri, istoric și scroll; geometria ferestrei — rotunjirea e
      testată automat pe scenarii, iar fumul real (binar pornit de 2
      ori cu workspace însămânțat cu 5 tab-uri filtrare/categorie/
      detaliu + favorite/cont) a confirmat restaurarea identică și
      geometria finală salvată corect
- [x] recuperare verificată pe fișier corrupt (trunchiat și versiune
      viitoare, backup păstrat, pornire cu defaults, salvare curată
      ulterioară) — automat + rulat pe binarul real
- [ ] geometria ferestrei pe schimbări reale de monitor (mutarea
      fizică între monitoare) — clamp-ul e testat la nivel pur cu
      fixture-uri de monitoare; confirmarea cu monitoare reale rămâne
      manuală pentru manager (ca la gesturi în 4a/4b)

## Etapa 6 — QA și packaging (implementată, noiembrie 2026)

Conținut: profilare memorie/GPU, build portabil (instalatorul Windows a
fost sărit onest: un singur exe, fără servicii/registry — un instalator
rămâne opțional pentru o distribuție mai largă), iconiță (documentată
ca imposibilă onest cu gogpu v0.54.1 pe Windows — resurse PE; detalii
în README „Limitări cunoscute”), documente de risc actualizate.

Implementat: corecția randării GPU (importul acceleratorului `gg/gpu`
lipsea — totul randa pe CPU, cu mesajul „gg: falling back to CPU
rendering”; măsurători înainte/după în
docs/research/stage6-performance-packaging.md), titlurile persistate
pentru file restaurate neactivate, butonul de logout activ doar pe
starea verificată (logica veche era inversată), nume curat pentru
backup-urile corupte, throttle pentru curățarea cache-ului de imagini,
benchmarks offline (parser/imgcache), script de build portabil
(`scripts/build.ps1`, versiune ștampilată prin -ldflags), README cu
secțiunea „Limitări cunoscute”, politica allowlist CDN în secțiunea de
riscuri.

**Poartă de acceptare (doar porțile verificate):**
- [x] binar Windows distribuibil (`bin/my-olx.exe` din
      `scripts/build.ps1`, `CGO_ENABLED=0`, versiune ștampilată;
      `-version` funcțional). Pornirea pe mașină fără Go nu a putut fi
      verificată fizic din harness (o singură mașină de dezvoltare
      disponibilă), dar exe-ul nu are decât dependențele sistemului
      Windows (gogpu e Go pur) — listat onest ca verificare
      reziduală pentru manager
- [x] fallback software renderer documentat (GOGPU_GRAPHICS_API=software
      pornit pe binarul produs: adapter „Software Renderer”, funcțional;
      condițiile exacte ale fallback-ului CPU + măsurători — în README și
      docs/research/stage6-performance-packaging.md)
- [x] `gofmt` curat, `go mod tidy` stabil, `go vet ./...`,
      `go build ./...`, `go test -count=1 ./...` cu `CGO_ENABLED=0`
- [x] fum pe binarul produs: pornire → restaurare workspace → salvare
      curată la WM_CLOSE; recuperare din document corupt (backup cu
      numele corectat); pornire cu software renderer
- [ ] semnarea exe-ului (Authenticode) — opțională, necesită certificat;
      escaladată managerului pentru decizia de distribuție

## Etapa 7 — Migrarea Wails v3 + funcțiile de urmărire (implementată)

Migrarea completă la stiva **Wails v3 + SolidJS** (ADR-012), cu
fazele M1–M5 din ADR-012; binarul legacy gogpu a fost retras, iar
`internal/ui`, `internal/app` și `internal/winbounds` au fost șterse.
Nucleul de orchestrare trăiește în `internal/appcore` (fără UI
framework, serializat pe mutex-ul Hub-ului); serviciile Wails din
`cmd/my-olx` îl conduc și publică starea prin evenimente
(`tabs:changed`, `page:changed`). Scurtăturile (inclusiv Ctrl+Tab,
limitarea din era gogpu) sunt acum gestionate în frontend; zoom
Ctrl+/Ctrl-/Ctrl+0 este nou.

Funcții noi de urmărire a anunțurilor:

- **favorite locale, fără cont** (`localfavorites.go`, document
  `favorites.json`, marcate onest „local");
- **grafic de preț** în lista de favorite: anunțurile favorite sunt
  re-verificate periodic în fundal (prima ~20 s, apoi la 30 min,
  politicos, pe rând) și fiecare schimbare devine snapshot în
  `listing-history.json` (doar schimbările se înregistrează; cap per
  anunț; istoricul supraviețuiește scoaterii din favorite);
- **istoricul modificărilor** anunțului (preț/titlu/descriere) în
  popup pe pagina de detaliu (`listingchanges.go`);
- **autentificare prin fereastra de browser** (ADR-011): Edge/Chrome
  cu profil propriu izolat, conexiune DevTools locală, doar token-ul
  de reînnoire persistat (DPAPI), token-ul de acces doar în memorie,
  reînnoire grant standard `refresh_token`, „Ieși din cont" șterge
  sesiunea și profilul.

**Poartă de acceptare (doar porțile verificate):**
- [x] `go.mod` fără module gogpu; un singur binar (`cmd/my-olx`);
      `internal/ui`, `internal/app`, `internal/winbounds` șterse
- [x] teste offline pentru nucleul migrat (`appcore`: hub/slot/persist,
      listinghistory, listingchanges, localfavorites) și pentru sesiunea
      de browser (signin, bearer, import)
- [x] invariantele ADR-004 păstrate: workspace.json v2 + backup-uri
      corupt/viitor, fără scriere tăcută
- [x] documentația rescrisă pentru stiva nouă și numele „My OLX":
      README, ARCHITECTURE, PRODUCT, AGENTS, ROADMAP (această etapă)
- [ ] confirmarea manuală a geometriei ferestrei pe mașina reală
      (maximizat + mutare între monitoare) și a fluxului de login în
      browser rămân verificări manuale pentru manager
