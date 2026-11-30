// Package app wires the application together: it loads the persisted
// workspace, builds the native gogpu window with the restored geometry,
// starts the shell UI, and saves the workspace on exit.
//
// Threading model: Run blocks the calling goroutine for the whole window
// lifetime (gogpu owns the OS main thread). Everything on the UI thread
// is callback-based; background work (window-geometry restore and the
// bounds watcher) runs in short-lived goroutines and touches the UI only
// through thread-safe OS calls (see ADR-004).
package app

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/gogpu/gogpu"
	"github.com/gogpu/ui/app"
	"github.com/gogpu/ui/desktop"
	"github.com/gogpu/ui/theme"
	"github.com/gogpu/ui/widget"

	"olxnative/internal/cache"
	"olxnative/internal/crash"
	"olxnative/internal/olx/client"
	"olxnative/internal/persistence"
	"olxnative/internal/session"
	"olxnative/internal/ui"
	"olxnative/internal/winbounds"
)

// boundsPollInterval is how often the watcher samples the OS window
// geometry. gogpu v0.54.1 cannot observe window moves itself, so this
// keeps the last known position fresh enough for the save at exit.
const boundsPollInterval = 500 * time.Millisecond

// hwndFindTimeout bounds how long startup waits for the native window to
// exist before giving up on restoring its placement.
const hwndFindTimeout = 5 * time.Second

// Run starts the application and blocks until the window is closed.
func Run(opts Options) error {
	dataDir, err := ResolveDataDir(opts.DataDir)
	if err != nil {
		return err
	}

	// Crash resilience: every panic that reaches this goroutine (all
	// gogpu UI work and the frame loop run on the OS main thread) writes
	// a timestamped crash report (stack + last actions) into the app
	// data dir, then re-panics: the Go runtime still prints the panic to
	// stderr and exits with the panic exit code (2). Nothing is swallowed
	// — the report is the only trace a windowed exe can leave.
	reporter := crash.NewReporter(dataDir, Version, Stage)
	defer reporter.Guard()

	store := persistence.NewStore(dataDir)
	loaded, err := store.Load()
	if err != nil {
		// Load always returns a usable workspace; an error here is
		// environmental (e.g. directory not creatable).
		return err
	}
	if loaded.Recovered {
		slog.Warn("workspace recovered", "reason", loaded.Reason)
	}
	ws := loaded.Workspace
	// Map the persisted tabs onto the UI's restore data (kinds, exact
	// queries, history, active tab). The fixed singleton tabs are not
	// restored — BuildShell always creates them.
	restore, activeID := restoreTabs(ws.Tabs, ws.ActiveTab)

	width, height := restoredSize(ws.Window, opts.InitialWidth, opts.InitialHeight)
	slog.Info("starting",
		"app", AppName, "version", Version, "stage", Stage,
		"data_dir", dataDir, "window", width, "x", height,
		"restored_tabs", len(restore))

	// Glass window (DESIGN.md "Glass"): the window is created with
	// per-pixel alpha (gogpu WithTransparent — DwmBlurBehind on Windows,
	// verified upstream for the Vulkan/GLES/DX12 GPU paths) and the UI
	// paints translucent glass fills instead of an opaque background.
	// The framework theme's Background is the root clear color: it must
	// be fully transparent so nothing paints an opaque base layer.
	// Honest limitation (gogpu docs/windows-transparency.md): the
	// software render backend cannot composite per-pixel alpha; on such
	// machines the window silently falls back to opaque.
	gogpuApp := gogpu.NewApp(gogpu.DefaultConfig().
		WithTitle(opts.Title).
		WithSize(width, height).
		WithMinSize(minWindowSize, minWindowSize).
		WithTransparent(true))

	uiApp := app.New(
		app.WithWindowProvider(gogpuApp),
		app.WithPlatformProvider(gogpuApp),
		app.WithEventSource(gogpuApp.EventSource()),
		app.WithTheme(transparentRootTheme()),
	)

	// Worker → UI delivery: worker goroutines enqueue closures through
	// the runner; the frame loop drains them on the OS main thread.
	runner := &uiRunner{}
	gogpuApp.OnUpdate(func(float64) { runner.drain() })
	runner.wake = func() { gogpuApp.RequestRedraw() }

	// The session store owns the protected, persistent cookie jar
	// (DPAPI-encrypted on Windows; memory-only elsewhere). HTTP lives
	// only in the client and session packages; the UI never touches it.
	sess := session.New(dataDir)
	if sessRes, err := sess.Load(); err != nil {
		slog.Warn("session load failed", "err", err)
	} else if sessRes.Recovered {
		slog.Warn("session recovered", "reason", sessRes.Reason)
	}
	defer func() {
		if err := sess.Save(); err != nil && !errors.Is(err, session.ErrPersistUnsupported) {
			slog.Warn("session save failed", "err", err)
		}
	}()

	// The tab page wiring owns HTTP, parsing and caching. Every tab
	// owns its own cancellation slot inside it; the UI consumes it only
	// through the ui.TabWiring / ui.ImageWiring interfaces.
	client.Version = Version // honest User-Agent reports the app version
	hc := client.New(client.Options{Jar: sess})
	cc := cache.New()
	service := newSearchService(hc, cc, runner)
	service.setCrash(reporter)
	service.memory = newPageMemory(dataDir)
	defer service.stop()

	ic := client.NewImageClient(client.ImageOptions{})
	images := newImageService(ic, runner, dataDir, reporter)
	defer images.stop()
	service.onCloseTab(images.CancelTab)

	account := newAccountService(hc, sess, runner)
	account.setCrash(reporter)
	account.useBrowser(dataDir)
	defer account.stop()

	// The tab mirror keeps the latest tab snapshot for the save at
	// exit (the frame loop is gone by then; the UI cannot be asked).
	mirror := &tabMirror{}
	uiApp.SetRoot(ui.BuildShell(ui.DefaultTheme(), ui.BuildInfo{
		Version: Version,
		Stage:   Stage,
		DataDir: dataDir,
	}, ui.Wiring{Tabs: service, Favorites: account, Auth: account, Images: images, Trace: reporter}, ui.ShellOptions{
		Restore:       restore,
		ActiveTab:     activeID,
		OnTabsChanged: mirror.update,
	}))

	// Restore placement once the native window exists: position first
	// (applies to the restored geometry), then maximize. Retrying
	// tolerates the brief gap between surface creation and a queryable
	// HWND. SetWindowPos is safe from a non-UI thread.
	gogpuApp.OnSurfaceAvailable(func() {
		reporter.Go("restore-placement", func() {
			restorePlacement(gogpuApp, opts.Title, ws.Window)
		})
	})

	// Track live window geometry so the save at exit reflects moves and
	// resizes the user made after startup.
	stopWatch := make(chan struct{})
	var boundsMu sync.Mutex
	var lastBounds *winbounds.Bounds
	reporter.Go("bounds-watcher", func() {
		watchBounds(&stopWatch, &boundsMu, &lastBounds, opts.Title)
	})

	// desktop.Run blocks until the window closes.
	runErr := desktop.Run(gogpuApp, uiApp)
	close(stopWatch)

	// One final direct read: the watcher's last poll can be up to
	// boundsPollInterval stale, and the save must carry the geometry
	// the user actually left (ADR-004: the exact workspace returns).
	// On a failed read (e.g. window already destroyed) the last valid
	// watcher observation is kept.
	if b, err := winbounds.Read(opts.Title); err == nil {
		boundsMu.Lock()
		lastBounds = &b
		boundsMu.Unlock()
	}

	boundsMu.Lock()
	b := lastBounds
	boundsMu.Unlock()
	if b != nil {
		ws.Window = windowStateFromBounds(*b, ws.Window)
	}

	// The tab list comes from the latest UI-published mirror; when the
	// UI never got to publish (immediate exit), the loaded document is
	// kept as-is.
	if snap, ok := mirror.current(); ok {
		ws.Tabs = tabStatesFromSnapshot(snap)
		ws.ActiveTab = snap.ActiveID
	}

	if err := store.Save(ws); err != nil {
		slog.Error("workspace save failed", "err", err)
	} else {
		slog.Info("workspace saved",
			"tabs", len(ws.Tabs), "active", ws.ActiveTab, "maximized", ws.Window.Maximized)
	}

	return runErr
}

// restorePlacement reapplies the persisted window placement.
//
// The saved position is clamped to the monitors that exist *now*
// (ADR-004 invariant: a saved window must never reopen completely
// off-screen, e.g. after the monitor layout changed). The clamp is a
// pure function in internal/winbounds; only the Win32 enumeration is
// platform code.
func restorePlacement(gogpuApp *gogpu.App, title string, wsWindow persistence.WindowState) {
	ctx, cancel := context.WithTimeout(context.Background(), hwndFindTimeout)
	defer cancel()

	for {
		if b, err := winbounds.Read(title); err == nil {
			wsWindow = clampRestoredPosition(wsWindow, b)
			break
		}
		select {
		case <-ctx.Done():
			slog.Debug("placement restore skipped: window not found in time")
			return
		case <-time.After(50 * time.Millisecond):
		}
	}

	if wsWindow.PositionSet {
		savedX, savedY := wsWindow.X, wsWindow.Y
		if err := winbounds.SetPosition(title, savedX, savedY); err != nil {
			slog.Debug("position restore skipped", "err", err)
		}
		if b, err := winbounds.Read(title); err == nil && (b.X != savedX || b.Y != savedY) {
			slog.Info("window position clamped to visible monitors", "saved_x", savedX, "saved_y", savedY, "x", b.X, "y", b.Y)
		}
	}
	if wsWindow.Maximized {
		gogpuApp.Maximize()
	}
}

// clampRestoredPosition adjusts a persisted position to the monitor
// layout observed at startup, so a saved window can never reopen
// completely off-screen. The persisted document is not rewritten; the
// clamp only affects the applied placement (the next save records the
// clamped position as observed).
func clampRestoredPosition(ws persistence.WindowState, observed winbounds.Bounds) persistence.WindowState {
	mons, err := winbounds.Monitors(observed.Scale)
	if err != nil || len(mons) == 0 {
		return ws // nothing to clamp against; keep the saved position
	}
	x, y := winbounds.ClampPosition(ws.X, ws.Y, ws.Width, ws.Height, mons)
	next := ws
	next.X, next.Y = x, y
	next.PositionSet = true
	return next
}

// watchBounds polls the OS window geometry until stop is closed and keeps
// the last valid observation in *dst under mu.
func watchBounds(stop *chan struct{}, mu *sync.Mutex, dst **winbounds.Bounds, title string) {
	ticker := time.NewTicker(boundsPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-*stop:
			return
		case <-ticker.C:
			b, err := winbounds.Read(title)
			if err != nil {
				continue
			}
			mu.Lock()
			*dst = &b
			mu.Unlock()
		}
	}
}

// transparentRootTheme builds the framework-side theme the window
// renders with. Only the Background matters here: it is the clear
// color of the root boundary (ui/desktop draws it before the widget
// tree), so the glass look needs it fully transparent. Every other
// visible color comes from internal/ui's own dark theme.
func transparentRootTheme() *theme.Theme {
	t := theme.DefaultLight()
	t.Colors.Background = widget.Color{}
	return t
}
