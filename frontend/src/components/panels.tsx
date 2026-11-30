import { createResource, createSignal, Show } from "solid-js";
import { AppService } from "../../bindings/olxnative/cmd/olx-native";
import Panel, { DataRow } from "./Panel";

/**
 * Panourile M1 — schelet onest.
 *
 * Regula de onestitate a comportamentului (AGENTS.md / ADR-012) se aplică
 * și aici: nimic fals. Nu există încă cale de date (M2), deci panourile
 * spun exact asta: ce este migrat, ce nu este, și unde rămâne funcțional
 * real (binarul gogpu existent).
 */

export function SearchPanel() {
  const [info] = createResource(() => AppService.AppInfo());

  return (
    <div class="panel-grid">
      <Panel
        title="Căutare pe olx.ro"
        hint="Binarul legacy (cmd/olx-native) rămâne disponibil până la comutare; ambele binare scriu același workspace.json și nu trebuie rulate simultan."
      >
        <p class="panel-note">
          Paginile de căutare și de detaliu sunt în plină migrare către noul
          binar Wails (faza M4). Acest binar (M1) oferă fereastra, tema
          „glass” și persistența spațiului de lucru — încă fără date reale
          de la olx.ro.
        </p>
        <p class="panel-note">
          Fila „Căutare” de aici este un marcator onest, nu o funcție
          dezactivată din greșeală.
        </p>
      </Panel>

      <Panel
        title="Despre acest binar"
        hint="Faptele de build vin din Go prin binding (AppService.AppInfo) — nu sunt constante în pagină."
      >
        <Show when={info()} fallback={<p class="panel-note">Se încarcă…</p>}>
          {(i) => (
            <>
              <DataRow label="Versiune" value={i().version} />
              <DataRow label="Fază" value={i().stage} />
              <DataRow label="Director date" value={<span class="mono">{i().dataDir}</span>} />
              <DataRow label="Motor UI" value="Wails v3.1.0 + WebView2 (SolidJS)" />
            </>
          )}
        </Show>
        <p class="panel-hint">
          Lumina de fundal (acrylic) estompează desktopul REAL din spatele
          ferestrei — e un efect OS, setat o dată la creare. Necesită
          Windows 11 build 22621+; pe Windows mai vechi se degradează onest
          (fără simulare).
        </p>
      </Panel>

      <RefractionPanel />
    </div>
  );
}

export function RefractionPanel() {
  const supported = CSS.supports("backdrop-filter", "url(#liquid)");
  const [active, setActive] = createSignal(true);
  const enabled = () => supported && active();

  return (
    <Panel
      title="Sticlă lichidă — refracție SVG"
      hint="Un filtru SVG inline (feTurbulence → feDisplacementMap) îndoaie backdrop-ul la margine; detectat prin CSS.supports, cu variantă fallback etichetată când nu e suportat."
    >
      <div class="lg-stage">
        <div class="lg-target lg-target-alt" aria-hidden="true">
          <div class="lg-bars lg-bars-alt">
            <span /><span /><span /><span /><span /><span />
          </div>
        </div>
        <div
          class="lg-pane lg-pane-refract"
          classList={{ "is-refracted": enabled(), "is-fallback": !enabled() }}
        >
          <span class="lg-pane-label">{enabled() ? "refracted" : "fallback"}</span>
        </div>
      </div>
      <div class="panel-actions">
        <button
          type="button"
          class="lg-chip"
          classList={{ "is-active": active() }}
          disabled={!supported}
          onClick={() => setActive(!active())}
        >
          {supported ? (active() ? "Filtru SVG pornit" : "Filtru SVG oprit") : "nesuportat aici"}
        </button>
        <span class="panel-note mono">backdrop-filter: url(#liquid)</span>
      </div>
      <Show when={!supported}>
        <p class="panel-note">
          Acest WebView2 a respins filtrul SVG de referință — se afișează
          fallback blur onest, fără refracție simulată.
        </p>
      </Show>
    </Panel>
  );
}

export function FavoritesPanel() {
  return (
    <div class="panel-grid">
      <Panel
        title="Favorite"
        hint="Tab fix (singleton): nu se închide, ca în binarul legacy."
      >
        <p class="panel-note">
          Lista reală de favorite de pe contul OLX nu este încă conectată
          la acest binar — se migrează în faza M4, cu aceleași reguli:
          doar favorite reale de pe cont, stare onestă „necesită cont”
          când sesiunea lipsește.
        </p>
      </Panel>
    </div>
  );
}

export function AccountPanel() {
  return (
    <div class="panel-grid">
      <Panel
        title="Cont"
        hint="Tab fix (singleton): nu se închide, ca în binarul legacy."
      >
        <p class="panel-note">
          Panoul de cont (conectare în browser, import de sesiune,
          deconectare) se migrează în faza M4. Sesiunea ta este
          stocată în continuare separat (session.bin, criptat DPAPI) și
          nu este atinsă de acest binar.
        </p>
      </Panel>
    </div>
  );
}
