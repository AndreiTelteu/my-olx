package appcore

import "sync"

// Bounds of the user-resizable tab sidebar, in DIP. The frontend enforces
// the same ones while dragging (components/SidebarResizer.tsx).
const (
	MinSidebarWidth = 160
	MaxSidebarWidth = 420
)

// Layout holds the user's interface sizes until the save at exit. It is
// safe for concurrent use.
type Layout struct {
	mu           sync.Mutex
	sidebarWidth int
}

// NewLayout seeds the layout from the persisted workspace.
func NewLayout(sidebarWidth int) *Layout {
	l := &Layout{}
	l.SetSidebarWidth(sidebarWidth)
	return l
}

// SidebarWidth is the chosen sidebar width; 0 means the default.
func (l *Layout) SidebarWidth() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sidebarWidth
}

// SetSidebarWidth records a width, kept within bounds. Zero or less
// returns to the default.
func (l *Layout) SetSidebarWidth(width int) {
	if width <= 0 {
		width = 0
	} else {
		width = min(max(width, MinSidebarWidth), MaxSidebarWidth)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sidebarWidth = width
}
