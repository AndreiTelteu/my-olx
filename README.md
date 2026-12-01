# My OLX

**My OLX** este o aplicație desktop pentru Windows care îți permite să
caută și să răsfoiești anunțurile de pe [olx.ro](https://www.olx.ro)
dintr-o fereastră proprie, rapidă și fără reclamă — nu din browser.

## Ce poate face aplicația

- **Căutare cu filtre** — cauți pe olx.ro și aplici filtrele publice
  OLX (deocamdată se aplică onest intervalul de preț; restul filtrelor
  apar, dar nu pot fi aplicate — vezi „Limitări" mai jos).
- **Răsfoire confortabilă** — liste de anunțuri și pagina de detaliu,
  deschise în tab-uri interne, ca într-un browser: click dreapta sau
  click mijloc deschide un anunț într-un tab nou, Ctrl+click în fundal.
- **Vânzători de încredere** — în pagina de detaliu vezi ratingul în
  stele și numărul de reviewuri ale vânzătorului; dai click și apare
  lista completă de reviewuri.
- **Contul tău OLX** — te loghezi în aplicație și ai favoritele reale:
  dai inimă la anunțuri și vezi lista de favorite din cont. Parola
  nu se salvează nicăieri.
- **Totul rămâne de la o sesiune la alta** — tab-urile deschise,
  istoricul, poziția de scroll și chiar poziția și dimensiunea
  ferestrei se restaurează exact cum le-ai lăsat.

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

1. Copiază `my-olx.exe` oriunde pe calculator (nu are nevoie de
   instalare, de drepturi de administrator sau de altceva).
2. Deschide exe-ul cu dublu-click. Datele se creează singure în
   `%APPDATA%\My OLX\`.
3. La ieșire, totul se salvează automat; la următoarea pornire găsești
   exact unde ai rămas.

Câteva detalii utile:

- Versiunea se afișează cu `my-olx.exe -version`.
- Vrei datele într-un alt loc (de exemplu pe un stick)? Pornește cu
  `my-olx.exe -data-dir D:\cale`.
- Pe calculatoare fără placă grafică modernă, aplicația merge în modul
  compatibil: funcționează la fel, doar puțin mai lent. Dacă vrei să
  forțezi acest mod, setează variabila `GOGPU_GRAPHICS_API=software`
  înainte de pornire.

## Limitări (spuse onest)

- **Doar filtrul de preț se aplică efectiv.** OLX aplică restul
  filtrelor printr-un mecanism intern pe care aplicația nu îl poate
  folosi, deci filtrele non-preț apar dezactivate, cu explicație.
- **Loginul din aplicație poate fi blocat de OLX.** Pagina de login
  OLX e protejată de un sistem anti-robot (CAPTCHA). Dacă îl întâlnești,
  aplicația se oprește onest și îți spune — nu încearcă niciodată să
  ocolească protecția. Dacă te-ai logat în browser și sesiunea a fost
  preluată, ea se păstrează criptat între porniri.
- **Mutarea anunțurilor între liste de favorite nu e încă disponibilă** —
  favoritele arată fidel starea reală a contului tău.
- **Ctrl+Tab pentru schimbat tab-urile nu merge încă** — e o limitare a
  framework-ului de interfață; folosește click pe tab sau click mijloc.
- **Pe calculatoare mai vechi poate merge mai lent** în modul compatibil
  (vezi mai sus).

## Unde sunt datele mele

Totul stă local, în `%APPDATA%\My OLX\`:

- `workspace.json` — tab-urile, istoricul și fereastra;
- `session.bin` — sesiunea de login, criptată (cheia o decriptează doar
  contul tău Windows, prin DPAPI); absent dacă nu te-ai logat;
- `images/` — imaginile anunțurilor, ca cache; se golește singur (max
  128 MB);
- `crash/` — dacă aplicația se închide brusc, aici apare un raport;
  conținutul celui mai recent fișier e cel mai util dacă vrei să
  semnalezi problema.

## Confidențialitate și securitate

- **Nu stocăm parole.** Parola ta nu e salvată, nu e logată și nu e
  trimisă nicăieri; se păstrează doar sesiunea de login, criptată.
- **Fără ocolirea protecțiilor OLX.** Aplicația nu ocolește CAPTCHA și
  nu folosește proxy-uri. Când OLX cere verificare, funcția respectivă
  se oprește și te informează.
- **Fără urmărire.** Nicio telemetrie, nicio reclamă, nicio cerere către
  alte site-uri decât olx.ro și serverele sale oficiale de imagini.
- **Navigare politicoasă.** Aplicația face cereri în ritmul unei
  navigări normale, în numele tău. Ține cont că termenii olx.ro pot
  interzice accesul automatizat — decizia de a folosi aplicația îți
  aparține.

## Licență

Nedecisă încă (proiect privat).

---

*Ești dezvoltator sau vrei să contribui? Ghidurile pentru contribuitori
sunt în [`AGENTS.md`](AGENTS.md), detaliile tehnice în
[`ARCHITECTURE.md`](ARCHITECTURE.md), iar deciziile de proiect în
[`docs/decisions/`](docs/decisions/).*
