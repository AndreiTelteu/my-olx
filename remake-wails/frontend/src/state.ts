import { createSignal } from "solid-js";

/**
 * App-wide UI state for the tabbed hybrid mock.
 *
 * The window itself is created once in main.go with fixed options (frameless +
 * translucent background + DWM Acrylic backdrop) — none of that is runtime
 * state. Everything below is real, observable page/window state.
 */

export type TabId = "acrylic" | "liquid" | "controls" | "about";

/** Active tab of the glass tab bar (the liquid pill wears this tab). */
export const [activeTab, setActiveTab] = createSignal<TabId>("acrylic");

/** Incremented to replay the one-shot shine sweep on the moving glass pill. */
export const [shineTick, setShineTick] = createSignal(0);

/** Aurora drift paused (blob animations frozen). */
export const [auroraPaused, setAuroraPaused] = createSignal(false);

/** Scene layer dimmed → less page paint, more OS acrylic/desktop shows through. */
export const [sceneDimmed, setSceneDimmed] = createSignal(false);

/** Whether the OS window frame is currently off (custom titlebar is the chrome). */
export const [frameless, setFrameless] = createSignal(true);
