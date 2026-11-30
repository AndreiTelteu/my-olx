# ADR-004: Persistența durabilă a workspace-ului și a ferestrei

- **Stare:** acceptat
- **Data:** 2026-11-29
- **Etapa:** 1 (implementată parțial: fereastra; tab-urile etapele 4–5)

## Context

MVP cere ca la restart să se restaureze **exact** starea dinainte de
închidere: toate tab-urile deschise, tab-ul activ, istoricul/scroll-ul per
tab, plus poziția, dimensiunea și starea maximizată a ferestrei. Nu e
suficient să persistăm cookie-urile sesiunii — starea de UI e separată.

Găsire verificată pe versiunea folosită de ui v0.1.55 (gogpu v0.54.1):
API-ul public poate **seta** poziția
ferestrei doar prin `Window.SetPosition` (fereastră inaccesibilă public),
poate maximiza (`App.Maximize`) și poate citi starea maximizată
(`App.IsMaximized`), dar **nu poate citi poziția ferestrei**.

## Decizie

### Modelul de date

Un singur document JSON, `workspace.json` (directorul de date al
utilizatorului, override prin `-data-dir`), schema versionată:

```
Workspace { version, window { position_set, x, y, width, height,
                              maximized, scale },
            tabs [] { id, kind, title, history[], history_index, scroll },
            active_tab, saved_at }
```

- `version` permite migrări ascendente; versiune **mai nouă** decât
  cunoscută -> backup + defaults, niciodată suprascriere (preteje date
  dintr-un build viitor revenit înapoi).
- Tab-urile și fereastra în același document: o singură salvare atomică
  la ieșire, fără curse între două fișiere.

### Salvare atomică

Serializare completă în memorie -> fișier temporar în același director ->
`os.Rename` (pe Windows MoveFileEx cu REPLACE_EXISTING, deci atomic din
perspectiva cititorilor). Un crash lasă documentul precedent intact.

### Recuperare din stări corupte

- JSON invalid sau ilizibil -> redenumire în `workspace.json.corrupt-<ts>.json`
  (se păstrează max 3) + defaults; aplicația pornește mereu.
- Versiune viitoare -> același tratament, cu suffix `corrupt-future`.
- Teste acoperă: round-trip, corupt, versiune viitoare, prune backups.

### Geometria ferestrei (implementat etapa 1)

- **Citire**: `internal/winbounds` (Win32 izolat) citește la închidere
  `GetWindowPlacement` (geometria de „restored”, stabilă) pentru poziție
  și `GetClientRect` pentru dimensiunea client (cea pe care o gestionează
  gogpu) — ambele convertite în DIP cu `GetDpiForWindow`; plus
  `IsZoomed` pentru starea maximizată. Același pachet scrie poziția
  (`SetWindowPos`) la restaurare. Fereastra e găsită prin EnumWindows
  după PID + titlu exact.
- **Scriere la pornire**: dimensiunea logică în `gogpu.DefaultConfig`,
  poziția prin `SetWindowPos` după apariția ferestrei, maximizare prin
  `App.Maximize()`.
- Un watcher (500 ms) urmărește geometria vie pentru mutările făcute de
  utilizator, deoarece gogpu nu expune eveniment de mutare a ferestrei.

### Tab-urile (etapele 4–5)

Schema (`TabState`) există din etapa 1; popularea ei (istoric OLX,
scroll, tab activ) e realizată în etapa de integrare. Invariantul rămâne:
tab-urile persistă **în același document atomic** cu fereastra.

## Consecințe

- Titlul ferestrei (`OLX Native`) este contract pentru winbounds — nu se
  schimbă fără a actualiza matching-ul.
- Dacă gogpu expune pe viitor API public pentru poziția ferestrei,
  watcher-ul și EnumWindows se pot simplifica; se re-evaluează la upgrade.
- `workspace.json` nu conține niciodată secrete (vezi ADR-003).
