package persistence_test

import (
	"os"
	"path/filepath"
	"testing"

	"olxnative/internal/persistence"
)

// TestGoldenFixtureV1 pins the on-disk schema of the shipped fixture.
// The fixture lives next to the package (persistence/testdata) and is
// the reference example of schema v1; schema changes must update it.
// Since schema v2 (stage 4a) the document migrates on Load, so the
// loaded version is CurrentVersion, not the fixture's on-disk version.
func TestGoldenFixtureV1(t *testing.T) {
	dir := t.TempDir()
	fixture := filepath.Join("testdata", "workspace-v1.json")

	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, persistence.FileName), data, 0o644); err != nil {
		t.Fatalf("seed fixture: %v", err)
	}

	res, err := persistence.NewStore(dir).Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if res.Recovered {
		t.Fatalf("fixture must load without recovery, reason: %s", res.Reason)
	}

	ws := res.Workspace
	if ws.Version != persistence.CurrentVersion {
		t.Errorf("Version = %d, want migrated %d", ws.Version, persistence.CurrentVersion)
	}
	if !ws.Window.PositionSet || ws.Window.X != 130 || ws.Window.Y != 130 {
		t.Errorf("window position not restored: %+v", ws.Window)
	}
	if ws.Window.Width != 1180 || ws.Window.Height != 780 {
		t.Errorf("window size = %dx%d, want 1180x780", ws.Window.Width, ws.Window.Height)
	}
	if len(ws.Tabs) != 1 || ws.Tabs[0].Kind != "search" || len(ws.Tabs[0].History) != 1 {
		t.Errorf("tabs not restored: %+v", ws.Tabs)
	}
	if ws.ActiveTab != ws.Tabs[0].ID {
		t.Errorf("ActiveTab = %q, want %q", ws.ActiveTab, ws.Tabs[0].ID)
	}
}
