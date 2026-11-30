package main

import (
	"embed"

	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Wails uses Go's `embed` package to embed the frontend files into the binary.
// Any files in the frontend/dist folder will be embedded into the binary and
// made available to the frontend.
// See https://pkg.go.dev/embed for more information.

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Register a custom event whose associated data type is string.
	// This is not required, but the binding generator will pick up registered events
	// and provide a strongly typed JS/TS API for them.
	application.RegisterEvent[string]("time")
}

// main function serves as the application's entry point. It initializes the application, creates the single
// "UI Test Lab" window, and starts a goroutine that emits a time-based event every second. It subsequently
// runs the application and logs any error that might occur.
//
// This binary is a UI test mock for the OLX Native remake, not a product. The
// window demonstrates the approved "hybrid" glass architecture:
//
//  1. OS-level Acrylic backdrop (DWM) blurs the REAL desktop behind the
//     window — set ONCE at creation time (BackgroundType/BackdropType are
//     creation-time-only in wails v3.1.0 and cannot be changed at runtime).
//  2. Liquid-glass CSS layers (backdrop-filter recipes, SVG displacement,
//     masked borders) sit on top of IN-PAGE content only.
//
// Acrylic needs Windows 11 build 22621+; on older Windows wails silently
// degrades (accent blur-behind fallback), and the UI discloses this honestly.
func main() {
	// Create a new Wails application by providing the necessary options.
	// Variables 'Name' and 'Description' are for application metadata.
	// 'Assets' configures the asset server with the 'FS' variable pointing to the frontend files.
	// 'Bind' is a list of Go struct instances. The frontend has access to the methods of these instances.
	// 'Mac' options tailor the application when running an macOS.
	app := application.New(application.Options{
		Name:        "remake-wails",
		Description: "UI test mock for the OLX Native remake (not a product)",
		Services: []application.Service{
			application.NewService(&GreetService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// Create a new window with the necessary options.
	// 'Title' is the title of the window.
	// 'Frameless' removes the OS window frame (custom chrome is drawn by the UI).
	// BackgroundTypeTranslucent + Windows.BackdropType: Acrylic is the OS base
	// layer of the hybrid: DWM blurs the real desktop behind the window's
	// transparent areas (verified against the v3.1.0 module source:
	// webview_window_windows.go setBackdropType → w32.EnableTranslucency;
	// WebView2 background is forced to (0,0,0,0) so the acrylic shows through).
	// Both options apply only at window creation in v3.1.0, so they are set
	// here exactly once and never re-applied.
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "OLX Native — Remake UI Lab",
		Frameless:      true,
		Width:          1000,
		Height:         660,
		MinWidth:       720,
		MinHeight:      480,
		BackgroundType: application.BackgroundTypeTranslucent,
		Windows: application.WindowsWindow{
			BackdropType: application.Acrylic,
		},
		URL: "/",
	})

	// Create a goroutine that emits an event containing the current time every second.
	// The frontend can listen to this event and update the UI accordingly.
	go func() {
		for {
			now := time.Now().Format(time.RFC1123)
			app.Event.Emit("time", now)
			time.Sleep(time.Second)
		}
	}()

	// Run the application. This blocks until the application has been exited.
	err := app.Run()

	// If an error occurred while running the application, log it and exit.
	if err != nil {
		log.Fatal(err)
	}
}
