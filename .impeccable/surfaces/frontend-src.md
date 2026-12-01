---
version: 1
slug: "frontend-src"
primary_target: "frontend/src"
related_targets: []
---

# Surface brief — app shell (Operate), Wails/SolidJS frontend

Scope: every view in `frontend/src` (titlebar, search toolbar, filters, status/meta, results list, skeletons, pager, listing detail, favorites, account, context menus, toasts, empty/error/anti-bot states). EXCLUDED and frozen: the left tab rail (`.tabs-sidebar`, `.tab*`, `.tab-pill*`, `TabShape.tsx`, `SidebarResizer.tsx`, `--tab-*`, seam rules). Mode: Operate. Romanian copy unchanged, real data only, dark only. This replaces the "Night Standard" seed world; the redesign request overrides it and lifts its glass ban.

## Direction contract

THESIS: the tab rail's liquid glass becomes the whole app's material, applied with restraint. The content stays a calm, dense, readable sheet. Glass floats only on chrome and overlays: titlebar, command bar, filter chips, detail decision panel, pager, menus and toasts. It refuses glass-on-everything, frosted cards on every row, neon glow and the flat grey admin look.
OWN-WORLD:
- Acrylic window over a deep ink-blue scene with slow colour blobs.
- One "glass" recipe shared with the rail: white top-sheen gradient, a 1px rim around 0.16–0.4 white, cyan #78dcff and pink #ff82dc chromatic fringe hairlines, blur 14–20px, saturate 1.9.
- The content sheet stays near-opaque ink (#0E1217–#10151B) and merges with the active pill.
- Accent #2563EB, with a lighter #6E9BFF for text on dark.
- Segoe UI Variable (Display for headings, Text for UI); tabular price numerals.
- Inline SVG icon set, 1.5px stroke; no Unicode glyph icons.
- Radii: 10 for controls, 14 for glass panels, 10 for thumbs.
STORY: caută → filtrează preț → deschide anunțul → salvează → revin. Price is the loudest datum. Honest states read as designed states, not leftovers.
FIRST VIEWPORT:
- Rail stays left.
- On the sheet: a floating glass command bar at the top holds back/forward icon buttons, a 40px search field with a magnifier icon, and Caută as the single accent button.
- Below it, a row of glass filter chips (price from–to, category, Aplică), then the summary line.
- Result rows are separated by hairlines. Each row has a 120×90 thumb with radius 10, a 2-line title, quiet meta and a right-aligned 17px price. A row lifts with a subtle glass sheen on hover.
- A glass pager floats at the bottom.
- Detail: a large gallery on the left and a sticky glass decision panel on the right (price 28px, favorite toggle, params, seller).
- Signature interaction: the rail's shine sweep is reused once when the favorite toggles on, and when a menu opens.
FORM: the incumbent rail world, extended; seed: none (pinned) — "singurul care imi place si sa ramana cam asa e sidebarul cu taburile astea frumoase", "poti adauga liquid glass sau glassmophism unde are sens"; craft bar: Windows 11 Fluent/Acrylic, Arc, Raycast.
FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
