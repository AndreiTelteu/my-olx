package ui

import (
	"image"
	"time"

	"olxnative/internal/olx/models"
)

// ActionTracer records the last user-visible actions for the crash
// report (internal/crash). Nil means no tracing (tests). Implementations
// must be goroutine-safe; Note is called from UI-thread code only.
type ActionTracer interface {
	// Note records one action verbatim (plain, non-sensitive text:
	// gestures and tab operations — never fetched page URLs, never
	// credentials).
	Note(action string)
}

// Wiring bundles the app-owned contracts handed to BuildShell. Every
// member may be nil (stage-1 builds without wiring); nil members
// render honest empty states, never fake data.
type Wiring struct {
	// Tabs is the stage-4a per-tab page fetch wiring.
	Tabs TabWiring
	// Favorites is the stage-3 remote favorites wiring.
	Favorites FavoritesWiring
	// Auth is the stage-3 login/logout wiring.
	Auth AuthWiring
	// Images is the stage-4b async image wiring (thumbnails and
	// detail galleries). Nil renders honest placeholders only.
	Images ImageWiring
	// Trace records the last actions for the crash report. May be nil.
	Trace ActionTracer
}

// TabWiring is the app-owned contract the UI consumes for live OLX
// page fetches, scoped per tab. The UI never performs HTTP; the
// wiring layer (internal/app) implements it with internal/olx/client
// + parser + cache.
//
// Every tab id owns exactly one cancellation slot inside the wiring:
// a new request in the same tab supersedes (cancels) the previous one,
// and CloseTab cancels everything for the tab. Deliveries produced by
// superseded requests or addressed to closed tabs are dropped inside
// the wiring — the UI never receives stale or cross-tab data.
//
// Every deliver function runs on the UI thread.
type TabWiring interface {
	// SearchText fetches one search result page for the tab.
	SearchText(tabID string, q models.SearchQuery, deliver func(SearchDelivery))
	// OpenListingURL fetches the detail page of one listing URL for
	// the tab. Used both for card clicks (with the card's URL) and for
	// restored listing tabs (with the history URL).
	OpenListingURL(tabID string, url string, deliver func(ListingDelivery))
	// SearchFromURL fetches a search page derived from an OLX search
	// URL. Used when a restored tab carries only the history URL (a
	// schema-v1 document) and the exact query is unknown; the wiring
	// reverses the URL honestly and reports when it cannot.
	SearchFromURL(tabID string, url string, deliver func(SearchDelivery))
	// CloseTab releases the tab's request slot: all in-flight work for
	// the tab is cancelled and its deliveries are dropped from then on.
	CloseTab(tabID string)
}

// PageMemory is optionally implemented by a TabWiring that remembers
// pages across restarts. Recall is synchronous and local (never HTTP):
// a restored tab shows the remembered version at once, labeled with its
// fetch time, while a fresh one loads.
type PageMemory interface {
	RememberedSearch(q models.SearchQuery, url string) (SearchDelivery, bool)
	RememberedListing(url string) (ListingDelivery, bool)
}

// TabsSnapshot is the app-readable mirror of the tab strip state,
// published by the UI on every change that affects persistence (open,
// close, select, navigation, title, scroll). It is plain data so
// internal/app can map it onto the persistence schema without the UI
// importing internal/persistence.
type TabsSnapshot struct {
	// Tabs are the open tabs in display order.
	Tabs []TabSnapshot
	// ActiveID is the selected tab's ID.
	ActiveID string
}

// TabSnapshot is one tab at publication time.
type TabSnapshot struct {
	// ID is the tab's stable identifier (persisted as-is).
	ID string
	// Kind is the persistence kind: "search", "listing", "favorites",
	// "account".
	Kind string
	// Title is the strip title.
	Title string
	// History holds the page URLs of the tab's history, oldest first.
	// Empty for the fixed tabs.
	History []string
	// HistoryIndex points at the current entry in History.
	HistoryIndex int
	// Scroll is the current vertical scroll offset of the tab content.
	Scroll float32
	// Query is the exact originating search of the current page for
	// browsable tabs; nil otherwise.
	Query *models.SearchQuery
}

// DeliveryErrorKind classifies the honest failures the UI can render
// without leaking implementation details.
type DeliveryErrorKind int

const (
	ErrKindOther DeliveryErrorKind = iota
	ErrKindCaptcha
	ErrKindAntiBot
	ErrKindRateLimit
	ErrKindNotFound
	// ErrKindLoginRequired: the feature needs a verified OLX session.
	ErrKindLoginRequired
	// ErrKindFeatureUnavailable: the feature cannot work in this
	// stage (honest explanation travels in Msg).
	ErrKindFeatureUnavailable
)

// DeliveryError is the wiring layer's translation of a fetch failure.
// internal/app maps its typed client errors onto this; the UI only
// knows the kinds above (it never imports internal/olx/client).
type DeliveryError struct {
	Kind DeliveryErrorKind
	Msg  string
}

// ImageWiring is the app-owned contract for async image loads
// (stage 4b). The UI never performs HTTP and never decodes images on
// the UI thread: requests are answered with already-scaled images
// through deliver, which always runs on the UI thread. A tab's
// deliveries are dropped after CloseTab, mirroring TabWiring.
type ImageWiring interface {
	// RequestImage loads url scaled into a w×h display box. cover
	// crops the image to fill the box (result-card thumbnails);
	// otherwise it is letterboxed (gallery rows).
	RequestImage(tabID string, url string, w, h int, cover bool, deliver func(ImageDelivery))
	// CancelTab drops all future image deliveries for the tab.
	CancelTab(tabID string)
}

// ImageDelivery is one finished image load.
type ImageDelivery struct {
	// Err carries the honest failure (host refused, decode failed...).
	Err error
	// Img is the scaled image, ready to draw 1:1; nil on error.
	Img image.Image
	// FromCache is true when the image came from the local caches.
	FromCache bool
}

func (e *DeliveryError) Error() string { return e.Msg }

// SearchDelivery is one finished (or failed) search page fetch.
type SearchDelivery struct {
	// Err carries the honest failure (rate limit, CAPTCHA, network...).
	Err error
	// Result is the parsed page; nil on error.
	Result *models.SearchResult
	// Filters is the page's public filter form and category tree
	// (stage 4b); nil when the page carries none or parsing failed.
	// The UI renders the honest filter panel from it.
	Filters *models.SearchFilters
	// FetchedAt is when OLX served the page.
	FetchedAt time.Time
	// FromCache is true when the page came from the local TTL cache
	// instead of a fresh request; the UI shows this honestly.
	FromCache bool
}

// ListingDelivery is one finished (or failed) listing detail fetch.
type ListingDelivery struct {
	Err       error
	Detail    *models.ListingDetail
	FetchedAt time.Time
	FromCache bool
}
