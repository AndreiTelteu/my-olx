package app

import (
	"os"
	"path/filepath"
)

// Options configure one application run. The zero value is invalid; use
// DefaultOptions.
type Options struct {
	// Title is the window title; winbounds matches the main window by it,
	// so it must stay stable.
	Title string
	// DataDir is the directory holding workspace.json.
	DataDir string
	// InitialWidth/InitialHeight are the logical window size used when no
	// persisted size exists yet.
	InitialWidth  int
	InitialHeight int
}

// DefaultOptions returns the options for a normal launch.
func DefaultOptions() Options {
	return Options{
		Title:         AppName,
		DataDir:       "",
		InitialWidth:  1180,
		InitialHeight: 780,
	}
}

// ResolveDataDir returns the effective data directory. An explicit dir
// (CLI flag, tests) always wins; otherwise the per-user config directory
// is used ("%APPDATA%/OLX Native" on Windows).
func ResolveDataDir(explicit string) (string, error) {
	if explicit != "" {
		return filepath.Abs(explicit)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, AppName), nil
}
