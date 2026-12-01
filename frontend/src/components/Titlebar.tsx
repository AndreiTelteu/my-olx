import { Show, createResource, createSignal, onCleanup, onMount } from "solid-js";
import { Events, Window } from "@wailsio/runtime";
import { AppService } from "../../bindings/olxnative/cmd/olx-native";
import Icon from "./icons";

/**
 * Custom frameless-window titlebar (the OS chrome is disabled in main.go).
 *
 * The whole bar is a drag region via the CSS variable
 * `--wails-draggable: drag` (set on .titlebar in styles.css); every
 * interactive child overrides it with the .no-drag class
 * (`--wails-draggable: no-drag`), which is what @wailsio/runtime's drag
 * handler checks (dist/drag.js:99 in v3.1.0).
 *
 * Minimise / ToggleMaximise / Close call the real window API. Any
 * rejection surfaces as a transient toast in the titlebar area — never
 * silently ignored, never faked.
 */
interface TitlebarProps {
  onNewTab?: () => void;
}
export default function Titlebar(props: TitlebarProps) {
  const [maximised, setMaximised] = createSignal(false);

  onMount(() => {
    // Sync the max/restore glyph with the real window state, then keep it
    // in sync with the platform events wails emits on WM_SIZE (verified
    // event names in pkg/events/events.go of v3.1.0).
    Window.IsMaximised().then(setMaximised).catch(() => {});
    const offMax = Events.On("windows:WindowMaximise", () => setMaximised(true));
    const offUnmax = Events.On("windows:WindowUnMaximise", () => setMaximised(false));
    onCleanup(() => {
      offMax();
      offUnmax();
    });
  });

  const [info] = createResource(() => AppService.AppInfo());

  // Surface window-control rejections as a transient toast.
  const [error, setError] = createSignal<string>();
  let errorTimer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(errorTimer));

  const report = (action: string, err: unknown) => {
    console.error(`${action} a eșuat`, err);
    setError(
      `${action} a eșuat: ${err instanceof Error ? err.message : String(err)}`,
    );
    clearTimeout(errorTimer);
    errorTimer = setTimeout(() => setError(), 4000);
  };

  const minimise = () => Window.Minimise().catch((err) => report("Minimizare", err));
  const toggleMax = () =>
    Window.ToggleMaximise().catch((err) => report("Maximizare/restaurare", err));
  const close = () => Window.Close().catch((err) => report("Închidere", err));

  return (
    <header class="titlebar" role="banner">
      <div class="titlebar-brand">
        <div class="titlebar-mark" aria-hidden="true">
          OLX
        </div>
        <span class="titlebar-title">OLX Native</span>
        <span class="titlebar-tag" title="Binarul Wails (migrarea ADR-012, faza M1) rulează în paralel cu binarul gogpu">
          migrare M4
        </span>
        <Show when={info()}>
          {(i) => (
            <span class="titlebar-version">v{i().version}</span>
          )}
        </Show>
        <Show when={props.onNewTab}>
          <button type="button" class="btn btn-sm no-drag titlebar-new" onClick={() => props.onNewTab?.()}>
            <Icon name="plus" size={16} />
            Tab nou
          </button>
        </Show>
      </div>

      <div class="titlebar-controls">
        <button
          type="button"
          class="wbtn no-drag"
          title="Minimizează"
          aria-label="Minimizează fereastra"
          onClick={minimise}
        >
          <svg viewBox="0 0 10 10" aria-hidden="true">
            <path d="M0.5 5.5 H9.5" />
          </svg>
        </button>
        <button
          type="button"
          class="wbtn no-drag"
          title={maximised() ? "Restaurează" : "Maximizează"}
          aria-label={maximised() ? "Restaurează fereastra" : "Maximizează fereastra"}
          onClick={toggleMax}
        >
          {maximised() ? (
            <svg viewBox="0 0 10 10" aria-hidden="true">
              <rect x="0.5" y="2.5" width="6" height="6" rx="1" />
              <path d="M2.5 2.5 V1.5 H8.5 V7.5 H7.5" fill="none" />
            </svg>
          ) : (
            <svg viewBox="0 0 10 10" aria-hidden="true">
              <rect x="0.5" y="0.5" width="9" height="9" rx="1.5" />
            </svg>
          )}
        </button>
        <button
          type="button"
          class="wbtn wbtn-close no-drag"
          title="Închide"
          aria-label="Închide fereastra"
          onClick={close}
        >
          <svg viewBox="0 0 10 10" aria-hidden="true">
            <path d="M0.7 0.7 L9.3 9.3 M9.3 0.7 L0.7 9.3" />
          </svg>
        </button>
      </div>
      <Show when={error()}>
        <div class="titlebar-toast toast glass" data-kind="error" role="alert">
          <Icon name="alert" size={16} />
          <span class="toast-text">{error()}</span>
        </div>
      </Show>
    </header>
  );
}
