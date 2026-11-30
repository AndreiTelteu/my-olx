package persistence

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// FileName is the workspace document file name inside the data directory.
const FileName = "workspace.json"

// maxBackups limits how many recovered/corrupt backups are kept.
const maxBackups = 3

// Store loads and saves the workspace document for one data directory.
// All methods are safe for concurrent use by a single caller; the app
// currently uses one Store for the process lifetime.
type Store struct {
	dir string
}

// NewStore returns a Store rooted at dir.
func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

// Path is the absolute path of the workspace document.
func (s *Store) Path() string { return filepath.Join(s.dir, FileName) }

// LoadResult reports what happened during Load so callers can log it
// without the persistence package needing a logger.
type LoadResult struct {
	// Workspace is always non-nil: a usable document (fresh, restored or
	// migrated) is returned even when the file was corrupt or unreadable.
	Workspace Workspace
	// Recovered is true when the on-disk file existed but could not be
	// used (corrupt JSON, unsupported future version, unreadable). The
	// original file was preserved as a backup and defaults were returned.
	Recovered bool
	// Reason describes the recovery, for logging; empty otherwise.
	Reason string
}

// Load reads the workspace document.
//
// Recovery policy (ADR-004):
//
//   - missing file            -> defaults, no backup
//   - corrupt / unreadable    -> backup file, then defaults
//   - version > supported     -> backup file, then defaults (never write
//     an older schema over newer data)
//   - version < supported     -> defaults for now; migrations are added
//     here in later stages alongside schema changes
func (s *Store) Load() (LoadResult, error) {
	ws := NewWorkspace()

	data, err := os.ReadFile(s.Path())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return LoadResult{Workspace: ws}, nil
		}
		return LoadResult{Workspace: ws, Recovered: true,
			Reason: fmt.Sprintf("unreadable (%v); using defaults", err)}, nil
	}

	var parsed Workspace
	if err := json.Unmarshal(data, &parsed); err != nil {
		backup := s.backup("corrupt")
		return LoadResult{Workspace: ws, Recovered: true,
			Reason: fmt.Sprintf("corrupt workspace (%v); backed up as %q, using defaults", err, backup)}, nil
	}
	if parsed.Version > CurrentVersion {
		backup := s.backup("future")
		return LoadResult{Workspace: ws, Recovered: true,
			Reason: fmt.Sprintf("schema version %d is newer than supported %d; backed up as %q, using defaults", parsed.Version, CurrentVersion, backup)}, nil
	}
	if parsed.Version < CurrentVersion {
		parsed = migrate(parsed)
	}

	// Tabs must never be nil so JSON round-trips are stable.
	if parsed.Tabs == nil {
		parsed.Tabs = []TabState{}
	}
	return LoadResult{Workspace: parsed}, nil
}

// Save atomically writes the workspace document.
//
// Strategy (ADR-004): serialize fully in memory, write to a temporary file
// in the same directory, then rename over the target. On Windows, Go's
// os.Rename replaces an existing target (MoveFileEx with
// MOVEFILE_REPLACE_EXISTING), so the save is a single atomic step; a crash
// mid-write leaves the previous document untouched.
func (s *Store) Save(ws Workspace) error {
	ws.Version = CurrentVersion
	if ws.Tabs == nil {
		ws.Tabs = []TabState{}
	}
	ws.SavedAt = time.Now().UTC().Format(time.RFC3339)

	data, err := json.MarshalIndent(ws, "", "  ")
	if err != nil {
		return fmt.Errorf("persistence: marshal workspace: %w", err)
	}
	data = append(data, '\n')

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("persistence: create data dir: %w", err)
	}

	tmp, err := os.CreateTemp(s.dir, FileName+".tmp-*")
	if err != nil {
		return fmt.Errorf("persistence: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after successful rename

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("persistence: write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("persistence: sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("persistence: close temp file: %w", err)
	}
	if err := os.Rename(tmpName, s.Path()); err != nil {
		return fmt.Errorf("persistence: atomic rename: %w", err)
	}

	s.pruneBackups()
	return nil
}

// backup renames the current workspace file aside for manual recovery and
// returns the new name (or "" when there is no file to back up).
//
// Naming: a corrupt/unreadable document is backed up as
// "workspace.json.corrupt-<unix-seconds>.json" — the base kind is already
// in the fixed prefix, so the corrupt case must not repeat it (the older
// "workspace.json.corrupt-corrupt-<ts>" double suffix was a stage-6
// review nit). The future-version case keeps its discriminating kind:
// "workspace.json.corrupt-future-<ts>.json". Both shapes match the
// "*.corrupt-*.json" cleanup glob.
func (s *Store) backup(kind string) string {
	src := s.Path()
	if _, err := os.Stat(src); err != nil {
		return ""
	}
	var dst string
	if kind == "corrupt" {
		dst = filepath.Join(s.dir, fmt.Sprintf("%s.corrupt-%d.json",
			FileName, time.Now().Unix()))
	} else {
		dst = filepath.Join(s.dir, fmt.Sprintf("%s.corrupt-%s-%d.json",
			FileName, kind, time.Now().Unix()))
	}
	if err := os.Rename(src, dst); err != nil {
		return ""
	}
	return dst
}

// pruneBackups keeps only the newest maxBackups corrupt backups.
func (s *Store) pruneBackups() {
	matches, err := filepath.Glob(filepath.Join(s.dir, FileName+".corrupt-*.json"))
	if err != nil || len(matches) <= maxBackups {
		return
	}
	// Names sort chronologically because they embed a Unix timestamp.
	for _, old := range matches[:len(matches)-maxBackups] {
		_ = os.Remove(old)
	}
}

// migrate upgrades older schema versions to CurrentVersion. Each
// migration must be additive: older readers can ignore unknown fields,
// and the tab/window documents must survive a roundtrip through any
// intermediate version. Fixtures under testdata pin every migration.
func migrate(ws Workspace) Workspace {
	switch ws.Version {
	case 1:
		// v1 -> v2 adds the optional TabState.Query field. A v1 document
		// carries no queries (tabs restore from History URLs alone), so
		// no field rewrite is needed: only the version tag moves.
		fallthrough
	case 2:
		// v2 -> v3 adds the optional Workspace.SidebarWidth. Its zero
		// value already means "default width".
		ws.Version = CurrentVersion
	}
	return ws
}
