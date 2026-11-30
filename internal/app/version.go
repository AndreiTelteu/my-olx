package app

// Version is the application version. It is a var (not a const) so a
// portable build can stamp it without touching the source:
//
//	go build -ldflags "-X olxnative/internal/app.Version=0.6.0" ./cmd/olx-native
//
// The source default stays the honest dev value; the build script
// (scripts/build.ps1) stamps the release number. It feeds the window
// log line, the honest User-Agent (client.Version) and `olx-native -version`.
var Version = "0.1.0-dev"

// Stage is the roadmap stage this build belongs to (ROADMAP.md).
const Stage = "6"

// AppName is the window title and the data directory name.
const AppName = "OLX Native"
