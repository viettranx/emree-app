#!/bin/sh
# Writes frontend/src/api, through which the page calls the Go services. It is not in git: run this after a fresh checkout and after changing
# a service. The build scripts run it themselves. Usage: [TAGS=gtk3] scripts/make-bindings.sh
set -eu
cd "$(dirname "$0")/.."
go run github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0 generate bindings -ts -names -f "-tags=production,${TAGS:-}" -d "${1:-frontend/src/api}" ./cmd/localai
