package app

import (
	"olxnative/internal/persistence"
	"olxnative/internal/winbounds"
)

// minWindowSize is the smallest useful window in DIP; it also matches the
// gogpu min-size applied at startup so restored sizes stay on-screen.
const minWindowSize = 640

// restoredSize picks the initial logical window size: the persisted size
// when plausible, otherwise the given default.
func restoredSize(ws persistence.WindowState, defaultW, defaultH int) (width, height int) {
	width = defaultW
	height = defaultH
	if ws.Width >= minWindowSize && ws.Height >= minWindowSize {
		width, height = ws.Width, ws.Height
	}
	return clampSize(width, height)
}

func clampSize(w, h int) (int, int) {
	if w < minWindowSize {
		w = minWindowSize
	}
	if h < minWindowSize {
		h = minWindowSize
	}
	return w, h
}

// windowStateFromBounds maps a successful OS observation into the
// persisted schema. GetWindowPlacement reports the restored (non-maximized)
// geometry, which is exactly what must survive restarts, and a maximized
// window is recorded separately in Maximized.
func windowStateFromBounds(b winbounds.Bounds, previous persistence.WindowState) persistence.WindowState {
	next := previous
	next.PositionSet = true
	next.X = b.X
	next.Y = b.Y
	next.Width, next.Height = clampSize(b.Width, b.Height)
	next.Maximized = b.Maximized
	if b.Scale > 0 {
		next.Scale = b.Scale
	}
	return next
}
