#!/bin/sh
# Builds a Linux folder on the Linux machine itself, for trying the app out. Usage: [TAGS=gtk3] [VERSION=1.2.3] scripts/build-linux.sh <output folder>
# The packages it needs and the engines are described in docs/building.md.
set -eu
cd "$(dirname "$0")/.."
out="${1:?give an output folder}"
mkdir -p "$out" && out="$(cd "$out" && pwd)/LocalAI-linux"
[ "$(uname -s)" = Linux ] || { echo "run this on Linux: the window uses the libraries of the system" >&2; exit 1; }
case " ${TAGS:-} " in *" gtk3 "*) need="gtk+-3.0 webkit2gtk-4.1" ;; *) need="gtk4 webkitgtk-6.0" ;; esac
# shellcheck disable=SC2086 # two names
pkg-config --exists $need || { echo "missing packages for: $need" >&2; exit 1; }
scripts/make-bindings.sh
(cd frontend && pnpm install --frozen-lockfile && pnpm run build)
mkdir -p "$out/engine" "$out/speech"
version=${VERSION:-0.0.0-dev} # without a version the app never updates itself
go build -tags "production ${TAGS:-}" -trimpath -ldflags "-s -w -X localai/internal/brand.Version=$version" -o "$out/localai" ./cmd/localai
go build -trimpath -ldflags "-s -w" -o "$out/try-engine" ./cmd/try-engine
echo "$out"
