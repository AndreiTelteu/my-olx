package appcore

import (
	"os"
	"path/filepath"
	"testing"

	"olxnative/internal/olx/models"
)

func testSummary(id string, numeric int64) models.ListingSummary {
	return models.ListingSummary{
		ID: id, NumericID: numeric, Title: "SSD test",
		URL: "https://www.olx.ro/d/oferta/ssd-" + id + ".html",
	}
}

func TestLocalFavoritesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := NewLocalFavorites(dir)
	if err := s.Add(testSummary("IDa1b2c", 42)); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := s.Add(testSummary("IDd4e5f", 0)); err != nil {
		t.Fatalf("add: %v", err)
	}
	if !s.Has("IDa1b2c", 0) || !s.Has("", 42) {
		t.Fatal("Has must match by short code and numeric id")
	}
	if got := len(s.List()); got != 2 {
		t.Fatalf("list = %d entries, want 2", got)
	}

	// A fresh store over the same data dir restores the entries.
	s2 := NewLocalFavorites(dir)
	if got := len(s2.List()); got != 2 {
		t.Fatalf("restored = %d entries, want 2", got)
	}
	e := s2.List()[0]
	if e.Listing.ID != "IDa1b2c" || e.Listing.Title != "SSD test" || e.AddedAt.IsZero() {
		t.Fatalf("restored entry wrong: %+v", e)
	}

	// Removal persists too.
	if err := s2.Remove("", 42); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if s2.Has("IDa1b2c", 0) {
		t.Fatal("entry must be gone after removal")
	}
	s3 := NewLocalFavorites(dir)
	if got := len(s3.List()); got != 1 || s3.List()[0].Listing.ID != "IDd4e5f" {
		t.Fatalf("after removal restore wrong: %+v", s3.List())
	}
}

func TestLocalFavoritesAddRefreshesAndValidates(t *testing.T) {
	dir := t.TempDir()
	s := NewLocalFavorites(dir)
	if err := s.Add(models.ListingSummary{ID: "IDx"}); err == nil {
		t.Fatal("an entry without a URL must be refused (cannot be opened)")
	}
	if err := s.Add(testSummary("IDa1b2c", 42)); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := s.Add(testSummary("IDa1b2c", 42)); err != nil {
		t.Fatalf("re-add: %v", err)
	}
	if got := len(s.List()); got != 1 {
		t.Fatalf("re-add duplicated the entry: %d", got)
	}
}

func TestLocalFavoritesCorruptFileBackedUpAndReset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, favoritesFileName)
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewLocalFavorites(dir)
	if got := len(s.List()); got != 0 {
		t.Fatalf("corrupt file must reset to empty, got %d", got)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, favoritesFileName+".corrupt-*.json"))
	if len(matches) != 1 {
		t.Fatalf("corrupt file must be backed up, matches = %v", matches)
	}
	// The store must keep working over the reset state.
	if err := s.Add(testSummary("IDa1b2c", 1)); err != nil {
		t.Fatalf("add after reset: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("document must be rewritten after reset: %v", err)
	}
}

func TestLocalFavoritesFutureVersionBackedUpAndReset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, favoritesFileName)
	if err := os.WriteFile(path, []byte(`{"version":99,"entries":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewLocalFavorites(dir)
	if got := len(s.List()); got != 0 {
		t.Fatalf("future version must reset to empty, got %d", got)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, favoritesFileName+".corrupt-*.json"))
	if len(matches) != 1 {
		t.Fatalf("future-version file must be backed up, matches = %v", matches)
	}
}
