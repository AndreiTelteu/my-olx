package app

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"

	"olxnative/internal/imgcache"
	"olxnative/internal/olx/client"
	"olxnative/internal/ui"
)

// stubFetcher is an imgcache.Fetcher with no HTTP at all.
type stubFetcher struct {
	mu    sync.Mutex
	calls []string
}

func (f *stubFetcher) GetImage(ctx context.Context, url string) (*client.ImageResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, url)
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{0xFF, 0, 0, 0xFF})
	var buf strings.Builder
	if err := png.Encode(&pngWriter{&buf}, img); err != nil {
		return nil, err
	}
	return &client.ImageResponse{Body: []byte(buf.String()), ContentType: "image/png"}, nil
}

// pngWriter adapts a strings.Builder to io.Writer for the test image.
type pngWriter struct{ b *strings.Builder }

func (w *pngWriter) Write(p []byte) (int, error) { return w.b.Write(p) }

// TestImageServiceTabGuard pins the per-tab delivery slot: a tab that
// was closed via CancelTab receives no deliveries, and the first
// request arms the slot.
func TestImageServiceTabGuard(t *testing.T) {
	runner := &uiRunner{}
	st := imgcache.New(&stubFetcher{}, runner.RunOnUI, imgcache.Options{})
	s := &imageService{store: st, open: map[string]bool{}}

	var got ui.ImageDelivery
	s.RequestImage("tabA", "https://x/img.png", 32, 32, true, func(d ui.ImageDelivery) { got = d })
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		runner.drain()
		if got.Img != nil || got.Err != nil {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if got.Img == nil {
		t.Fatalf("armed tab got no image: %+v", got)
	}

	// closed tab: deliveries are dropped
	s.CancelTab("tabA")
	calls := 0
	s.RequestImage("tabA", "https://x/img2.png", 32, 32, true, func(ui.ImageDelivery) { calls++ })
	runner.drain()
	if calls != 0 {
		t.Fatalf("closed tab received a delivery (%d)", calls)
	}
}

// TestImageServiceImplementsWiring pins the compile-time contract.
func TestImageServiceImplementsWiring(t *testing.T) {
	var _ ui.ImageWiring = newImageService(&stubFetcher{}, &uiRunner{}, t.TempDir())
}
