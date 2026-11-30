package app

import (
	"path/filepath"
	"testing"

	"olxnative/internal/persistence"
	"olxnative/internal/winbounds"
)

func TestRestoredSize(t *testing.T) {
	cases := []struct {
		name  string
		ws    persistence.WindowState
		defW  int
		defH  int
		wantW int
		wantH int
	}{
		{"persisted size used", persistence.WindowState{Width: 1180, Height: 780}, 1280, 800, 1180, 780},
		{"too small falls back", persistence.WindowState{Width: 300, Height: 200}, 1180, 780, 1180, 780},
		{"zero falls back", persistence.WindowState{}, 1280, 800, 1280, 800},
		{"undersized defaults clamped", persistence.WindowState{}, 100, 100, 640, 640},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, h := restoredSize(tc.ws, tc.defW, tc.defH)
			if w != tc.wantW || h != tc.wantH {
				t.Errorf("restoredSize = %dx%d, want %dx%d", w, h, tc.wantW, tc.wantH)
			}
		})
	}
}

func TestClampSize(t *testing.T) {
	w, h := clampSize(10, 100000)
	if w != 640 || h != 100000 {
		t.Errorf("clampSize = %dx%d, want 640x100000", w, h)
	}
}

func TestWindowStateFromBounds(t *testing.T) {
	prev := persistence.WindowState{Scale: 1.5}

	got := windowStateFromBounds(winbounds.Bounds{
		X: -1920, Y: 30, Width: 1180, Height: 780,
		Maximized: true, Scale: 1.25,
	}, prev)

	if !got.PositionSet {
		t.Error("PositionSet must be true after a real reading")
	}
	if got.X != -1920 || got.Y != 30 {
		t.Errorf("position = %d,%d, want -1920,30", got.X, got.Y)
	}
	if got.Width != 1180 || got.Height != 780 {
		t.Errorf("size = %dx%d, want 1180x780", got.Width, got.Height)
	}
	if !got.Maximized {
		t.Error("Maximized must be copied")
	}
	if got.Scale != 1.25 {
		t.Errorf("Scale = %v, want 1.25", got.Scale)
	}
}

func TestWindowStateFromBoundsZeroScaleKeepsPrevious(t *testing.T) {
	prev := persistence.WindowState{Scale: 1.5}
	got := windowStateFromBounds(winbounds.Bounds{Width: 800, Height: 600}, prev)
	if got.Scale != 1.5 {
		t.Errorf("Scale = %v, want previous 1.5", got.Scale)
	}
}

func TestResolveDataDirExplicitWins(t *testing.T) {
	dir, err := ResolveDataDir("some/relative/path")
	if err != nil {
		t.Fatalf("ResolveDataDir: %v", err)
	}
	if !filepath.IsAbs(dir) || filepath.Base(dir) != "path" {
		t.Errorf("ResolveDataDir = %q, want absolute path ending in path", dir)
	}
}

func TestDefaultOptions(t *testing.T) {
	opts := DefaultOptions()
	if opts.Title == "" {
		t.Error("Title must be set")
	}
	if opts.InitialWidth == 0 || opts.InitialHeight == 0 {
		t.Error("initial window size must be set")
	}
}

func TestVersionConstants(t *testing.T) {
	if Version == "" || Stage == "" || AppName == "" {
		t.Error("version constants must be populated")
	}
}

// Compile-time check that the winbounds API surface compiles and fails
// gracefully without a matching window (this test runs on every OS).
func TestWinboundsReadWithoutWindow(t *testing.T) {
	if _, err := winbounds.Read("no-such-window-title"); err == nil {
		t.Error("expected an error from winbounds.Read without a window")
	}
}
