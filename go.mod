module olxnative

go 1.26.0

// Dev-only build tool, pinned through the `tools` build tag in
// tools/tools.go; never linked into the application binary.
require github.com/akavel/rsrc v0.10.0

require (
	github.com/wailsapp/wails/v3 v3.1.0
	golang.org/x/image v0.45.0
	golang.org/x/net v0.60.0
	golang.org/x/sys v0.48.0
)

require (
	github.com/coder/websocket v1.8.14 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	golang.org/x/term v0.46.0 // indirect
)
