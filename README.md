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
- Rating de stele și numărul de reviewuri ale vânzătorului în pagina de
  detaliu; click pe ele deschide popup cu lista reviewurilor de pe
  profil (doar datele reale ale serviciului public de ratinguri OLX)
- Tab-uri native interne; deschidere în tab nou/fundal din meniu context
  (click dreapta), click mijloc și Ctrl+click
- Login OLX cu sesiune autentificată persistentă (parola nu se salvează)
- Favorite reale: toggle inimă și lista de favorite de pe contul OLX
- Persistență completă: toate tab-urile deschise, tab-ul activ, istoricul
  de navigare și scroll-ul per tab, plus poziția, dimensiunea și starea
  (maximizat) a ferestrei — toate supraviețuiesc închiderii și redeschiderii
- Fără module de publicitate

## Capturi de ecran

Capturile arată interfața redesenată (liquid glass) cu date de test
sintetice: anunțurile, prețurile și vânzătorii din imagini nu sunt reale.

| Căutare | Anunț |
|---|---|
| ![Rezultatele căutării](docs/screenshots/cautare.png) | ![Pagina de detaliu a unui anunț](docs/screenshots/anunt.png) |

| Favorite | Cont |
|---|---|
| ![Lista de favorite](docs/screenshots/favorite.png) | ![Pagina de cont](docs/screenshots/cont.png) |

| Meniu contextual | Protecție anti-bot (CAPTCHA) |
|---|---|
| ![Meniul contextual al unui anunț](docs/screenshots/meniu.png) | ![Starea afișată când OLX cere CAPTCHA](docs/screenshots/captcha.png) |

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
