package app

// imageService implements ui.ImageWiring on top of client.ImageClient
// and imgcache.Store. Tab semantics mirror the page wiring: a tab's
// image deliveries are dropped once CloseTab runs (the searchService's
// CloseTab hook calls CancelTab so one close releases every slot the
// tab owns). Fetches themselves are shared across tabs (deduplicated
// by URL+box in the store) and bounded: they are small, non-retried
// and their result serves every viewer, so a closed tab does not
// cancel a shared in-flight fetch — the delivery guard makes it
// unobservable. The app-lifetime context bounds everything at exit.

import (
	"path/filepath"
	"sync"

	"olxnative/internal/crash"
	"olxnative/internal/imgcache"
	"olxnative/internal/olx/client"
	"olxnative/internal/ui"
)

// compile-time proof the production fetcher satisfies the seam.
var _ imgcache.Fetcher = (*client.ImageClient)(nil)

type imageService struct {
	store *imgcache.Store
	// open tracks tabs with live delivery slots.
	mu   sync.Mutex
	open map[string]bool
}

// newImageService builds the store on the Fetcher seam (the real
// client.ImageClient in production; tests substitute fakes so the disk
// cache can be exercised fully offline). An optional crash reporter
// routes the store's worker/cleanup goroutines through it so a panicking
// decode writes a crash report before the process exits.
func newImageService(f imgcache.Fetcher, runner *uiRunner, dataDir string, crashReporter ...*crash.Reporter) *imageService {
	opts := imgcache.Options{
		// the disk cache lives under the app data dir, in its own
		// subdirectory, capped by the store's policy
		Dir: filepath.Join(dataDir, "images"),
	}
	if len(crashReporter) > 0 && crashReporter[0] != nil {
		r := crashReporter[0]
		opts.Spawn = func(name string, fn func()) { r.Go(name, fn) }
	}
	store := imgcache.New(f, runner.RunOnUI, opts)
	return &imageService{store: store, open: map[string]bool{}}
}

// RequestImage implements ui.ImageWiring. The tab's delivery slot is
// implicit: the first request arms it, CloseTab (CancelTab) closes it.
// Rows are built only while their tab is in the tree, so a late
// request after a close cannot happen.
//
// Gallery requests (cover=false) are rewritten to the CDN's own
// sizing parameter (";s=WxH", observed in the real pages) so the app
// fetches a ~display-sized variant instead of the multi-megapixel
// original OLX embeds — a politeness rule, never a content change.
// Thumbnail requests keep the card's own URL (it already carries its
// small variant).
func (s *imageService) RequestImage(tabID, url string, w, h int, cover bool, deliver func(ui.ImageDelivery)) {
	if !cover {
		url = client.GalleryVariantURL(url, galleryVariantW, galleryVariantH)
	}
	s.store.Request(url, w, h, cover, func(d imgcache.Delivery) {
		s.mu.Lock()
		ok := s.open[tabID]
		s.mu.Unlock()
		if !ok {
			return // tab closed while the fetch ran: drop honestly
		}
		deliver(ui.ImageDelivery{Err: d.Err, Img: d.Img, FromCache: d.FromCache})
	})
	s.mu.Lock()
	s.open[tabID] = true
	s.mu.Unlock()
}

// CancelTab implements ui.ImageWiring.
func (s *imageService) CancelTab(tabID string) {
	s.mu.Lock()
	delete(s.open, tabID)
	s.mu.Unlock()
}

// stop clears every open slot (app exit path).
func (s *imageService) stop() {
	s.mu.Lock()
	s.open = map[string]bool{}
	s.mu.Unlock()
}

// galleryVariantW/H is the CDN sizing parameter for gallery rows
// (display box 480×300 DIP; the 720×450 physical variant covers DPR
// 1–1.5 while staying a fraction of the original's size).
const (
	galleryVariantW = 720
	galleryVariantH = 450
)

var _ ui.ImageWiring = (*imageService)(nil)
