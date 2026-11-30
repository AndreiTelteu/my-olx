// Command olx-native is the OLX Native desktop application: a native
// (non-webview) navigation layer over olx.ro built on gogpu/ui.
//
// See README.md and ROADMAP.md for the implemented features and the
// roadmap.
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	_ "github.com/gogpu/gg/gpu" // registers the gg GPU accelerator: without
	// this blank import the desktop render loop falls back to CPU rendering
	// for every frame ("gg: falling back to CPU rendering" in the log) even
	// on machines with a capable GPU. The accelerator itself degrades
	// honestly to CPU when no Vulkan/DX12 device is available.

	"olxnative/internal/app"
)

func main() {
	dataDir := flag.String("data-dir", "", "directory for workspace state (default: per-user config dir)")
	showVersion := flag.Bool("version", false, "print the application version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("%s %s (etapa %s)\n", app.AppName, app.Version, app.Stage)
		return
	}

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

	opts := app.DefaultOptions()
	opts.DataDir = *dataDir

	if err := app.Run(opts); err != nil {
		slog.Error("application failed", "err", err)
		os.Exit(1)
	}
}
