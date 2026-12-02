package imgcache

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"myolx/internal/olx/client"
)

// fakeFetcher serves deterministic test images (and typed refusals).
type fakeFetcher struct {
	mu    sync.Mutex
	calls []string
	fail  error
	raw   []byte
}

func (f *fakeFetcher) GetImage(ctx context.Context, url string) (*client.ImageResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, url)
	if f.fail != nil {
		return nil, f.fail
	}
	if f.raw == nil {
		f.raw = testPNG(64, 48)
	}
	return &client.ImageResponse{Body: f.raw, ContentType: "image/png", FinalURL: url}, nil
}

func testPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 0x80, 0xFF})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// memoryGetAll exposes the decoded-cache keys (tests).
func (s *Store) memoryGetAll() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.memory))
	for k := range s.memory {
		out = append(out, k)
	}
	return out
}

// runner collects deliveries synchronously in call order.
type runner struct {
	mu    sync.Mutex
	funcs []func()
}

func (r *runner) RunOnUI(f func()) {
	r.mu.Lock()
	r.funcs = append(r.funcs, f)
	r.mu.Unlock()
}

func (r *runner) drain() int {
	r.mu.Lock()
	fs := r.funcs
	r.funcs = nil
	r.mu.Unlock()
	for _, f := range fs {
		f()
	}
	return len(fs)
}

func waitFor(t *testing.T, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal(msg)
}

func TestStoreFetchDecodeScaleDeliver(t *testing.T) {
	f := &fakeFetcher{}
	r := &runner{}
	s := New(f, r.RunOnUI, Options{})

	var got Delivery
	s.Request("https://cdn.example/a.png", 32, 32, true, func(d Delivery) { got = d })
	waitFor(t, func() bool { r.drain(); return got.Img != nil }, "delivery expected")
	if got.Err != nil || got.Img == nil {
		t.Fatalf("delivery = %+v", got)
	}
	if b := got.Img.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Errorf("scaled image = %v, want 32x32", b)
	}
	// second request for the same key is a memory hit: no new fetch
	waitFor(t, func() bool { return len(s.memoryGetAll()) == 1 }, "memory cache populated")
	var got2 Delivery
	s.Request("https://cdn.example/a.png", 32, 32, true, func(d Delivery) { got2 = d })
	r.drain()
	f.mu.Lock()
	n := len(f.calls)
	f.mu.Unlock()
	if n != 1 {
		t.Fatalf("fetches = %d, want 1 (dedupe + memory cache)", n)
	}
	if !got2.FromCache {
		t.Errorf("second delivery should be from cache: %+v", got2)
	}
}

func TestStoreDifferentBoxIsSeparateEntry(t *testing.T) {
	f := &fakeFetcher{}
	r := &runner{}
	s := New(f, r.RunOnUI, Options{})

	s.Request("https://cdn.example/a.png", 32, 32, true, func(Delivery) {})
	waitFor(t, func() bool { r.drain(); return len(s.memoryGetAll()) >= 1 }, "first image")
	s.Request("https://cdn.example/a.png", 64, 64, false, func(Delivery) {})
	waitFor(t, func() bool { r.drain(); return len(s.memoryGetAll()) >= 2 }, "second box")
	f.mu.Lock()
	n := len(f.calls)
	f.mu.Unlock()
	if n != 2 {
		t.Fatalf("fetches = %d, want 2 (different box = different entry)", n)
	}
}

func TestStoreErrorDelivery(t *testing.T) {
	f := &fakeFetcher{fail: errors.New("blocked")}
	r := &runner{}
	s := New(f, r.RunOnUI, Options{})

	var got Delivery
	s.Request("https://cdn.example/a.png", 32, 32, true, func(d Delivery) { got = d })
	waitFor(t, func() bool { r.drain(); return got.Err != nil }, "error delivery expected")
	if got.Err == nil || got.Img != nil {
		t.Fatalf("error delivery = %+v", got)
	}
}

func TestStoreDiskCacheRoundTrip(t *testing.T) {
	f := &fakeFetcher{}
	r := &runner{}
	dir := t.TempDir()
	s := New(f, r.RunOnUI, Options{Dir: dir})

	s.Request("https://cdn.example/a.png", 32, 32, true, func(Delivery) {})
	waitFor(t, func() bool { return s.DiskBytes() > 0 }, "disk cache populated")
	// a fresh store over the same dir serves from disk without a fetch
	f2 := &fakeFetcher{}
	s2 := New(f2, r.RunOnUI, Options{Dir: dir})
	var got Delivery
	s2.Request("https://cdn.example/a.png", 32, 32, true, func(d Delivery) { got = d })
	waitFor(t, func() bool { r.drain(); return got.Img != nil }, "disk round trip delivery expected")
	if got.Err != nil || got.Img == nil {
		t.Fatalf("disk round trip = %+v", got)
	}
	f2.mu.Lock()
	n := len(f2.calls)
	f2.mu.Unlock()
	if n != 0 {
		t.Fatalf("disk hit must not fetch: %d calls", n)
	}
	if got.FromCache {
		// disk-originated images report FromCache (documented honesty)
	} else {
		t.Error("disk hit should report FromCache")
	}
}

func TestStoreDiskCleanupUnderCap(t *testing.T) {
	r := &runner{}
	dir := t.TempDir()
	// two stale files, cap of only one file's size → the oldest goes
	f1 := filepath.Join(dir, "aaaa.img")
	f2 := filepath.Join(dir, "bbbb.img")
	old := time.Now().Add(-2 * time.Hour)
	recent := time.Now()
	if err := os.WriteFile(f1, make([]byte, 512), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, make([]byte, 512), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(f1, old, old)
	_ = os.Chtimes(f2, recent, recent)

	s := New(&fakeFetcher{}, r.RunOnUI, Options{Dir: dir, MaxDiskBytes: 600})
	s.cleanupDisk()
	if _, err := os.Stat(f1); !os.IsNotExist(err) {
		t.Error("oldest file must be deleted under the cap")
	}
	if _, err := os.Stat(f2); err != nil {
		t.Error("recent file must survive under the cap")
	}
}

func TestStoreDiskCleanupAge(t *testing.T) {
	r := &runner{}
	dir := t.TempDir()
	f1 := filepath.Join(dir, "aaaa.img")
	if err := os.WriteFile(f1, make([]byte, 100), 0o600); err != nil {
		t.Fatal(err)
	}
	stale := time.Now().Add(-45 * 24 * time.Hour)
	_ = os.Chtimes(f1, stale, stale)

	now := time.Now
	s := New(&fakeFetcher{}, r.RunOnUI, Options{Dir: dir, Now: now})
	s.cleanupDisk()
	if _, err := os.Stat(f1); !os.IsNotExist(err) {
		t.Error("file older than MaxFileAge must be deleted")
	}
}

func TestMemoryLRUEviction(t *testing.T) {
	f := &fakeFetcher{}
	r := &runner{}
	// tiny caps: 2 entries
	s := New(f, r.RunOnUI, Options{MaxMemoryEntries: 2})

	for _, u := range []string{"a", "b", "c"} {
		s.Request("https://cdn.example/"+u+".png", 16, 16, true, func(Delivery) {})
		waitFor(t, func() bool { r.drain(); return true }, "delivered")
	}
	if got := len(s.memoryGetAll()); got > 2 {
		t.Fatalf("memory entries = %d, want <= 2", got)
	}
}

func TestScaleFitCoverAndContain(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 50))
	out := scaleFit(src, 40, 40, true) // cover: crops to square
	if b := out.Bounds(); b.Dx() != 40 || b.Dy() != 40 {
		t.Errorf("cover = %v, want 40x40", b)
	}
	for i := range src.Pix {
		src.Pix[i] = 0xFF
	}
	out = scaleFit(src, 40, 40, false) // contain: letterboxed, nothing cut
	if b := out.Bounds(); b.Dx() != 40 || b.Dy() != 40 {
		t.Errorf("contain = %v, want 40x40", b)
	}
	// a 2:1 photo in a square box occupies the middle half only
	if _, _, _, a := out.At(20, 2).RGBA(); a != 0 {
		t.Error("contain must leave a transparent margin above the photo")
	}
	if _, _, _, a := out.At(1, 20).RGBA(); a == 0 {
		t.Error("contain must keep the photo's full width")
	}
	if got := scaleFit(nil, 40, 40, true); got != nil {
		t.Error("nil source must stay nil")
	}
}

func TestRequestKeyDistinguishesBoxAndFit(t *testing.T) {
	if requestKey("u", 10, 10, true) == requestKey("u", 10, 10, false) {
		t.Error("cover/contain must be separate cache entries")
	}
	if requestKey("u", 10, 10, true) == requestKey("u", 11, 10, true) {
		t.Error("different boxes must be separate cache entries")
	}
}

// TestCleanupRacesWritesSafely pins the shutdown safety of the disk
// cache: the startup cleanup goroutine and concurrent fetch-writes
// share one lock, so an app exit in the middle of a cleanup can never
// corrupt a write (each write stays temp+rename atomic anyway, but the
// cleanup's read-then-delete passes must not interleave unchecked).
// Run under -race in CI-adjacent checks.
func TestCleanupRacesWritesSafely(t *testing.T) {
	r := &runner{}
	dir := t.TempDir()
	s := New(&fakeFetcher{}, r.RunOnUI, Options{Dir: dir, MaxDiskBytes: 4096})

	done := make(chan struct{})
	for i := 0; i < 4; i++ {
		go func(n int) {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 25; j++ {
				s.diskWrite(urlKey(n, j), testPNG(8, 8))
			}
		}(i)
	}
	for i := 0; i < 4; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 25; j++ {
				s.cleanupDisk()
			}
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	// The cap must still be honored after the storm, within the
	// stage-6 throttle's documented slack: writes trigger the full cap
	// scan only every cleanupEveryWrites-th write, so the overshoot is
	// bounded by that many cached files.
	oneFile := int64(0)
	if infos, err := os.ReadDir(dir); err == nil && len(infos) > 0 {
		if fi, err := infos[0].Info(); err == nil {
			oneFile = fi.Size()
		}
	}
	slack := int64(cleanupEveryWrites) * oneFile
	if got := s.DiskBytes(); got > 4096+slack {
		t.Errorf("disk cache over cap after concurrent cleanup: %d bytes (slack %d)", got, slack)
	}
}

func urlKey(n, j int) string {
	return "https://frankfurt.apollo.olxcdn.com/img-" + strconv.Itoa(n) + "-" + strconv.Itoa(j) + ".jpg"
}

func TestStoreDiskTransientReadFailure(t *testing.T) {
	f := &fakeFetcher{}
	r := &runner{}
	dir := t.TempDir()
	s := New(f, r.RunOnUI, Options{Dir: dir})

	s.Request("https://cdn.example/a.png", 32, 32, true, func(Delivery) {})
	waitFor(t, func() bool { return s.DiskBytes() > 0 }, "disk cache populated")

	// a fresh store whose first disk reads transiently fail (Windows
	// antivirus/indexer behavior on a freshly renamed file) still
	// serves the delivery from disk — without any fetch
	f2 := &fakeFetcher{}
	s2 := New(f2, r.RunOnUI, Options{Dir: dir})
	var mu sync.Mutex
	remaining := 3
	errTransient := errors.New("transient lock")
	s2.opts.readFile = func(name string) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		if remaining > 0 {
			remaining--
			return nil, errTransient
		}
		return os.ReadFile(name)
	}
	var got Delivery
	s2.Request("https://cdn.example/a.png", 32, 32, true, func(d Delivery) { got = d })
	waitFor(t, func() bool { r.drain(); return got.Img != nil }, "delivery after transient disk failures")
	if got.Err != nil || got.Img == nil {
		t.Fatalf("delivery = %+v", got)
	}
	f2.mu.Lock()
	n := len(f2.calls)
	f2.mu.Unlock()
	if n != 0 {
		t.Fatalf("transient disk failures must not fetch: %d calls", n)
	}
	if !got.FromCache {
		t.Error("disk hit after retries should report FromCache")
	}
}

func TestStoreDiskPermanentReadFailure(t *testing.T) {
	// a file that is permanently unreadable (decode missing would be a
	// fetch, but unreadable-and-existing is re-read limited) — the
	// delivery must not hang; corrupt content falls back to fetch.
	f := &fakeFetcher{}
	r := &runner{}
	dir := t.TempDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	key := client.ImageDiskKey("https://cdn.example/b.png")
	p := filepath.Join(dir, key+".img")
	if err := os.WriteFile(p, []byte{0x00, 0x01, 0x02}, 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(f, r.RunOnUI, Options{Dir: dir})
	var got Delivery
	s.Request("https://cdn.example/b.png", 32, 32, true, func(d Delivery) { got = d })
	waitFor(t, func() bool { r.drain(); return got.Img != nil || got.Err != nil }, "delivery must complete")
	f.mu.Lock()
	n := len(f.calls)
	f.mu.Unlock()
	if n != 1 || got.Img == nil {
		t.Fatalf("corrupt disk bytes must be dropped and re-fetched: calls=%d delivery=%+v", n, got)
	}
}
