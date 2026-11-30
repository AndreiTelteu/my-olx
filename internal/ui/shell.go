package ui

import (
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
)

// BuildInfo carries the facts the shell displays about itself. It is
// supplied by internal/app; the UI never hard-codes build facts.
type BuildInfo struct {
	Version string
	Stage   string
	DataDir string
}

// ShellOptions configures the tab workspace: the tabs restored from
// the workspace document and the persistence mirror callback.
type ShellOptions struct {
	// Restore are the browsable tabs persisted at the last exit.
	Restore []TabRestore
	// ActiveTab is the persisted active tab ID ("" = first tab).
	ActiveTab string
	// OnTabsChanged receives the persistence mirror on every change;
	// internal/app keeps the latest snapshot for the save at exit.
	OnTabsChanged func(TabsSnapshot)
}

// BuildShell returns the root widget of the application.
//
// Stage 4a replaces the fixed three-screen switcher with the native
// tab workspace: a vertical rail of openable/closeable browsable tabs
// (search/listing) with the fixed Favorite/Cont rows pinned at the
// bottom, per-tab content hosting and the browser-like gestures on
// result cards. The glass redesign (DESIGN.md) renders the rail as
// translucent glass over the transparent window.
func BuildShell(th Theme, info BuildInfo, w Wiring, opts ShellOptions) widget.Widget {
	_, root := buildShell(th, info, w, opts)
	return root
}

// buildShell constructs the shell and also returns the tab hub, which
// the offline screenshot harness drives directly.
func buildShell(th Theme, info BuildInfo, w Wiring, opts ShellOptions) (*tabHub, widget.Widget) {
	setPaintTheme(th)
	hub := newTabHub(th, info, w, opts.OnTabsChanged)
	hub.setup(opts.Restore, opts.ActiveTab)
	hub.activateInitial()

	rail := newSidebarWidget(hub)
	host := newContentHost(hub)
	// New tabs created after construction must be linked into the
	// host's parent chain (upward dirty propagation, ADR-028).
	hub.onNewTab = host.adopt

	// Glass layout (DESIGN.md "Glass"): the rail holds the tab rows
	// vertically, with the fixed Favorite/Cont rows pinned at its bottom;
	// the content panel fills the rest. Nothing paints an opaque window
	// background — the root clear is transparent and both surfaces paint
	// their own translucent glass fills, so the desktop shows through.
	shell := primitives.HBox(
		rail,
		primitives.Expanded(host),
	)

	// The root wrapper routes the app-level keyboard shortcuts
	// (Ctrl+T, Ctrl+W, Alt+Left/Right — stage 4b) to the tab hub; the
	// Ctrl+Tab cycle stays a documented framework limitation.
	return hub, newShortcutHost(shell, hub)
}
