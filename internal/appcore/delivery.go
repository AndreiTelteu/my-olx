package appcore

import (
	"time"

	"myolx/internal/olx/models"
)

// Persistence kind values of the schema (persistence.TabState.Kind).
const (
	KindSearch    = "search"
	KindListing   = "listing"
	KindFavorites = "favorites"
	KindAccount   = "account"
)

// Reserved ids of the fixed singleton tabs (restore resolves a
// persisted active id onto them; see persist.go).
const (
	FixedFavoritesID = "tab-favorites"
	FixedAccountID   = "tab-account"
)

// DeliveryErrorKind classifies the honest failures the frontend can
// render without leaking implementation details. Ported from the
// legacy internal/ui contract verbatim.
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

// LoginState enumerates the honest account states the frontend can
// render. Ported from the legacy internal/ui contract verbatim.
type LoginState int

const (
	// LoginLoggedOut: no verified session exists.
	LoginLoggedOut LoginState = iota
	// LoginPending: an attempt is running.
	LoginPending
	// LoginUnavailable: the ordinary web flow is stopped by OLX's own
	// protections (e.g. DataDome CAPTCHA) or needs a manager decision.
	LoginUnavailable
	// LoginLoggedIn: a verified session exists.
	LoginLoggedIn
	// LoginExpired: a session existed but OLX no longer accepts it.
	LoginExpired
	// LoginImported: browser cookies are stored but olx.ro has not
	// confirmed the account.
	LoginImported
)

// LoginDelivery is one finished (or failed) login/logout step.
type LoginDelivery struct {
	State LoginState `json:"state"`
	// Msg is the honest, secret-free explanation for the user.
	Msg string `json:"msg"`
}

// Favorite sources of FavoriteRow.Source.
const (
	// FavSourceLocal: saved in the app itself, works without an account.
	FavSourceLocal = "local"
	// FavSourceAccount: saved on the signed-in OLX account.
	FavSourceAccount = "account"
)

// PricePoint is one chartable point of an ad's price history
// (deliverable form of ListingHistory's snapshots).
type PricePoint struct {
	// At is when the value was observed.
	At time.Time `json:"at"`
	// Price is the numeric price in the currency's major unit.
	Price float64 `json:"price"`
}

// FavoriteRow is one entry of the merged favorites list with its honest
// source ("local" or "account") — the frontend shows it as a badge, it
// must not be inferred from the ad data.
type FavoriteRow struct {
	Listing models.ListingSummary `json:"listing"`
	Source  string                `json:"source"`
	// AddedAt is when the ad was saved locally (zero for account rows).
	AddedAt time.Time `json:"addedAt"`
	// PriceHistory is the recorded price history of the ad, oldest
	// first; nil when nothing was recorded yet (no chart column).
	PriceHistory []PricePoint `json:"priceHistory,omitempty"`
}

// FavoritesDelivery is one finished favorites fetch: the merged list
// (account rows first when the account answered, then the app-local
// ones) plus the honest account failure, if any. Local favorites exist
// with or without a signed-in account, so they are never an error.
type FavoritesDelivery struct {
	// Rows is the merged favorites list.
	Rows []FavoriteRow `json:"rows"`
	// AccountErr describes why the account's own favorites are missing;
	// nil when the account list was fetched (or there is no session).
	AccountErr *DeliveryError `json:"accountErr,omitempty"`
	// FetchedAt is when the account list was served (zero: local only).
	FetchedAt time.Time `json:"fetchedAt"`
}

// ToggleDelivery is one finished (or failed) favorite toggle.
type ToggleDelivery struct {
	// Err carries the honest failure; on error the UI must roll back
	// the optimistic state.
	Err error `json:"err,omitempty"`
	// Favorited is the verified remote state after success.
	Favorited bool `json:"favorited"`
}

// DeliveryError is the core's translation of a fetch failure.
// mapClientError (search.go) maps the typed client errors onto this;
// the frontend only knows the kinds (it never imports
// internal/olx/client — AGENTS.md boundary).
type DeliveryError struct {
	Kind DeliveryErrorKind `json:"kind"`
	Msg  string            `json:"msg"`
}

func (e *DeliveryError) Error() string { return e.Msg }

// SearchDelivery is one finished (or failed) search page fetch.
type SearchDelivery struct {
	// Err carries the honest failure (rate limit, CAPTCHA, network...).
	Err error
	// Result is the parsed page; nil on error.
	Result *models.SearchResult
	// Filters is the page's public filter form and category tree;
	// nil when the page carries none or parsing failed.
	Filters *models.SearchFilters
	// FetchedAt is when OLX served the page.
	FetchedAt time.Time
	// FromCache is true when the page came from the local TTL cache
	// instead of a fresh request; the provenance line shows this
	// honestly.
	FromCache bool
}

// ListingDelivery is one finished (or failed) listing detail fetch.
type ListingDelivery struct {
	Err       error
	Detail    *models.ListingDetail
	FetchedAt time.Time
	FromCache bool
}

// TabsSnapshot is the persistence mirror of the tab strip state,
// published by the core on every change that affects persistence
// (open, close, select, navigation, title, scroll). Plain data so
// persist.go can map it onto the schema without this package
// importing internal/persistence.
type TabsSnapshot struct {
	// Tabs are the open tabs in display order.
	Tabs []TabSnapshot `json:"tabs"`
	// ActiveID is the selected tab's ID.
	ActiveID string `json:"activeId"`
}

// TabSnapshot is one tab at publication time.
type TabSnapshot struct {
	// ID is the tab's stable identifier (persisted as-is).
	ID string `json:"id"`
	// Kind is the persistence kind: "search", "listing", "favorites",
	// "account".
	Kind string `json:"kind"`
	// Title is the strip title.
	Title string `json:"title"`
	// Busy is true while a fetch for the tab is in flight (strip
	// spinner). Not persisted.
	Busy bool `json:"busy"`
	// Closeable is false for the fixed singleton tabs.
	Closeable bool `json:"closeable"`
	// History holds the page URLs of the tab's history, oldest first.
	// Empty for the fixed tabs.
	History []string `json:"history,omitempty"`
	// HistoryIndex points at the current entry in History.
	HistoryIndex int `json:"historyIndex"`
	// Scroll is the current vertical scroll offset of the tab content.
	Scroll float32 `json:"scroll"`
	// Query is the exact originating search of the current page for
	// browsable tabs; nil otherwise.
	Query *models.SearchQuery `json:"query,omitempty"`
}

// TabRestore is the persisted state of one tab, mapped from the
// workspace document (persist.go). Fixed singleton tabs are never
// restored here: the hub always creates them.
type TabRestore struct {
	ID           string              `json:"id"`
	Kind         string              `json:"kind"`
	Title        string              `json:"title"`
	History      []string            `json:"history"`
	HistoryIndex int                 `json:"historyIndex"`
	Scroll       float32             `json:"scroll"`
	Query        *models.SearchQuery `json:"query,omitempty"`
}

// SetupPayload is the complete state the frontend hydrates at launch:
// the strip, the active tab and one page state per browsable tab
// (restored tabs not yet activated are staged: honest empty pages,
// titles carried by the strip).
type SetupPayload struct {
	Tabs     []TabSnapshot         `json:"tabs"`
	ActiveID string                `json:"activeId"`
	Pages    map[string]*PageState `json:"pages"`
}

// Page state values of PageState.Mode.
const (
	ModeLoading = "loading"
	ModeResults = "results"
	ModeDetail  = "detail"
)

// Page state values of PageState.StatusKind (the provenance/status
// dot classes, ported from the legacy statusKind enum).
const (
	StatusNeutral = "neutral"
	StatusLoading = "loading"
	StatusError   = "error"
	StatusCache   = "cache"
)

// PageState is the serializable per-tab page state the core publishes
// after every change the frontend must render: current mode, honest
// status/provenance lines, results or detail data, pagination and
// navigation affordances. It is a full snapshot (not a diff), built
// under the hub lock, so the frontend can apply it atomically.
type PageState struct {
	// TabID addresses the event.
	TabID string `json:"tabId"`
	// Mode selects what the content area renders.
	Mode string `json:"mode"`
	// Status is the honest status line above the content (count,
	// "Se încarcă…", error copy — pre-built by the core so the
	// frontend shows today's exact texts).
	Status string `json:"status"`
	// StatusKind classifies the status line (provenance dot).
	StatusKind string `json:"statusKind"`
	// Error is the structured honest failure behind StatusKind
	// "error" (kind for icon/action decisions). Nil otherwise.
	Error *DeliveryError `json:"error,omitempty"`
	// Meta is the provenance line under the content ("peste N
	// rezultate · din cache, preluat la …").
	Meta string `json:"meta"`
	// Results carries the current page's listings in results mode.
	Results []models.ListingSummary `json:"results,omitempty"`
	// Detail carries the open listing in detail mode.
	Detail *models.ListingDetail `json:"detail,omitempty"`
	// Started is true once the tab began its first real navigation;
	// the first-run empty state shows only before that — never after
	// an honest zero-result search.
	Started bool `json:"started"`
	// Delivered is true when the current page's data arrived: only
	// then is an empty list an honest "no results".
	Delivered bool `json:"delivered"`
	// Loading/Refreshing are the two fetch-in-flight shapes: Loading
	// replaces the content area, Refreshing keeps it (fresh copy
	// behind the content already on screen).
	Loading    bool `json:"loading"`
	Refreshing bool `json:"refreshing"`
	// QueryText mirrors the query input for the current page (back/
	// forward restore the applied text honestly).
	QueryText string `json:"queryText"`
	// CategoryID is the current category slug chain (filter UI).
	CategoryID string `json:"categoryId,omitempty"`
	// Filters is the parsed public filter form of the current page
	// (data travels now; the filter panel is rendered in M3).
	Filters *models.SearchFilters `json:"filters,omitempty"`
	// Pagination state of the current results page: "pagina X din Y"
	// only when OLX publishes it.
	PageCurrent int  `json:"pageCurrent"`
	PageTotal   int  `json:"pageTotal"`
	PageHasNext bool `json:"pageHasNext"`
	// DeliverySeq increments on every content-changing delivery; the
	// frontend uses it to detect a fresh page (apply Scroll once).
	DeliverySeq int `json:"deliverySeq"`
	// Scroll is the offset to apply after a fresh delivery (restored
	// tab or back/forward step; the DOM clamps it to the content).
	Scroll float32 `json:"scroll"`
	// Back/ForwardEnabled drive the honest navigation buttons.
	BackEnabled    bool `json:"backEnabled"`
	ForwardEnabled bool `json:"forwardEnabled"`
	// M3a filter UI helpers: price range currently applied and the
	// honest note about filter groups that cannot be applied here.
	PriceFrom  string `json:"priceFrom,omitempty"`
	PriceTo    string `json:"priceTo,omitempty"`
	FilterNote string `json:"filterNote,omitempty"`
	// Sort is the applied olx.ro sort value ("relevance:desc",
	// "created_at:desc", "filter_float_price:asc/desc"); empty means
	// the site default (oferte pentru tine).
	Sort string `json:"sort,omitempty"`
}
