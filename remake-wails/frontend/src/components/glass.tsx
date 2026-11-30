import { createSignal, For, Show } from "solid-js";
import type { JSX } from "solid-js";
import Panel from "./Panel";

/**
 * "Liquid Glass" web-layer showcase — the demos for the "Liquid demo" tab.
 *
 * These cards sit ON TOP of the OS Acrylic layer (DWM blurs the real desktop
 * behind the window, set once in main.go). Everything implemented here is
 * web-layer: layered backdrop-filter recipes, SVG displacement refraction,
 * masked gradient borders and specular highlights refracting the in-page
 * aurora/colour bars — never claiming to be an OS backdrop themselves.
 */

/* --------------------------------------------------------------------- */
/* 1) Core recipe: layered backdrop-filter with switchable presets        */
/* --------------------------------------------------------------------- */

type Preset = "soft" | "deep" | "frost";

const PRESETS: { id: Preset; label: string; hint: string }[] = [
  { id: "soft", label: "Soft", hint: "blur(14px) · saturate(1.6) · brightness(1.05) · fill 3%" },
  { id: "deep", label: "Deep", hint: "blur(24px) · saturate(2.0) · brightness(1.15) · fill 8%" },
  { id: "frost", label: "Frost", hint: "blur(18px) · saturate(1.8) · brightness(1.10) · fill 6% + refraction ring" },
];

// Recipe variables consumed by styles.css (.lg-pane).
const PRESET_STYLE: Record<Preset, JSX.CSSProperties> = {
  soft: { "--lg-blur": "14px", "--lg-sat": "1.6", "--lg-bri": "1.05", "--lg-fill": "0.03" },
  deep: { "--lg-blur": "24px", "--lg-sat": "2.0", "--lg-bri": "1.15", "--lg-fill": "0.08" },
  frost: { "--lg-blur": "18px", "--lg-sat": "1.8", "--lg-bri": "1.10", "--lg-fill": "0.06" },
};

export function GlassCorePanel() {
  const [preset, setPreset] = createSignal<Preset>("deep");

  return (
    <Panel
      title="Liquid glass — core recipe"
      hint="The pane refracts the moving colour bars behind it: backdrop-filter does the blur/saturation, while a specular highlight, a masked light border and inset edge rings do the 'liquid' part. The pane's backdrop-filter targets the in-page stage; the desktop blur is the separate OS acrylic layer."
    >
      <div class="lg-stage">
        <div class="lg-target" aria-hidden="true">
          <div class="lg-bars">
            <span /><span /><span /><span /><span /><span />
          </div>
        </div>
        <div
          class="lg-pane"
          classList={{ "lg-frost-ring": preset() === "frost" }}
          style={PRESET_STYLE[preset()]}
        >
          <span class="lg-pane-label">glass</span>
        </div>
      </div>
      <div class="lg-presets" role="group" aria-label="Glass presets">
        <For each={PRESETS}>
          {(p) => (
            <button
              type="button"
              class="lg-chip"
              classList={{ "is-active": preset() === p.id }}
              onClick={() => setPreset(p.id)}
            >
              {p.label}
            </button>
          )}
        </For>
      </div>
      <p class="panel-note">{PRESETS.find((p) => p.id === preset())!.hint}</p>
    </Panel>
  );
}

/* --------------------------------------------------------------------- */
/* 2) Real SVG refraction: feTurbulence + feDisplacementMap on the        */
/*    backdrop via backdrop-filter: url(#liquid), feature-detected.       */
/* --------------------------------------------------------------------- */

export function RefractionPanel() {
  // Chromium (WebView2) claims support for SVG reference filters in
  // backdrop-filter; verified visually with feDisplacementMap in the dev
  // preview. If a future WebView2 regresses, degrade to a labeled fallback.
  const supported = CSS.supports("backdrop-filter", "url(#liquid)");
  const [active, setActive] = createSignal(true);

  const enabled = () => supported && active();

  return (
    <Panel
      title="Liquid glass — SVG refraction"
      hint="An inline SVG filter (feTurbulence → feDisplacementMap) bends the backdrop at the rim, faked nowhere: the browser displaces the actual pixels behind the pane. Feature-detected via CSS.supports, with a labeled fallback variant when unsupported."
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
          <span class="lg-pane-label">
            {enabled() ? "refracted" : "fallback"}
          </span>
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
          {supported ? (active() ? "SVG filter on" : "SVG filter off") : "not supported here"}
        </button>
        <span class="panel-note mono">
          backdrop-filter: url(#liquid)
        </span>
      </div>
      <Show when={!supported}>
        <p class="panel-note">
          This WebView2 build rejected the SVG reference filter — showing the
          blur-only fallback instead of pretending it refracts.
        </p>
      </Show>
    </Panel>
  );
}

