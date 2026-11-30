package app

// Stage-5 integration scenarios: the exact workspace the user left must
// come back after a restart. These tests exercise the full chain with
// the real persistence store, the real restore/snapshot mappings and
// httptest-backed fetches; nothing here touches olx.ro.

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"olxnative/internal/imgcache"
	"olxnative/internal/olx/client"
	"olxnative/internal/olx/models"
	"olxnative/internal/persistence"
	"olxnative/internal/session"
	"olxnative/internal/ui"
	"olxnative/internal/winbounds"
)

// seedWorkspace builds the exact mixed workspace of the stage-5 gate:
// a filtered search on page 2, a category browse, a listing detail with
// history depth, the fixed singletons — plus window geometry.
func seedWorkspace() persistence.Workspace {
	priceQ := testQuery("bicicleta")
	priceQ.Page = 2
	priceQ.Filters = map[string][]string{"filter_float_price:to": {"1000"}}
	catQ, err := models.NewSearchQuery("", "imobiliare/apartamente-garsoniere-de-vanzare", 3)
	if err != nil {
		panic(err)
	}
	return persistence.Workspace{
		Version: persistence.CurrentVersion,
		Window: persistence.WindowState{
			PositionSet: true, X: -1920, Y: 40,
			Width: 1180, Height: 780, Scale: 1.25,
		},
		Tabs: []persistence.TabState{
			{
				ID: "t1", Kind: "search", Title: "bicicleta",
				History: []string{
					"https://www.olx.ro/oferte/q-bicicleta/",
					"https://www.olx.ro/oferte/q-bicicleta/?page=2",
				},
				HistoryIndex: 1, Scroll: 640.5,
				Query: &persistence.QueryState{
					Text: "bicicleta", Page: 2,
					Filters: map[string][]string{"filter_float_price:to": {"1000"}},
				},
			},
			{
				ID: "t2", Kind: "listing", Title: "Garsoniera",
				History: []string{
					"https://www.olx.ro/imobiliare/apartamente-garsoniere-de-vanzare/",
					"https://www.olx.ro/d/oferta/garsoniera-centru-IDa1b2c.html",
					"https://www.olx.ro/d/oferta/garsoniera-oberg-IDd4e5f6.html",
				},
				HistoryIndex: 2, Scroll: 300,
			},
			{
				ID: "t3", Kind: "search", Title: "apartamente",
				History:      []string{"https://www.olx.ro/imobiliare/apartamente-garsoniere-de-vanzare/?page=3"},
				HistoryIndex: 0, Scroll: 0,
				Query: &persistence.QueryState{CategoryID: catQ.CategoryID, Page: 3},
			},
			{ID: "tab-favorites", Kind: "favorites", Title: "Favorite"},
			{ID: "tab-account", Kind: "account", Title: "Cont"},
		},
		ActiveTab: "t2",
	}
}

// TestWorkspaceRoundTripFullFidelity pins the stage-5 gate at mapping
// level: the persisted document restores into the exact UI workspace
// (all browsable tabs, active tab, per-tab history incl. back/forward
// positions, filters/category/page, scroll), and a second exit cycle
// through the snapshot mapping writes the same document back.
func TestWorkspaceRoundTripFullFidelity(t *testing.T) {
	store := persistence.NewStore(t.TempDir())
	in := seedWorkspace()
	if err := store.Save(in); err != nil {
		t.Fatalf("Save: %v", err)
	}

	res, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if res.Recovered {
		t.Fatalf("clean document must not be recovered: %s", res.Reason)
	}
	ws := res.Workspace

	// Restore mapping (what BuildShell receives).
	restore, active := restoreTabs(ws.Tabs, ws.ActiveTab)
	if len(restore) != 3 {
		t.Fatalf("restore = %d browsable tabs, want 3", len(restore))
	}
	if active != "t2" {
		t.Fatalf("active = %q, want the listing tab t2", active)
	}

	t1 := restore[0]
	if t1.ID != "t1" || t1.Kind != "search" || t1.HistoryIndex != 1 || t1.Scroll != 640.5 ||
		len(t1.History) != 2 || t1.History[1] != "https://www.olx.ro/oferte/q-bicicleta/?page=2" {
		t.Errorf("search tab restore wrong: %+v", t1)
	}
	if t1.Query == nil || t1.Query.Text != "bicicleta" || t1.Query.Page != 2 ||
		t1.Query.Filters["filter_float_price:to"][0] != "1000" {
		t.Errorf("search tab query (filters/page) lost: %+v", t1.Query)
	}

	t2 := restore[1]
	if t2.ID != "t2" || t2.Kind != "listing" || len(t2.History) != 3 || t2.HistoryIndex != 2 ||
		t2.History[2] != "https://www.olx.ro/d/oferta/garsoniera-oberg-IDd4e5f6.html" || t2.Scroll != 300 {
		t.Errorf("listing tab restore wrong: %+v", t2)
	}

	t3 := restore[2]
	if t3.Query == nil || t3.Query.Text != "" ||
		t3.Query.CategoryID != "imobiliare/apartamente-garsoniere-de-vanzare" || t3.Query.Page != 3 {
		t.Errorf("category tab query lost: %+v", t3.Query)
	}

	// Second cycle: the UI's exit snapshot maps back onto the schema and
	// re-saving produces the same durable tab document (SavedAt apart).
	snap := ui.TabsSnapshot{ActiveID: active}
	for _, r := range restore {
		var q *models.SearchQuery
		if r.Query != nil {
			qq := *r.Query
			q = &qq
		}
		snap.Tabs = append(snap.Tabs, ui.TabSnapshot{
			ID: r.ID, Kind: r.Kind, Title: r.Title,
			History: r.History, HistoryIndex: r.HistoryIndex,
			Scroll: r.Scroll, Query: q,
		})
	}
	snap.Tabs = append(snap.Tabs,
		ui.TabSnapshot{ID: "tab-favorites", Kind: "favorites", Title: "Favorite"},
		ui.TabSnapshot{ID: "tab-account", Kind: "account", Title: "Cont"})

	ws.Tabs = tabStatesFromSnapshot(snap)
	ws.ActiveTab = snap.ActiveID
	if err := store.Save(ws); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	again, err := store.Load()
	if err != nil {
		t.Fatalf("second Load: %v", err)
	}
	if len(again.Workspace.Tabs) != len(in.Tabs) || again.Workspace.ActiveTab != in.ActiveTab {
		t.Fatalf("second-cycle document mismatch: %+v", again.Workspace)
	}
	for i, want := range in.Tabs {
		got := again.Workspace.Tabs[i]
		if got.ID != want.ID || got.Kind != want.Kind || got.HistoryIndex != want.HistoryIndex ||
			got.Scroll != want.Scroll || !equalStrings(got.History, want.History) {
			t.Errorf("tab %d mismatch after second cycle:\n got %+v\nwant %+v", i, got, want)
		}
		if (got.Query == nil) != (want.Query == nil) {
			t.Errorf("tab %d query presence mismatch: got %+v want %+v", i, got.Query, want.Query)
		} else if got.Query != nil &&
			(got.Query.Text != want.Query.Text || got.Query.CategoryID != want.Query.CategoryID ||
				got.Query.Page != want.Query.Page ||
				!equalStringSlicesMap(got.Query.Filters, want.Query.Filters)) {
			t.Errorf("tab %d query mismatch:\n got %+v\nwant %+v", i, got.Query, want.Query)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalStringSlicesMap(a, b map[string][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok || !equalStrings(va, vb) {
			return false
		}
	}
	return true
}

// TestRestoreFromGoldenFixtures pins restore on the shipped golden
// fixtures: the v1 document restores through URL-only history, the v2
// document restores with exact queries, active tab and scroll.
func TestRestoreFromGoldenFixtures(t *testing.T) {
	dir := t.TempDir()
	v1, err := os.ReadFile(filepath.Join("..", "persistence", "testdata", "workspace-v1.json"))
	if err != nil {
		t.Fatalf("read v1 fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, persistence.FileName), v1, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := persistence.NewStore(dir).Load()
	if err != nil || res.Recovered {
		t.Fatalf("v1 fixture must migrate cleanly: %v / %v", err, res.Reason)
	}
	restore, active := restoreTabs(res.Workspace.Tabs, res.Workspace.ActiveTab)
	if len(restore) != 1 || restore[0].Kind != "search" || restore[0].Query != nil {
		t.Errorf("v1 restore wrong: %+v", restore)
	}
	if active != restore[0].ID {
		t.Errorf("v1 active = %q", active)
	}

	dir2 := t.TempDir()
	v2, err := os.ReadFile(filepath.Join("..", "persistence", "testdata", "workspace-v2.json"))
	if err != nil {
		t.Fatalf("read v2 fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir2, persistence.FileName), v2, 0o644); err != nil {
		t.Fatal(err)
	}
	res2, err := persistence.NewStore(dir2).Load()
	if err != nil || res2.Recovered {
		t.Fatalf("v2 fixture must load cleanly: %v / %v", err, res2.Reason)
	}
	restore2, active2 := restoreTabs(res2.Workspace.Tabs, res2.Workspace.ActiveTab)
	if len(restore2) != 2 || active2 != restore2[1].ID {
		t.Fatalf("v2 restore/active wrong: %+v active=%q", restore2, active2)
	}
	if restore2[0].Query == nil || restore2[0].Query.Text != "bicicleta" || restore2[0].Query.Page != 2 {
		t.Errorf("v2 search query lost: %+v", restore2[0].Query)
	}
}

// TestCorruptWorkspaceRecoveryIntegration runs the corrupt/invalid-version
// recovery through the full startup mapping: defaults, honest backup,
// and the next save leaves a clean document while the backup survives.
func TestCorruptWorkspaceRecoveryIntegration(t *testing.T) {
	cases := []struct {
		name string
		body []byte
		kind string
	}{
		{"truncated", []byte(`{"version": 2, "window": {"width": 11`), "corrupt"},
		{"future version", []byte(`{"version": 99, "tabs": []}`), "future"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, persistence.FileName), tc.body, 0o644); err != nil {
				t.Fatal(err)
			}
			store := persistence.NewStore(dir)
			res, err := store.Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if !res.Recovered || res.Workspace.Version != persistence.CurrentVersion {
				t.Fatalf("recovery wrong: recovered=%v version=%d reason=%s",
					res.Recovered, res.Workspace.Version, res.Reason)
			}
			// Startup restore on defaults: no browsable tabs restored.
			restore, _ := restoreTabs(res.Workspace.Tabs, res.Workspace.ActiveTab)
			if len(restore) != 0 {
				t.Errorf("recovered workspace must restore no tabs: %+v", restore)
			}
			// The exit path saves a clean document; the backup survives.
			if err := store.Save(res.Workspace); err != nil {
				t.Fatalf("Save after recovery: %v", err)
			}
			// Stage-6 naming: the corrupt kind lost its doubled segment
			// ("workspace.json.corrupt-<ts>.json"), future keeps
			// ".corrupt-future-<ts>.json".
			pattern := persistence.FileName + ".corrupt-" + tc.kind + "-*.json"
			if tc.kind == "corrupt" {
				pattern = persistence.FileName + ".corrupt-*.json"
			}
			kept, _ := filepath.Glob(filepath.Join(dir, pattern))
			if len(kept) != 1 {
				t.Fatalf("backup of kind %s missing: %v", tc.kind, kept)
			}
			clean, err := persistence.NewStore(dir).Load()
			if err != nil || clean.Recovered {
				t.Fatalf("document after recovery must load cleanly: %v / %v", err, clean.Recovered)
			}
		})
	}
}

// TestShutdownSavesMirrorUnderInflightRequest pins the exit contract:
// the final atomic save wins with the last published mirror, in-flight
// requests are cancelled, nothing is delivered after stop, the save
// happens exactly once and leaves no temp files behind.
func TestShutdownSavesMirrorUnderInflightRequest(t *testing.T) {
	release := make(chan struct{})
	svc, runner, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(pageHTML("Bicicleta")))
	}))
	svc.onCloseTab(func(string) {}) // the wiring used by Run

	// A snapshot the UI already published (tab open, scroll set).
	q := testQuery("bicicleta")
	snap := ui.TabsSnapshot{
		ActiveID: "t1",
		Tabs: []ui.TabSnapshot{
			{ID: "t1", Kind: "search", Title: "bicicleta",
				History:      []string{"https://www.olx.ro/oferte/q-bicicleta/"},
				HistoryIndex: 0, Scroll: 88, Query: &q},
			{ID: "tab-favorites", Kind: "favorites", Title: "Favorite"},
			{ID: "tab-account", Kind: "account", Title: "Cont"},
		},
	}
	mirror := &tabMirror{}
	mirror.update(snap)

	// Request in flight while the app "closes".
	delivered := make(chan ui.SearchDelivery, 1)
	svc.SearchText("t1", testQuery("bicicleta"), func(d ui.SearchDelivery) { delivered <- d })
	time.Sleep(20 * time.Millisecond)

	// Exit path (the order of Run's deferred stops).
	svc.stop()
	close(release)
	time.Sleep(50 * time.Millisecond)
	if n := drainRunner(runner); n != 0 {
		t.Fatalf("%d deliveries reached the UI after shutdown stop", n)
	}
	select {
	case d := <-delivered:
		t.Fatalf("a cancelled request was delivered: %+v", d)
	default:
	}

	// Final save from the mirror (exactly what Run does).
	dataDir := t.TempDir()
	store := persistence.NewStore(dataDir)
	ws := persistence.NewWorkspace()
	ws.Window = persistence.WindowState{PositionSet: true, X: 10, Y: 10, Width: 1180, Height: 780}
	if s, ok := mirror.current(); ok {
		ws.Tabs = tabStatesFromSnapshot(s)
		ws.ActiveTab = s.ActiveID
	}
	if err := store.Save(ws); err != nil {
		t.Fatalf("final Save: %v", err)
	}

	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("temp file left behind at exit: %s", e.Name())
		}
	}
	res, err := store.Load()
	if err != nil {
		t.Fatalf("Load final: %v", err)
	}
	got := res.Workspace
	if got.ActiveTab != "t1" || len(got.Tabs) != 3 {
		t.Fatalf("final document wrong: active=%q tabs=%d", got.ActiveTab, len(got.Tabs))
	}
	if got.Tabs[0].Scroll != 88 || got.Tabs[0].Query == nil || got.Tabs[0].Query.Text != "bicicleta" {
		t.Errorf("final document lost the tab state: %+v", got.Tabs[0])
	}
}

// TestRestoredTabErrorPathsStayHonest pins every honest offline error
// state in a tab during a restore-like scenario: the delivery arrives,
// the kind is honest and the tab remains navigable (a next fetch in
// the same tab succeeds).
func TestRestoredTabErrorPathsStayHonest(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
		want    ui.DeliveryErrorKind
	}{
		{"captcha classified 200", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body><div data-sitekey="abc"></div><script src="recaptcha/api.js"></script></body></html>`))
		}, ui.ErrKindCaptcha},
		{"429", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}, ui.ErrKindRateLimit},
		{"404", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}, ui.ErrKindNotFound},
		{"unsupported markup", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body>totul e pierdut</body></html>"))
		}, ui.ErrKindOther},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, runner, srv := newTestService(t, tc.handler)
			got := make(chan ui.SearchDelivery, 2)
			// Restore-like entry: URL-only history (v1-style reversal).
			svc.SearchFromURL("t1", srv.URL+"/oferte/q-bicicleta/", func(d ui.SearchDelivery) { got <- d })
			if waitQueued(runner, 1, 2*time.Second) != 1 {
				t.Fatal("error delivery must reach the UI")
			}
			d := <-got
			de, ok := d.Err.(*ui.DeliveryError)
			if !ok || de.Kind != tc.want {
				t.Fatalf("kind = %v, want %v (%v)", d.Err, tc.want, d.Err)
			}
			// Tab remains navigable: re-point the server at a good page.
			good := pageHTML("Bicicleta")
			srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				_, _ = w.Write([]byte(good))
			})
			svc.SearchText("t1", testQuery("bicicleta"), func(dd ui.SearchDelivery) { got <- dd })
			if waitQueued(runner, 1, 2*time.Second) != 1 {
				t.Fatal("recovery delivery missing")
			}
			if dd := <-got; dd.Err != nil || dd.Result == nil || len(dd.Result.Listings) != 1 {
				t.Fatalf("tab did not recover: %+v", dd)
			}
		})
	}
}

// TestNetworkFailDuringRestoreIsHonest pins the transport failure path
// (server gone) as an honest other-error, and the tab stays navigable.
func TestNetworkFailDuringRestoreIsHonest(t *testing.T) {
	svc, runner, srv := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	deadURL := srv.URL + "/oferte/q-bicicleta/"
	srv.Close()

	got := make(chan ui.SearchDelivery, 2)
	svc.SearchFromURL("t1", deadURL, func(d ui.SearchDelivery) { got <- d })
	if waitQueued(runner, 1, 2*time.Second) != 1 {
		t.Fatal("delivery missing")
	}
	d := <-got
	// The wiring translates the typed client error; the honest kind is
	// "other" and the transport cause stays visible in the message.
	de, ok := d.Err.(*ui.DeliveryError)
	if !ok || de.Kind != ui.ErrKindOther {
		t.Fatalf("honest network failure kind wrong: %v", d.Err)
	}
	// The transport cause stays visible in the honest message.
	if !strings.Contains(de.Msg, "network error") {
		t.Fatalf("transport cause must stay visible: %q", de.Msg)
	}
	var ne *client.NetworkError
	if !errors.As(&client.NetworkError{URL: "u", Err: errors.New("x")}, &ne) {
		t.Fatal("NetworkError must stay typed for the mapping")
	}
}

// TestSearchFromURLReversalErrorReachesRestoredTab pins the stage-5
// bug fix: a restored tab whose URL cannot be reversed (e.g. a detail
// URL persisted as a search entry) must still receive the honest
// error — before the fix the delivery was dropped and the tab stuck
// in the loading state forever.
func TestSearchFromURLReversalErrorReachesRestoredTab(t *testing.T) {
	svc, runner, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("no HTTP request may happen for an unreversible URL")
	}))
	got := make(chan ui.SearchDelivery, 1)
	svc.SearchFromURL("t1", "https://www.olx.ro/d/oferta/bicicleta-IDa1b2c.html", func(d ui.SearchDelivery) { got <- d })
	if waitQueued(runner, 1, 2*time.Second) != 1 {
		t.Fatal("the honest reversal error must reach the UI (it used to be dropped)")
	}
	d := <-got
	de, ok := d.Err.(*ui.DeliveryError)
	if !ok || de.Kind != ui.ErrKindOther || !strings.Contains(de.Msg, "nu îl poate reîncărca onest") {
		t.Fatalf("honest reversal error wrong: %+v", d.Err)
	}
}

// TestSessionIntegrationAcrossRestart runs the protected session
// through an app-like restart cycle: authenticated flag and cookies
// come back from session.bin, drive honest UI decisions, and logout
// leaves nothing behind for the next start.
func TestSessionIntegrationAcrossRestart(t *testing.T) {
	dir := t.TempDir()

	// First run: an authenticated session is saved at exit.
	store1 := session.New(dir)
	if _, err := store1.Load(); err != nil {
		t.Fatalf("first Load: %v", err)
	}
	u, _ := url.Parse("https://www.olx.ro/")
	store1.SetCookies(u, []*http.Cookie{{Name: "session_scope", Value: "v1", Path: "/"}})
	if err := store1.SetAuthenticated(true); err != nil {
		t.Fatalf("SetAuthenticated: %v", err)
	}
	if err := store1.Save(); err != nil {
		t.Fatalf("first Save: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, session.FileName)); err != nil {
		t.Fatalf("session.bin missing: %v", err)
	}

	// Second run: the flag and cookies flow into honest decisions.
	store2 := session.New(dir)
	if res, err := store2.Load(); err != nil || res.Recovered {
		t.Fatalf("second Load: %v / %v", err, res.Reason)
	}
	if !store2.Authenticated() || store2.CookieCount() == 0 {
		t.Fatalf("restart lost the session: auth=%v cookies=%d",
			store2.Authenticated(), store2.CookieCount())
	}
	acc2, runner := newAccountOnStore(t, store2)
	var tog ui.ToggleDelivery
	acc2.ToggleFavorite("IDa1b2c", true, func(d ui.ToggleDelivery) { tog = d })
	if waitQueued(runner, 1, 2*time.Second) == 0 {
		t.Fatal("no toggle delivery")
	}
	// A restored flag with cookies is not enough to change the account:
	// without a token or a renewable sign-in nothing is sent.
	if de, ok := tog.Err.(*ui.DeliveryError); !ok || de.Kind != ui.ErrKindLoginRequired {
		t.Fatalf("toggle without a token must ask for a sign-in: %v", tog.Err)
	}

	// Logout: the file is deleted; a third run starts clean.
	var lo ui.LoginDelivery
	acc2.Logout(func(d ui.LoginDelivery) { lo = d })
	if waitQueued(runner, 1, 2*time.Second) == 0 {
		t.Fatal("no logout delivery")
	}
	if lo.State != ui.LoginLoggedOut {
		t.Fatalf("logout state = %v", lo.State)
	}
	if _, err := os.Stat(filepath.Join(dir, session.FileName)); !os.IsNotExist(err) {
		t.Fatalf("session file must be gone after logout: %v", err)
	}
	store3 := session.New(dir)
	if _, err := store3.Load(); err != nil {
		t.Fatalf("third Load: %v", err)
	}
	if store3.Authenticated() || store3.CookieCount() != 0 {
		t.Fatal("third run started with stale session state")
	}
}

func newAccountOnStore(t *testing.T, store *session.Store) (*accountService, *uiRunner) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, favoritesLoggedOutPage)
	}))
	t.Cleanup(srv.Close)
	hc := client.New(client.Options{BaseURL: srv.URL, RequestGap: time.Millisecond})
	runner := &uiRunner{}
	svc := newAccountService(hc, store, runner)
	t.Cleanup(svc.stop)
	return svc, runner
}

// TestClampRestoredPositionMonitorFixture exercises the monitor-change
// clamp through the app's own restore path with fixture monitors (pure
// level; the Win32 enumeration itself stays in winbounds).
func TestClampRestoredPositionMonitorFixture(t *testing.T) {
	primary := winbounds.Monitor{Work: winbounds.Rect{X: 0, Y: 0, W: 1920, H: 1040}, Primary: true}
	saved := persistence.WindowState{
		PositionSet: true,
		X:           -2200, Y: 100, // was the left monitor, now removed
		Width: 1180, Height: 780,
	}
	observed := winbounds.Bounds{X: -2200, Y: 100, Width: 1180, Height: 780, Scale: 1.25}

	got := clampRestoredPosition(saved, observed)
	if got == saved {
		t.Fatal("an unusable position must be clamped")
	}
	if !got.PositionSet {
		t.Error("clamped placement must carry PositionSet")
	}
	// The clamped position must be visible on the remaining monitor.
	mons := []winbounds.Monitor{primary}
	if x, y := winbounds.ClampPosition(got.X, got.Y, got.Width, got.Height, mons); x != got.X || y != got.Y {
		t.Errorf("clamped position %d,%d is still unusable", got.X, got.Y)
	}
	// The persisted document is not rewritten by the clamp.
	if saved.X != -2200 || saved.Y != 100 {
		t.Errorf("clamp must not mutate the persisted state: %+v", saved)
	}

	// A still-usable position is kept untouched.
	usable := persistence.WindowState{PositionSet: true, X: 100, Y: 100, Width: 1180, Height: 780}
	if got := clampRestoredPosition(usable, observed); got != usable {
		t.Errorf("usable position must be kept: %+v", got)
	}
}

// TestWindowGeometryDPIScaleChangeAcrossSave pins: a DPI scale change
// between two runs does not corrupt the restore — the document stays
// in DIP, the scale is re-observed and re-saved, sizes stay plausible.
func TestWindowGeometryDPIScaleChangeAcrossSave(t *testing.T) {
	store := persistence.NewStore(t.TempDir())

	// Run A: window saved at scale 1.25.
	wsA := persistence.NewWorkspace()
	wsA.Window = persistence.WindowState{PositionSet: true, X: 120, Y: 80, Width: 1180, Height: 780, Scale: 1.25}
	if err := store.Save(wsA); err != nil {
		t.Fatal(err)
	}

	// Run B: the OS now reports the same logical size at scale 1.5.
	res, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	observed := winbounds.Bounds{X: 120, Y: 80, Width: 1180, Height: 780, Scale: 1.5, Maximized: false}
	next := windowStateFromBounds(observed, res.Workspace.Window)
	if next.Width != 1180 || next.Height != 780 || next.Scale != 1.5 {
		t.Fatalf("scale change corrupted the geometry: %+v", next)
	}
	wssave := persistence.NewWorkspace()
	wssave.Window = next
	wssave.Tabs = res.Workspace.Tabs
	if err := store.Save(wssave); err != nil {
		t.Fatal(err)
	}
	final, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if final.Workspace.Window.Width != 1180 || final.Workspace.Window.Scale != 1.5 {
		t.Fatalf("reload after scale change wrong: %+v", final.Workspace.Window)
	}
}

// TestImageDiskCacheSurvivesRestart pins image-cache continuity: the
// same request in a second run (fresh service, same data dir) is
// answered from disk before any network request, and the cache lives
// in its own subdirectory under the data dir. The fetcher seam is
// faked (the real client is https-only against the CDN allowlist), so
// the disk path is exercised fully offline.
func TestImageDiskCacheSurvivesRestart(t *testing.T) {
	dataDir := t.TempDir()
	const imgURL = "https://frankfurt.apollo.olxcdn.com/test-img.jpg"

	counting := func(fail bool) *countingFetcher {
		return &countingFetcher{img: testImagePNG(), fail: fail}
	}

	run := func(f imgcacheFetcher) ui.ImageDelivery {
		runner := &uiRunner{}
		svc := newImageService(f, runner, dataDir)
		var got ui.ImageDelivery
		svc.RequestImage("t1", imgURL, 96, 72, true, func(d ui.ImageDelivery) { got = d })
		if waitQueued(runner, 1, 2*time.Second) == 0 {
			t.Fatal("image delivery missing")
		}
		return got
	}

	first := run(counting(false))
	if first.Err != nil || first.Img == nil || first.FromCache {
		t.Fatalf("first run wrong: err=%v fromCache=%v", first.Err, first.FromCache)
	}
	cacheDir := filepath.Join(dataDir, "images")
	entries, err := os.ReadDir(cacheDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("disk cache not under %s: %v", cacheDir, err)
	}

	// Second run: fresh process semantics; the disk cache must answer
	// before any fetch (a network touch would mean cache damage).
	second := run(counting(true))
	if second.Err != nil || second.Img == nil || !second.FromCache {
		t.Fatalf("second run must come from disk cache: err=%v fromCache=%v", second.Err, second.FromCache)
	}
}

// countingFetcher is the Fetcher seam with a request counter; fail
// makes any network touch an error (used to prove a disk-cache hit).
type countingFetcher struct {
	img   []byte
	fail  bool
	calls int
}

func (f *countingFetcher) GetImage(ctx context.Context, url string) (*client.ImageResponse, error) {
	f.calls++
	if f.fail {
		return nil, &client.NetworkError{URL: url, Err: errors.New("offline test")}
	}
	return &client.ImageResponse{Body: f.img, ContentType: "image/png", FinalURL: url}, nil
}

// imgcacheFetcher aliases the seam for readability in tests.
type imgcacheFetcher = imgcache.Fetcher

// TestImageCacheWritesAreNotPlaintextSecrets is a sanity gate for the
// security review: the disk cache holds only image bytes in its own
// directory; no session or workspace material may appear there.
func TestImageCacheWritesAreNotPlaintextSecrets(t *testing.T) {
	dataDir := t.TempDir()
	runner := &uiRunner{}
	svc := newImageService(&countingFetcher{img: testImagePNG()}, runner, dataDir)
	svc.RequestImage("t1", "https://frankfurt.apollo.olxcdn.com/img.jpg", 96, 72, true, func(ui.ImageDelivery) {})
	if waitQueued(runner, 1, 2*time.Second) == 0 {
		t.Fatal("image delivery missing")
	}
	cacheDir := filepath.Join(dataDir, "images")
	entries, err := os.ReadDir(cacheDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("cache dir wrong: %v", err)
	}
	for _, e := range entries {
		name := e.Name()
		if strings.Contains(name, "session") || strings.Contains(name, "workspace") ||
			strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".bin") {
			t.Errorf("unexpected non-image file in cache dir: %s", name)
		}
	}
}

// testImagePNG returns a tiny valid PNG for the image integration test.
func testImagePNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 0x80, 0xFF})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
