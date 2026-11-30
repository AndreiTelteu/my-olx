---
name: OLX Native
description: Native Windows dark business app over real olx.ro data — The Night Standard (category-standard dark app at full craft fidelity).
world: night-standard
colors:
  root: "#0A0C0E"
  surface: "#101418"
  card: "#141A20"
  raised: "#1A212A"
  overlay: "#161B22"
  field-bg: "#0C1014"
  border: "#222B33"
  border-strong: "#2E3842"
  text-primary: "#E8EDF2"
  text-secondary: "#9AA8B4"
  text-muted: "#74808C"
  accent: "#2563EB"
  accent-hover: "#3D6FE0"
  accent-soft: "rgba(37,99,235,0.16)"
  on-accent: "#FFFFFF"
  success: "#3FB950"
  warning: "#D29922"
  danger: "#F85149"
  menu-shadow: "rgba(0,0,0,0.45)"
typography:
  title:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "17px"
    fontWeight: 700
    lineHeight: 1.35
  heading:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "15px"
    fontWeight: 700
    lineHeight: 1.35
  body:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.35
  label:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "13px"
    fontWeight: 400
    lineHeight: 1.35
  meta:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "12px"
    fontWeight: 400
    lineHeight: 1.35
  caption:
    fontFamily: "Inter, system-ui, sans-serif"
    fontSize: "11px"
    fontWeight: 400
    lineHeight: 1.35
rounded:
  control: "6px"
  tab: "6px"
  chip: "999px"
  card: "12px"
  thumb: "6px"
  gallery: "8px"
  menu: "8px"
  window: "0px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "16px"
  lg: "24px"
  xl: "32px"
components:
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "{colors.on-accent}"
    rounded: "{rounded.control}"
    height: "36px"
  button-primary-hover:
    backgroundColor: "{colors.accent-hover}"
    textColor: "{colors.on-accent}"
    rounded: "{rounded.control}"
  button-primary-disabled:
    backgroundColor: "{colors.raised}"
    textColor: "{colors.text-muted}"
    rounded: "{rounded.control}"
  button-secondary:
    backgroundColor: "{colors.root}"
    textColor: "{colors.text-primary}"
    rounded: "{rounded.control}"
  button-ghost:
    textColor: "{colors.text-secondary}"
    rounded: "{rounded.control}"
  text-field:
    backgroundColor: "{colors.field-bg}"
    textColor: "{colors.text-primary}"
    rounded: "{rounded.control}"
    height: "36px"
  tab:
    backgroundColor: "{colors.root}"
    textColor: "{colors.text-secondary}"
    rounded: "{rounded.tab}"
    height: "36px"
  tab-active:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text-primary}"
    rounded: "{rounded.tab}"
  result-row:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text-primary}"
    rounded: "{rounded.control}"
    height: "108px"
    padding: "12px 8px"
  card:
    backgroundColor: "{colors.card}"
    rounded: "{rounded.card}"
    padding: "16px"
---

# Design System: OLX Native

<!-- world replacement: user-locked canon "The category standard"; seed: seed:64ff7cce989a2673; craft bar Linear + Raycast + Notion dark; code-led (Operate); previous world night-desk replaced. -->

## Overview

**Creative North Star: "The Night Standard"**

Aplicația business dark standard, executată impecabil. Nu o lume nouă,
ci lumea categoriei la craft maxim: suprafețe negre stratificate, rigle
hairline, cifre tabulare, un singur accent folosit rar, control native
în stări complete, zero ornament. Craft bar: Linear / Raycast / Notion
dark. Vizitatorul știe unde e totul înainte să observe lumea; claritatea
bate expresivitatea; onestitatea e vizibilă mereu. Unic mecanism:
onestitate totală a datelor (rezultate reale, proveniență etichetată,
stări adevărate; anti-bot/CAPTCHA onest; nimic simulat).

**Key Characteristics:**
- **Dark-only**, stratificare prin ton + hairline, nu umbră.
- **Glass stratificat** — rail de tab-uri translucid (α 0.72), panou
  central aproape opac (α 0.94), vezi „Glass" la Colors.
- **Un singur accent** `#2563EB`, rar, pe acțiune/focus/stare vie.
- **Cifre tabulare**, scară clară, Română onestă.
- **Control native** în stări complete; proveniență vizibilă.
- **Persistență totală** + onestitate ca trăsătură de produs.

### Signature moves (product-specific)
1. **Proveniența onestă** — linia de proveniență e componentă de
   design: caption 12, dot 8px pe linia care poartă starea
   (status→eroare/încărcare; meta→cache); numărul de anunțuri singur pe
   linia de status; nimic repetat în două voci.
2. **Ierarhie de magnitudine** — prețul cel mai tare datum (17 bold,
   coloană fixă 144px aliniată la dreapta; 112px sub 760px); titlu 15 max
   2 linii; locație/oră 12.5; „Promovat" capsulă hairline 18px pe linia
   meta; „Negociabil" sub preț; „fără preț" nu e cel mai tare datum.
3. **Stări pictate, nu etichetate** — eroare/anti-bot/CAPTCHA/cache ca
   dot + copy; stări complete; disabled păstrează forma.
4. **Prima pagină proiectată** — explică produsul + trei căutări-exemplu
   reale; după prima navigare, lista preia ecranul.
5. **Grilă curată, o accentare** — aliniere strictă, scară 4px, ritm
   coerent, înălțimi fixe; accent de câteva ori pe ecran, niciodată masiv.

### Raises (donații din challengere respinse)
- Shoulder + apparatus + proveniență onestă (rw-lexicon).
- Un singur accent pe stare vie + rampă tipografică (Metro).
- Numerică exactă tabulară (Labanotation).
- Resemnare după navigare + evidențiere stare (Airport wayfinding).
- Disciplină numerică + hairline + densitate (Datamatics).
- Grilă pe celule + stare marcată (Doujin).

### Verdicturi challengeri (seed:64ff7cce989a2673)
- canon — **user-locked**; craft bar Linear + Raycast + Notion dark.
- rw-lexicon-shoulder-and-plate — **competitive**; păstrat apparatus.
- pop-culture-shelf-doujin-event-catalog — **declined**; păstrat grilă.
- digital-design-canon-metro-typographic-tiles — **declined**; păstrat accent+tipografie.
- notation-diagram-systems-labanotation — **declined**; păstrat numerică tabulară.
- wayfinding-cartography-signage-terminal-yellow-wayfinding — **declined**; păstrat resemnare; paleta conflictă dark-only+accent.
- ikeda-datamatics — **declined**; păstrat disciplină numerică+hairline.

## Colors

Paletă exclusiv neagră; nicio variantă albă. Token-uri normative în
frontmatter; sursa în `internal/ui/theme.go` (`DefaultTheme`).

### Primary
- **Accent** (`#2563EB`): acțiune primară, focus ring, tab activ,
  pagina curentă, inimă activă, cursor, selecție (`accent-soft` 16%).
  **AccentHover** `#3D6FE0`. **OnAccent** alb. Accent non-verde-OLX.

### Neutral
- **Root** `#0A0C0E`: fundal de rezervă pentru chrome montat de framework.
- **Surface** `#101418`: panouri opace în pagini (rails, carduri mari).
- **Card** `#141A20`: carduri, sloturi imagine, form panel.
- **Raised** `#1A212A`: hover rânduri, controale interactive.
- **Overlay** `#161B22`: meniuri contextuale.
- **FieldBg** `#0C1014`: fundal input-uri.
- **Border** `#222B33`: hairline 1px. **BorderStrong** `#2E3842`.
- **TextPrimary** `#E8EDF2`. **TextSecondary** `#9AA8B4`. **TextMuted** `#74808C`.

### Status
- **Success** `#3FB950`. **Warning** `#D29922` (cache/degradat).
  **Danger** `#F85149` (eroare/CAPTCHA/anti-bot).

### Glass
Fereastra e creată per-pixel transparentă (gogpu `WithTransparent`);
nimic nu pictează un fundal opac de fereastră — see-through-ul vine din
două straturi translucide pictate exact o dată fiecare:
- **GlassRail** `#0B0F14` α 0.72 — fill-ul rail-ului de tab-uri. Vezi
  clar în spatele ferestrei.
- **GlassSurface** `#101418` α 0.94 — panoul central de conținut, pictat
  o singură dată de `contentHost`; paginile NU mai au fundal propriu.
- **GlassHover** `#E8EDF2` α 0.08 — hover pe sticlă; lumină translucidă
  ca să rămână lizibil peste orice desktop.
Contrastul textului e calculat pe tonurile RGB (ca pe fundal opac
gros); rail-ul la α 0.72 rămâne lizibil peste desktop-uri normale, dar
un desktop alb foarte deschis îl poate spăla — trade-off asumat al
sticlei. Paginile opace (Card etc.) stau peste panou intact.

**Blocare upstream (onestă):** straturile de randare `gg` v0.52.6 golesc
suprafața swapchain cu negru opac (`ClearValue {0,0,0,1}` în
`session_blit_pass`) și blit-uiesc „over”, deci alpha-ul ferestrei
ajunge la DWM ca 1 — see-through-ul real nu compune încă pe stack-ul
gogpu/ui v0.1.55 + gg v0.52.6 (verificat empiric peste fundal magenta).
Panoul/rail-ul arată identic și pe fereastra opacă de azi; când
upstream golește cu alpha 0, design-ul devine transparent fără nicio
schimbare în OLX Native.

### Named Rules
**The One Accent Rule.** `#2563EB` apare de câteva ori pe ecran, niciodată repetat masiv; nimic altceva nu e colorat în afara stărilor. **The Dark-Only Rule.** Nicio variantă light. **Contrast.** TextPrimary 16.6/15.7:1, Secondary 8.1/7.6, Muted 4.9/4.6 pe Root/Surface (≥AA 4.5), alb pe Accent 5.2:1, Warning 7.3, Danger 5.5 pe Surface.

## Typography

**Display Font:** Inter (embedded în gogpu/ui v0.1.55) **Body Font:** Inter **Label:** Inter

**Character:** sans discretă, scară clară de mărime/greutate, Română; cifre tabulare pentru prețuri/paginare/numerice; nu monospace ca costum.

### Hierarchy
- **Title** (700, 17px): titlu anunț detaliu.
- **Heading** (700, 15px): preț în rând, titluri panou/empty.
- **Body** (400, 14px): titlu rând, buton Large/Medium.
- **Label** (400, 13px): controale, tab-uri, parametri, status.
- **Meta** (400, 12px): proveniență, locație, labels spec.
- **Caption** (400, 11px): badge-uri, „Descriere", version.

### Named Rules
**The Tabular Rule.** Numerice aliniate tabular, lățime constantă per caracter, nimic nu se reordonează.

## Layout

Chrome pe o coloană: rail-ul de tab-uri (208px, vezi „Glass") în stânga;
Favorite și Cont fixate jos de tot în rail. Titlul aplicației stă în
bara de titlu a sistemului; versiunea stă pe ecranul „Cont". Pagina
din dreapta rail-ului: toolbar (←/→, câmp, „Caută", control 36) → bara
de filtre (se rupe pe linii la ferestre înguste) → hairline → linia de
sumar (40) → zona de conținut → footer de paginare (52). Conținutul stă
pe o coloană centrată de maxim 1120px, gutter 16, inset 8. Control 36;
rând rezultat 108; chip paginare 32. Scară spațiu 4px XS4/SM8/MD16/LG24/
XL32. Fereastra minimă 640×640 trebuie să rămână completă: nimic nu iese
din ecran.

**Detaliu:** de la 988px lățime, două coloane — poze (576×408 + strip
80×60), descriere (măsură 576) și „Detalii" derulează; panoul de decizie
(preț 24, titlu 17, locație, acțiuni, vânzător; 336–480px) rămâne pe loc
în dreapta, cu thumb-ul de scroll la marginea paginii. Sub prag, o
coloană: panoul de decizie înaintea pozelor.

**Imagini:** se cer exact la dimensiunea cutiei (canvas-ul gogpu
desenează 1 pixel = 1 unitate logică). Miniaturile umplu cutia (cover);
poza mare e întreagă (contain) pe fundal FieldBg. Colțuri drepte:
renderer-ul GPU nu decupează imaginea rotunjit.

## Elevation & Depth

**The Flat-By-Default Rule.** Elevație o dată per element: **bordură,
nu umbră**. Tonal layering + hairline. Singurele umbră: meniuri soft
offset 5 (`menu-shadow`), plutește peste conținut. Niciun ghost card
(1px + umbră lată), niciun hard offset shadow. Hover schimbă ton (Raised).

## Shapes

Controale/tab-uri radius 6; chips 999 (pills pentru mici); carduri 12;
thumbnail 6; galerie 8; meniuri 8. Hairline 1px pe pixel grid.
Focus ring Accent 55% offset 2. Chevron desenat; săgeți/`×`/`…`
glyph-uri textuale (nu icon system); nu emoji.

## Components

### Buttons
- **Shape:** radius 6; Medium 36 (implicit în app) / Large 44.
- **Primary:** Accent fill + alb; hover AccentHover; pressed întunecat;
  disabled păstrează forma (fill Raised, text TextMuted).
- **Secondary:** hairline BorderStrong pe Card + TextPrimary; hover Raised.
- **Ghost:** fără chrome, TextSecondary; hover Raised + TextPrimary.
- **Iconițe:** desenate (1.5px, grilă 16), un singur set în `icons.go`;
  eticheta textuală rămâne numele accesibil.
- **Focus:** ring Accent 55% offset 2.

### Tab rail (sidebar stânga)
- Lățime redimensionabilă 160–420px (implicit 208), trasă de linia
  dintre rail și panou; dublu click revine la implicit, săgețile merg în
  pași de 8px; se păstrează la repornire (`workspace.json`, schema v3),
  iar o fereastră îngustă doar o limitează la afișare.
- Coloană („Glass"): buton „+” (32px) în header, rânduri de tab-uri
  36px sub el, „Favorite" și „Cont” fixate la baza rail-ului, cu iconiță.
- Rândurile au mereu lățimea întreagă a rail-ului minus padding (212) —
  **nu se micșorează niciodată**; când nu încap, rail-ul face scroll
  (roată, thumb onest 4px `border-strong` la marginea dreaptă) și tab-ul
  activ e adus mereu în vizual.
- Rând activ: formă „liquid glass” rotunjită la stânga (12px), deschisă
  la dreapta, legată de panou prin colțuri inversate (concave) de 12px
  sus și jos. Sticla merge până la panou și trece brusc în culoarea lui
  (`--content-bg`), fără gradient. O bordură albă de 1px (`--tab-seam`)
  ține toată înălțimea rail-ului și ocolește tabul activ; strălucire o
  singură dată la schimbarea tabului; text alb.
  Hover: `raised`, desprins 8px de panou, ca doar tabul activ să pară
  lipit. Spinner Accent cât timp pagina se încarcă.
- Reordonare prin tragere: tabul însuși urmează cursorul pe verticală,
  cu aspectul de repaus (cel activ cu toată forma de sticlă), iar vecinii
  alunecă să-i facă loc; la eliberare intră în slot. Esc anulează. Lista
  derulează singură la margini.
- Meniu context: „Închide fila”, „Închide celelalte file” (doar pe
  tab-uri de navigare; Favorite/Cont nu se închid). Fără bară accent.

### Rânduri, panouri, stări
- **Result row:** 108px; thumb 112×84; bloc titlu+meta centrat pe thumb;
  preț în dreapta; hover Raised; gesturi standard.
- **Linie de sumar:** număr bold + proveniență secundară; dot doar când
  există stare (încărcare Accent, cache Warning, eroare Danger).
- **Panou de mesaj** (prima pagină, zero rezultate, eroare, favorite):
  iconiță în tile 48, titlu 17, o explicație, acțiunea de recuperare,
  centrat la 72px de sus. Eroarea fără rezultate vechi oferă „Reîncearcă".
- **Încărcare:** schelet static de rânduri, fără text sau cifre.
- **Filtre:** picker categorie 232, preț min–max 88, „Aplică"; „Șterge
  filtrele" apare doar când există filtre; o linie onestă despre filtrele
  disponibile numai pe site.
- **Paginare:** footer fix; curent Accent; restul text; „pagina X din Y" la
  dreapta; ascunsă în detaliu.
- **Favorite:** rânduri ca la rezultate, plus inima plină (Accent) în
  coloana din dreapta (44px) care elimină anunțul; rândul dispare doar
  după acceptul olx.ro. Inima din detaliu arată starea reală din cont.
- **Cont:** coloană 440 care derulează; card „Conectează-te la OLX"
  (singura acțiune primară, deschide fereastra de browser), „Ieși din
  cont", apoi alternativa cu antete copiate.

### Inputs / Fields
- FieldBg; hairline BorderStrong r6; 14 TextPrimary; placeholder TextMuted;
  hover Secondary; focus Accent; înălțime 36 în toolbar, 40 în formular.

### Navigation
- Ctrl+T/Ctrl+W/Alt+←/→; meniu contextual; Înapoi/Înainte restaurează
  poziția de scroll a paginii; o pagină nouă începe de sus.

## Do's and Don'ts

### Do
- **Do** folosește token-urile `Theme`, nimic hard-codat inline; hairline 1px pe pixel grid.
- **Do** păstrează accentul rar + pe stare vie; stări complete; contrast AA.
- **Do** cifre tabulare; prețul cel mai tare datum; proveniență onestă.
- **Do** onestitate totală; nimic simulat; erori oneste cu recovery.
- **Do** păstrează persistența + cancellation + anti-bot onest; nimic schimbat comportamental.
- **Do** border-not-shadow; elevație o dată.

### Don't
- **Don't** variantă light; **Don't** accent masiv/verde-OLX; **Don't** kicker/eyebrow; numerotare secțiuni.
- **Don't** gradient text; glass; bară laterală accent în rounded box; hard offset shadows; ghost card.
- **Don't** emoji ca iconițe; monospace costum; display în face sistem.
- **Don't** carduri umplutură; hero-metric; nested cards; paginare în detaliu.
- **Don't** glife Unicode pe post de iconițe.
- **Don't** meta repetată în două voci; **Don't** stare falsă; favorite false; login fals; anti-bot ocolit.

## Persistență & honesty (neatins de redesign)

Designul nu schimbă behavior: persistența workspace-ului (tab-uri,
istoric, scroll, geometrie, query exact), copy onest, anulări,
protecții anti-bot, sesiune protejată rămân. Orice stare falsă e bug.

## Notă despre glife și verificare

Subsetul Inter înglobat **nu are** ▾ ▸ ◂ ▴; iconițele sunt desenate.
Verificare vizuală: `OLXNATIVE_SHOTS=<dir> go test ./internal/ui -run
TestScreenshots` randează offline fiecare stare în PNG (date din
fixture-urile golden, poze sintetice).
