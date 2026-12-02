package main

import (
	"context"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"myolx/internal/appcore"
	"myolx/internal/cache"
	"myolx/internal/crash"
	"myolx/internal/olx/client"
	"myolx/internal/olx/models"
	"myolx/internal/persistence"
	"myolx/internal/session"
)

type TabService struct {
	app *application.App

	dataDir string
	store   *persistence.Store

	reporter *crash.Reporter

	session *session.Store

	search  *appcore.SearchService
	images  *appcore.ImageService
	account *appcore.AccountService
	ratings *appcore.RatingService
	hub     *appcore.Hub
	layout  *appcore.Layout

	loadedTabs   []persistence.TabState
	loadedActive string

	setupOnce sync.Once
	setupVal  appcore.SetupPayload
}

func NewTabService(dataDir string, ws persistence.Workspace, reporter *crash.Reporter) *TabService {
	ts := &TabService{
		dataDir:      dataDir,
		reporter:     reporter,
		loadedTabs:   ws.Tabs,
		loadedActive: ws.ActiveTab,
		layout:       appcore.NewLayout(ws.SidebarWidth),
	}
	// session store
	sess := session.New(dataDir)
	if _, err := sess.Load(); err != nil {
		// non-fatal
	}
	ts.session = sess

	hc := client.New(client.Options{Jar: sess})
	cc := cache.New()
	svc := appcore.NewSearchService(hc, cc)
	svc.SetCrash(reporter)
	pm := appcore.NewPageMemory(dataDir)
	svc.SetPageMemory(pm)

	ic := client.NewImageClient(client.ImageOptions{})
	images := appcore.NewImageService(ic, dataDir, reporter)
	svc.SetOnCloseTab(images.CancelTab)

	account := appcore.NewAccountService(hc, sess, appcore.NewLocalFavorites(dataDir), dataDir)
	account.SetCrash(reporter)
	account.StartHistoryLoop() // periodic favorites snapshots while the app is open

	ts.search = svc
	ts.images = images
	ts.account = account
	ts.ratings = appcore.NewRatingService(client.NewRatingClient(client.RatingOptions{}))
	ts.hub = appcore.NewHub(svc, svc, ts)
	// Every delivered detail page feeds the history of favorited ads.
	ts.hub.SetDetailSink(account.SnapshotDetail)
	return ts
}

func (ts *TabService) SetApp(app *application.App) { ts.app = app }

// EventSink
func (ts *TabService) StripChanged(snap appcore.TabsSnapshot) {
	if ts.app != nil {
		ts.app.Event.Emit("tabs:changed", snap)
	}
}
func (ts *TabService) PageChanged(p appcore.PageState) {
	if ts.app != nil {
		ts.app.Event.Emit("page:changed", p)
	}
}

// crashTrace
func (ts *TabService) Note(action string) {
	if ts.reporter != nil {
		ts.reporter.Note(action)
	}
}
func (ts *TabService) TraceNote(note string) {}

func (ts *TabService) Setup() appcore.SetupPayload {
	ts.setupOnce.Do(func() {
		restore, active := appcore.RestoreTabs(ts.loadedTabs, ts.loadedActive)
		ts.setupVal = ts.hub.Setup(restore, active)
	})
	return ts.setupVal
}

func (ts *TabService) ActivateInitial() { ts.hub.ActivateInitial() }

// Layout bindings; the value is written to the workspace at exit.
func (ts *TabService) SidebarWidth() int         { return ts.layout.SidebarWidth() }
func (ts *TabService) SetSidebarWidth(width int) { ts.layout.SetSidebarWidth(width) }

func (ts *TabService) OpenSearchTab()                        { ts.hub.OpenSearchTab() }
func (ts *TabService) CloseTab(id string)                    { ts.hub.CloseTab(id) }
func (ts *TabService) CloseSelected()                        { ts.hub.CloseSelected() }
func (ts *TabService) CloseOthers(id string)                 { ts.hub.CloseOthers(id) }
func (ts *TabService) SelectTab(id string)                   { ts.hub.SelectTab(id) }
func (ts *TabService) ReorderTab(id string, beforeID string) { ts.hub.ReorderTab(id, beforeID) }
func (ts *TabService) CycleTab(delta int)                    { ts.hub.CycleTab(delta) }
func (ts *TabService) Back(tabID string)                     { ts.hub.Back(tabID) }
func (ts *TabService) Forward(tabID string)                  { ts.hub.Forward(tabID) }
func (ts *TabService) Retry(tabID string)                    { ts.hub.Retry(tabID) }
func (ts *TabService) Refresh(tabID string)                  { ts.hub.Refresh(tabID) }
func (ts *TabService) StartSearch(tabID string, text string) { ts.hub.StartSearch(tabID, text) }
func (ts *TabService) GotoPage(tabID string, page int)       { ts.hub.GotoPage(tabID, page) }
func (ts *TabService) OpenListing(tabID string, l models.ListingSummary) {
	ts.hub.OpenListing(tabID, l)
}
func (ts *TabService) OpenListingTab(l models.ListingSummary, focus bool) {
	ts.hub.OpenListingTab(l, focus)
}
func (ts *TabService) SetCategory(tabID string, categoryID string) {
	ts.hub.SetCategory(tabID, categoryID)
}
func (ts *TabService) ApplyFilter(tabID string, from, to string) { ts.hub.ApplyFilter(tabID, from, to) }
func (ts *TabService) SetSort(tabID string, sort string)         { ts.hub.SetSort(tabID, sort) }
func (ts *TabService) SetScroll(tabID string, scroll float64) {
	ts.hub.SetScroll(tabID, float32(scroll))
}

func (ts *TabService) RequestImage(tabID, url string, w, h int, cover bool) (string, error) {
	return ts.images.RequestImage(tabID, url, w, h, cover)
}

// RequestThumbnail loads one favorites-row thumbnail through the image
// store's disk cache: after the first fetch the bytes are served from
// the app data dir, so reopening favorites never refetches the CDN.
func (ts *TabService) RequestThumbnail(tabID, url string, w, h int) (string, error) {
	return ts.images.RequestThumbnail(tabID, url, w, h)
}

// Categories returns the OLX category tree for the always-visible
// category picker, fetching (and caching) the homepage once per TTL
// window. Synchronous: called at most a few times per session.
func (ts *TabService) Categories() ([]models.CategoryInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return ts.search.Categories(ctx)
}

// Account bindings
func (ts *TabService) AttemptLogin(user, pass string) appcore.LoginDelivery {
	return ts.account.AttemptLogin(user, pass)
}
func (ts *TabService) Logout() appcore.LoginDelivery {
	return ts.account.Logout()
}
func (ts *TabService) ImportSession(raw string) appcore.LoginDelivery {
	return ts.account.ImportSession(raw)
}
func (ts *TabService) SignIn() appcore.LoginDelivery {
	return ts.account.SignIn()
}
func (ts *TabService) SessionAuthenticated() bool { return ts.account.SessionAuthenticated() }
func (ts *TabService) ImportedSession() bool      { return ts.account.ImportedSession() }
func (ts *TabService) SavedSignIn() bool          { return ts.account.SavedSignIn() }
func (ts *TabService) FetchFavorites() appcore.FavoritesDelivery {
	return ts.account.FetchFavorites()
}
func (ts *TabService) ToggleFavorite(l models.ListingSummary, favorited bool) appcore.ToggleDelivery {
	return ts.account.ToggleFavorite(l, favorited)
}
func (ts *TabService) FavoriteState(id string) (bool, bool) {
	return ts.account.FavoriteState(id)
}
func (ts *TabService) PriceHistory(id string) []appcore.PricePoint {
	return ts.account.PriceHistory(id)
}

// ChangeHistory returns the recorded field changes (price, title,
// description) of one ad, grouped by observation moment — the data
// behind the detail page's change-history popup. Local document read:
// nothing is fetched, so the groups exist only for ads the history
// already observed (favorited ads, while the app runs).
func (ts *TabService) ChangeHistory(id string) appcore.ListingChangesDelivery {
	return ts.account.ChangeHistory(id)
}

// SellerRating returns the verified star rating summary of one seller
// (identified by the user UUID carried by the listing detail). The
// ratings CDN is public account data: no session material leaves the
// app, and an empty uuid is an honest "cannot verify" delivery.
func (ts *TabService) SellerRating(uuid string) appcore.SellerRatingDelivery {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return ts.ratings.SellerRating(ctx, uuid)
}

// SellerReviews returns one page of the seller's received reviews,
// filtered by the rating cluster the summary belongs to ("Vânzător")
// when known. offset selects the window (20 per page, as the live site
// requests).
func (ts *TabService) SellerReviews(uuid, cluster string, offset int) appcore.SellerReviewsDelivery {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return ts.ratings.SellerReviews(ctx, uuid, cluster, offset, 0)
}

func (ts *TabService) Mirror() (appcore.TabsSnapshot, bool) { return ts.hub.Mirror() }

func (ts *TabService) Stop() {
	ts.search.Stop()
	ts.images.Stop()
	ts.account.Stop()
}
