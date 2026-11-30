//go:build tools
// +build tools

// Package tools pins dev-only build tools as Go module dependencies
// without affecting the app's runtime build graph: the `tools` build tag
// is never set by CI, `go build` or `go test`, so these imports are
// compiled only when explicitly requested. See scripts/build.ps1, which
// runs the rsrc CLI to produce the Windows icon resource (app_rsrc.syso).
package tools

import (
	_ "github.com/akavel/rsrc/rsrc" // resource compiler (dev-only)
)
