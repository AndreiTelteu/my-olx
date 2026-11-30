# ADR-001: UI nativ custom pe gogpu/ui

- **Stare:** acceptat
- **Data:** 2026-11-29
- **Etapa:** 1

## Context

OLX Native trebuie să fie o aplicație desktop nativă, nu un wrapper webview.
Cerințe: Go, Windows primul, CGO_ENABLED=0 (ecosistemul gogpu e Go pur),
design vizual propriu, tab-uri, meniuri contextuale, widget-uri tabulate
și virtualizate (liste/grid de anunțuri).

## Decizie

Folosim **github.com/gogpu/ui**, versiunea **v0.1.55** (pin în `go.mod`,
împreună cu versiunile de `gogpu`/`gg` pe care le aduce `go mod tidy`).
Justificare verificată pe sursa/versiunea pin-uită:

- Go pur, CGO_ENABLED=0, randare WebGPU (Vulkan/DX12/Metal/GLES/software)
  — fallback software există și este documentat în README;
- widget-urile necesare MVP există deja: `core/tabview`, `core/listview`,
  `core/gridview`, `core/scrollview`, `core/textfield`, `core/dropdown`,
  `core/menu` (MenuBar + ContextMenu), `core/dialog`, `core/titlebar`;
- sistem de semnale reactive (`state`) pentru legarea datelor scraping → UI;
- suport testare headless (`offscreen`, `uitest`) pentru smoke-tests.

Designul vizual este **custom**: paleta/spațierea/radius-urile sunt
token-uri proprii în `internal/ui/theme.go`; painter-ele personalizate
ajung în etapele 2–4. Nu adoptăm material3/fluent wholesale.

## Alternative respinse

- **Fyne** — folosește CGO (OpenGL); încalcă cerința CGO_ENABLED=0.
- **Gio** — Go pur, dar model de programare imediat (bazat pe trimitere de
  evenimente), fără widget-uri tabulate/meniu gata făcut; efort UI mult
  mai mare pentru MVP.
- **Wails/Electron/webview** — wrapper web; interzis de brief.

## Consecințe

- Înainte de a folosi API-uri gogpu, se consultă docs/examples ale
  versiunii pin-uite; API-urile sunt în v0.x și se pot schimba.
- Actualizarea se face doar etapă cu etapă, cu `go mod tidy` care aduce
  perechea compatibilă `ui`+`gogpu`+`gg` (documentat în docs gogpu).
- Nealinierea de API găsită la upgrade se rezolvă pe loc sau se escaladează
  managerului; nu se păstrează cod care „merge cumva”.
