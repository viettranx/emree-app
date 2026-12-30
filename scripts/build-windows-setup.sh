#!/bin/sh
# Packs the folder of build-windows.sh and the engines into one installer. Needs NSIS ("makensis"), which runs on every system.
# Usage: VERSION=1.2.3 scripts/build-windows-setup.sh <LocalAI-windows folder> <engine folder> <speech folder> <output .exe>
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
full() { (cd "$1" && pwd); }
app=$(full "${1:?give the folder of the app}"); engine=$(full "${2:?give the engine}"); speech=$(full "${3:?give the speech engine}")
mkdir -p "$(dirname "${4:?give the installer to write}")"
setup="$(full "$(dirname "$4")")/$(basename "$4")"
brand="$here/../internal/brand"
field() { sed -n "s/.*\"$1\": *\"\([^\"]*\)\".*/\1/p" "$brand/brand.json"; }
name=$(field name)
[ -f "$app/$name.exe" ] && [ -f "$engine/llama-server.exe" ] && [ -f "$speech/transcribe.dll" ] && [ -f "$speech/ear.dll" ] || { echo "the app or an engine is missing" >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/engine" "$work/speech" "$work/licences"
cp "$app/$name.exe" "$work/"
# Only the server and its libraries. The part that shares a model over the network stays out: it has a known flaw, and the app does not use it.
cp "$engine/llama-server.exe" "$engine"/*.dll "$work/engine/"
cp "$speech"/*.dll "$work/speech/"
[ ! -f "$app/speech/speech-worker.exe" ] || cp "$app/speech/speech-worker.exe" "$work/speech/" # only on ARM
rm -f "$work/engine/ggml-rpc.dll" "$work/speech/ggml-rpc.dll"
for f in "$work"/engine/llama-*-impl.dll; do [ "${f##*/}" = llama-server-impl.dll ] || rm "$f"; done # of the other tools
cp "$here/windows/llama.cpp-LICENSE.txt" "$here/../docs/licences.md" "$work/licences/"
[ ! -f "$engine/LICENSE-LLVM-OpenMP" ] || cp "$engine/LICENSE-LLVM-OpenMP" "$work/licences/LLVM-OpenMP-LICENSE.txt"
cp "$here/../native/tinyasr/LICENSE" "$work/licences/TinyASR-LICENSE.txt"
cp "$here/../LICENSE" "$work/licences/LICENSE.txt"
cp "$here/../NOTICE" "$work/licences/NOTICE.txt"
cat "$speech/licenses/LICENSE" "$speech/licenses/ggml/LICENSE" "$speech"/licenses/src/third_party/*/LICENSE > "$work/licences/transcribe.cpp-LICENSE.txt"
native() { if command -v cygpath >/dev/null; then cygpath -w "$1"; else echo "$1"; fi; } # on Windows NSIS finds no files behind a slash
if [ -n "$(find "$work/engine" -name 'cudart64_*' -o -name 'cublas*')" ]; then cp "$here/windows/NVIDIA-CUDA-LICENSE.txt" "$work/licences/"; fi # NVIDIA's own libraries came along
version=${VERSION:?give a version such as 1.2.3}
makensis -V2 -INPUTCHARSET UTF8 -DNAME="$name" -DID="$(field id)" -DPUBLISHER="$(field publisher)" -DHOME="$(field home)" -DVERSION="$version" \
  -DSOURCE="$(native "$work")" -DICON="$(native "$(full "$brand")/icon.ico")" -DSETUP="$(native "$setup")" "$(native "$here/windows/setup.nsi")"
echo "$setup"
