# OLX Native

**OLX Native** este o aplicație desktop nativă pentru Windows — un strat de
navigare peste [olx.ro](https://www.olx.ro), construit în Go cu
[Wails v3](https://wails.io) și un frontend [SolidJS](https://www.solidjs.com).
Interfața folosește blur acrylic la nivel de OS plus efecte glass în pagină;
temă neagră, business, curată și utilitară (tokeni și contracte de
componente în `DESIGN.md`).

## Caracteristici vizate (MVP)

- Căutare pe olx.ro cu filtrele publice OLX, inclusiv filtrele dependente
  de categorie
- Răsfoirea listelor de anunțuri și pagina de detaliu a anunțului
- Tab-uri native interne; deschidere în tab nou/fundal din meniu context
  (click dreapta), click mijloc și Ctrl+click
- Login OLX cu sesiune autentificată persistentă (parola nu se salvează)
- Favorite reale: toggle inimă și lista de favorite de pe contul OLX
- Persistență completă: toate tab-urile deschise, tab-ul activ, istoricul
  de navigare și scroll-ul per tab, plus poziția, dimensiunea și starea
  (maximizat) a ferestrei — toate supraviețuiesc închiderii și redeschiderii
- Fără module de publicitate

## Starea implementării (etapa 6 — QA, performanță, packaging)

Etapa 1 (fundația): shell nativ gogpu/ui, persistență atomică a
workspace-ului, geometria ferestrei (inclusiv clamp pe monitoarele
existente la pornire — o fereastră salvată nu se poate redeschide
complet în afara ecranului).

Implementat în etapa 2:

- **Prima căutare reală**, vertical funcțional: câmp de căutare nativ,
  worker în fundal cu anularea contextului, afișare încărcare/eroare/
  gol și rezultate organice reale (anunțurile promovate sunt marcate
  onest, nu reordonate)
- **Pagina de detaliu reală** a unui anunț, randată nativ (titlu, preț,
  descriere, parametri, vânzător, localitate, galerie), cu buton înapoi
- `internal/olx/client`: HTTP politicos (User-Agent onest care numește
  aplicația, rate limit cu interval fix, timeout-uri, anulări, redirecționări
  doar în domeniile olx.ro, limită de mărime, erori tipizate pentru
  HTTP/429/CAPTCHA/anti-bot). La CAPTCHA sau pagină anti-bot aplicația
  **se oprește onest** și informează utilizatorul — nu ocolește niciodată
  protecția
- `internal/olx/parser`: parsare DOM (marker-e `data-testid` ale
  markup-ului live din noiembrie 2026) pentru liste de anunțuri, pagina
  de detaliu, formularul de filtre (inclusiv opțiunile „select” ascunse
  din markup) și arborele de categorii; `window.__PRERENDERED_STATE__`
  și JSON-LD sunt folosite **doar** ca sursă secundă, cu teste
- `internal/cache`: cache în memorie cu TTL și limite (intrări + bytes,
  LRU); rezultatele din cache sunt etichetate onest („din cache, preluat
  la …”) și niciodată prezentate ca timp real
- Fixture-uri golden capturate din HTML real (minimizate, fără cookie-uri
  sau date de cont), teste offline deterministe byte-for-byte

Implementat în etapa 3:

- **Sesiune protejată persistentă** (`internal/session`): cookie-jar
  propriu (RFC 6265 submulțime: domenii, path, expiry, secure),
  persistat criptat cu **DPAPI** pe Windows ( CryptProtectData,
  Go pur, fără CGO), salvare atomică (temp + rename), permisiuni
  restrânse, format versionat, recuperare fișier corupt/versiune
  viitoare (backup, fără suprascriere tăcută), logout care șterge
  materialul protejat. Pe alte OS-uri persistarea e refuzată onest
  (sesiune doar în memorie; niciodată plaintext). **Nicio parolă nu
  se stochează niciodată.**
- **Clientul folosește jar-ul de sesiune**; cookie-urile sunt limitate
  la domeniile olx.ro. Redirecționările pentru fluxul de autentificare
  (auth.olx.ro) sunt permise doar în sondajul dedicat (`ProbeLogin`),
  nu în cererile publice obișnuite.
- **Ecran „Cont” onest**: sondajul real al fluxului de login OLX rulat
  live (noiembrie 2026) arată că pagina de login (auth.olx.ro) e
  protejată de CAPTCHA **DataDome** (HTTP 403, JS obligatoriu) —
  aplicația se oprește onest, nu ocolește protecția și nu transmite
  credențiale; detaliile: `docs/research/stage3-auth-favorites.md`,
  ADR-005. Starea „conectat” nu apare niciodată fals.
- **Ecran „Favorite”**: încarcă lista reală din pagina
  `/anunturi-salvate/search/`; pentru utilizatorii neautentificați
  afișează onest „necesită cont” (marker-e `observed-log-in` reale),
  niciodată o listă goală falsă. Expirarea sesiunii e marcată onest.
- **Inimă (favorit)** pe pagina de detaliu: fără sesiune verificată
  răspunde onest „necesită cont”; mutarea remote (endpoint-ul real de
  pe olx.ro) nu a putut fi verificată fără cont, deci nu e implementată
  și nu se pretinde altceva (rollback onest la eroare).

Implementat în etapa 4a:

- **Tab-uri native, stil browser**: bară de tab-uri cu buton „+",
  închidere (×), stare activă din token-urile proprii de design;
  fiecare filă navighează olx.ro independent, cu propriul istoric
  înapoi/înainte (navigarea nouă trunchiază istoricul înainte, ca într-
  un browser).
- **Deschidere în tab nou din carduri**: click dreapta → meniu
  contextual („Deschide în tab nou”, „Deschide în fundal”, „Copiază
  linkul” — linkul ajunge în clipboard-ul sistemului), click mijloc →
  tab în fundal, Ctrl+click → tab nou activat. Pe pagina de detaliu:
  doar „Copiază linkul”. Capabilitățile reale ale gogpu/ui v0.1.55 au
  fost verificate în surse; nimic nu e simulat (detalii în ADR-006).
- **Izolare per filă**: fiecare filă deține propriul context de cerere
  — o căutare nouă într-o filă nu anulează cererea din altă filă;
  închiderea unei file anulează tot ce e în zbor pentru ea și refuză
  livrările ei. Cache-ul local (etichetat onest „din cache”) rămâne
  partajat între file.
- **Persistența completă a tab-urilor**: toate filele, tab-ul activ,
  istoricul per filă, scroll-ul și interogarea exactă a paginii curente
  supraviețuiesc restartului (schema v2, migrare aditivă de la v1);
  filele restaurate reîncarcă politicos pagina curentă la prima
  activare. Ecranele Favorite și Cont sunt tab-uri singleton fixe,
  mereu accesibile (decizie în ADR-006).

Implementat în etapa 4b:

- **Filtre publice, aplicate onest**: intervalul de preț (de la / la)
  funcționează prin cheile URL verificate live
  (`search[filter_float_price:from|to]`), se integrează cu istoricul
  per filă și cu persistența (`QueryState.Filters`); buton „Șterge
  filtrele". Cercetarea live re-verificată (noiembrie 2026) arată că
  **doar** intervalul de preț se aplică prin URL-uri publice — orice
  altă cheie răspunde 404 sau e ignorată (site-ul le aplică prin
  API-ul intern GraphQL, pe care aplicația nu îl folosește); restul
  grupurilor de filtre apar onest, dezactivate, cu o explicație de o
  linie în română. Sortarea (`search[order]`) e onorată de server,
  dar markup-ul livrat pierde lista organică de rezultate — deci nu
  este oferită. Detalii: ADR-007 și
  `docs/research/stage4b-filters-categories-images.md`.
- **Răsfoirea pe categorii**: selector de categorii (top-level +
  subcategorii) construit din arborele parsat din paginile OLX;
  cheile URL verificate live sunt `/<categorie>/`,
  `/<categorie>/<subcategorie>/`, `/<categorie>/q-<text>/` și
  `/<…>/?page=N`. Interogarea rămâne schema-first
  (`SearchQuery.CategoryID` ține lanțul de slug-uri), URL-ul e valoare
  derivată.
- **Poze reale**: thumbnails reale pe carduri și galerie reală pe
  pagina de detaliu, încărcate asincron (pool de workeri cu contexte
  per cerere, cache LRU în memorie + cache pe disc sub directorul de
  date, cap 128 MB + curățare LRU pe mtime și vârstă, politici oneste
  pentru stare de încărcare / eșec / lipsă poază). Clientul de imagini
  are allowlist explicit doar pentru CDN-urile de imagini observate în
  paginile reale (`frankfurt.apollo.olxcdn.com`,
  `img-resizer.prd.01.eu-west-1.eu.olx.org`) — https, fără cookie-uri,
  fără Referer, fără domenii de reclame/tracking, limitator separat
  conservator. Variații de dimensiune cerute prin propriul parametru
  al CDN-ului (`;s=WxH`) în locul originalurilor multi-megapixel.
- **Paginare pe rezultate**: controale ‹ pagina › / numerotare cu
  fereastră mărginită, integrate cu istoricul per filă
  (`SearchQuery.Page`) și etichete oneste („pagina X din Y" doar când
  OLX îl publică).
- **Scurtături de tastatură**: Ctrl+T (tab nou), Ctrl+W (închide
  fila), Alt+←/→ (înapoi/înainte în istoricul filei). Ctrl+Tab /
  Ctrl+Shift+Tab (ciclu între file) **nu poate fi implementat** în
  gogpu/ui v0.1.55: managerul de focus consumă orice Tab înaintea
  arborelui de widget-uri și API-ul public nu permite înregistrarea
  de scurtături la nivel de fereastră — raportat onest în ADR-007.
- **Corecție necesară**: paginile live încarcă acum propriul pachet JS
  reCAPTCHA (flux normal de verificare telefonică), iar clasificatorul
  de pagini-CAPTCHA din etapa 2 dădea fals pozitiv pe orice pagină
  reală; markerul cere acum un construct de provocare real
  (`data-sitekey`, `recaptcha/api.js`, `grecaptcha`) — o pagină de
  provocare reală oprește aplicația la fel de onest ca înainte.

Implementat în etapa 5 (integrare și consolidare):

- **Rotunjirea completă a workspace-ului, verificată pe scenarii**: un
  set mixt de tab-uri (căutare filtrată, pagină de categorie, detaliu
  cu istoric adânc, favorite/cont) revine la restart cu toate tab-urile,
  tab-ul activ, istoricul înapoi/înainte, interogarea exactă
  (filtre/categorie/pagină) și scroll-ul per filă; migrarea v1→v2 și
  recuperarea din fișiere corupte/versiuni viitoare (cu backup
  `.corrupt-*.json`) sunt testate cap-coadă, nu doar la nivel de schemă.
- **Salvare la închidere corectă**: la WM_CLOSE se citește geometria
  finală a ferestrei direct (nu ultima observație a watcher-ului, care
  poate fi veche de până la 500 ms), apoi workspace-ul se scrie exact
  o dată, atomic; cererile în zbor sunt anulate, iar livrările târzii
  sunt refuzate — ultima oglindă publicată de UI câștigă.
- **Cache-ul de imagini pe disc supraviețuiește restartului**
  (`%APPDATA%\OLX Native\images`): a doua rulare deservă aceeași
  imagine **din disc înaintea rețelei**, iar curățarea LRU/cap se face
  în siguranță față de scrierile concurente și față de închiderea
  aplicației.
- **Sesiunea în fluxul de pornire**: `session.bin` e încărcat la
  pornire; starea „conectat” influențează onest deciziile (mutarea
  inimii, expirarea la favorite). La **logout** se șterge sesiunea
  protejată *și* se resetează stările de UI care au presupus-o: lista
  de favorite e golită cu mesajul onest „necesită cont”, iar inimile
  din paginile de detaliu deschise revin la starea neverificată —
  nu rămâne niciodată UI autentificat învechit.
- **Căi de eroare oneste în tab-uri restaurate**: CAPTCHA la body 200,
  429, 404, eșec de rețea și markup nesuportat ajung în fila
  respectivă cu mesaj onest în română, fila rămâne în stare de
  încărcare-sfârșită și navigabilă (Corecție: eroarea de inversare a
  URL-ului unei file restaurate ajungea odinioară nicăieri — fila rămânea
  blocată în „Se încarcă…”).
- **Corecții de fidelitate la restaurare**: intrările de istoric
  restaurate au acum identități unice (o livrare nu mai rescrie URL-ul
  altei intrări), iar o pagină restabilită doar din URL arată corect
  „pagina N” (nu „pagina 0”) și categoria din care face parte.

Implementat în etapa 6 (QA, performanță, packaging):

- **Randarea GPU e acum activă de fapt**: aplicația nu importa
  `github.com/gogpu/gg/gpu`, deci acceleratorul GPU din gg nu era
  niciodată înregistrat — bucla de randare desktop randa totul pe CPU
  și scria la fiecare cadru `gg: falling back to CPU rendering` chiar
  și pe mașini cu GPU capabil. Cu importul, mesajele au dispărut, iar
  costul de CPU în primele 8 s de rulare a sczut măsurat de la
  ~0,33 s la ~0,20 s pe mașina de referință (vezi
  `docs/research/stage6-performance-packaging.md`). Pe mașini fără
  Vulkan/DX12 acceleratorul degradează onest la CPU, fără zgomot în
  log.
- **Titlurile filelor restaurate rămân cele persistate până la prima
  activare** (decizia din review-ul etapei 5): o filă nesactivată nu
  mai este re-etichetat onest cu „Căutare”/„Anunț”; la activare titlul
  se reface din starea derivată, ca înainte.
- **Butonul „Ieși din cont” e activ doar pe starea verificată
  LoginLoggedIn** (decizia din review-ul etapei 5; logica veche era
  inversată — dezactiva butonul exact pe starea conectată). La pornire
  starea live nu poate fi cunoscută, deci butonul rămâne dezactivat;
  dacă există o sesiune protejată pe disc, ecranul explică onest de
  ce, fără a activa o presupunere.
- **Backup-urile corupte au nume curat** (`workspace.json.corrupt-<ts>.json`;
  dublul „corrupt-corrupt” dinainte a fost corectat).
- **Curățarea cache-ului de imagini pe disc e throttlată** (scanare
  completă o dată la 24 de scrieri, nu după fiecare scriere — explozia
  O(n²) într-o pagină cu zeci de thumbnails); capacul rămâne onest,
  cu un depășire mărginită de cel mult 24 de fișiere între scanări.
- **Benchmarks offline** pentru părțile pure: parsarea paginii de
  căutare (golden, ~4,7 ms pe pagina reală de 312 KB), decodarea JPEG
  (~2,4 ms pentru ~50 KB) și scalarea thumbnails (~3,3 ms) / galerie
  (~20 ms) — totul pe gorutine de worker, niciodată pe firul UI.
- **Build portabil Windows** (`build.bat` / `scripts\build.ps1`, PowerShell
  nativ, fără Make): `bin\olx-native.exe` cu `CGO_ENABLED=0`, versiune
  ștampilată prin `-ldflags -X` (vizibil în `olx-native -version`, în
  User-Agent și în linia de pornire), verificate gofmt/vet/test înainte
  de build. Fum verificat pe exe-ul produs: pornire, restaurare,
  salvare curată la închidere (WM_CLOSE), recuperare corupt,
  pornire `GOGPU_GRAPHICS_API=software`.

**Nu este încă implementat** (decât în etapele următoare, vezi
`ROADMAP.md`): sortarea rezultatelor (imposibilă onest prin URL,
vezi ADR-007), nivelurile de categorii mai adânci de două (forme URL
neverificate în picker), loginul, mutarea favoritelor. Interfața nu
conține date false sau simulate.

## Limitări cunoscute (MVP, onest)

- **Filtrele aplicate onest sunt doar intervalul de preț.** Restul
  grupurilor de filtre răspund 404 prin URL-uri publice (site-ul le
  aplică prin API-ul intern GraphQL, pe care aplicația nu îl folosește)
  și apar dezactivate cu explicație. Sortarea e exclusă (rupe lista
  organică server-rendered). Detalii: ADR-007.
- **Loginul din aplicație e blocat onest**: pagina de login OLX
  (auth.olx.ro) e protejată de CAPTCHA DataDome (HTTP 403, JS
  obligatoriu); aplicația se oprește și nu transmite credențiale.
  Butonul „Ieși din cont” e activ doar pe o stare autentificată
  verificată (LoginLoggedIn) — cu o sesiune restaurată dar neverificată
  rămâne dezactivat cu explicație (etapa 6). Detalii: ADR-005.
- **Mutarea favoritelor (inima) rămâne indisponibilă** până când
  endpoint-ul real de mutare nu e verificat cu un cont real; lista de
  favorite arată onest starea reală a contului. Neverificat fără cont
  real — debta documentată în cercetarea etapei 3.
- **Ctrl+Tab / Ctrl+Shift+Tab nu pot fi implementate** în gogpu/ui
  v0.1.55: managerul de focus consumă Tab înaintea arborelui de
  widget-uri, iar API-ul public nu permite scurtături la nivel de
  fereastră. Limitare de framework, documentată în ADR-007.
- **Iconița în Explorer rezolvată cu resurse PE, nu cu gogpu** (post-
  etapa 6): gogpu v0.54.1 nu poate seta resurse PE Windows (`WithIcon`
  e no-op pe Windows), așa că exe-ul primește iconița din resursele PE
  generate cu rsrc: `assets/app.ico` e desenată programatic de
  `tools/genicon` (imagini std library, pătrat rotunjit negru + lupă albastră),
  iar `cmd/olx-native/app_rsrc_windows_amd64.syso` e compilat de rsrc
  (dependență dev-only, pinuită în `tools/tools.go`) și legat automat de
  `go build` pentru windows/amd64; build-urile pe alte GOOS îl ignoră.
  `scripts\build.ps1` regenerează resursa doar când lipsește sau când
  sursele iconiței s-au schimbat.
- **Fallback pe randare CPU se întâmplă în două condiții distincte:**
  (1) fără importul acceleratorului `gg/gpu` (corectat în etapa 6 —
  dacă reapare, e o regresie de packaging) și (2) mașină fără Vulkan/
  DX12 sau cu `GOGPU_GRAPHICS_API=software`, unde randarea CPU e
  intenționată: funcțional completă, dar cu cost CPU mai mare
  (măsurat ~14× în faza de pornire/randare) și amprentă de memorie mai
  mică. Setarea `GOGPU_GRAPHICS_API=dx12` (sau `vulkan`) forțează
  explicit backend-ul preferat; `software` rămâne planul B onest.

### Limitare cunoscută — filtrele dependente de categorie

Formularul de filtre este parsat complet (etichete, valori mașină,
opțiuni), dar **aplicarea** filtrelor non-preț prin URL-uri publice nu
merge pe olx.ro-ul actual — re-verificat live în etapa 4b inclusiv pe
paginile de categorie: cheile precum `search[brand]`,
`search[state]`, `search[compartimentare]` răspund HTTP 404 (sau sunt
ignorate tăcut), doar `search[filter_float_price:from|to]` fiind
acceptate și **demonstrat aplicate** de server. Site-ul aplică
filtrele client-side prin API-ul său intern (GraphQL), pe care
aplicația nu îl folosește. Vezi ADR-002, ADR-007,
`docs/research/stage4b-filters-categories-images.md` și rezumatul
etapelor 2 și 4b.

## Cerințe și comenzi (Windows)

Cerințe: **Go 1.25+** (dezvoltat pe 1.26.6; `go.mod` cere 1.25.0,
minimul real al dependențelor) și **Git**. Ecosistemul gogpu este Go
pur — se compilează obligatoriu cu `CGO_ENABLED=0`.

```powershell
# build
$env:CGO_ENABLED=0; go build -o bin/olx-native.exe ./cmd/olx-native

# rulare (fără build)
$env:CGO_ENABLED=0; go run ./cmd/olx-native

# rulare cu director de date explicit (util în dezvoltare)
$env:CGO_ENABLED=0; go run ./cmd/olx-native -data-dir .\workspace-dev

# teste și analize statice (offline; go test nu face cereri live)
$env:CGO_ENABLED=0; go vet ./...
$env:CGO_ENABLED=0; go test ./...

# formatare (gofmt, fără argumente)
gofmt -l -w .

# smoke manual cu cereri REALE către olx.ro (comandă separată,
# nu rulează în go test): o căutare + o pagină de detaliu
$env:CGO_ENABLED=0; go run ./cmd/livesmoke bicicleta

# smoke live pentru traseurile etapei 4b: filtrul de preț, paginare,
# categorie + subcategorie, o poază reală prin noul pipeline
$env:CGO_ENABLED=0; go run ./cmd/livesmoke -filters

# build portabil (etapa 6): gofmt + vet + test + exe ștampilat în bin\
# build.bat e wrapper-ul de dublu-click peste scripts\build.ps1
build.bat
build.bat -SkipTests
build.bat -Version 0.6.0 -SkipTests
powershell -ExecutionPolicy Bypass -File scripts\build.ps1
powershell -ExecutionPolicy Bypass -File scripts\build.ps1 -Version 0.6.0 -SkipTests

# varianta manuală echivalentă a build-ului portabil
$env:CGO_ENABLED=0
$env:VERSION="0.6.0"
go build -trimpath -ldflags "-X olxnative/internal/app.Version=$env:VERSION -s -w" `
  -o bin/olx-native.exe ./cmd/olx-native
```

Locația implicită a datelor: `%APPDATA%\OLX Native\` — `workspace.json`
(tab-uri + fereastră), `session.bin` (sesiune criptată DPAPI; absent
fără cont), `images/` (cache-ul de imagini pe disc, cap 128 MB, se
golește singur), backup-urile `.corrupt-*.json` ale documentelor
deteriorate și `crash/` — rapoartele de crash (`crash-AAAAmmJJ-LLmmSS.mmm.log`,
câte un fișier marcat cu timp: valoarea panicii, stack complet și
ultimele acțiuni ale utilizatorului). Dacă aplicația se închide
brusc, conținutul celui mai recent fișier din `crash/` e cel mai util
tribunal de debug (pachetul `internal/crash`; procesul se oprește onest
cu codul de ieșire al panicii, nimic nu e înghițit).

In GitHub Copilot/VS Code, configurația din `.vscode/` setează deja
`CGO_ENABLED=0` pentru build, test și debug.

### Build portabil și pornire pe mașină curată

`scripts\build.ps1` produce un exe portabil: nu are nevoie de Go, de
instalare, de drepturi de administrator sau de registry. Fereastra de
pornire (checklist) pe o mașină fără Go:

1. copiază `bin\olx-native.exe` pe mașină;
2. rulează exe-ul (dublu-click sau consola) — se deschide fereastra
   nativă; datele se creează singure în `%APPDATA%\OLX Native\`;
3. versiunea se verifică cu `olx-native.exe -version`;
4. pentru un director de date izolat: `olx-native.exe -data-dir D:\cale`;
5. închiderea se face din butonul ferestrei (WM_CLOSE) — la ieșire se
   salvează exact workspace-ul (tab-uri, geometrie, sesiune criptată);
6. mașini fără accelerare GPU: setează `GOGPU_GRAPHICS_API=software`
   înainte de pornire (funcțional, mai lent — vezi „Limitări cunoscute").

Exe-ul are iconiță proprie în Explorer (pătrat rotunjit negru cu lupă albastră,
resursă PE generată din `assets/app.ico`; vezi „Limitări cunoscute").

Niciun instalator: pentru MVP, build-ul portabil e suficient (un singur
exe, fără servicii, fără registry); un instalator (MSIX/Inno) rămâne
opțional pentru o distribuție mai largă și e documentat ca viitor
decizie de manager.

## Binarul Wails în paralel (migrarea ADR-012, faza M1)

Pe lângă binarul nativ gogpu (`cmd/olx-native`), în repo se construiește
acum și **binarul Wails** (`cmd/olx-native-wails`) — fundația migrării
către Wails v3 + SolidJS (decizia ADR-012). În faza M1 oferă fereastra
nouă (frameless, cu titlbar din sticlă și fundal acrylic real — estompare
DWM a desktopului din spate) și shell-ul de tab-uri, **fără încă datele
reale de la olx.ro** (paginile revin onest în faza M2). Tot ce nu e
implementat încă spune asta în interfață — nimic simulat.

```powershell
# build (generare bindings → build vite → go build cu -tags production)
wails3 task build

# rulare
bin\olx-native-wails.exe

# dezvoltare cu frontend live (vite dev server + rebuild Go)
wails3 task dev

# director de date izolat
bin\olx-native-wails.exe -data-dir D:\cale
```

Cerințe suplimentare față de binarul nativ:

- **WebView2 Evergreen Runtime** (prezent pe Windows 10/11 actualizate;
  aplicația pornește doar cu el instalat) — cerință nouă, dezvăluită
  onest aici până la implementarea verificării la pornire;
- **Node.js/npm** doar pentru build (dist-ul frontend-ului e embedded în
  exe, nu e nevoie de Node la rulare);
- `CGO_ENABLED=0` rămâne obligatoriu (ecosistemul Wails v3 pe Windows e
  purego, fără CGO).

**Important — același director de date.** Ambele binare citesc și scriu
același `workspace.json` (schema v2, neschimbată) în
`%APPDATA%\OLX Native\`. În timpul migrării ele pot fi folosite
alternativ fără pierdere de date (tab-uri, geometria ferestrei și
sesiunea se reportesc între ele), dar **nu trebuie rulate simultan**:
documentul de workspace e single-writer, iar ultimul binar închis
„câștigă" (last-writer-wins), ca astăzi pentru o singură instanță.

Faza M1 e validată cu un test de dus-întors al geometriei:
fereastră salvată de binarul vechi se restaurează identic în binarul
nou și invers (offsetul ramei ferestrei legacy e compensat în mapare).

## Arhitectură (rezumat)

```
cmd/olx-native          punct de intrare (flags, logging)
cmd/livesmoke           smoke manual live (nu rulează în teste)
internal/app            bootstrap + wiring: client+parser+cache → UI pe UI-thread,
                        sloturi de anulare per filă + oglinda tab-urilor
frontend/               interfață SolidJS (tab-uri, pagini, filtre, cont)
cmd/olx-native          binarul Wails: fereastră, geometrie, servicii Go
internal/olx/models     contractele de date OLX (anunț, căutare, filtre, categorii)
internal/olx/client     client HTTP politicos, erori tipizate, politică domenii,
                        client de imagini cu allowlist explicit CDN
internal/olx/parser     parsare HTML real → models; fixture-uri golden
internal/imgcache       cache imagini asincron: LRU memorie + disc (cap,
                        curățare), pool de workeri, scalare prealabilă
internal/cache          cache TTL/LRU în memorie, etichetat onest în UI
internal/session        cookie-jar persistent protejat DPAPI, fără parole
internal/persistence    schema workspace.json + salvare atomică + recuperare

testdata                fixture-uri pentru teste (fără live)
```

Regulile de care orice contribuitor trebuie să țină cont sunt în
`AGENTS.md`. Detaliile complete: `ARCHITECTURE.md`, `ROADMAP.md` și ADR-urile
din `docs/decisions/`.

## Confidențialitate, securitate și riscuri

- **Nu stocăm parole.** Credențialele tranzitează doar câmpurile de text
  din UI și sunt aruncate imediat (nu se copiază, nu se loghează,
  nu se trimit în rețea în etapa 3); persistăm doar sesiunea
  (cookie-jar), criptată cu DPAPI pe Windows. Butoanele de autentificare
  din aplicație nu pot trimite credențiale: fluxul e blocat onest de
  CAPTCHA-ul OLX (DataDome), iar aplicația nu ocolește protecția.
- **Fără ocolirea anti-bot.** Aplicația nu ocolește CAPTCHA și nu rotește
  proxy-uri. Dacă olx.ro prezintă un CAPTCHA, funcționalitatea respectivă
  se oprește onest — utilizatorul e informat, nu se încearcă evitarea.
- **Riscul legal al scraping-ului.** OLX Native face request-uri HTTP ale
  paginilor HTML publice ale olx.ro în numele utilizatorului, la ritmul
  unei navigări umane (interval minim între cereri, identificare onestă).
  Termenii olx.ro pot interzice accesul automatizat; asta este un risc
  real, documentat în `docs/decisions/` (ADR-002), nu un detaliu ignorat.
  Decizia de a folosi aplicația aparține utilizatorului.
- **Telemetrie: nu există.** Fără tracking, fără ad module, fără cereri
  către alte domenii decât olx.ro (redirecționările în afara domeniului
  sunt blocate).
- **Politica allowlist pentru imaginile de anunț (etapa 6).** Cererile
  de imagini pleacă exclusiv din `internal/olx/client` (`ImageClient`),
  doar către host-urile HTTPS observate explicit în paginile reale ale
  OLX — `frankfurt.apollo.olxcdn.com` și
  `img-resizer.prd.01.eu-west-1.eu.olx.org`. Orice alt host e refuzat
  tipizat: niciun domeniu de reclame/tracking nu primește cereri,
  niciodată. Cererile merg fără cookie-uri și fără Referer (nu expun
  sesiunea către CDN-uri), cu limitator propriu, mai conservator decât
  cel pentru HTML, cap de corp și variante de dimensiune cerute prin
  parametrul propriu al CDN-ului (`;s=WxH`) în locul originalurilor
  multi-megapixel. Extinderea allowlist-ului (un CDN nou observat în
  pagini) e o modificare explicită de cod, testată — nu o relaxare
  automată; detaliile în ADR-007.

## Licență

Nedecisă încă (proiect privat); vor fi adăugate licențele dependențelor
(MIT pentru gogpu/ui, BSD pentru pachetele golang.org/x) la prima
distribuție.
