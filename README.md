# My OLX

**My OLX** este o aplicație desktop pentru Windows care îți permite să
cauți și să răsfoiești anunțurile de pe [olx.ro](https://www.olx.ro)
dintr-o fereastră proprie, rapidă și fără reclamă — nu din browser.

Tehnic: construită cu [Wails v3](https://wails.io) (Go + WebView2) și
un frontend [SolidJS](https://www.solidjs.com); temă exclusiv neagră,
titlbar din sticlă cu fundal acrylic real. Nu e o aplicație oficială
OLX și nu are nicio legătură cu OLX.

## Ce poate face aplicația

### Căutare și răsfoire

- **Căutare cu filtre și categorii** — cauți pe olx.ro, alegi categoria
  și aplici filtrele publice OLX. Deocamdată se aplică onest intervalul
  de preț; restul filtrelor apar în panou, dar nu pot fi aplicate (vezi
  „Limitări").
- **Liste și detalii reale** — rezultatele căutării și pagina de
  detaliu sunt date de pe olx.ro, cu paginare reală („pagina X din Y"
  apare doar când OLX îl publică).
- **Tab-uri ca într-un browser** — deschizi anunțuri în tab-uri
  interne: click dreapta (meniu: „Deschide în tab nou" / „Deschide în
  fundal" / „Copiază linkul"), click mijloc (tab în fundal), Ctrl+click
  (tab activat), tragere pentru reordonare, închiderea mai multor
  tab-uri dintr-o dată.
- **Scurtături** — Ctrl+T (tab nou de căutare), Ctrl+W (închide tab),
  Alt+←/→ (înapoi/înainte în istoricul tab-ului), Ctrl+Tab /
  Ctrl+Shift+Tab (comută între tab-uri), Ctrl+`+` / Ctrl+`-` /
  Ctrl+`0` (zoom).
- **Vânzători de încredere** — în pagina de detaliu vezi ratingul în
  stele și numărul de reviewuri ale vânzătorului; dai click și apare
  lista completă de reviewuri.

### Favorite și urmărirea anunțurilor

- **Favorite reale, cu sau fără cont.** Te poți loga în contul tău
  OLX și folosești favoritele contului; sau, fără cont, îți salvezi
  anunțuri local în aplicație (marcate onest ca „local"). Ambele liste
  persistă între porniri.
- **Urmărirea prețului** — pentru anunțurile favorite, aplicația le
  reverifică periodic în fundal (la ~20 secunde de la pornire, apoi
  la fiecare 30 minute, politicos, pe rând) și desenează un **grafic
  al prețului** direct în lista de favorite.
- **Istoricul modificărilor** — fiecare schimbare observată la un
  anunț urmărit (preț, titlu, descriere, specificații, locație) e
  memorată; în pagina de detaliu un popup îți arată istoricul complet
  al modificărilor. Se înregistrează doar schimbările reale — nimic
  inventat. Istoricul rămâne păstrat și după ce scoți anunțul din
  favorite, ca graficul să nu se rupă.

### Cont și sesiune

- **Login prin fereastra de browser** — deoarece pagina de login OLX
  e păzită de un sistem anti-robot pe care aplicația nu o ocolește,
  autentificarea se face într-o fereastră Edge/Chrome deschisă de
  aplicație, cu profil propriu izolat: te loghezi tu, normal, iar
  aplicația preia doar sesiunea, pe care o păstrează criptat.
- **Parola nu se salvează nicăieri.** Se păstrează doar token-ul de
  reînnoire, criptat cu DPAPI Windows (îl poate decripta doar contul
  tău Windows); token-ul de acces rămâne doar în memorie.
- **Ieși din cont** șterge sesiunea și profilul de browser.

### Persistență completă

Tab-urile deschise, tab-ul activ, istoricul înapoi/înainte, poziția de
scroll, filtrele aplicate, favoritele, istoricul de preț — plus
poziția, dimensiunea și starea (maximizat) a ferestrei: toate se
restaurează exact cum le-ai lăsat la închidere.

## Capturi de ecran

Capturile arată interfața cu date de test: anunțurile, prețurile și
vânzătorii din imagini nu sunt reale.

| Căutare | Anunț |
|---|---|
| ![Rezultatele căutării](docs/screenshots/cautare.png) | ![Pagina de detaliu a unui anunț](docs/screenshots/anunt.png) |

| Favorite | Cont |
|---|---|
| ![Lista de favorite](docs/screenshots/favorite.png) | ![Pagina de cont](docs/screenshots/cont.png) |

| Meniu contextual | Protecție anti-bot (CAPTCHA) |
|---|---|
| ![Meniul contextual al unui anunț](docs/screenshots/meniu.png) | ![Starea afișată când OLX cere CAPTCHA](docs/screenshots/captcha.png) |

## Cum începi

1. Copiază `my-olx.exe` oriunde pe calculator. Nu are nevoie de
   instalare, de drepturi de administrator sau de Go — e un singur
   fișier portabil.
2. Deschide exe-ul cu dublu-click. Ai nevoie de **WebView2** (prezent
   pe orice Windows 10/11 actualizat). Datele se creează singure în
   `%APPDATA%\My OLX\`.
3. La ieșire totul se salvează automat; la următoarea pornire găsești
   exact unde ai rămas.

Câteva detalii utile:

- Versiunea se afișează cu `my-olx.exe -version`.
- Vrei datele într-un alt loc (de exemplu pe un stick)? Pornește cu
  `my-olx.exe -data-dir D:\cale`.
- Închiderea se face din butonul ferestrei; salvarea se face exact la
  acel moment.

## Limitări (spuse onest)

- **Doar filtrul de preț se aplică efectiv.** OLX aplică restul
  filtrelor printr-un mecanism intern pe care aplicația nu îl folosește
  (site-ul le aplică client-side), deci filtrele non-preț apar
  dezactivate, cu explicație în panou.
- **Loginul direct din aplicație nu există** — pagina de login OLX e
  protejată de CAPTCHA (DataDome) și aplicația nu ocolește protecția;
  de aceea autentificarea se face prin fereastra de browser (vezi mai
  sus). Dacă OLX cere verificare în timpul navigării, aplicația se
  oprește onest și îți spune.
- **Mutarea anunțurilor între listele de favorite nu e încă
  disponibilă** — favoritele arată fidel starea reală a contului tău.
- **Efectul acrylic depinde de Windows** — pe un Windows fără
  compoziție activă (moduri de performanță/eco) fundalul estompat
  cade onest pe un fundal solid.

## Unde sunt datele mele

Totul stă local, în `%APPDATA%\My OLX\`:

- `workspace.json` — tab-urile, istoricul de navigare și fereastra;
- `favorites.json` — favoritele locale (fără cont) și starea inimilor;
- `listing-history.json` — istoricul de preț și modificări al
  anunțurilor urmărite;
- `session.bin` — sesiunea de login, criptată cu DPAPI; absent dacă
  nu te-ai logat;
- `browser-profile/` — profilul propriu de browser folosit doar pentru
  autentificare (șters la „Ieși din cont");
- `images/` — imaginile anunțurilor, ca cache; se golește singur (max
  128 MB);
- `crash/` — dacă aplicația se închide brusc, aici apare un raport
  marcat cu timp; conținutul celui mai recent fișier e cel mai util
  dacă vrei să semnalezi problema.

## Confidențialitate și securitate

- **Nu stocăm parole.** Parola ta nu e salvată, nu e logată și nu e
  trimisă nicăieri. Se păstrează doar token-ul de reînnoire al
  sesiunii, criptat cu DPAPI; token-ul de acces rămâne doar în
  memorie.
- **Fără ocolirea protecțiilor OLX.** Aplicația nu ocolește CAPTCHA și
  nu folosește proxy-uri. Când OLX cere verificare, funcția respectivă
  se oprește și te informează.
- **Fără urmărire.** Nicio telemetrie, nicio reclamă, nicio cerere
  către alte site-uri decât olx.ro și serverele sale oficiale de
  imagini (o listă explicită, verificată în cod — orice alt host e
  refuzat).
- **Navigare politicoasă.** Aplicația face cereri în ritmul unei
  navigări normale, în numele tău. Ține cont că termenii olx.ro pot
  interzice accesul automatizat — decizia de a folosi aplicația îți
  aparține.
- **Fereastra de login e onestă.** Aplicația nu tastează și nu apasă
  nimic în fereastra de browser — te autentifici tu; aplicația citește
  doar sesiunea rezultată.

## Licență

Nedecisă încă (proiect privat).

---

*Ești dezvoltator sau vrei să contribui? Ghidurile pentru contribuitori
sunt în [`AGENTS.md`](AGENTS.md), detaliile tehnice în
[`ARCHITECTURE.md`](ARCHITECTURE.md), deciziile de proiect în
[`docs/decisions/`](docs/decisions/) — construirile se fac cu
`build.bat` sau `wails3 task build`.*
