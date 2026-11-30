// Package winbounds reads and adjusts the OS-level geometry of the main
// application window. It exists because the gogpu v0.56.0 public API can
// set the window position only indirectly and cannot read it back at all
// (ADR-004), while OLX Native must persist and restore window position,
// size and maximized state across restarts.
//
// This is the only package allowed to call Win32 window APIs; keep all
// future OS-specific window logic here. The non-Windows build provides a
// stub so the rest of the codebase stays platform-independent.
package winbounds

import "errors"

// Bounds is the observed geometry of the main window in logical (DIP)
// units, describing the *restored* (non-maximized) geometry.
type Bounds struct {
	// X and Y are the window's top-left corner in DIP, relative to the
	// virtual screen origin.
	X, Y int
	// Width and Height are the restored client size in DIP.
	Width, Height int
	// Maximized is true when the window is currently maximized.
	Maximized bool
	// Scale is the DPI scale of the window (96 DPI = 1.0).
	Scale float64
}

// ErrWindowNotFound is returned when no visible window with the expected
// title belongs to this process.
var ErrWindowNotFound = errors.New("winbounds: main window not found")

// Rect is an axis-aligned rectangle in logical (DIP) screen
// coordinates, relative to the virtual screen origin.
type Rect struct {
	X, Y, W, H int
}

// Monitor describes one display's usable area (its work area, i.e.
// without the taskbar).
type Monitor struct {
	Work Rect
	// Primary is true for the system's main display.
	Primary bool
}

// minVisible is how much of the window must intersect a monitor work
// area for its position to be considered usable: the title bar plus a
// usable slice of the client area.
var (
	minVisibleW = 120
	minVisibleH = 48
)

// ClampPosition returns a position for a window of size w x h so that
// at least minVisible x minVisible of it intersects the union of the
// given monitors. It is a pure function (tested without OS access):
//
//   - the original position is kept when already usable;
//   - otherwise it is shifted minimally along one axis at a time so
//     the required slice is inside the nearest monitor;
//   - as a last resort it is placed at the primary monitor's top-left
//     work-area corner.
//
// A saved window can therefore never reopen completely off-screen, no
// matter how the monitor layout changed since the last run.
func ClampPosition(x, y, w, h int, monitors []Monitor) (int, int) {
	usable := func(px, py int) bool {
		for _, m := range monitors {
			ix := overlap(px, px+w, m.Work.X, m.Work.X+m.Work.W)
			iy := overlap(py, py+h, m.Work.Y, m.Work.Y+m.Work.H)
			if ix >= minVisibleW && iy >= minVisibleH {
				return true
			}
		}
		return false
	}
	if usable(x, y) || len(monitors) == 0 || w <= 0 || h <= 0 {
		return x, y
	}

	// Try each monitor: clamp so the visible slice fits inside it.
	for _, m := range monitors {
		nx, ny := clampToWork(x, y, w, h, m)
		if usable(nx, ny) {
			return nx, ny
		}
	}

	// Fallback: primary monitor's work-area top-left (with a small
	// margin), or the first monitor if none is marked primary.
	for _, m := range monitors {
		if m.Primary {
			return m.Work.X + 8, m.Work.Y + 8
		}
	}
	return monitors[0].Work.X + 8, monitors[0].Work.Y + 8
}

// clampToWork shifts (x, y) minimally so that the window's visible
// slice required by minVisible fits inside m's work area.
func clampToWork(x, y, w, h int, m Monitor) (int, int) {
	nx, ny := x, y
	// horizontal: keep at least minVisibleW inside the work area
	leftLimit := m.Work.X - (w - minVisibleW)       // right edge at work right
	rightLimit := m.Work.X + m.Work.W - minVisibleW // left edge inside
	if nx < leftLimit {
		nx = leftLimit
	}
	if nx > rightLimit {
		nx = rightLimit
	}
	// vertical
	topLimit := m.Work.Y - (h - minVisibleH)
	bottomLimit := m.Work.Y + m.Work.H - minVisibleH
	if ny < topLimit {
		ny = topLimit
	}
	if ny > bottomLimit {
		ny = bottomLimit
	}
	return nx, ny
}

// overlap returns the size of the intersection of [a1,a2) and [b1,b2).
func overlap(a1, a2, b1, b2 int) int {
	if a2 < b1 || b2 < a1 {
		return 0
	}
	lo, hi := a1, a2
	if b1 > lo {
		lo = b1
	}
	if b2 < hi {
		hi = b2
	}
	return hi - lo
}
