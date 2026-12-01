#!/usr/bin/env bash
# Preview OLX Native with live frontend reload (Wails dev: vite + rebuilt Go binary).
# Runs in the foreground; stop with Ctrl+C. Requires wails3 on PATH.
set -euo pipefail
cd "$(dirname "$0")"
export CGO_ENABLED=0
export PATH="$PATH:$HOME/go/bin"
exec wails3 dev
