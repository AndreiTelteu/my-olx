# Changelog

Toate schimbările notabile ale proiectului **My OLX** sunt documentate
în acest fișier.

Formatul urmează [Keep a Changelog](https://keepachangelog.com/ro-RO/1.1.0/)
iar versionarea [Semantic Versioning](https://semver.org/lang/ro/).

## [0.7.0] — 2026-12-02

### Adăugat

- Bară de paginare cu numere: când olx.ro publică numărul total de
  pagini, bara afișează numerele (fereastră cu „…" peste 9 pagini) iar
  un chip de liquid glass glisează animat peste pagina activă la click
  (hover pe numere dă highlight discret). Când totalul nu e cunoscut,
  bara păstrează eticheta onestă „Pagina X din ?”. Chip-ul rămâne
  montat pe durata încărcării paginii noi: noul `keepResultsView` din
  core păstrează `mode = results` pentru navigarea pagină→pagină, deci
  animația nu dispare nici la schimbarea paginilor; deasupra listei se
  vede skeleton-ul normal.

- Sortare pentru rezultate, cu design de dropdown identic cu pickerul
  de categorii: **Oferte pentru tine** (implicit, fără parametru),
  **Noi**, **Ieftine** și **Scumpe**. Valoarea merge ca `search[order]`
  în URL-ul public de pe olx.ro, re-verificat live la 2026-12-02
  (verificarea din etapa 4b — paginile sortate fără carduri organice —
  nu se mai aplică). Sortarea se păstrează la aplicarea filtrului de
  preț și supraviețuiește restart-ului și istoricului tab-ului
  (traversează `Filters`, fără migrație de schemă).

- Build de release automat: la orice tag nou se construiește exe-ul
  portabil și se publică la GitHub Release, versionat cu numele tagului.

## [0.6.0] — 2026-12-02

Prima versiune publicată sub numele **My OLX** (fost „OLX Native”),
pe stiva Wails v3 + SolidJS.

### Adăugat

- Căutare reală pe olx.ro cu filtre publice (onest: se aplică
  intervalul de preț; restul filtrelor apar dezactivate, cu explicație)
  și răsfoire pe categorii cu picker și căutare fuzzy.
- Liste de anunțuri și pagină de detaliu, cu paginare reală.
- Tab-uri interne stil browser: deschidere în tab nou/fundal (click
  dreapta, click mijloc, Ctrl+click), reordonare, închidere multiplă,
  istoric înapoi/înainte per tab; scurtături Ctrl+T / Ctrl+W /
  Alt+←/→ / Ctrl+Tab și zoom Ctrl+`+` / Ctrl+`-` / Ctrl+`0`.
- Favorite reale: favoritele contului OLX și favorite locale, fără cont
  (marcate onest „local”), cu inimă pe pagina de detaliu.
- Urmărirea anunțurilor favorite: re-verificare periodică politicoasă,
  **grafic de preț** în lista de favorite și **istoric de modificări**
  (preț/titlu/descriere) în popup pe pagina de detaliu; istoricul
  supraviețuiește scoaterii din favorite.
- Rating și reviewuri reale de vânzător pe pagina de detaliu.
- Autentificare prin fereastra de browser (Edge/Chrome, profil izolat):
  parola rămâne între utilizator și OLX; doar token-ul de reînnoire se
  păstrează, criptat DPAPI; „Ieși din cont” șterge sesiunea și profilul.
- Galerie foto cu lightbox, gesturi de swipe și zoom la nivel de aplicație.
- Persistență completă: tab-uri, istoric, scroll, filtre, favorite,
  istoric de preț, geometria ferestrei — restaurate identic la restart.
- Temă exclusiv neagră, business, cu titlbar din sticlă și fundal
  acrylic real.
- Imagini reale asincrone cu cache LRU memorie + disc (cap 128 MB) și
  allowlist explicit de CDN-uri.
- Rapoarte de crash marcate cu timp în `%APPDATA%\My OLX\crash\`.
- Binar Windows portabil (un singur exe, fără instalare, `-version`,
  `-data-dir`), iconiță proprie în Explorer.

### Cunoscut și (intenționat) nerezolvat

- Doar filtrul de preț se aplică efectiv (restul filtrelor OLX merg
  prin API-ul intern al site-ului, nu prin URL-uri publice).
- Loginul direct din aplicație nu există — pagina de login OLX e
  protejată de CAPTCHA DataDome și nu o ocolim; autentificarea se face
  prin fereastra de browser.
- Mutarea anunțurilor între listele de favorite nu e disponibilă.

[Unreleased]: https://github.com/AndreiTelteu/my-olx/compare/v0.7.0...HEAD
[0.7.0]: https://github.com/AndreiTelteu/my-olx/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/AndreiTelteu/my-olx/releases/tag/v0.6.0
