package ui

import (
	"github.com/gogpu/ui/event"

	"olxnative/internal/olx/models"
)

// Card gesture decisions for result rows and the detail view. The
// classification and hit-testing are pure functions so the browser-like
// gestures (right-click menu, middle-click, Ctrl+click) are testable
// without a window (stage-4a requirement).
//
// Capability notes verified against gogpu/ui v0.1.55 + gogpu v0.56.0:
//   - the Win32 platform delivers WM_RBUTTON*/WM_MBUTTON* as pointer
//     events and the event bridge maps them to event.ButtonRight /
//     event.ButtonMiddle with Ctrl carried in the Modifiers bitmask;
//   - gogpu/ui's listview consumes left-button presses only, so a
//     wrapping widget sees right/middle presses (and can intercept
//     Ctrl+left before the list's own click handling);
//   - core/menu ContextMenu.Show positions via the window overlay
//     manager in window coordinates, clamped to the viewport;
//   - the system clipboard is reachable through widget.ClipboardWrite
//     (registered by the desktop layer at startup).

// cardGesture is the action decided for one press on a result card.
type cardGesture int

const (
	// cardNone: the press is an ordinary interaction; let it through.
	cardNone cardGesture = iota
	// cardNewTabForeground: Ctrl+click — open the card in a new tab
	// and select it.
	cardNewTabForeground
	// cardOpenBackground: middle-click — open the card in a new tab
	// without changing the selection.
	cardOpenBackground
	// cardContextMenu: right-click — open the card's context menu
	// (Deschide în tab nou / Deschide în fundal / Copiază linkul).
	cardContextMenu
)

// classifyCardGesture maps one mouse press to its card action. Only
// presses are classified; modifiers follow the Windows convention
// (Ctrl+click opens a link).
func classifyCardGesture(btn event.Button, mods event.Modifiers) cardGesture {
	switch {
	case btn == event.ButtonRight:
		return cardContextMenu
	case btn == event.ButtonMiddle:
		return cardOpenBackground
	case btn == event.ButtonLeft && mods.IsCtrl():
		return cardNewTabForeground
	default:
		return cardNone
	}
}

// cardIndexAt resolves the result row under a press. localY is the
// press position in the list wrapper's coordinates; scrollY is the
// list's current scroll offset (the wrapper sits outside the scroll
// transform); rowHeight is the fixed result row height. Returns -1
// when the press is not on a row (header area, below the last row).
func cardIndexAt(localY, scrollY, rowHeight float32, count int) int {
	if rowHeight <= 0 || count <= 0 {
		return -1
	}
	contentY := localY + scrollY
	if contentY < 0 {
		return -1
	}
	idx := int(contentY / rowHeight)
	if idx >= count {
		return -1
	}
	return idx
}

// contextAction enumerates the entries of a card's context menu.
type contextAction int

const (
	ctxActionOpenForeground contextAction = iota
	ctxActionOpenBackground
	ctxActionCopyLink
)

// contextTarget is the page object a card gesture acts on: the result
// card's listing, or the currently open detail page.
type contextTarget struct {
	// URL is the target's olx.ro page URL (also what "Copiază linkul"
	// writes to the clipboard).
	URL string
	// Summary is the card's listing summary; nil when the target is
	// the currently open detail page (which cannot "open itself in a
	// new tab", so only the copy action is offered honestly).
	Summary *models.ListingSummary
}

// contextMenuItems lists the actions a context menu offers for target.
// A result card offers all three; an open detail page offers only the
// link copy, because "open in a new tab" for the page already on
// screen would be a fake gesture.
func contextMenuItems(target contextTarget) []contextAction {
	if target.Summary == nil {
		return []contextAction{ctxActionCopyLink}
	}
	return []contextAction{ctxActionOpenForeground, ctxActionOpenBackground, ctxActionCopyLink}
}

// contextActionLabel is the Romanian menu label of one action.
func contextActionLabel(a contextAction) string {
	switch a {
	case ctxActionOpenForeground:
		return "Deschide în tab nou"
	case ctxActionOpenBackground:
		return "Deschide în fundal"
	default:
		return "Copiază linkul"
	}
}
