---
name: OLX Native
description: Aplicație Windows dark peste date reale olx.ro — sticlă lichidă a rail-ului de tab-uri extinsă cu reținere pe chrome și overlay-uri, peste o foaie de conținut calmă, aproape opacă.
colors:
  root: "#0A0C0E"
  surface: "#101418"
  card: "#141A20"
  raised: "#1A212A"
  overlay: "#161B22"
  field-bg: "#0C1014"
  border: "#222B33"
  border-strong: "#2E3842"
  hairline: "rgba(255,255,255,0.07)"
  hairline-strong: "rgba(255,255,255,0.12)"
  content-sheet: "rgba(16,20,24,0.94)"
  text-primary: "#E8EDF2"
  text-secondary: "#9AA8B4"
  text-muted: "#74808C"
  accent: "#2563EB"
  accent-hover: "#3D6FE0"
  accent-soft: "rgba(37,99,235,0.16)"
  accent-text: "#6E9BFF"
  row-title: "#D3DBE3"
  on-accent: "#FFFFFF"
  glass-cool: "#78DCFF"
  glass-warm: "#FF82DC"
  success: "#3FB950"
  warning: "#D29922"
  danger: "#F85149"
typography:
  page-title:
    fontFamily: "Segoe UI Variable Display, Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "24px"
    fontWeight: 600
    lineHeight: 1.2
    letterSpacing: "-0.01em"
  detail-price:
    fontFamily: "Segoe UI Variable Display, Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "28px"
    fontWeight: 700
    lineHeight: 1.1
    letterSpacing: "-0.01em"
    fontFeature: "tnum"
  state-title:
    fontFamily: "Segoe UI Variable Display, Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "20px"
    fontWeight: 600
    lineHeight: 1.25
  row-price:
    fontFamily: "Segoe UI Variable Display, Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "18px"
    fontWeight: 700
    lineHeight: 1.2
    fontFeature: "tnum"
  heading:
    fontFamily: "Segoe UI Variable Display, Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "17px"
    fontWeight: 600
    lineHeight: 1.3
  title:
    fontFamily: "Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "15px"
    fontWeight: 400
    lineHeight: 1.35
  body:
    fontFamily: "Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.35
  label:
    fontFamily: "Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "13px"
    fontWeight: 600
    lineHeight: 1
  meta:
    fontFamily: "Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "12.5px"
    fontWeight: 400
    lineHeight: 1.35
  caption:
    fontFamily: "Segoe UI Variable Text, Segoe UI, system-ui, sans-serif"
    fontSize: "11px"
    fontWeight: 600
    lineHeight: 1.5
  rail-tab:
    fontFamily: "Inter, system-ui, -apple-system, Segoe UI, sans-serif"
    fontSize: "13px"
    fontWeight: 600
    lineHeight: 1.35
  mono:
    fontFamily: "Cascadia Code, Consolas, monospace"
    fontSize: "12.5px"
    fontWeight: 400
    lineHeight: 1.5
rounded:
  control: "10px"
  card: "14px"
  thumb: "10px"
  gallery: "14px"
  menu: "14px"
  menu-item: "8px"
  tab: "12px"
  state-mark: "16px"
  pill: "999px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "16px"
  lg: "24px"
  xl: "32px"
components:
  button:
    backgroundColor: "rgba(255,255,255,0.06)"
    textColor: "{colors.text-primary}"
    rounded: "{rounded.control}"
    height: "36px"
    padding: "0 14px"
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.on-accent}"
    rounded: "{rounded.control}"
    height: "36px"
    padding: "0 14px"
  button-primary-hover:
    backgroundColor: "{colors.accent-hover}"
    textColor: "{colors.on-accent}"
  icon-button:
    textColor: "{colors.text-secondary}"
    rounded: "{rounded.control}"
    size: "36px"
  search-field:
    backgroundColor: "rgba(255,255,255,0.06)"
    textColor: "{colors.text-primary}"
    rounded: "{rounded.control}"
    height: "40px"
    padding: "0 12px"
  input:
    backgroundColor: "{colors.field-bg}"
    textColor: "{colors.text-primary}"
    rounded: "{rounded.control}"
    height: "40px"
    padding: "0 12px"
  chip:
    textColor: "{colors.text-secondary}"
    rounded: "{rounded.control}"
    height: "36px"
    padding: "0 12px"
  badge:
    backgroundColor: "{colors.accent-soft}"
    textColor: "{colors.accent-text}"
    rounded: "{rounded.pill}"
    padding: "1px 8px"
  result-row:
    textColor: "{colors.text-primary}"
    rounded: "{rounded.card}"
    padding: "12px"
    height: "114px"
  result-thumb:
    backgroundColor: "{colors.card}"
    rounded: "{rounded.thumb}"
    width: "120px"
    height: "90px"
  detail-panel:
    textColor: "{colors.text-primary}"
    rounded: "{rounded.card}"
    padding: "20px"
  context-menu-item:
    textColor: "{colors.text-primary}"
    rounded: "{rounded.menu-item}"
    height: "34px"
    padding: "0 10px"
  tab:
    textColor: "{colors.text-secondary}"
    rounded: "{rounded.tab}"
    padding: "8px 16px 8px 11px"
---

# Design System: OLX Native

<!-- Lumea aceasta a ÎNLOCUIT lumea-sămânță „night-standard" (care interzicea sticla), la cererea explicită a utilizatorului de redesign complet cu liquid glass. Rail-ul de tab-uri e păstrat neatins: e componenta pe care utilizatorul o iubește. Documentat din cod (frontend/src/styles.css, app.css, components/*.tsx), nu din intenții. -->

## Overview

**Creative North Star: "Sticla din rail, aplicată cu reținere"**

Materialul rail-ului de tab-uri (sticlă lichidă: sclipire albă sus, rim de 1px, franjuri cromatice cyan și roz, blur + saturație) devine materialul întregii aplicații, dar plutește doar pe chrome și pe overlay-uri: bara de titlu, bara de comandă, chip-urile de filtre, panoul de decizie din detaliu, paginarea, meniurile și toast-urile. Conținutul (rânduri, galerie, formulare) rămâne pe o foaie de cerneală aproape opacă, calmă și densă. Fereastra e acrilică peste o scenă ink-albastră cu pete de culoare care derivă încet.

Prețul rămâne cel mai tare datum: cifre tabulare, 18px în rând, 28px în detaliu. Stările onest-proiectate (gol, refuz anti-bot, eroare) sunt componente de design, nu rămășițe. Un singur accent, `#2563EB`, cu `#6E9BFF` pentru text pe dark.

Respinse confirmat de contract: sticlă pe tot, carduri înghețate pe fiecare rând, neon glow, look-ul admin gri plat.

**Key Characteristics:**
- **Dark-only**; foaie aproape opacă (`content-sheet`, α 0.94) cu sticla doar pe chrome și overlay.
- **O singură rețetă de sticlă**, partajată între rail și restul (`--glass-filter`, `--glass-shine`, `.glass` / `.glass-quiet`).
- **Scenă ambientală**: gradient ink-albastru + trei pete blurate + grilă + zgomot, în spatele ferestrei.
- **Accent unic** `#2563EB` / `#6E9BFF`; un singur buton solid accent per ecran (Caută).
- **Segoe UI Variable** (Display pentru titluri și prețuri, Text pentru UI); rail-ul fixează Inter.
- **Set de iconițe SVG inline**, grilă 20, linie 1.5px, rotunjit, `currentColor`.

## Colors

Paletă de cerneală rece cu un accent albastru; culoarea în plus vine doar din scenă și din franjurile sticlei.

### Primary
- **Albastru de acțiune** (`#2563EB`, hover `#3D6FE0`, apăsat `#1F56D0`): butonul primar (Caută, Conectează-te), focus pe câmpul de căutare, marginea câmpurilor, thumb-ul curent din galerie, miezul mărcii din bara de titlu.
- **Albastru de text** (`#6E9BFF`): text/iconițe accent pe dark (inimă activă, badge „Promovat", caret, iconițe în notice și toast, pictograma focus-within a căutării). Tintă `accent-soft` (16%) pentru fundal de badge și favorite activ.

### Secondary (franjuri de sticlă, nu culori de UI)
- **Franj rece** (`#78DCFF`, `120 220 255`) și **franj cald** (`#FF82DC`, `255 130 220`): doar hairline-uri inset pe colțuri opuse ale sticlei, în ambient și în rim-ul tabului activ. Niciodată fundal, text sau umplere.

### Neutral
- **Root** (`#0A0C0E`), **Surface** (`#101418`), **Card** (`#141A20`), **Raised** (`#1A212A`, hover de tab), **Overlay** (`#161B22`, opțiuni select), **Field** (`#0C1014`, input).
- **Content sheet** (`rgba(16,20,24,0.94)`): foaia de conținut, aceeași suprafață ca tabul activ.
- **Border** (`#222B33`), **Border strong** (`#2E3842`, scrollbar); **Hairline** (α 0.07) între rânduri, **Hairline strong** (α 0.12) pe câmpuri și secțiuni.
- **Text**: primar `#E8EDF2`, secundar `#9AA8B4`, mut `#74808C`.

### Status
- **Success** `#3FB950` (flag activ), **Warning** `#D29922` (ton „warn" al stărilor), **Danger** `#F85149` (eroare, închidere fereastră, buton periculos). Textele de eroare folosesc tonuri mai deschise de pe danger (`#FF9AA5`, `#FFC2C8`).

### Named Rules
**The One Solid Accent Rule.** Pe un ecran există un singur buton accent plin (Caută); acțiunile secundare din chip-uri sunt sticlă tentată în accent, nu umplere plină.
**The Fringe Is Light Rule.** Cyan și roz apar numai ca lumină pe muchii de sticlă, în hairline-uri inset de 1px; niciodată ca element de culoare.
**The Dark-Only Rule.** `color-scheme: dark`; nicio variantă light.

## Typography

**Display Font:** Segoe UI Variable Display (cu Segoe UI Variable Text, Segoe UI, system-ui)
**Body Font:** Segoe UI Variable Text (cu Segoe UI, system-ui, -apple-system, sans-serif)
**Rail:** Inter (cu system-ui, -apple-system, Segoe UI), fixat pe `.tabbar` / `.tabs-sidebar`
**Mono:** Cascadia Code (cu Consolas, monospace), doar pentru zone tehnice

**Character:** fontul nativ Windows 11, curat și contemporan; Display strânge ușor titlurile și prețurile, Text poartă UI-ul. Cifrele sunt tabulare peste tot unde sunt numere (prețuri, paginare, versiune, filtre, parametri).

### Hierarchy
- **Page title** (600, 24px, 1.2, −0.01em): titlul paginii (Favorite, Cont).
- **Price, detail** (700, 28px, 1.1, tabular): prețul din panoul de decizie.
- **State title** (600, 20px, 1.25): titlul stărilor gol/eroare/refuz.
- **Price, row** (700, 18px, 1.2, tabular, `#FFFFFF`): prețul din rând, aliniat dreapta.
- **Heading** (600 → Semibold, 17px, 1.3): secțiuni în detaliu și cont.
- **Title** (400, 15px, 1.35, `#D3DBE3`, max 2 linii): titlul rândului.
- **Body** (400, 14px, 1.35): text implicit, câmpuri; descrierea anunțului 14.5/1.65, max 70ch.
- **Label** (600 → Semibold, 13px): butoane, tab-uri, chip-uri.
- **Meta** (400, 12.5px): locație/oră, parametri, rezumat.
- **Caption** (600, 11px): badge „Promovat".
- **Mono** (400, 12.5px/1.5): doar `textarea.input` din Cont (antete copiate lipite de utilizator). Clasa `.mono` și selectorul `code` există, dar sunt folosite numai de `panels.tsx`, care nu e importat nicăieri (cod mort); nu sunt rol de design viu.

### Named Rules
**The Tabular Rule.** Orice număr afișat poartă `font-variant-numeric: tabular-nums`; prețul e cel mai tare datum al fiecărui rând.
**The Two Weights Rule.** Instanța Segoe UI Variable instalată fixează greutățile 500 și 600 pe Semibold, deci singurele greutăți distincte sunt 400 (Regular) și 700 (Bold). Ierarhia se face prin mărime, culoare și 400/700; nu se declară 500 ca „mediu". Declarațiile 500/600 existente (etichete, titluri de secțiune, pager) se randează oricum ca Semibold.
**The Native Face Rule.** Display e Segoe UI Variable Display, nu un font de sistem generic; monospace nu e costum, doar pentru date tehnice lipite.

## Layout

Fereastră în coloană: bară de titlu (42px) deasupra; dedesubt rândul `.app-body` cu rail-ul de tab-uri la stânga (lățime redimensionabilă, seam de 1px cu golul urmărind tabul activ) și foaia de conținut la dreapta. Pagina e o coloană centrată de maxim 1160px, padding `16px 24px 0`, gap 12px; sub 760px padding 12px și rând comprimat (thumb 96×72, preț 15px). Ritm de spațiu pe scara 4 (4/8/16/24/32).

Rând de rezultat: grilă `120px | 1fr | auto` (a patra coloană pentru acțiunea de favorite), înălțime minimă 114px, padding 12px, gap 16px. Detaliu: două coloane (`1fr` + panou 320–380px), panoul lipicios; sub 820px lățime de container devine o coloană, panou înaintea descrierii. Cont: grilă de 2 coloane (max 1000px), o coloană sub 760px. Scroll-ul stă în `.scroll-container` (scrollbar 10px, thumb `border-strong`).

## Elevation & Depth

Sistem hibrid: **sticlă pe chrome și overlay, ton + hairline pe conținut.** Adâncimea vine din blur-ul din spate, rim-ul de 1px, sclipirea de sus și o umbră lungă, difuză, de contact (nu offset dur).

### Shadow Vocabulary
- **Glass** (`--glass-filter: blur(14px) saturate(1.9) brightness(1.18)`; fundal gradient alb 0.18→0.07; rim gradient 135° 0.5/0.12/0.05/0.2; inset `0 1px 0 rgba(255,255,255,.32)` + franjuri 14%/10%; drop `0 12px 32px -12px rgb(2 6 16/.65)`): `.glass`, panouri mici (chip-uri, toast, meniu).
- **Glass quiet** (gradient 0.085→0.035, spec 0.12, rim 0.34, drop `0 10px 28px -14px`): chrome mare plutitor (bara de comandă, panourile din Cont).
- **Detail panel** (gradient 0.1→0.04, rim 0.36, drop `0 18px 44px -18px`).
- **Pager** (blur 22px, saturate 2, brightness 1.15; fundal 0.17→0.09). „Dock"-ul de dedesubt (degrade `rgb(16 20 24/.96)` + lumină radială 240×56 albastră la 10%) apare doar cât timp mai e conținut dedesubt (clasa `.has-more`, comutată din poziția de scroll); la capătul listei nu există fade.
- **Titlebar** (strat pe `::before`: gradient alb 0.085→0.03 peste `rgb(9 13 19/.5)`, blur 20px saturate 1.4): deliberat pe pseudo-element, ca toast-ul din bară să poată face blur la ce e în spatele lui.
- **Hover de rând** (gradient alb 0.075→0.025 + inset sclipire + franjuri discrete, fără blur): foaia nu primește blur, doar o sclipire.
- **Buton primar** (`inset 0 1px 0 rgba(255,255,255,.24), 0 6px 16px -8px rgb(37 99 235/.7)`).

### Scena ambientală
Strat `.scene` fix, `z-index −3`: gradient 165° (`rgba(15,20,40,.34)` → `rgba(4,6,12,.62)`), trei pete blurate de 72px care derivă 46–58s (teal `rgba(56,217,180,.30)`, violet `rgba(126,108,255,.26)`, albastru `rgba(72,140,255,.24)`), peste ele `.grid-overlay` (44px, mascat radial, 3.3% alb) și `.noise-overlay` (zgomot fractal, opacitate 0.05). `.ambient` repetă o lumină cyan/albastru/roz în primii 260px ai foii, ca sticla de sus să aibă ce refracta.

### Named Rules
**The Sheet Stays Calm Rule.** Rândurile, galeria și formularele nu primesc sticlă; foaia rămâne aproape opacă (α 0.94). Sticla e doar pentru ce plutește.
**The One Recipe Rule.** Orice sticlă nouă pornește din `.glass` / `.glass-quiet` și își ajustează doar `--g-a/--g-b/--g-spec/--g-rim/--g-drop`; nu se inventează o a doua rețetă.
**The Shine Once Rule.** Sweep-ul de sclipire (0.7s, `skewX(-20deg)`) rulează o singură dată: la schimbarea tabului, la activarea favoritului, la deschiderea unui meniu. Dispare sub reduced-motion.

## Shapes

Controale, câmpuri și chip-uri au 10px; sticla mare, rândurile, galeria și meniurile 14px; thumb-urile 10px; marca de stare 16px; tab-urile din rail 12px (colțuri inversate la capătul din dreapta, vezi Tab rail); pastilele (badge, flag, contor) 999px; elementele din meniu 8px. Fără bordură groasă: contururile sunt hairline sau rim de sticlă de 1px.

## Components

### Tab rail (CANONIC, înghețat)
Componenta pe care utilizatorul o iubește („singurul care îmi place și să rămână cam așa"). Nu se modifică forma, tranzițiile, culorile sau sticla; orice lucru nou se adaptează la ea, nu invers. Se documentează aici ca referință, nu ca loc de redesign.
- **Rail:** `.tabs-sidebar` fără padding, fundal gradient alb 0.045→0.015, `blur(20px) saturate(1.4)`, Inter 13px/600. Seam alb de 1px (`--tab-seam`, α 0.4) pe toată înălțimea, cu gol `--seam-gap-top/bottom` care urmărește tabul activ.
- **Tab activ:** formă de sticlă lichidă (`.tab-pill`), rotunjită stânga 12px, deschisă dreapta, legată de foaie prin colțuri inversate de 12px sus și jos; folosește `--glass-filter` și `--glass-shine`; rim cu franjuri cyan/roz; text `#f4f8ff`. Alunecă cu `--tab-slide` (0.42s `cubic-bezier(0.16,1,0.3,1)`).
- **Hover:** `raised`, desprins 8px de foaie, ca doar tabul activ să pară lipit. **Focus:** ring accent 2px, offset −3px.
- **Reordonare:** tabul ținut urmărește cursorul, vecinii alunecă; **scroll** `direction: rtl` cu thumb de 8px.
- Resizer de 8px centrat pe seam (focus: linie accent de 2px).

### Bară de titlu
Sticlă pe pseudo-element (vezi Elevation), 42px, trăgabilă. Marca (24×24, raza 8, gradient albastru + sclipire inset), titlu 13px/600 Display, versiune 11.5px tabulară. Butoane de fereastră 46px lățime, iconițe SVG 10px cu linie 1.1; hover alb 9%, închidere pe `danger`.

### Butoane
- **Formă:** 36px înălțime (sm 28, lg 40), raza 10px, 600 13px, padding `0 14px`.
- **Implicit:** fundal alb 6%, hairline alb 11%; hover 10%/20%; apăsat coboară 1px; dezactivat opacitate 0.45 (păstrează forma).
- **Primar:** `#2563EB`, alb, rim alb 20%, umbră de lumină albastră; hover `#3D6FE0`. **Periculos:** text `#ff9aa5` pe roșu 8%.
- **Icon button:** 36×36, transparent, hover alb 10%; în pager 32×32.
- **Busy:** `aria-busy` cu cursor progress; spinner 14px.

### Bară de comandă și câmp de căutare
Plutește pe sticlă quiet (rim 0.22): back/forward ca icon buttons, câmp de 40px (alb 6%, lupă, 14.5px; focus-within: ring albastru 2px `rgb(37 99 235/.7)` și iconiță `#6E9BFF`), apoi **Caută** ca singurul buton accent plin.

### Chip-uri de filtre
Sticlă mai discretă decât bara de comandă: 36px, raza 10px, rim 0.12, fundal 0.06→0.03, bordură `rgba(255,255,255,0.07)`; hover: rim 0.4, bordură 0.18, fundal 0.09→0.045. Câmpuri fără chenar în interior (preț de la–până 76px tabular, categorie cu chevron SVG). Focus-within: bordură accent `rgb(110 155 255/.5)`, rim albastru și ring 3px. Bara de comandă păstrează rim 0.22. **Aplică** e chip tentat în accent (gradient `rgb(37 99 235/.38→.2)`, text `#dbe7ff`); nu e a doua umplere solidă.

### Rând de rezultat
Fără sticlă la repaus; hairline între rânduri (inset 12px, dispare pe rândul hover și pe cel de deasupra). Thumb 120×90 raza 10 (cover, ring alb 6%), titlu 15/400 `#D3DBE3` max 2 linii, meta 12.5 secundar, badge „Promovat", preț dreapta 18/700 `#FFF` tabular cu „Negociabil" dedesubt. Hover: sclipire de sticlă fără blur. Focus: contur accent 2px. Rândurile de favorite păstrează o coloană de acțiune (inimă `#6E9BFF`, hover periculos).
- **Skeleton:** aceeași anatomie ca rândul real, shimmer 1.6s, fără text.

### Paginare
`.pager` sticlă quiet cu blur 22px, centrată în `.pager-dock` lipicios; etichetă „pagina X din Y" tabulară cu numărul curent 600 alb; 32×32 icon buttons.

### Detaliu
Galerie stânga (raport 576/408, `contain` pe `field-bg`, strip de thumb-uri 88×66, curentul cu ring accent 2px + halou 4px), panou de decizie lipicios dreapta pe sticlă: titlu 18/600, preț 28/700, buton favorit 40px full-width (apăsat: accent 20%, text `#6E9BFF`, sweep o dată), parametri pe rânduri cu hairline, vânzător cu avatar rotund 40px. Descrierea sub galerie, 14.5px, max 70ch.

### Stări (gol, refuz, eroare)
Mark 56×56 raza 16 (sticlă fină pe `card`, ton `warn`/`error` tentat), titlu 20/600, text 14 secundar max 52ch, acțiuni centrate, la 56px sub bară. Sunt componente proiectate; copy-ul onest, fără date inventate.

### Cont
Trei panouri `glass-quiet` în grilă de 2 coloane echilibrate (conectează întinsă pe ambele rânduri la stânga, sesiune și import în dreapta), padding 20; câmpuri `.input` 40px cu fundal `rgba(255,255,255,0.06)` și bordură 0.12 (hover 0.08/0.20; focus: bordură accent plus ring 3px), textarea de import cu 4 rânduri (min 88px); **notice** (hairline + icon, tentă danger pentru eroare); flag-uri pastilă 28px (activ: contur `rgb(63 185 80/.4)` și bifă success).

### Meniu contextual și toast
Meniu pe sticlă, min 232px, padding 6, elemente 34px raza 8 (hover alb 12%, focus inset ring `#6E9BFF`), intră cu `overlay-in` 0.16s și sweep la deschidere. Toast pe sticlă (alb 0.16→0.07), max 420px, 13px, iconiță tonală (info `#6E9BFF`, eroare `#ff9aa5`, succes `#7ee29a`), colț dreapta-jos sau sub bara de titlu.

### Iconițe
Set inline în `components/icons.tsx`: grilă 20×20, linie 1.5px, capete și îmbinări rotunjite, `currentColor`; fără glife Unicode, fără font de iconițe, fără emoji.

## Do's and Don'ts

### Do:
- **Do** pornește orice sticlă nouă din `.glass` / `.glass-quiet`, reglată doar prin `--g-*`.
- **Do** ține conținutul (rânduri, galerie, formulare) pe foaia aproape opacă; sticla doar pe chrome și overlay.
- **Do** folosește un singur buton accent plin pe ecran; restul acțiunilor, sticlă sau ghost.
- **Do** cifre tabulare pe orice număr; prețul cel mai tare datum (18 în rând, 28 în detaliu).
- **Do** desenează iconițele în setul `icons.tsx` (grilă 20, 1.5px) și dă-le nume accesibil.
- **Do** tratează stările (gol, refuz anti-bot, eroare) ca stări proiectate, onest, cu recovery.
- **Do** respectă `prefers-reduced-motion` (sweep-ul și animațiile se opresc).
- **Do** tratează rail-ul de tab-uri ca pe un contract: adaptează restul lui.

### Don't:
- **Don't** pune sticlă pe toate rândurile sau pe tot conținutul; **Don't** neon glow; **Don't** look de admin gri plat.
- **Don't** redesena, recolora sau reanima rail-ul de tab-uri, tabul activ sau seam-ul.
- **Don't** folosi franjurile cyan/roz ca umplere, text sau culoare de UI.
- **Don't** introduce a doua rețetă de sticlă sau umbre offset dure.
- **Don't** folosi glife Unicode, emoji sau icon font pe post de iconițe.
- **Don't** folosi kicker/eyebrow, text cu gradient, sau font de sistem generic pe display.
- **Don't** simula date, login, favorite sau ocoli anti-bot; copy-ul rămâne onest, în română.

## Persistență & honesty (neschimbat de redesign)

Designul nu schimbă comportamentul: persistența workspace-ului (tab-uri, istoric, scroll, geometrie), copy onest, anulări, protecții anti-bot, sesiune protejată rămân. Orice stare falsă e bug.
