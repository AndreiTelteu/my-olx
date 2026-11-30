package persistence_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"olxnative/internal/persistence"
)

func newStore(t *testing.T) (*persistence.Store, string) {
	t.Helper()
	dir := t.TempDir()
	return persistence.NewStore(dir), dir
}

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	s, _ := newStore(t)

	res, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if res.Recovered {
		t.Errorf("unexpected recovery: %s", res.Reason)
	}
	if res.Workspace.Version != persistence.CurrentVersion {
		t.Errorf("Version = %d, want %d", res.Workspace.Version, persistence.CurrentVersion)
	}
	if res.Workspace.Window.Width == 0 || res.Workspace.Window.Height == 0 {
		t.Errorf("default window size must be non-zero, got %+v", res.Workspace.Window)
	}
	if res.Workspace.Tabs == nil {
		t.Error("Tabs must never be nil")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	s, _ := newStore(t)

	in := persistence.NewWorkspace()
	in.Window = persistence.WindowState{
		PositionSet: true,
		X:           -1920, Y: 40, // second monitor, negative X must survive
		Width: 1180, Height: 780,
		Maximized: false,
		Scale:     1.25,
	}
	in.Tabs = []persistence.TabState{{
		ID:           "01JEXAMPLE",
		Kind:         "search",
		Title:        "apartament 2 camere",
		History:      []string{"https://www.olx.ro/imobiliare/apartamente-2-camere/", "https://www.olx.ro/imobiliare/apartamente-2-camere/q-apartament/?page=2"},
		HistoryIndex: 1,
		Scroll:       640.5,
		Query: &persistence.QueryState{
			Text: "apartament 2 camere",
			Page: 2,
			Filters: map[string][]string{
				"filter_float_price:to": {"1000"},
			},
		},
	}}
	in.ActiveTab = in.Tabs[0].ID

	if err := s.Save(in); err != nil {
		t.Fatalf("Save: %v", err)
	}

	res, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got := res.Workspace

	if got.Window != in.Window {
		t.Errorf("window state round-trip:\n got %+v\nwant %+v", got.Window, in.Window)
	}
	tab := got.Tabs[0]
	if len(got.Tabs) != 1 || tab.ID != in.Tabs[0].ID || tab.Scroll != 640.5 {
		t.Errorf("tabs round-trip mismatch: %+v", got.Tabs)
	}
	if tab.Query == nil || tab.Query.Text != "apartament 2 camere" || tab.Query.Page != 2 ||
		tab.Query.Filters["filter_float_price:to"][0] != "1000" {
		t.Errorf("query round-trip mismatch: %+v", tab.Query)
	}
	if got.ActiveTab != in.ActiveTab {
		t.Errorf("ActiveTab = %q, want %q", got.ActiveTab, in.ActiveTab)
	}
	if got.SavedAt == "" {
		t.Error("SavedAt must be set by Save")
	}
}

// TestLoadV1FixtureMigratesToCurrent pins the v1 golden fixture: the
// stage-1 document must load, migrate to CurrentVersion and keep every
// field (window, tabs, history, active tab) intact.
func TestLoadV1FixtureMigratesToCurrent(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "workspace-v1.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, persistence.FileName), fixture, 0o644); err != nil {
		t.Fatalf("seed fixture: %v", err)
	}

	res, err := persistence.NewStore(dir).Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if res.Recovered {
		t.Fatalf("v1 fixture must migrate without recovery, reason: %s", res.Reason)
	}
	ws := res.Workspace
	if ws.Version != persistence.CurrentVersion {
		t.Errorf("Version = %d, want migrated %d", ws.Version, persistence.CurrentVersion)
	}
	if len(ws.Tabs) != 1 || ws.Tabs[0].Kind != "search" || len(ws.Tabs[0].History) != 1 {
		t.Errorf("tabs not migrated: %+v", ws.Tabs)
	}
	// A v1 document has no Query: restore falls back to the History URLs.
	if ws.Tabs[0].Query != nil {
		t.Errorf("v1 tab must not gain a fabricated query: %+v", ws.Tabs[0].Query)
	}
}

// TestLoadV2Fixture pins the v2 golden fixture: browsable tabs with an
// exact query, scroll offsets and the fixed singleton tabs migrate to
// CurrentVersion and restore identically through Save/Load.
func TestLoadV2Fixture(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "workspace-v2.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, persistence.FileName), fixture, 0o644); err != nil {
		t.Fatalf("seed fixture: %v", err)
	}

	res, err := persistence.NewStore(dir).Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if res.Recovered {
		t.Fatalf("v2 fixture must load without recovery, reason: %s", res.Reason)
	}
	ws := res.Workspace
	if ws.Version != persistence.CurrentVersion {
		t.Errorf("Version = %d, want migrated %d", ws.Version, persistence.CurrentVersion)
	}
	if ws.SidebarWidth != 0 {
		t.Errorf("v2 document must keep the default sidebar width, got %d", ws.SidebarWidth)
	}
	if len(ws.Tabs) != 4 {
		t.Fatalf("tabs = %d, want 4", len(ws.Tabs))
	}
	search := ws.Tabs[0]
	if search.Kind != "search" || search.HistoryIndex != 1 || search.Scroll != 320 ||
		search.Query == nil || search.Query.Text != "bicicleta" || search.Query.Page != 2 {
		t.Errorf("search tab not restored: %+v", search)
	}
	listing := ws.Tabs[1]
	if listing.Kind != "listing" || listing.Query != nil || listing.Scroll != 511.5 {
		t.Errorf("listing tab not restored: %+v", listing)
	}
	if ws.Tabs[2].Kind != "favorites" || ws.Tabs[3].Kind != "account" {
		t.Errorf("fixed tabs not restored: %+v", ws.Tabs)
	}
	if ws.ActiveTab != listing.ID {
		t.Errorf("ActiveTab = %q, want %q", ws.ActiveTab, listing.ID)
	}

	// Round-trip: re-saving must reproduce the same tab document.
	if err := persistence.NewStore(dir).Save(ws); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, err := persistence.NewStore(dir).Load()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(again.Workspace.Tabs) != 4 || again.Workspace.Tabs[0].Query == nil ||
		again.Workspace.Tabs[0].Query.Text != "bicicleta" {
		t.Errorf("v2 round-trip mismatch: %+v", again.Workspace.Tabs)
	}
}

func TestSaveIsAtomicLeavesNoTempFiles(t *testing.T) {
	s, dir := newStore(t)

	if err := s.Save(persistence.NewWorkspace()); err != nil {
		t.Fatalf("Save: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, persistence.FileName)); err != nil {
		t.Errorf("workspace.json missing after Save: %v", err)
	}
}

func TestLoadCorruptFileRecovers(t *testing.T) {
	s, dir := newStore(t)
	corrupt := []byte(`{"version": 1, "window": {"width": `) // truncated JSON
	if err := os.WriteFile(filepath.Join(dir, persistence.FileName), corrupt, 0o644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}

	res, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !res.Recovered {
		t.Error("expected recovery for corrupt file")
	}
	if res.Workspace.Window.Width == 0 {
		t.Error("expected default workspace after recovery")
	}

	// The corrupt file must be preserved, not silently deleted.
	kept, _ := filepath.Glob(filepath.Join(dir, persistence.FileName+".corrupt-*.json"))
	if len(kept) != 1 {
		t.Fatalf("expected 1 corrupt backup, found %v", kept)
	}
	if body, err := os.ReadFile(kept[0]); err != nil || len(body) != len(corrupt) {
		t.Errorf("corrupt backup not preserved: %v", err)
	}
	// Stage-6 nit: the corrupt backup must not carry a doubled
	// "corrupt-corrupt" kind segment.
	if strings.Contains(kept[0], "corrupt-corrupt") {
		t.Errorf("corrupt backup must be named %q, got doubled suffix: %q",
			persistence.FileName+".corrupt-<ts>.json", kept[0])
	}
}

func TestLoadFutureVersionRecoversWithoutOverwriting(t *testing.T) {
	s, dir := newStore(t)
	future := map[string]any{"version": 99, "window": map[string]any{"width": 999, "height": 888}}
	data, _ := json.Marshal(future)
	if err := os.WriteFile(filepath.Join(dir, persistence.FileName), data, 0o644); err != nil {
		t.Fatalf("write future file: %v", err)
	}

	res, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !res.Recovered {
		t.Error("expected recovery for future schema version")
	}
	if res.Workspace.Version != persistence.CurrentVersion {
		t.Errorf("Version = %d, want defaults (%d)", res.Workspace.Version, persistence.CurrentVersion)
	}

	// A subsequent Save must not overwrite the future document's backup.
	if err := s.Save(persistence.NewWorkspace()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	kept, _ := filepath.Glob(filepath.Join(dir, persistence.FileName+".corrupt-future-*.json"))
	if len(kept) != 1 {
		t.Fatalf("future-version document must be preserved as backup, found %v", kept)
	}
	if strings.Contains(strings.Join(kept, ","), "corrupt-future") {
		main, err := os.ReadFile(filepath.Join(dir, persistence.FileName))
		if err == nil && strings.Contains(string(main), `"version": 99`) {
			t.Error("main file must not contain the future schema after Save")
		}
	}
}

func TestPruneKeepsOnlyNewestBackups(t *testing.T) {
	s, dir := newStore(t)

	for i := 0; i < 6; i++ {
		if err := os.WriteFile(filepath.Join(dir, persistence.FileName), []byte("{bad"), 0o644); err != nil {
			t.Fatalf("seed: %v", err)
		}
		if _, err := s.Load(); err != nil {
			t.Fatalf("Load %d: %v", i, err)
		}
	}

	kept, _ := filepath.Glob(filepath.Join(dir, persistence.FileName+".corrupt-*.json"))
	if len(kept) > 3 {
		t.Errorf("expected at most 3 backups, found %d", len(kept))
	}
}

// TestLoadV3Fixture pins the v3 golden fixture: the resized sidebar
// width survives Load and a Save/Load round-trip.
func TestLoadV3Fixture(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "workspace-v3.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, persistence.FileName), fixture, 0o644); err != nil {
		t.Fatalf("seed fixture: %v", err)
	}
	store := persistence.NewStore(dir)

	res, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if res.Recovered {
		t.Fatalf("v3 fixture must load without recovery, reason: %s", res.Reason)
	}
	if res.Workspace.SidebarWidth != 264 {
		t.Errorf("SidebarWidth = %d, want 264", res.Workspace.SidebarWidth)
	}
	if err := store.Save(res.Workspace); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, err := store.Load()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if again.Workspace.SidebarWidth != 264 {
		t.Errorf("SidebarWidth after round-trip = %d, want 264", again.Workspace.SidebarWidth)
	}
}
