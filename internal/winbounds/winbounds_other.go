//go:build !windows

// Non-Windows stub: OLX Native currently targets Windows only, but the
// rest of the codebase must stay buildable on any OS (CI runs Linux too).
// Platform support is added here, in this isolated package, never in
// application code (see AGENTS.md).

package winbounds

import "errors"

// ErrUnsupported is returned by every operation on non-Windows platforms.
var ErrUnsupported = errors.New("winbounds: not supported on this platform")

// Read always reports ErrUnsupported outside Windows.
func Read(string) (Bounds, error) { return Bounds{}, ErrUnsupported }

// SetPosition always reports ErrUnsupported outside Windows.
func SetPosition(string, int, int) error { return ErrUnsupported }

// Monitors always reports ErrUnsupported outside Windows.
func Monitors(float64) ([]Monitor, error) { return nil, ErrUnsupported }
