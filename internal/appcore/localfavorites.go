package appcore

// LocalFavorites is the app-local, account-independent favorites store:
// ads saved in the app itself, persistent across restarts, and labeled
// honestly with the "local" source. It answers the "favorite without an
// account" need: adding to favorites works with no OLX session at all,
// and when a session exists the account keeps owning its own favorites
// (source "account") while local entries stay local.
//
// Storage is one JSON document (favorites.json in the data dir), written
// atomically (temp file + rename) on every change, following the same
// recovery policy as the workspace document: a corrupt or future-version
// file is backed up (.corrupt-*.json) and never silently overwritten;
// defaults (an empty list) are used instead. Entries hold public ad data
// only — never credentials.
//
// Every failure is non-fatal for the app run but honest for the user: a
// toggle whose save failed is reported as failed and the in-memory state
// is rolled back, so the screen never shows a favorite the disk lost.

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"olxnative/internal/olx/models"
	"olxnative/internal/olx/parser"
)

const (
	favoritesVersion  = 1
	favoritesFileName = "favorites.json"
)

// favoriteEntry is one locally saved ad with the moment it was saved.
type favoriteEntry struct {
	AddedAt time.Time             `json:"added_at"`
	Listing models.ListingSummary `json:"listing"`
}

// favoritesDoc is the on-disk document.
type favoritesDoc struct {
	Version int             `json:"version"`
	SavedAt string          `json:"saved_at"`
	Entries []favoriteEntry `json:"entries"`
}

// LocalFavorite is one entry as the service consumers see it.
type LocalFavorite struct {
	Listing models.ListingSummary
	AddedAt time.Time
}

// LocalFavorites owns the in-memory list and the document file.
type LocalFavorites struct {
	dir     string
	mu      sync.Mutex
	entries []favoriteEntry
}

// NewLocalFavorites builds the store rooted at dataDir and loads the
// saved entries (non-fatal on failure: a corrupt file is backed up and
// the store starts empty).
func NewLocalFavorites(dataDir string) *LocalFavorites {
	s := &LocalFavorites{dir: dataDir}
	s.entries, _ = s.load()
	return s
}

// Has reports whether the ad is locally saved. It matches either
// identifier form the UI passes: the short code (l.ID) or OLX's numeric
// id (0 = unknown).
func (s *LocalFavorites) Has(id string, numeric int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.indexLocked(id, numeric) >= 0
}

// Add stores (or refreshes) the ad's summary and saves the document.
func (s *LocalFavorites) Add(l models.ListingSummary) error {
	if err := l.Validate(); err != nil {
		return fmt.Errorf("local favorite: %w", err)
	}
	s.mu.Lock()
	prev := s.entries
	if i := s.indexLocked(l.ID, l.NumericID); i >= 0 {
		s.entries[i].Listing = l
	} else {
		s.entries = append(s.entries, favoriteEntry{AddedAt: time.Now(), Listing: l})
	}
	if err := s.saveLocked(); err != nil {
		s.entries = prev
		s.mu.Unlock()
		return err
	}
	s.mu.Unlock()
	return nil
}

// Remove drops the locally saved ad (when present) and saves the
// document. A missing entry is not an error (the toggle is idempotent).
func (s *LocalFavorites) Remove(id string, numeric int64) error {
	s.mu.Lock()
	prev := s.entries
	if i := s.indexLocked(id, numeric); i >= 0 {
		s.entries = append(s.entries[:i], s.entries[i+1:]...)
		if err := s.saveLocked(); err != nil {
			s.entries = prev
			s.mu.Unlock()
			return err
		}
	}
	s.mu.Unlock()
	return nil
}

// List returns the saved entries, oldest first.
func (s *LocalFavorites) List() []LocalFavorite {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]LocalFavorite, len(s.entries))
	for i, e := range s.entries {
		out[i] = LocalFavorite{Listing: e.Listing, AddedAt: e.AddedAt}
	}
	return out
}

// indexLocked finds the entry matching either identifier (lock held).
func (s *LocalFavorites) indexLocked(id string, numeric int64) int {
	for i, e := range s.entries {
		if id != "" && e.Listing.ID == id {
			return i
		}
		if numeric > 0 && e.Listing.NumericID == numeric {
			return i
		}
	}
	return -1
}

// path is the document file path.
func (s *LocalFavorites) path() string { return filepath.Join(s.dir, favoritesFileName) }

// load reads the document. Missing file -> empty; corrupt or
// future-version -> backup beside the original and empty (workspace
// recovery policy); unreadable dir -> empty.
func (s *LocalFavorites) load() ([]favoriteEntry, error) {
	data, err := os.ReadFile(s.path())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var doc favoritesDoc
	if jerr := json.Unmarshal(data, &doc); jerr != nil {
		backup := s.backup()
		slog.Warn("local favorites file corrupt; backed up and reset", "err", jerr, "backup", backup)
		return nil, nil
	}
	if doc.Version > favoritesVersion {
		backup := s.backup()
		slog.Warn("local favorites file from a newer version; backed up and reset", "version", doc.Version, "backup", backup)
		return nil, nil
	}
	// Summaries saved by older builds may embed OLX's negotiable
	// suffix in PriceDisplay (the history cycle refreshed them from
	// ParseDetail before the parser stopped keeping it); heal them at
	// load so the UI never shows the label twice.
	for i := range doc.Entries {
		doc.Entries[i].Listing.PriceDisplay = parser.StripNegotiableSuffix(doc.Entries[i].Listing.PriceDisplay)
	}
	return doc.Entries, nil
}

// backup renames the unreadable favorites file aside and returns the
// new name ("" when there was nothing to back up).
func (s *LocalFavorites) backup() string {
	src := s.path()
	if _, err := os.Stat(src); err != nil {
		return ""
	}
	dst := filepath.Join(s.dir, fmt.Sprintf("%s.corrupt-%d.json", favoritesFileName, time.Now().Unix()))
	if err := os.Rename(src, dst); err != nil {
		return ""
	}
	return dst
}

// saveLocked writes the document atomically (temp file + rename).
func (s *LocalFavorites) saveLocked() error {
	doc := favoritesDoc{Version: favoritesVersion, Entries: s.entries}
	if doc.Entries == nil {
		doc.Entries = []favoriteEntry{}
	}
	doc.SavedAt = time.Now().UTC().Format(time.RFC3339)
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("local favorites: marshal: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("local favorites: create data dir: %w", err)
	}
	tmp, err := os.CreateTemp(s.dir, favoritesFileName+".tmp-*")
	if err != nil {
		return fmt.Errorf("local favorites: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("local favorites: write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("local favorites: sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("local favorites: close temp file: %w", err)
	}
	if err := os.Rename(tmpName, s.path()); err != nil {
		return fmt.Errorf("local favorites: atomic rename: %w", err)
	}
	return nil
}
