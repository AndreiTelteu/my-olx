// Package persistence defines and stores the durable "workspace" document
// for OLX Native.
//
// The workspace is a single versioned JSON file that must survive
// application restarts. It currently carries:
//
//   - the OS window geometry (position, size, maximized state, DPI scale)
//   - the open tabs, their navigation history and per-tab scroll position
//   - the width the user gave the tab sidebar
//
// Tab state is persisted in the same document as window state by design
// (ADR-004): one atomic write restores the exact workspace the user left,
// and it avoids two files racing each other during shutdown.
//
// Stage 1 wrote only window state. Stage 4a fills the tab list: kinds
// "search"/"listing" (browsable OLX tabs) and the fixed singleton tabs
// "favorites"/"account". The schema is intentionally small and every
// field is written by Save, so old readers can safely ignore unknown
// fields and new readers can migrate older versions.
package persistence

// CurrentVersion is the schema version produced by this build.
//
// v1: window state only (stage 1).
// v2: adds TabState.Query, the originating search of a browsable tab
// (stage 4a). Restoring a tab honestly needs the exact query: reversing
// the q-<slug> URL back to text would lose diacritics and punctuation.
// v3: adds Workspace.SidebarWidth, the user-resized tab sidebar.
const CurrentVersion = 3

// Workspace is the root document persisted to workspace.json.
type Workspace struct {
	// Version is the schema version of this document.
	Version int `json:"version"`
	// Window is the persisted OS window geometry.
	Window WindowState `json:"window"`
	// Tabs are the open tabs, in display order.
	Tabs []TabState `json:"tabs"`
	// ActiveTab identifies the selected tab by its ID; empty when no tabs.
	ActiveTab string `json:"active_tab,omitempty"`
	// SidebarWidth is the tab sidebar width in DIP; 0 means the user kept
	// the default. Added in schema v3.
	SidebarWidth int `json:"sidebar_width,omitempty"`
	// SavedAt is the wall-clock time of the last successful save.
	SavedAt string `json:"saved_at,omitempty"`
}

// WindowState describes the main application window on screen.
//
// Width/Height are logical (DIP) sizes and X/Y are logical screen
// coordinates, measured with the DPI scale recorded in Scale. Physical
// pixels are derived at restore time as value * Scale, which keeps the
// document readable and stable across DPI changes.
type WindowState struct {
	// PositionSet is false until the first save that observed a real
	// window position; without it the window uses the OS default.
	PositionSet bool `json:"position_set,omitempty"`
	// X and Y are the window's top-left corner in DIP.
	X int `json:"x,omitempty"`
	Y int `json:"y,omitempty"`
	// Width and Height are the client size in DIP.
	Width  int `json:"width"`
	Height int `json:"height"`
	// Maximized is true when the window was maximized at last save.
	Maximized bool `json:"maximized,omitempty"`
	// Scale is the display DPI scale (96 DPI = 1.0) observed at save.
	Scale float64 `json:"scale,omitempty"`
}

// TabState is the durable state of one application tab.
//
// History holds OLX URLs (absolute, https-only) from oldest to newest,
// HistoryIndex points at the current entry, and Scroll is the content
// scroll offset in DIP. For browsable tabs (kind "search"/"listing")
// Query carries the exact originating search of the current page, so a
// restored tab can re-fetch it without guessing from the URL slug.
// The fixed singleton tabs ("favorites"/"account") carry no history.
type TabState struct {
	// ID is a stable identifier for this tab (ULID-style string).
	ID string `json:"id"`
	// Kind is the tab type: "search", "listing", "favorites", "account".
	Kind string `json:"kind"`
	// Title is the human-readable tab title shown in the tab strip.
	Title string `json:"title"`
	// History is the navigation history for this tab.
	History []string `json:"history,omitempty"`
	// HistoryIndex is the current position within History.
	HistoryIndex int `json:"history_index"`
	// Scroll is the vertical scroll offset of the tab content, in DIP.
	Scroll float64 `json:"scroll,omitempty"`
	// Query is the exact originating search of the current page for
	// browsable tabs; nil for the fixed tabs and for tabs saved by
	// schema v1. Added in schema v2.
	Query *QueryState `json:"query,omitempty"`
}

// QueryState is the durable form of one OLX search query. It mirrors
// the fields the scraping layer needs to rebuild and re-fetch the exact
// result page; it carries no UI state.
type QueryState struct {
	// Text is the free-text query, as typed by the user.
	Text string `json:"text,omitempty"`
	// CategoryID is the OLX category identifier; empty for the root.
	CategoryID string `json:"category,omitempty"`
	// Page is the 1-based result page number.
	Page int `json:"page,omitempty"`
	// Filters are the public filter key/value pairs of the query.
	Filters map[string][]string `json:"filters,omitempty"`
}

// NewWorkspace returns a Workspace with defaults for a first launch.
func NewWorkspace() Workspace {
	return Workspace{
		Version: CurrentVersion,
		Window:  WindowState{Width: 1180, Height: 780},
		Tabs:    []TabState{},
	}
}
