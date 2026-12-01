package appcore

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync/atomic"
	"testing"

	"olxnative/internal/olx/client"
)

// fakeFetcher counts the image fetches and answers with one tiny PNG.
type fakeFetcher struct {
	fetches atomic.Int64
	lastURL atomic.Value // string
}

func (f *fakeFetcher) GetImage(ctx context.Context, url string) (*client.ImageResponse, error) {
	f.fetches.Add(1)
	f.lastURL.Store(url)
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	img.Set(0, 0, color.White)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return &client.ImageResponse{Body: buf.Bytes(), ContentType: "image/png"}, nil
}

// TestRequestThumbnailDiskCache pins the favorites-row promise: the
// apollo URL is rewritten to a small card variant, the first load
// fetches it once, and the second load is served from the disk cache —
// reopening favorites never refetches the CDN.
func TestRequestThumbnailDiskCache(t *testing.T) {
	f := &fakeFetcher{}
	svc := NewImageService(f, t.TempDir())
	const url = "https://frankfurt.apollo.olxcdn.com:443/v1/files/h53d3jir4ht73-RO/image"

	first, err := svc.RequestThumbnail("t1", url, 240, 180)
	if err != nil {
		t.Fatalf("first RequestThumbnail: %v", err)
	}
	if !strings.HasPrefix(first, "data:image/png;base64,") {
		t.Fatalf("first load is not a PNG data URL: %q", first[:40])
	}
	if got := f.lastURL.Load().(string); got != url+";s=216x152" {
		t.Fatalf("fetch did not use the small card variant: %q", got)
	}
	if n := f.fetches.Load(); n != 1 {
		t.Fatalf("first load fetched %d times", n)
	}

	second, err := svc.RequestThumbnail("t2", url, 240, 180)
	if err != nil {
		t.Fatalf("second RequestThumbnail: %v", err)
	}
	if second != first {
		t.Fatal("second load differs from the first")
	}
	if n := f.fetches.Load(); n != 1 {
		t.Fatalf("second load refetched the CDN (%d fetches total)", n)
	}
}
