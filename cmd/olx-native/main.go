package main

import (
	"embed"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"olxnative/internal/appcore"
	"olxnative/internal/crash"
	"olxnative/internal/persistence"
)

var Version = "0.1.0-dev"

const Stage = "6-wails-m4"
const AppName = "OLX Native"

const startupRestoreTimeout = 5 * time.Second
const geometryDebounce = 100 * time.Millisecond

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	dataDirFlag := flag.String("data-dir", "", "directory for workspace state (default: per-user config dir)")
	showVersion := flag.Bool("version", false, "print the application version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("%s %s (%s)\n", AppName, Version, Stage)
		return
	}

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

	dataDir, err := ResolveDataDir(*dataDirFlag)
	if err != nil {
		slog.Error("data dir resolve failed", "err", err)
		os.Exit(1)
	}

	reporter := crash.NewReporter(dataDir, Version, Stage)
	defer reporter.Guard()

	store := persistence.NewStore(dataDir)
	loaded, err := store.Load()
	if err != nil {
		slog.Error("workspace load failed", "err", err)
		os.Exit(1)
	}
	if loaded.Recovered {
		slog.Warn("workspace recovered", "reason", loaded.Reason)
	}
	ws := loaded.Workspace

	width, height := restoredSize(ws.Window.Width, ws.Window.Height, initialWidth, initialHeight)

	tabService := NewTabService(dataDir, ws, reporter)

	app := application.New(application.Options{
		Name:        AppName,
		Description: "OLX Native (Wails)",
		Services: []application.Service{
			application.NewService(&AppService{
				reporter: reporter,
				Info: AppInfo{
					Version: Version,
					Stage:   Stage,
					DataDir: dataDir,
				},
			}),
			application.NewService(tabService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})
	tabService.SetApp(app)

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:           "main",
		Title:          AppName,
		Frameless:      true,
		Width:          width,
		Height:         height,
		MinWidth:       minWidth,
		MinHeight:      minHeight,
		BackgroundType: application.BackgroundTypeTranslucent,
		Windows: application.WindowsWindow{
			BackdropType: application.Acrylic,
			Theme:        application.Dark,
		},
		URL: "/",
	})

	observer := newGeometryObserver(win, ws.Window)

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		reporter.Go("restore-placement", func() {
			observer.restore(app.Screen.GetAll(), startupRestoreTimeout)
		})
		reporter.Go("activate-initial", func() {
			tabService.ActivateInitial()
		})
	})

	observer.watch(geometryDebounce)

	var saveOnce sync.Once
	save := func() {
		saveOnce.Do(func() {
			observer.stop()
			observer.observeFinal()
			ws.Window = observer.documentState(ws.Window)
			tabService.Stop()
			ws.SidebarWidth = tabService.SidebarWidth()
			if snap, ok := tabService.Mirror(); ok {
				ws.Tabs = appcore.TabStatesFromSnapshot(snap)
				ws.ActiveTab = snap.ActiveID
			}
			if err := store.Save(ws); err != nil {
				slog.Error("workspace save failed", "err", err)
			}
		})
	}
	app.OnShutdown(save)

	runErr := app.Run()
	save()

	// session save
	if ts := tabService.session; ts != nil {
		if err := ts.Save(); err != nil {
			slog.Warn("session save failed", "err", err)
		}
	}

	if runErr != nil {
		slog.Error("application failed", "err", runErr)
		os.Exit(1)
	}
}
