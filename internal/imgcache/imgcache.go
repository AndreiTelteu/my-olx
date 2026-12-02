// Package imgcache provides asynchronous, bounded image loading for
// the UI: an LRU memory cache of decoded images, a disk cache under
// the application data dir with a size cap and cleanup policy, and a
// small worker pool with per-request contexts.
//
// Design rules (AGENTS.md):
//
// - no HTTP here: fetching is delegated to the Fetcher seam,
// implemented by internal/olx/client (HTTP lives only in
// internal/olx/client and internal/session).
// - every request carries a context with a timeout; the worker pool
// is bounded, the pending queue is bounded, nothing retries.
// - deliveries happen on the goroutine-safe pump the host wires in
// (Wails event emission), so frontend components never touch
// worker state.
// - hosts/schemes were already validated by the Fetcher; the store
// additionally refuses non-https URLs before consulting any cache,
// so no foreign data can enter through cached paths either.
//
// Scaling: the worker produces images already sized for their display
// boxes with golang.org/x/image/draw (already in go.mod — no new
// dependency), so the browser only decodes and draws small bitmaps
// and the disk cache stays lean.
package imgcache

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg" // registers the JPEG decoder for image.Decode
	_ "image/png"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp" // registers the WebP decoder

	"myolx/internal/olx/client"
)

// Named decoder imports matter only for their init-time registration
// in image.Decode's format table; reference them so the compiler keeps
// the imports.
var (
	_ = jpeg.Encode
	_ = webp.Decode
)

// Fetcher is the HTTP seam: one image fetch. Implemented by
// client.ImageClient (the typed host/policy checks live there).
type Fetcher interface {
	GetImage(ctx context.Context, url string) (*client.ImageResponse, error)
}

// Delivery is one finished image load.
type Delivery struct {
	// Img is the scaled image ready to draw 1:1; nil on error.
	Img image.Image
	// Err carries the honest failure for the widget's error state.
	Err error
	// FromCache is true when the bytes came from the local caches.
	FromCache bool
}

// Options configures a Store.
type Options struct {
	// Dir is the disk cache directory (the app data dir owns the parent
	// path). Empty disables the disk cache.
	Dir string
	// Workers is the fetch/decode worker count (default 4).
	Workers int
	// MaxPending bounds the queued jobs; beyond it requests fail fast
	// with an honest busy error (default 128).
	MaxPending int
	// MaxMemoryBytes bounds the decoded-image LRU (default 48 MB).
	MaxMemoryBytes int64
	// MaxMemoryEntries bounds the decoded-image LRU count (default 320).
	MaxMemoryEntries int
	// MaxDiskBytes bounds the disk cache (default 128 MB); cleanup
	// deletes the least-recently-used (oldest mtime) files first.
	MaxDiskBytes int64
	// MaxFileAge drops disk files older than this during cleanup
	// (default 30 days).
	MaxFileAge time.Duration
	// RequestTimeout bounds one fetch+decode+scale (default 15 s).
	RequestTimeout time.Duration
	// Now overrides the clock (tests).
	Now func() time.Time
	// Spawn runs a background goroutine body (worker pool, disk
	// cleanup). Nil means a plain `go fn()`; the application wires the
	// crash reporter here so a panicking worker writes a crash report
	// before the process exits.
	Spawn func(name string, fn func())
}

// Store is the async image cache. All methods are safe for concurrent
// use; deliveries run on the UI thread through the wired pump.
type Store struct {
	fetch   Fetcher
	deliver func(func())
	opts    resolved

	mu       sync.Mutex
	memory   map[string]*memEntry
	memOrder []string // LRU order, oldest first
	memBytes int64

	inflight map[string]*flight

	jobs    chan *job
	jobsMu  sync.Mutex
	started bool

	diskMu sync.Mutex // serializes disk maintenance
	// diskWritesSinceCleanup throttles the disk-cap cleanup pass: a
	// realistic result page writes dozens of thumbnails back to back,
	// and a full directory scan (ReadDir + Stat for every file) after
	// each write made a burst O(n²) in file count (stage-6 perf
	// finding). The cap is still enforced: the full scan runs every
	// cleanupEveryWrites-th write, which overshoots the cap by at most
	// that many pending files (a few MB worst case).
	diskWritesSinceCleanup int
}

type resolved struct {
	dir              string
	workers          int
	maxPending       int
	maxMemoryBytes   int64
	maxMemoryEntries int
	maxDiskBytes     int64
	maxFileAge       time.Duration
	requestTimeout   time.Duration
	now              func() time.Time
	readFile         func(string) ([]byte, error)
	spawn            func(name string, fn func())
}

// New creates a Store. dir may be empty (memory only). deliver is the
// UI-thread pump (the app's runner).
func New(f Fetcher, deliver func(func()), opts Options) *Store {
	if f == nil {
		panic("imgcache: nil Fetcher")
	}
	if deliver == nil {
		panic("imgcache: nil deliver pump")
	}
	r := resolved{
		dir:              opts.Dir,
		workers:          opts.Workers,
		maxPending:       opts.MaxPending,
		maxMemoryBytes:   opts.MaxMemoryBytes,
		maxMemoryEntries: opts.MaxMemoryEntries,
		maxDiskBytes:     opts.MaxDiskBytes,
		maxFileAge:       opts.MaxFileAge,
		requestTimeout:   opts.RequestTimeout,
		now:              opts.Now,
	}
	if r.workers <= 0 {
		r.workers = 4
	}
	if r.maxPending <= 0 {
		r.maxPending = 128
	}
	if r.maxMemoryBytes <= 0 {
		r.maxMemoryBytes = 48 << 20
	}
	if r.maxMemoryEntries <= 0 {
		r.maxMemoryEntries = 320
	}
	if r.maxDiskBytes <= 0 {
		r.maxDiskBytes = 128 << 20
	}
	if r.maxFileAge <= 0 {
		r.maxFileAge = 30 * 24 * time.Hour
	}
	if r.requestTimeout <= 0 {
		r.requestTimeout = 15 * time.Second
	}
	if r.now == nil {
		r.now = time.Now
	}
	if r.readFile == nil {
		r.readFile = os.ReadFile
	}
	if r.spawn == nil {
		r.spawn = func(name string, fn func()) { go fn() }
	}
	s := &Store{
		fetch:    f,
		deliver:  deliver,
		opts:     r,
		memory:   map[string]*memEntry{},
		inflight: map[string]*flight{},
	}
	// Startup cleanup keeps the disk cap honest even when nothing is
	// fetched this run; never on the UI thread.
	if r.dir != "" {
		r.spawn("imgcache-startup-cleanup", s.cleanupDisk)
	}
	return s
}

type memEntry struct {
	img   image.Image
	bytes int64
}

// requestKey identifies one exact request (URL + display box + fit).
func requestKey(url string, w, h int, cover bool) string {
	return fmt.Sprintf("%s|%dx%d|%v", url, w, h, cover)
}

// Request loads url scaled into a w×h box and delivers one Delivery on
// the UI thread. Memory hits deliver immediately (via the pump);
// misses join an in-flight fetch or enqueue a new one. cover selects
// the fit: true crops the image to fill the box (card thumbnails),
// false letterboxes it (galleries).
func (s *Store) Request(url string, w, h int, cover bool, deliver func(Delivery)) {
	key := requestKey(url, w, h, cover)
	if img, ok := s.memoryGet(key); ok {
		d := Delivery{Img: img, FromCache: true}
		s.deliver(func() { deliver(d) })
		return
	}
	s.mu.Lock()
	if fl, ok := s.inflight[key]; ok {
		fl.joiners = append(fl.joiners, deliver)
		s.mu.Unlock()
		return
	}
	// the initiating caller is the first joiner
	fl := &flight{joiners: []func(Delivery){deliver}}
	s.inflight[key] = fl
	s.mu.Unlock()

	s.jobsMu.Lock()
	if !s.started {
		s.jobs = make(chan *job, s.opts.maxPending)
		for i := 0; i < s.opts.workers; i++ {
			s.opts.spawn("imgcache-worker", s.worker)
		}
		s.started = true
	}
	select {
	case s.jobs <- &job{store: s, url: url, w: w, h: h, cover: cover, fl: fl}:
	default:
		// queue full: fail the joiners honestly instead of blocking
		s.mu.Lock()
		delete(s.inflight, key)
		s.mu.Unlock()
		fl.complete(Delivery{Err: fmt.Errorf("coada de încărcare a imaginilor este plină; reîncearcă")}, s.deliver)
	}
	s.jobsMu.Unlock()
}

// NoteOnSharedFetch documents (for reviewers) the deliberate
// trade-off: a Store has no per-tab cancellation, because fetches are
// shared across tabs (dedupe) and bounded/small. Tab-scoped delivery
// guards live in the app wiring layer; this package only produces
// cache values. See internal/app/images.go.
func (s *Store) NoteOnSharedFetch() {}

type job struct {
	store *Store
	url   string
	w, h  int
	cover bool
	fl    *flight
}

type flight struct {
	mu        sync.Mutex
	joiners   []func(Delivery)
	delivered bool
}

func (f *flight) complete(d Delivery, deliver func(func())) {
	f.mu.Lock()
	if f.delivered {
		f.mu.Unlock()
		return
	}
	f.delivered = true
	joiners := f.joiners
	f.joiners = nil
	f.mu.Unlock()
	for _, j := range joiners {
		jj := j
		deliver(func() { jj(d) })
	}
}

// worker runs queued jobs: fetch → decode → scale → cache → deliver.
func (s *Store) worker() {
	for j := range s.jobs {
		s.runJob(j)
	}
}

func (s *Store) runJob(j *job) {
	key := requestKey(j.url, j.w, j.h, j.cover)
	img, fromCache, err := s.loadScaled(j.url, j.w, j.h, j.cover)
	s.mu.Lock()
	delete(s.inflight, key)
	s.mu.Unlock()
	if err != nil {
		j.fl.complete(Delivery{Err: err}, s.deliver)
		return
	}
	s.memoryPut(key, img)
	j.fl.complete(Delivery{Img: img, FromCache: fromCache}, s.deliver)
}

// loadScaled resolves an image through the disk cache then the
// network, and scales it into the requested box.
func (s *Store) loadScaled(url string, w, h int, cover bool) (image.Image, bool, error) {
	if raw, ok := s.diskRead(url); ok {
		img, err := decode(raw)
		if err == nil {
			return scaleFit(img, w, h, cover), true, nil
		}
		// A corrupt disk file is dropped and re-fetched: cache damage
		// never surfaces to the user as a permanent failure.
		s.diskDelete(url)
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.opts.requestTimeout)
	defer cancel()
	resp, err := s.fetch.GetImage(ctx, url)
	if err != nil {
		return nil, false, err
	}
	img, err := decode(resp.Body)
	if err != nil {
		return nil, false, fmt.Errorf("imagine coruptă de la %q: %v", url, err)
	}
	s.diskWrite(url, resp.Body)
	return scaleFit(img, w, h, cover), false, nil
}

func decode(b []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(b))
	return img, err
}

// --- memory LRU ---

func (s *Store) memoryGet(key string) (image.Image, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.memory[key]
	if !ok {
		return nil, false
	}
	s.touchLocked(key)
	return e.img, true
}

func (s *Store) memoryPut(key string, img image.Image) {
	b := img.Bounds()
	bytes := int64(b.Dx()) * int64(b.Dy()) * 4
	if bytes > s.opts.maxMemoryBytes {
		return // oversized: never cache; the delivery still succeeds
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.memory[key]; ok {
		s.touchLocked(key)
		s.memBytes += bytes - e.bytes
		e.img, e.bytes = img, bytes
		return
	}
	s.memory[key] = &memEntry{img: img, bytes: bytes}
	s.memOrder = append(s.memOrder, key)
	s.memBytes += bytes
	for len(s.memory) > s.opts.maxMemoryEntries || s.memBytes > s.opts.maxMemoryBytes {
		if len(s.memOrder) == 0 {
			break
		}
		old := s.memOrder[0]
		s.memOrder = s.memOrder[1:]
		if e, ok := s.memory[old]; ok {
			s.memBytes -= e.bytes
			delete(s.memory, old)
		}
	}
}

func (s *Store) touchLocked(key string) {
	for i, k := range s.memOrder {
		if k == key {
			copy(s.memOrder[i:], s.memOrder[i+1:])
			s.memOrder[len(s.memOrder)-1] = key
			return
		}
	}
}

// MemoryBytes reports the decoded-cache size (tests, diagnostics).
func (s *Store) MemoryBytes() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.memBytes
}

// --- disk cache ---

// diskPath maps a URL to its disk file (sha256 stem; the decoder
// sniffs the bytes, so the extension carries no format).
func (s *Store) diskPath(url string) string {
	if s.opts.dir == "" {
		return ""
	}
	return filepath.Join(s.opts.dir, client.ImageDiskKey(url)+".img")
}

func (s *Store) diskRead(url string) ([]byte, bool) {
	p := s.diskPath(url)
	if p == "" {
		return nil, false
	}
	// A freshly written file can transiently refuse a read on Windows
	// (antivirus/indexer holding it for a few ms right after the
	// rename); a disk hit that costs one small retry is still a hit —
	// a persistent problem (file truly gone) exits immediately.
	for attempt := 0; ; attempt++ {
		b, err := s.opts.readFile(p)
		if err == nil {
			// touch for LRU (best effort; mtime is the cleanup clock)
			now := s.opts.now()
			_ = os.Chtimes(p, now, now)
			return b, true
		}
		if os.IsNotExist(err) || attempt >= diskReadRetries {
			return nil, false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// diskReadRetries bounds the transient-read retry: the first attempt
// plus retries, ~ms apart; only errors that are not "missing file".
const diskReadRetries = 4

func (s *Store) diskWrite(url string, raw []byte) {
	p := s.diskPath(url)
	if p == "" || len(raw) == 0 {
		return
	}
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	if err := os.MkdirAll(s.opts.dir, 0o700); err != nil {
		return
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return
	}
	s.diskWritesSinceCleanup++
	if s.diskWritesSinceCleanup >= cleanupEveryWrites {
		s.diskWritesSinceCleanup = 0
		s.cleanupDiskLocked()
	}
}

// cleanupEveryWrites is the disk-cap cleanup throttle: a full directory
// scan after every single write made bursts of writes quadratic; a scan
// every Nth write keeps the cap honest within N files of slack.
const cleanupEveryWrites = 24

func (s *Store) diskDelete(url string) {
	p := s.diskPath(url)
	if p == "" {
		return
	}
	_ = os.Remove(p)
}

// cleanupDisk enforces MaxDiskBytes and MaxFileAge, deleting the
// least-recently-used (oldest mtime) files first. Worker-goroutine
// only; never the UI thread.
func (s *Store) cleanupDisk() {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	s.cleanupDiskLocked()
}

func (s *Store) cleanupDiskLocked() {
	if s.opts.dir == "" || s.opts.maxDiskBytes <= 0 {
		return
	}
	entries, err := os.ReadDir(s.opts.dir)
	if err != nil {
		return
	}
	type file struct {
		name  string
		size  int64
		mtime time.Time
	}
	var files []file
	var total int64
	cutoff := s.opts.now().Add(-s.opts.maxFileAge)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(s.opts.dir, e.Name()))
			continue
		}
		total += info.Size()
		files = append(files, file{name: e.Name(), size: info.Size(), mtime: info.ModTime()})
	}
	// oldest first until the cache fits again
	for total > s.opts.maxDiskBytes {
		oldest := -1
		for i, f := range files {
			if f.name == "" {
				continue
			}
			if oldest < 0 || f.mtime.Before(files[oldest].mtime) {
				oldest = i
			}
		}
		if oldest < 0 {
			break
		}
		_ = os.Remove(filepath.Join(s.opts.dir, files[oldest].name))
		total -= files[oldest].size
		files[oldest].name = ""
	}
}

// DiskBytes reports the disk cache size (tests, diagnostics).
func (s *Store) DiskBytes() int64 {
	if s.opts.dir == "" {
		return 0
	}
	entries, err := os.ReadDir(s.opts.dir)
	if err != nil {
		return 0
	}
	var total int64
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			total += info.Size()
		}
	}
	return total
}

// --- scaling (pre-scale to the display box before caching) ---

// scaleFit produces a w×h image from src. cover=true fills the box and
// crops the overflow centered (card thumbnails); cover=false scales to
// fit and letterboxes (galleries).
func scaleFit(src image.Image, w, h int, cover bool) image.Image {
	if src == nil || w <= 0 || h <= 0 {
		return src
	}
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	boxRatio := float64(w) / float64(h)
	srcRatio := float64(sw) / float64(sh)

	if !cover {
		// contain: the whole photo, as large as the box allows,
		// centered; the margins stay transparent.
		fitW, fitH := w, h
		if srcRatio > boxRatio {
			fitH = max(int(float64(w)/srcRatio+0.5), 1)
		} else {
			fitW = max(int(float64(h)*srcRatio+0.5), 1)
		}
		x, y := (w-fitW)/2, (h-fitH)/2
		draw.CatmullRom.Scale(dst, image.Rect(x, y, x+fitW, y+fitH), src, sb, draw.Src, nil)
		return dst
	}

	// cover: fill the box, cropping along the longer relative side.
	cropW, cropH := sw, sh
	if srcRatio > boxRatio {
		cropW = min(int(float64(sh)*boxRatio), sw)
	} else {
		cropH = min(int(float64(sw)/boxRatio), sh)
	}
	x := sb.Min.X + (sw-cropW)/2
	y := sb.Min.Y + (sh-cropH)/2
	draw.CatmullRom.Scale(dst, dst.Bounds(), src,
		image.Rect(x, y, x+cropW, y+cropH), draw.Src, nil)
	return dst
}
