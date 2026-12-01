package appcore

// ListingHistory is the per-ad historical snapshot store behind the
// favorites price chart: while the app is open, the favorited ads are
// re-fetched periodically and every observed change (price, title,
// description, specifications, location...) is memorized as one
// snapshot. Only changes are recorded — an unchanged re-fetch adds
// nothing — so the document stays small and every snapshot is a real
// data point.
//
// The store keeps its own document (listing-history.json in the data
// dir), written atomically (temp file + rename) on every change, with
// the same recovery policy as the workspace and favorites documents: a
// corrupt or future-version file is backed up (.corrupt-*.json) and
// never silently overwritten; an empty store is used instead. Snapshots
// hold public ad data only — never credentials.
//
// History is deliberately kept after a favorite is removed (the chart
// continuity is worth more than the few KB); each listing's history is
// capped so the document cannot grow without bound.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"olxnative/internal/olx/models"
)

const (
	historyVersion       = 1
	historyFileName      = "listing-history.json"
	historyMaxPerListing = 100
)

// ListingSnapshot is one observed state of an ad.
type ListingSnapshot struct {
	At time.Time `json:"at"`

	Price           float64 `json:"price"`
	Currency        string  `json:"currency"`
	PriceDisplay    string  `json:"price_display"`
	PriceNegotiable bool    `json:"price_negotiable"`

	Title       string `json:"title"`
	Location    string `json:"location"`
	PublishedAt string `json:"published_at"`

	// Description and the specification parameters are collected now
	// (change detection + future diff views); they are not rendered yet.
	Description string             `json:"description"`
	Parameters  []models.Parameter `json:"parameters"`

	SellerName  string `json:"seller_name"`
	SellerSince string `json:"seller_since"`
}

// historyEntry is one ad's snapshot list in the document.
type historyEntry struct {
	Snapshots []ListingSnapshot `json:"snapshots"`
}

// historyDoc is the on-disk document.
type historyDoc struct {
	Version  int                      `json:"version"`
	SavedAt  string                   `json:"saved_at"`
	Listings map[string]*historyEntry `json:"listings"`
}

// ListingHistory owns the in-memory history and the document file.
type ListingHistory struct {
	dir string
	mu  sync.Mutex
	// listings maps the ad's stable short id ("IDkZiyu"; the numeric id
	// as text only when the short code is unavailable) to its history.
	listings map[string]*historyEntry
}

// NewListingHistory builds the store rooted at dataDir and loads the
// saved history (non-fatal on failure: a corrupt file is backed up and
// the store starts empty).
func NewListingHistory(dataDir string) *ListingHistory {
	s := &ListingHistory{dir: dataDir}
	s.listings, _ = s.load()
	return s
}

// Record memorizes the ad's observed state when it differs from the
// last recorded one. It reports whether a new snapshot was stored.
func (s *ListingHistory) Record(d models.ListingDetail) (bool, error) {
	key := historyKey(d.ID, d.NumericID)
	if key == "" {
		return false, errors.New("listing history: ad has no identifier")
	}
	snap := ListingSnapshot{
		At:              time.Now(),
		Price:           d.Price,
		Currency:        d.Currency,
		PriceDisplay:    d.PriceDisplay,
		PriceNegotiable: d.PriceNegotiable,
		Title:           d.Title,
		Location:        d.Location,
		PublishedAt:     d.PublishedAt,
		Description:     d.Description,
		Parameters:      d.Parameters,
		SellerName:      d.SellerName,
		SellerSince:     d.SellerSince,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.listings[key]
	if entry == nil {
		entry = &historyEntry{}
		if s.listings == nil {
			s.listings = map[string]*historyEntry{}
		}
		s.listings[key] = entry
	}
	if n := len(entry.Snapshots); n > 0 && sameSnapshot(entry.Snapshots[n-1], snap) {
		return false, nil
	}
	prev := entry.Snapshots
	entry.Snapshots = append(append([]ListingSnapshot{}, prev...), snap)
	if len(entry.Snapshots) > historyMaxPerListing {
		entry.Snapshots = entry.Snapshots[len(entry.Snapshots)-historyMaxPerListing:]
	}
	if err := s.saveLocked(); err != nil {
		entry.Snapshots = prev
		return false, err
	}
	return true, nil
}

// Points returns the chartable price points of the ad, oldest first.
// A single point is still returned (the caller decides what "enough
// history" means for rendering).
func (s *ListingHistory) Points(id string, numeric int64) []PricePoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.listings[historyKey(id, numeric)]
	if entry == nil {
		return nil
	}
	var out []PricePoint
	for _, snap := range entry.Snapshots {
		if snap.Price > 0 {
			out = append(out, PricePoint{At: snap.At, Price: snap.Price})
		}
	}
	return out
}

// Snapshots returns a copy of the ad's full snapshot history.
func (s *ListingHistory) Snapshots(id string, numeric int64) []ListingSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.listings[historyKey(id, numeric)]
	if entry == nil {
		return nil
	}
	out := make([]ListingSnapshot, len(entry.Snapshots))
	copy(out, entry.Snapshots)
	return out
}

// historyKey resolves the store key from either identifier form.
func historyKey(id string, numeric int64) string {
	if id != "" {
		return id
	}
	if numeric > 0 {
		return strconv.FormatInt(numeric, 10)
	}
	return ""
}

// sameSnapshot reports whether two snapshots carry the same observed
// data (the moment is ignored: it is exactly what changes).
func sameSnapshot(a, b ListingSnapshot) bool {
	if a.Price != b.Price || a.Currency != b.Currency ||
		a.PriceDisplay != b.PriceDisplay || a.PriceNegotiable != b.PriceNegotiable ||
		a.Title != b.Title || a.Location != b.Location || a.PublishedAt != b.PublishedAt ||
		a.Description != b.Description || a.SellerName != b.SellerName || a.SellerSince != b.SellerSince {
		return false
	}
	if len(a.Parameters) != len(b.Parameters) {
		return false
	}
	for i := range a.Parameters {
		if a.Parameters[i] != b.Parameters[i] {
			return false
		}
	}
	return true
}

// path is the document file path.
func (s *ListingHistory) path() string { return filepath.Join(s.dir, historyFileName) }

// load reads the document. Missing file -> empty; corrupt or
// future-version -> backup beside the original and empty (workspace
// recovery policy); unreadable dir -> empty.
func (s *ListingHistory) load() (map[string]*historyEntry, error) {
	data, err := os.ReadFile(s.path())
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]*historyEntry{}, nil
		}
		return nil, err
	}
	var doc historyDoc
	if jerr := json.Unmarshal(data, &doc); jerr != nil {
		backup := s.backup()
		slog.Warn("listing history file corrupt; backed up and reset", "err", jerr, "backup", backup)
		return map[string]*historyEntry{}, nil
	}
	if doc.Version > historyVersion {
		backup := s.backup()
		slog.Warn("listing history file from a newer version; backed up and reset", "version", doc.Version, "backup", backup)
		return map[string]*historyEntry{}, nil
	}
	if doc.Listings == nil {
		doc.Listings = map[string]*historyEntry{}
	}
	return doc.Listings, nil
}

// backup renames the unreadable history file aside and returns the new
// name ("" when there was nothing to back up).
func (s *ListingHistory) backup() string {
	src := s.path()
	if _, err := os.Stat(src); err != nil {
		return ""
	}
	dst := filepath.Join(s.dir, fmt.Sprintf("%s.corrupt-%d.json", historyFileName, time.Now().Unix()))
	if err := os.Rename(src, dst); err != nil {
		return ""
	}
	return dst
}

// saveLocked writes the document atomically (temp file + rename).
func (s *ListingHistory) saveLocked() error {
	doc := historyDoc{Version: historyVersion, Listings: s.listings}
	if doc.Listings == nil {
		doc.Listings = map[string]*historyEntry{}
	}
	doc.SavedAt = time.Now().UTC().Format(time.RFC3339)
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("listing history: marshal: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("listing history: create data dir: %w", err)
	}
	tmp, err := os.CreateTemp(s.dir, historyFileName+".tmp-*")
	if err != nil {
		return fmt.Errorf("listing history: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("listing history: write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("listing history: sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("listing history: close temp file: %w", err)
	}
	if err := os.Rename(tmpName, s.path()); err != nil {
		return fmt.Errorf("listing history: atomic rename: %w", err)
	}
	return nil
}
