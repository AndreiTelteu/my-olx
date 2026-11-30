# remake-wails — UI Test Lab (hibrid: Acrylic OS + Liquid Glass CSS)

Mock de UI (fără produs) pentru evaluarea migrării OLX Native la **Wails v3
(+ SolidJS)**. Rolul lui este de banc de probă pentru windowing și componente.
Arhitectura demonstrată e **hibridă**, aprobată de user:

1. **Stratul de bază — OS.** Fereastra e creată o singură dată cu
   `BackgroundType: BackgroundTypeTranslucent` + `Windows.BackdropType: Acrylic`
   în `main.go`, deci **DWM blur-ează desktopul REAL din spatele ferestrei**
   la nivel de sistem de operare. Nu e CSS, nu e simulare.
2. **Stratul web — deasupra.** Conținutul paginii (scena „aurora", panourile,
   bara de taburi) poartă rețete **liquid-glass CSS** (backdrop-filter blur +
   saturate + brightness, borduri gradient mascate, rim refraction, fringe
   cromatică, shine sweep) care refractă doar conținutul din pagină.

## Rulare

```sh
wails3 task dev     # mod development (hot reload frontend)
wails3 task build   # build de producție -> bin/remake-wails.exe
```

Buildul Go rulează cu `CGO_ENABLED=0`.

## Fereastra

- **Frameless** cu titlebar desenat de UI (`--wails-draggable: drag` pe
  titlebar și pe bara de taburi; butoanele min/max/close și taburile sunt
  `no-drag` și apelează API-ul Window real). Toggle-ul Frameless din tabul
  Controls comută cadrul OS la runtime.
- **1000×660, minim 720×480.** Titlebar + tab bar + panouri + footer, în
  coloană.

## Bara de taburi — highlight-ul de sticlă care se mișcă

Centrul mock-ului: o tab bar din sticlă cu 4 taburi — **Acrylic base**,
**Liquid demo**, **Controls**, **About**.

- Tabul activ poartă tratamentul liquid-glass: **un SINGUR element partajat**
  („pille"-ul `.tab-pill`) poziționat absolut în tab bar, mutat între taburi
  prin `translateX` + `width` (CSS transition, poziția măsurată din
  `getBoundingClientRect` al butoanelor, setată în variabile CSS
  `--pill-x` / `--pill-w`). Nu există highlight-uri separate re-montate per
  tab — același element alunecă și se morph-ează la noul tab.
- La sosire, pille-ul declanșează un **shine sweep** one-shot (clase
  alternante `run-a`/`run-b` care repornesc animația CSS), aceeași tehnică
  ca shine-ul din vechiul puck.
- Taburile inactive rămân chips translucide liniștite.
- **Tastatură**: tablist ARIA (`role="tablist/tab/tabpanel"`, roving
  tabindex), săgeți stânga/dreapta + Home/End mută selecția și focusul.
- **`prefers-reduced-motion`**: alunecarea și sweep-ul se dezactivează —
  schimbarea e instantă.
- Pille-ul e și suprafață de drag? Nu — tab bar strip-ul e drag surface,
  pille-ul e `pointer-events: none`.

## Taburi

- **Acrylic base** — explicație onestă a stratului OS + status live
  (`Window.Size` + `windows:WindowDidResize`, `System.Environment`,
  starea frameless). Spune explicit: e nevoie de Windows 11 build 22621+;
  pe Windows mai vechi efectul **degradează silențios** (wails cade pe accent
  blur-behind sau fundal simplu) — pagina nu poate fenta asta, doar o
  raportează.
- **Liquid demo** — showcase-ul web-layer păstrat din lab-ul vechi: cardul cu
  refracție SVG reală (`backdrop-filter: url(#liquid)` cu filtru inline
  `feTurbulence` + `feDisplacementMap`, detectat cu `CSS.supports`, cu
  fallback etichetat „blur only") și rețetele Soft / Deep / Frost.
- **Controls** — butoane care fac lucruri reale: toggle frameless
  (`Window.ToggleFrameless`), pauză/reia aurora, dim scene (mai mult
  desktop/acrylic se vede prin fereastră), replay shine pe pille, ping pe
  backend-ul Go (`GreetService`). Nimic fals.
- **About** — ce e mock-ul, arhitectura hibridă în două propoziții,
  limitări oneste.

## Ierarhia de butoane de sticlă

Un rând `.gbtn` apare în fiecare tab, cu acțiuni reale peste tot:

- **Primary** — sticlă umplută (toggle frameless);
- **Secondary** — sticlă outline (pauză/reia aurora);
- **Danger** — fringe roșu (dim/restore scene);
- **Disabled** — mostră dezactivată, etichetată onest ca atare.

Toate au stări hover / active / focus-visible (în `styles.css`).

## Rețetele de sticlă (web layer)

- **Rețeta de bază** — `backdrop-filter: blur(14–24px) saturate(160–200%)
  brightness(1.05–1.18)` + fill `rgba(255,255,255,3–9%)`, highlight specular
  (radial-gradient sus), border 1px cu gradient mascat și inele inset care
  simul refracția pe margine (inclusiv fringe cromatică cyan/magenta).
- **Refracție SVG reală** — `backdrop-filter: url(#liquid)`; browserul
  deformează efectiv pixelii din spatele sticlei. Suport detectat cu
  `CSS.supports`; fallback etichetat dacă WebView2 nu poate aplica filtrul.
- Scena „aurora" (blob-uri care derivează) e ținta de refracție a sticlei din
  pagină și stă **deasupra** stratului de acrylic OS.

## Notă despre Wails v3.1.0

`BackgroundType` și `Windows.BackdropType` se aplică **doar la crearea
ferestrei** în v3.1.0 (verificat în sursa modulului:
`pkg/application/webview_window_windows.go` — `setBackdropType` →
`w32.EnableTranslucency`; pe build-uri mai vechi de 22621 cade pe
`SetWindowCompositionAttribute` cu `ACCENT_ENABLE_BLURBEHIND`). Nu există
`SetBackgroundType` / `SetBackdropType` pe `WebviewWindow`, deci stratul de
bază e setat o dată în `main.go` și niciodată la runtime. Toggle-ul de
frameless folosește API-ul de runtime (`Window.ToggleFrameless`).
