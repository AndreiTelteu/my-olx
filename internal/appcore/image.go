package appcore

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"sync"
	"time"

	"olxnative/internal/crash"
	"olxnative/internal/imgcache"
	"olxnative/internal/olx/client"
)

// galleryVariantW/H is the CDN sizing parameter for gallery rows
// (display box 480×300 DIP; the 720×450 physical variant covers DPR
// 1–1.5 while staying a fraction of the original's size).
const (
	galleryVariantW = 720
	galleryVariantH = 450
)

// ImageService wraps imgcache.Store with a per-tab open-slot guard and
// delivers base64 PNG data URLs instead of decoded images (the Wails
// frontend cannot draw Go image.Image values directly).
type ImageService struct {
	Store *imgcache.Store
	mu    sync.Mutex
	open  map[string]bool
}

// NewImageService builds the store. An optional crash reporter routes the
// store's worker/cleanup goroutines through it.
func NewImageService(f imgcache.Fetcher, dataDir string, crashReporter ...*crash.Reporter) *ImageService {
	opts := imgcache.Options{Dir: dataDir + "/images"}
	if len(crashReporter) > 0 && crashReporter[0] != nil {
		r := crashReporter[0]
		opts.Spawn = func(name string, fn func()) { r.Go(name, fn) }
	}
	Store := imgcache.New(f, func(fn func()) { fn() }, opts)
	return &ImageService{Store: Store, open: map[string]bool{}}
}

// RequestImage loads url scaled into a w×h display box and blocks until
// the delivery arrives (or a timeout fires). cover crops the image to
// fill the box (card thumbnails); otherwise it is letterboxed and the
// URL is rewritten to the CDN's display-sized variant.
func (s *ImageService) RequestImage(tabID, url string, w, h int, cover bool) (string, error) {
	if !cover {
		url = client.GalleryVariantURL(url, galleryVariantW, galleryVariantH)
	}
	s.mu.Lock()
	s.open[tabID] = true
	s.mu.Unlock()

	ch := make(chan imgcache.Delivery, 1)
	s.Store.Request(url, w, h, cover, func(d imgcache.Delivery) {
		s.mu.Lock()
		ok := s.open[tabID]
		s.mu.Unlock()
		if !ok {
			return // tab closed while the fetch ran: drop honestly
		}
		ch <- d
	})
	select {
	case d := <-ch:
		if d.Err != nil {
			return "", d.Err
		}
		if d.Img == nil {
			return "", fmt.Errorf("no image delivered")
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, d.Img); err != nil {
			return "", err
		}
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
	case <-time.After(30 * time.Second):
		return "", fmt.Errorf("image request timed out")
	}
}

// CancelTab drops all future image deliveries for the tab.
func (s *ImageService) CancelTab(tabID string) {
	s.mu.Lock()
	delete(s.open, tabID)
	s.mu.Unlock()
}

// Stop clears every open slot (app exit path).
func (s *ImageService) Stop() {
	s.mu.Lock()
	s.open = map[string]bool{}
	s.mu.Unlock()
}
