#!/bin/sh
# Builds the small speech engine in native/ear and puts it beside the other one. Usage: scripts/build-ear.sh <mac|windows|linux> <speech folder>
# Needs Rust. The one for Windows can be built on every system that has MinGW-w64.
set -eu
to=$(cd "${2:?give the folder of the speech engine}" && pwd)
cd "$(dirname "$0")/../native/ear"
case "${1:?give mac, windows or linux}" in
  mac) rust=aarch64-apple-darwin made=libear.dylib; export MACOSX_DEPLOYMENT_TARGET=13.0 ;;
  linux) rust=x86_64-unknown-linux-gnu made=libear.so ;;
  windows) rust=x86_64-pc-windows-gnu made=ear.dll ;;
  *) echo "no engine for $1" >&2; exit 1 ;;
esac
if command -v rustup >/dev/null; then rustup target add "$rust"; fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cargo build --release --locked --target "$rust" --target-dir "$work"
cp "$work/$rust/release/$made" "$to/"
echo "$to/$made"
