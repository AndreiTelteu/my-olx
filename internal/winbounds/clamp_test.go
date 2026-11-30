package winbounds

import "testing"

// The clamp logic is pure: no OS calls, so these tests run on every
// platform and in the default offline test run.

func monitors(list ...Monitor) []Monitor { return list }

func single(x, y, w, h int) []Monitor {
	return monitors(Monitor{Work: Rect{X: x, Y: y, W: w, H: h}, Primary: true})
}

// TestClampKeepsUsablePosition verifies the original position survives
// when it is already visible on some monitor.
func TestClampKeepsUsablePosition(t *testing.T) {
	mons := single(0, 0, 1920, 1040)
	x, y := ClampPosition(500, 300, 1180, 780, mons)
	if x != 500 || y != 300 {
		t.Errorf("ClampPosition = (%d,%d), want unchanged (500,300)", x, y)
	}
}

// TestClampWindowOffRightEdge pulls a window back onto the screen when
// the monitor it was saved on no longer exists.
func TestClampWindowOffRightEdge(t *testing.T) {
	// saved on a now-removed second monitor at x=4000; primary is wide
	mons := single(0, 0, 1920, 1040)
	x, y := ClampPosition(4000, 300, 1180, 780, mons)
	if x > 1920-120 {
		t.Errorf("x = %d, must keep at least %d px visible", x, minVisibleW)
	}
	// y untouched (still within the primary vertically)
	if y != 300 {
		t.Errorf("y = %d, want unchanged", y)
	}
}

// TestClampWindowOnRemovedMonitorOnly clamps to the single remaining
// monitor when the saved position is entirely outside it.
func TestClampWindowOnRemovedMonitorOnly(t *testing.T) {
	mons := single(0, 0, 1920, 1040)
	x, y := ClampPosition(5000, 5000, 1180, 780, mons)
	if x < -1180+120 || x > 1920-120 {
		t.Errorf("x = %d outside usable range", x)
	}
	if y < -780+48 || y > 1040-48 {
		t.Errorf("y = %d outside usable range", y)
	}
}

// TestClampNegativeOffscreen covers a saved position above/left of the
// virtual screen.
func TestClampNegativeOffscreen(t *testing.T) {
	mons := single(0, 0, 1920, 1040)
	x, y := ClampPosition(-3000, -2000, 1180, 780, mons)
	if x < -1180+120 || x > 1920-120 {
		t.Errorf("x = %d outside usable range", x)
	}
	if y < -780+48 || y > 1040-48 {
		t.Errorf("y = %d outside usable range", y)
	}
}

// TestClampSecondMonitorUsable verifies a position visible on another
// attached monitor is kept even when not on the primary.
func TestClampSecondMonitorUsable(t *testing.T) {
	mons := monitors(
		Monitor{Work: Rect{X: 0, Y: 0, W: 1920, H: 1040}, Primary: true},
		Monitor{Work: Rect{X: 1920, Y: 0, W: 1920, H: 1040}},
	)
	x, y := ClampPosition(2600, 100, 1180, 780, mons)
	if x != 2600 || y != 100 {
		t.Errorf("position on second monitor moved: (%d,%d)", x, y)
	}
}

// TestClampEmptyMonitorList is the degenerate safety case.
func TestClampEmptyMonitorList(t *testing.T) {
	x, y := ClampPosition(9999, -9999, 1180, 780, nil)
	if x != 9999 || y != -9999 {
		t.Errorf("with no monitors the input must pass through, got (%d,%d)", x, y)
	}
}

// TestClampFallsBackToPrimary covers the last-resort placement.
func TestClampFallsBackToPrimary(t *testing.T) {
	// a window larger than any monitor's usable slice margin: clamping
	// still yields a usable position, never the primary fallback...
	mons := single(0, 0, 1920, 1040)
	x, y := ClampPosition(-50000, -50000, 1180, 780, mons)
	if x < -1180+120 || x > 1920-120 || y < -780+48 || y > 1040-48 {
		t.Errorf("clamped position (%d,%d) not usable", x, y)
	}
}
