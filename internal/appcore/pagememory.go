package appcore

// pageMemory keeps the last fetched version of recently seen pages on
// disk (ADR-009), so a restored tab can show it at once while a fresh
// copy loads. It holds public page data only: no cookies, no account
// state. Every failure is non-fatal: a page that cannot be remembered
// or recalled simply loads from olx.ro as before.
//
// Ported verbatim from the legacy internal/app implementation (the
// disk format is shared: the parallel binaries read each other's
// remembered pages).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"olxnative/internal/olx/models"
)

const (
	pageMemoryVersion = 1
	pageMemoryDir     = "pages"
	// pageMemoryMax bounds the files kept; the oldest writes go first.
	pageMemoryMax = 100
)

// rememberedPage is one stored page: exactly one of Search and Listing.
type rememberedPage struct {
	Version   int                   `json:"version"`
	URL       string                `json:"url"`
	FetchedAt time.Time             `json:"fetched_at"`
	Search    *cachedSearch         `json:"search,omitempty"`
	Listing   *models.ListingDetail `json:"listing,omitempty"`
}

type PageMemory struct {
	dir string
	mu  sync.Mutex
}

func NewPageMemory(dataDir string) *PageMemory {
	return &PageMemory{dir: filepath.Join(dataDir, pageMemoryDir)}
}

func (m *PageMemory) path(url string) string {
	sum := sha256.Sum256([]byte(url))
	return filepath.Join(m.dir, hex.EncodeToString(sum[:])+".json")
}

// save writes one page atomically. A nil receiver remembers nothing.
func (m *PageMemory) save(p rememberedPage) {
	if m == nil {
		return
	}
	p.Version = pageMemoryVersion
	if p.Listing != nil {
		// The favorite flag is account state: it is never stored here.
		public := *p.Listing
		public.Favorited = false
		p.Listing = &public
	}
	data, err := json.Marshal(p)
	if err != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.writeLocked(p.URL, data); err != nil {
		slog.Warn("page could not be remembered", "err", err)
		return
	}
	m.pruneLocked()
}

func (m *PageMemory) writeLocked(url string, data []byte) error {
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(m.dir, "page-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op after the rename
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), m.path(url))
}

func (m *PageMemory) pruneLocked() {
	files, err := filepath.Glob(filepath.Join(m.dir, "*.json"))
	if err != nil || len(files) <= pageMemoryMax {
		return
	}
	modified := func(f string) time.Time {
		if st, err := os.Stat(f); err == nil {
			return st.ModTime()
		}
		return time.Time{}
	}
	sort.Slice(files, func(i, k int) bool { return modified(files[i]).Before(modified(files[k])) })
	for _, old := range files[:len(files)-pageMemoryMax] {
		_ = os.Remove(old)
	}
}

// load recalls one page. Unreadable or foreign-version files are
// dropped: they are a disposable copy of public pages.
func (m *PageMemory) load(url string) (rememberedPage, bool) {
	if m == nil {
		return rememberedPage{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	data, err := os.ReadFile(m.path(url))
	if err != nil {
		return rememberedPage{}, false
	}
	var p rememberedPage
	if json.Unmarshal(data, &p) != nil || p.Version != pageMemoryVersion || p.URL != url {
		_ = os.Remove(m.path(url))
		return rememberedPage{}, false
	}
	return p, true
}
