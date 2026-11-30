import { createEffect } from "solid-js";
import Titlebar from "./components/Titlebar";
import TabShell from "./components/tabs";
import {
  AcrylicTab,
  AboutTab,
  ControlsTab,
  LiquidTab,
} from "./components/panels";
import { auroraPaused, sceneDimmed } from "./state";

/**
 * The inline SVG refraction filter used by the "SVG refraction" card in the
 * Liquid demo tab. It displaces the backdrop with low-frequency noise, which
 * is what reads as "liquid" bending at the rim of the glass pane. Referenced
 * from CSS as `backdrop-filter: url(#liquid)`.
 */
const LiquidFilter = () => (
  <svg class="lg-defs" aria-hidden="true">
    <filter
      id="liquid"
      x="-20%"
      y="-20%"
      width="140%"
      height="140%"
      color-interpolation-filters="sRGB"
    >
      <feTurbulence
        type="fractalNoise"
        baseFrequency="0.009 0.014"
        numOctaves="2"
        seed="7"
        result="noise"
      />
      <feGaussianBlur in="noise" stdDeviation="2" result="soft" />
      <feDisplacementMap
        in="SourceGraphic"
        in2="soft"
        scale="34"
        xChannelSelector="R"
        yChannelSelector="G"
      />
    </filter>
  </svg>
);

export default function App() {
  // Page-state signals drive document-level classes (scene dim, aurora pause).
  createEffect(() =>
    document.documentElement.classList.toggle("lg-motion-paused", auroraPaused()),
  );
  createEffect(() =>
    document.documentElement.classList.toggle("lg-scene-dimmed", sceneDimmed()),
  );

  return (
    <>
      {/* The inline filter definition must live in the document for
          backdrop-filter: url(#liquid) to resolve. */}
      <LiquidFilter />

      {/* Decorative in-page scene: the aurora is the refraction target of the
          in-page glass. It sits ABOVE the OS Acrylic layer — DWM has already
          blurred the real desktop behind the window; these blobs paint over
          it with semi-transparent layers. */}
      <div class="scene" aria-hidden="true">
        <div class="blob blob-teal" />
        <div class="blob blob-violet" />
        <div class="blob blob-blue" />
      </div>
      <div class="grid-overlay" aria-hidden="true" />
      <div class="noise-overlay" aria-hidden="true" />

      <div class="app">
        <Titlebar />

        {/* Glass tab bar with the single moving liquid-glass pill; the active
            tab wears the glass treatment, which visibly slides between tabs. */}
        <TabShell
          panels={{
            acrylic: <AcrylicTab />,
            liquid: <LiquidTab />,
            controls: <ControlsTab />,
            about: <AboutTab />,
          }}
        />

        <footer class="content-footer">
        <span>
          Hybrid honesty: the base blur of the REAL desktop behind this window is
          OS-level DWM Acrylic (set once at creation in main.go, needs Windows 11
          22621+ — silently degrades on older builds). Every liquid-glass effect
          on this page sits on top of it and refracts in-page content only.
        </span>
        <span class="content-footer-meta">
          wails v3.1.0 · solid-js · every control in the Controls tab calls a
          real window/service API
        </span>
        </footer>
      </div>
    </>
  );
}
