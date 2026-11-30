package ui

// Keyboard shortcuts (stage 4b).
//
// Capability evidence (gogpu/ui v0.1.55 + gogpu v0.54.1):
//
//   - the platform bridge translates every WM_KEYDOWN into
//     event.KeyEvent and dispatches it to the window; unconsumed key
//     events reach the root widget (app/window.go HandleEvent →
//     w.root.Event), and Box broadcasts non-mouse events to children,
//     so a root-level interceptor sees what nothing below consumed.
//   - the stock textfield consumes only its editing keys; Ctrl+T,
//     Ctrl+W and Alt+Left/Right fall through it (Rune==0 →
//     handleCharInput returns false, verified in
//     core/textfield/event.go).
//   - Ctrl+Tab / Ctrl+Shift+Tab are NOT implementable in v0.1.55: the
//     focus manager consumes every Tab press for traversal before the
//     widget tree sees it (internal/focus/manager.go
//     HandleKeyEvent → handleTab, no modifier distinction), and the
//     public API offers no window-level shortcut registration
//     (Window.FocusManager returns an internal-package manager whose
//     shortcut types cannot be constructed outside the module). The
//     only escape hatch (widget.KeyGrabber) requires the *focused*
//     widget to implement it; the stock textfield does not. Reported
//     honestly instead of faked.
//   - focus.Manager.RegisterShortcut is public but disconnected from
//     the window's own manager (app/window.go creates
//     internal/focus.New directly), so it cannot be used either.

import (
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

// appShortcut is the tab-level action of one key press.
type appShortcut int

const (
	shortcutNone appShortcut = iota
	// shortcutNewTab: Ctrl+T — new search tab.
	shortcutNewTab
	// shortcutCloseTab: Ctrl+W — close the active tab.
	shortcutCloseTab
	// shortcutBack: Alt+Left — the active tab's back history.
	shortcutBack
	// shortcutForward: Alt+Right — the active tab's forward history.
	shortcutForward
)

// classifyAppShortcut maps one key press to its action. Only presses
// count (repeats would spam tabs; releases are irrelevant). Tab
// combinations return none — see the package capability notes.
func classifyAppShortcut(e *event.KeyEvent) appShortcut {
	if e == nil || e.KeyType != event.KeyPress {
		return shortcutNone
	}
	mods := e.Modifiers()
	switch {
	case mods.IsCtrl() && !mods.IsShift() && !mods.IsAlt() && e.Key == event.KeyT:
		return shortcutNewTab
	case mods.IsCtrl() && !mods.IsShift() && !mods.IsAlt() && e.Key == event.KeyW:
		return shortcutCloseTab
	case mods.IsAlt() && !mods.IsCtrl() && !mods.IsShift() && e.Key == event.KeyLeft:
		return shortcutBack
	case mods.IsAlt() && !mods.IsCtrl() && !mods.IsShift() && e.Key == event.KeyRight:
		return shortcutForward
	default:
		return shortcutNone
	}
}

// shortcutHost is the root wrapper that routes app-level shortcuts to
// the tab hub. Everything else passes through to the wrapped shell.
type shortcutHost struct {
	widget.WidgetBase
	child widget.Widget
	hub   *tabHub
}

// newShortcutHost wraps the shell root for shortcut interception.
func newShortcutHost(child widget.Widget, hub *tabHub) *shortcutHost {
	h := &shortcutHost{child: child, hub: hub}
	h.SetVisible(true)
	h.SetEnabled(true)
	if ps, ok := child.(interface{ SetParent(widget.Widget) }); ok {
		ps.SetParent(h)
	}
	return h
}

func (h *shortcutHost) Layout(ctx widget.Context, constraints geometry.Constraints) geometry.Size {
	size := constraints.Constrain(geometry.Sz(constraints.MaxWidth, constraints.MaxHeight))
	widget.LayoutChild(h.child, ctx, geometry.Tight(size))
	if setter, ok := h.child.(interface{ SetBounds(geometry.Rect) }); ok {
		setter.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
	}
	// The host must carry its own bounds too: Layout only returns the
	// preferred size, and a root wrapper without bounds never draws
	// (empty-bounds early return) when the window layer does not set
	// them explicitly.
	h.SetBounds(geometry.NewRect(0, 0, size.Width, size.Height))
	return size
}

func (h *shortcutHost) Draw(ctx widget.Context, canvas widget.Canvas) {
	bounds := h.Bounds()
	if bounds.IsEmpty() {
		return
	}
	canvas.PushTransform(bounds.Min)
	widget.StampScreenOrigin(h.child, canvas)
	h.child.Draw(ctx, canvas)
	canvas.PopTransform()
}

func (h *shortcutHost) Event(ctx widget.Context, e event.Event) bool {
	if ke, ok := e.(*event.KeyEvent); ok {
		switch classifyAppShortcut(ke) {
		case shortcutNewTab:
			h.hub.openNewSearchTab(true)
			return true
		case shortcutCloseTab:
			h.hub.closeSelected()
			return true
		case shortcutBack:
			if pv := h.hub.activePageView(); pv != nil {
				pv.goBack()
			}
			return true
		case shortcutForward:
			if pv := h.hub.activePageView(); pv != nil {
				pv.goForward()
			}
			return true
		default:
			// nothing here: Ctrl+Tab stays a documented limitation
		}
	}
	return h.child.Event(ctx, e)
}

func (h *shortcutHost) Children() []widget.Widget {
	return []widget.Widget{h.child}
}
