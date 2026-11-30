import { createResource, createSignal, onCleanup, onMount, Show } from "solid-js";
import type { JSX } from "solid-js";
import { Events, System, Window } from "@wailsio/runtime";
import { GreetService } from "../../bindings/olxnative/remake-wails";
import {
  auroraPaused,
  frameless,
  sceneDimmed,
  setActiveTab,
  setAuroraPaused,
  setFrameless,
  setSceneDimmed,
  setShineTick,
  shineTick,
} from "../state";
import Panel, { DataRow, ErrorNote, Switch } from "./Panel";
import { GlassCorePanel, RefractionPanel } from "./glass";

/* ---------------------------------------------------------------------- */
/* Real actions (shared by the glass button hierarchy in every tab)        */
/* ---------------------------------------------------------------------- */

/** Toggle the real OS window frame via the runtime Window API. */
export async function toggleFrameless(): Promise<void> {
  // Real runtime call: pkg/application/webview_window.go ToggleFrameless.
  await Window.ToggleFrameless();
  setFrameless(!frameless());
}

/** Pause/resume the aurora drift (blob animations) — an instant visible change. */
function toggleAurora() {
  setAuroraPaused(!auroraPaused());
}

/** Dim the scene layer: less page paint, more OS acrylic/desktop shows through. */
function toggleScene() {
  setSceneDimmed(!sceneDimmed());
}

/** Replay the one-shot shine sweep on the moving glass tab pill. */
function replayShine() {
  setShineTick(shineTick() + 1);
}

/* ---------------------------------------------------------------------- */
/* Glass button hierarchy — one row, shown in every tab, all buttons real  */
/* ---------------------------------------------------------------------- */

/**
 * The four glass button styles with real behaviour (nothing is fake):
 * primary toggles the OS frame, secondary pauses the aurora, danger dims the
 * scene (more desktop shows through the acrylic), disabled is honestly a
 * disabled style sample. Hover/active/focus states live in styles.css.
 */
export function ButtonRow() {
  const [error, setError] = createSignal<string>();

  const onFrameless = () => {
    setError(undefined);
    toggleFrameless().catch((err) =>
      setError(err instanceof Error ? err.message : String(err)),
    );
  };

  return (
    <div class="gbtn-block">
      <div class="gbtn-row">
        <button type="button" class="gbtn gbtn-primary" onClick={onFrameless}>
          Frameless: {frameless() ? "on" : "off"}
        </button>
        <button type="button" class="gbtn gbtn-secondary" onClick={toggleAurora}>
          {auroraPaused() ? "Resume aurora" : "Pause aurora"}
        </button>
        <button type="button" class="gbtn gbtn-danger" onClick={toggleScene}>
          {sceneDimmed() ? "Restore scene" : "Dim scene"}
        </button>
        <button
          type="button"
          class="gbtn gbtn-secondary"
          disabled
          title="Disabled style sample — no action on purpose"
        >
          Disabled sample
        </button>
      </div>
      <ErrorNote message={error()} />
    </div>
  );
}

/* ---------------------------------------------------------------------- */
/* Tab 1 — "Acrylic base": the OS layer, explained and shown honestly      */
/* ---------------------------------------------------------------------- */

export function AcrylicTab() {
  const [env] = createResource(() => System.Environment());

  const [size, setSize] = createSignal("…");
  const readSize = () => {
    void Window.Size()
      .then((s) => setSize(`${s.width} × ${s.height}`))
      .catch(() => setSize("n/a"));
  };

  onMount(() => {
    readSize();
    // Live size while resizing (platform event name verified in events.go).
    const offResize = Events.On("windows:WindowDidResize", () => readSize());
    onCleanup(offResize);
  });

  const osLabel = () => {
    const e = env();
    if (!e) return "…";
    return `${e.OSInfo?.Name ?? e.OS} ${e.OSInfo?.Version ?? ""}`.trim();
  };

  return (
    <div class="panel-grid">
      <Panel
        title="The OS layer — Acrylic (DWM)"
        hint="This is the base blur of the hybrid: the window was created ONCE with BackgroundTypeTranslucent + Windows.BackdropType: Acrylic in main.go, so the DWM blurs the real desktop behind the window. Where the page is not painted, you see the blurred desktop — move the window over something colourful and look at the unpainted margins. This is an OS effect, not a web effect."
      >
        <DataRow label="Backdrop" value="DWM Acrylic (OS level)" />
        <DataRow label="Set at" value="window creation (main.go) — not runtime" />
        <DataRow label="Web layer above it" value="aurora scene + glass UI" />
        <DataRow label="Window size" value={size()} />
        <Show when={env()}>
          {(e) => <DataRow label="OS" value={osLabel()} />}
        </Show>
        <DataRow
          label="Frameless"
          value={frameless() ? "yes (custom titlebar)" : "no (OS frame)"}
        />
        <p class="panel-hint">
          Requires Windows 11 build 22621+. On older Windows the effect degrades
          silently (wails falls back to an accent blur-behind, or to a plain
          background) — this page cannot fake it, it can only report it.
        </p>
      </Panel>

      <Panel
        title="Try it"
        hint="The page sits ON TOP of the acrylic. Dimming the scene strips page paint away so the OS layer is easier to see."
      >
        <div class="panel-actions">
          <button type="button" class="lg-chip" onClick={toggleScene}>
            {sceneDimmed() ? "Restore scene" : "Dim the scene"}
          </button>
          <span class="panel-note">
            {sceneDimmed()
              ? "scene dimmed — what you now see behind the glass is mostly the OS acrylic"
              : "scene visible — the aurora refracts through the in-page glass"}
          </span>
        </div>
        <ButtonRow />
      </Panel>
    </div>
  );
}

/* ---------------------------------------------------------------------- */
/* Tab 2 — "Liquid demo": the web layer showcase (kept from the old lab)   */
/* ---------------------------------------------------------------------- */

export function LiquidTab() {
  return (
    <div class="panel-grid">
      <GlassCorePanel />
      <RefractionPanel />
      <Panel
        title="What refracts what"
        hint="The OS acrylic blurs the real desktop behind the window. These panes additionally refract the in-page aurora and colour bars with web-layer backdrop-filter recipes (blur/saturation/brightness, masked gradient borders, rim refraction, chromatic fringing). Two independent glass layers, each doing its own job."
      >
        <ButtonRow />
      </Panel>
    </div>
  );
}

/* ---------------------------------------------------------------------- */
/* Tab 3 — "Controls": every button does a real thing                     */
/* ---------------------------------------------------------------------- */

export function ControlsTab() {
  const [pending, setPending] = createSignal(false);
  const [error, setError] = createSignal<string>();
  const [reply, setReply] = createSignal<string>();

  const ping = async () => {
    setPending(true);
    setError(undefined);
    setReply(undefined);
    try {
      setReply(await GreetService.Greet("UI Lab"));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setPending(false);
    }
  };

  return (
    <div class="panel-grid">
      <Panel
        title="Window & scene controls"
        hint="Every control below calls a real API or flips real page state — no simulated behaviour."
      >
        <Switch
          checked={frameless()}
          label={frameless() ? "Frameless (custom titlebar)" : "OS frame active"}
          onToggle={() => {
            setError(undefined);
            toggleFrameless().catch((err) =>
              setError(err instanceof Error ? err.message : String(err)),
            );
          }}
        />
        <div class="panel-actions">
          <button type="button" class="gbtn gbtn-secondary" onClick={toggleAurora}>
            {auroraPaused() ? "Resume aurora" : "Pause aurora drift"}
          </button>
          <button type="button" class="gbtn gbtn-secondary" onClick={toggleScene}>
            {sceneDimmed() ? "Restore scene" : "Dim scene (more desktop shows through)"}
          </button>
          <button type="button" class="gbtn gbtn-primary" onClick={replayShine}>
            Replay shine (tab pill)
          </button>
        </div>
        <p class="panel-note">
          States — frameless: {frameless() ? "on" : "off"} · aurora:{" "}
          {auroraPaused() ? "paused" : "drifting"} · scene:{" "}
          {sceneDimmed() ? "dimmed" : "visible"} · shine replays: {shineTick()}
        </p>
        <ErrorNote message={error()} />
      </Panel>

      <Panel
        title="Backend link"
        hint="Calls GreetService.Greet over the generated bindings ($Call.ByID) — the same pipeline the real remake's services will use."
      >
        <div class="panel-actions">
          <button type="button" class="btn" disabled={pending()} onClick={ping}>
            {pending() ? "Calling…" : "Ping Go backend"}
          </button>
          <Show when={reply()}>
            <span class="backend-reply">
              <span class="backend-reply-tag">from Go</span>
              {reply()}
            </span>
          </Show>
        </div>
        <ErrorNote message={error()} />
      </Panel>

      <Panel
        title="Glass button hierarchy"
        hint="Primary (filled glass) · secondary (outline glass) · danger (fringed red) · disabled. Same real actions as above."
      >
        <ButtonRow />
      </Panel>
    </div>
  );
}

/* ---------------------------------------------------------------------- */
/* Tab 4 — "About": what this mock is, honestly                            */
/* ---------------------------------------------------------------------- */

export function AboutTab(): JSX.Element {
  return (
    <div class="panel-grid">
      <Panel title="What this is">
        <p class="panel-note">
          A UI test mock for the OLX Native remake evaluation (Wails v3 +
          SolidJS) — a windowing/glass laboratory, not a product. No listings,
          login or favourites live here, and anything not implemented says so.
        </p>
        <p class="panel-hint">
          Hybrid architecture, in two sentences: the OS draws an Acrylic backdrop
          that blurs the real desktop behind the window (set once at creation in
          main.go, DWM level). On top of that, in-page content wears liquid-glass
          CSS — backdrop-filter recipes, SVG displacement refraction and masked
          gradient borders — and the active tab carries the glass treatment,
          which visibly slides between tabs.
        </p>
        <ButtonRow />
      </Panel>

      <Panel title="Honest limitations">
        <DataRow
          label="Acrylic"
          value="needs Windows 11 22621+; silently degrades otherwise"
        />
        <DataRow
          label="Creation-time only"
          value="BackgroundType/BackdropType cannot change at runtime (wails v3.1.0)"
        />
        <DataRow
          label="SVG refraction"
          value="Chromium/WebView2 feature; labeled blur-only fallback if unsupported"
        />
        <DataRow label="Anti-fake rule" value="disabled buttons and fallbacks are labeled as such" />
        <p class="panel-hint">
          The moving tab highlight is a single shared element whose position
          animates between the tabs — it is not a per-tab re-mount of separate
          highlights.
        </p>
      </Panel>

      <Panel title="Wander off">
        <p class="panel-note">
          Enough glass for one window. The other tabs hold the actual demos.
        </p>
        <div class="panel-actions">
          <button type="button" class="gbtn gbtn-secondary" onClick={() => setActiveTab("liquid")}>
            Back to the Liquid demo
          </button>
        </div>
      </Panel>
    </div>
  );
}
