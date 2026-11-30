// Package session owns the authenticated OLX session: its cookie jar,
// its persistence and its logout.
//
// Policy (ADR-003, stage 3):
//
//   - Passwords are NEVER stored — only cookies and the session
//     metadata flag live here.
//   - On Windows the persisted file is encrypted per-user with DPAPI
//     (CryptProtectData/CryptUnprotectData, build-tag isolated, no
//     CGO). Other platforms must provide an equally secure native
//     mechanism: until one exists, persistence is refused and the
//     session stays memory-only for the current run (never plaintext).
//   - The file is written atomically (temp file + rename) with
//     restrictive permissions, versioned, and corrupt/future-version
//     files are backed up (never silently overwritten).
//   - Secret material never appears in logs or errors; all log fields
//     here are neutral (counts, reasons, paths only).
package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// CurrentVersion is the schema version produced by this build.
const CurrentVersion = 1

// FileName is the session file name inside the data directory (ADR-003).
const FileName = "session.bin"

// maxBackups limits kept corrupt backups.
const maxBackups = 3

// ErrPersistUnsupported reports the non-Windows policy: no equally
// secure persistence mechanism exists yet, so nothing is written.
// The session remains valid for the current process only.
var ErrPersistUnsupported = errors.New("session: persistent encrypted storage is not supported on this platform; session stays memory-only")

// ErrNotLoaded is internal: guards misuse ordering in tests.
var ErrNotLoaded = errors.New("session: store not loaded")

// protector encrypts/decrypts the persisted payload. The Windows
// implementation wraps DPAPI; tests substitute a fake.
type protector interface {
	Protect(plain []byte) ([]byte, error)
	Unprotect(blob []byte) ([]byte, error)
	// Name describes the mechanism for honest, secret-free logs.
	Name() string
}

// persistedDocument is the decrypted payload structure.
type persistedDocument struct {
	Version       int         `json:"version"`
	SavedAt       string      `json:"saved_at,omitempty"`
	Authenticated bool        `json:"authenticated"`
	Imported      bool        `json:"imported,omitempty"`
	Renewal       *Renewal    `json:"renewal,omitempty"`
	Cookies       []jarCookie `json:"cookies"`
}

// LoadResult reports recovery during Load for neutral logging.
type LoadResult struct {
	// Recovered is true when an on-disk file existed but was unusable.
	Recovered bool
	// Reason describes the recovery; contains no secret material.
	Reason string
}

// Store is the persistent, protected session of one data directory.
// It implements http.CookieJar and is safe for concurrent use.
type Store struct {
	dir    string
	file   string
	crypto protector
	now    func() time.Time
	jar    *cookieJar

	mu       sync.Mutex
	auth     bool
	imported bool
	renewal  *Renewal
}

// New creates a Store rooted at dataDir with the platform protector.
// The caller must invoke Load before first use (or accept an empty
// session), and Save at exit.
func New(dataDir string) *Store {
	return newStore(dataDir, platformProtector(), time.Now)
}

func newStore(dataDir string, p protector, now func() time.Time) *Store {
	return &Store{
		dir:    dataDir,
		file:   filepath.Join(dataDir, FileName),
		crypto: p,
		now:    now,
		jar:    newCookieJar(now, allowOLXDomains),
	}
}

// allowOLXDomains scopes every accepted cookie to the OLX domains the
// application itself talks to. Anything else is rejected at set time.
func allowOLXDomains(host string) bool {
	h := strings.ToLower(strings.TrimPrefix(host, "."))
	return h == "olx.ro" || strings.HasSuffix(h, ".olx.ro")
}

// Load reads the persisted session. Recovery policy mirrors the
// workspace store (ADR-004 discipline, ADR-003 secrets): a corrupt or
// future-version file is backed up as *.corrupt-<ts> and a fresh
// session is used; nothing is silently overwritten.
func (s *Store) Load() (LoadResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return LoadResult{}, nil
		}
		return LoadResult{Recovered: true,
			Reason: fmt.Sprintf("session unreadable (%v); starting fresh", err)}, nil
	}
	plain, err := s.crypto.Unprotect(data)
	if err != nil {
		backup := s.backupLocked(err)
		return LoadResult{Recovered: true,
			Reason: fmt.Sprintf("session decryption failed (%v); backed up as %q, starting fresh", err, backup)}, nil
	}
	var doc persistedDocument
	if err := json.Unmarshal(plain, &doc); err != nil {
		backup := s.backupLocked(err)
		return LoadResult{Recovered: true,
			Reason: fmt.Sprintf("session corrupt (%v); backed up as %q, starting fresh", err, backup)}, nil
	}
	if doc.Version > CurrentVersion {
		backup := s.backupLocked(fmt.Errorf("schema version %d > supported %d", doc.Version, CurrentVersion))
		return LoadResult{Recovered: true,
			Reason: fmt.Sprintf("session schema version %d is newer than supported %d; backed up as %q, starting fresh", doc.Version, CurrentVersion, backup)}, nil
	}
	s.jar.importAll(doc.Cookies)
	s.auth = doc.Authenticated
	s.imported = doc.Imported
	s.renewal = doc.Renewal
	return LoadResult{}, nil
}

// backupLocked renames the current file aside; callers hold s.mu.
func (s *Store) backupLocked(reason error) string {
	if _, err := os.Stat(s.file); err != nil {
		return ""
	}
	dst := fmt.Sprintf("%s.corrupt-%d", s.file, time.Now().Unix())
	if err := os.Rename(s.file, dst); err != nil {
		return ""
	}
	_ = reason // the message travels via the LoadResult, not the file name
	return dst
}

// persistDocument locks, serializes and writes; it is the single
// write path for Save and the automatic flushes.
func (s *Store) persistDocument() error {
	doc := persistedDocument{
		Version:       CurrentVersion,
		SavedAt:       s.now().UTC().Format(time.RFC3339),
		Authenticated: s.auth,
		Imported:      s.imported,
		Renewal:       s.renewal,
		Cookies:       s.jar.export(),
	}
	plain, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("session: marshal: %w", err)
	}
	defer zeroBytes(plain)
	blob, err := s.crypto.Protect(plain)
	if err != nil {
		if errors.Is(err, errUnsupportedProtector) {
			return ErrPersistUnsupported
		}
		return fmt.Errorf("session: protect: %w", err)
	}
	defer zeroBytes(blob)
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("session: create data dir: %w", err)
	}
	tmp, err := os.CreateTemp(s.dir, FileName+".tmp-*")
	if err != nil {
		return fmt.Errorf("session: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("session: chmod temp file: %w", err)
	}
	if _, err := tmp.Write(blob); err != nil {
		tmp.Close()
		return fmt.Errorf("session: write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("session: sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("session: close temp file: %w", err)
	}
	if err := os.Rename(tmpName, s.file); err != nil {
		return fmt.Errorf("session: atomic rename: %w", err)
	}
	s.pruneBackups()
	return nil
}

// Save writes the session atomically. On platforms without an equally
// secure storage mechanism it returns ErrPersistUnsupported and writes
// nothing (memory-only policy).
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.persistDocument()
}

// pruneBackups keeps only the newest maxBackups corrupt backups.
func (s *Store) pruneBackups() {
	matches, err := filepath.Glob(s.file + ".corrupt-*")
	if err != nil || len(matches) <= maxBackups {
		return
	}
	for _, old := range matches[:len(matches)-maxBackups] {
		_ = os.Remove(old)
	}
}

// Logout clears the protected session: cookies and the authenticated
// flag are dropped in memory, and the persisted file is deleted so no
// stale protected material remains on disk.
func (s *Store) Logout() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jar.clear()
	s.auth, s.imported, s.renewal = false, false, nil
	if err := os.Remove(s.file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("session: remove file: %w", err)
	}
	return nil
}

// SetAuthenticated records the honest account state (set only by a
// verified login outcome, never speculatively) and persists it.
func (s *Store) SetAuthenticated(v bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.auth == v {
		return nil
	}
	s.auth = v
	return s.persistDocument()
}

// Authenticated reports whether a verified login exists in this
// session. It is honest state, not a guess.
func (s *Store) Authenticated() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.auth
}

// CookieCount is a neutral, secret-free counter for status lines.
func (s *Store) CookieCount() int { return s.jar.len() }

// --- http.CookieJar implementation (delegates to the internal jar) ---

// SetCookies implements http.CookieJar; every state change is
// persisted so a crash cannot lose the last accepted cookies.
func (s *Store) SetCookies(u *url.URL, cookies []*http.Cookie) {
	before := s.jar.len()
	s.jar.SetCookies(u, cookies)
	if after := s.jar.len(); after != before || len(cookies) > 0 {
		// Persist best-effort: a failed write must never break the
		// in-flight request; the next change retries.
		s.mu.Lock()
		_ = s.persistDocument()
		s.mu.Unlock()
	}
}

// Cookies implements http.CookieJar.
func (s *Store) Cookies(u *url.URL) []*http.Cookie { return s.jar.Cookies(u) }

// zeroBytes overwrites a transient buffer (the best Go offers for
// byte slices; strings cannot be zeroized and are never copied here).
func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
