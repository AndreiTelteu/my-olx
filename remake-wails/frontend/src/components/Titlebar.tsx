import { Show, createSignal, onCleanup, onMount } from "solid-js";
import { Events, Window } from "@wailsio/runtime";

/**
 * Custom frameless-window titlebar (the OS chrome is disabled in main.go).
 *
 * The whole bar is a drag region via the CSS variable
 * `--wails-draggable: drag` (set on .titlebar in styles.css); every
 * interactive child overrides it with the .no-drag class
 * (`--wails-draggable: no-drag`), which is what @wailsio/runtime's drag
 * handler checks (dist/drag.js:99 in v3.1.0).
 */
export default function Titlebar() {
  const [maximised, setMaximised] = createSignal(false);

  onMount(() => {
    // Sync the max/restore glyph with the real window state, then keep it in
    // sync with the platform events wails emits on WM_SIZE (verified event
    // names in pkg/events/events.go).
    Window.IsMaximised().then(setMaximised).catch(() => {});
    const offMax = Events.On("windows:WindowMaximise", () => setMaximised(true));
    const offUnmax = Events.On("windows:WindowUnMaximise", () => setMaximised(false));
    onCleanup(() => {
      offMax();
      offUnmax();
    });
  });

  // Surface window-control rejections as a transient toast in the titlebar
  // area, the same way the lab panels surface service errors.
  const [error, setError] = createSignal<string>();
  let errorTimer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(errorTimer));

  const report = (action: string, err: unknown) => {
    console.error(`${action} failed`, err);
    setError(
      `${action} failed: ${err instanceof Error ? err.message : String(err)}`,
    );
    clearTimeout(errorTimer);
    errorTimer = setTimeout(() => setError(), 4000);
  };

  const minimise = () => Window.Minimise().catch((err) => report("Minimise", err));
  const toggleMax = () =>
    Window.ToggleMaximise().catch((err) => report("Maximize/restore", err));
  const close = () => Window.Close().catch((err) => report("Close", err));

  return (
    <header class="titlebar" role="banner">
      <div class="titlebar-brand">
        <div class="titlebar-mark" aria-hidden="true">
          OLX
        </div>
        <span class="titlebar-title">OLX Native — Remake UI Lab</span>
        <span class="titlebar-tag" title="Visual / windowing test mock, not a product">
          mock
        </span>
      </div>

      <div class="titlebar-controls">
        <button
          class="wbtn no-drag"
          title="Minimize"
          aria-label="Minimize window"
          onClick={minimise}
        >
          <svg viewBox="0 0 10 10" aria-hidden="true">
            <path d="M0.5 5.5 H9.5" />
          </svg>
        </button>
        <button
          class="wbtn no-drag"
          title={maximised() ? "Restore" : "Maximize"}
          aria-label={maximised() ? "Restore window" : "Maximize window"}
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
          class="wbtn wbtn-close no-drag"
          title="Close"
          aria-label="Close window"
          onClick={close}
        >
          <svg viewBox="0 0 10 10" aria-hidden="true">
            <path d="M0.7 0.7 L9.3 9.3 M9.3 0.7 L0.7 9.3" />
          </svg>
        </button>
      </div>
      <Show when={error()}>
        <div class="titlebar-toast" role="alert">
          {error()}
        </div>
      </Show>
    </header>
  );
}
