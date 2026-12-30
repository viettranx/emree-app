#!/bin/sh
# Builds a DEB package for Ubuntu on the Linux machine itself. Usage: [TAGS=gtk3] [VERSION=0.0.0] scripts/build-deb.sh <output folder> [unpacked llama.cpp folder] [unpacked transcribe.cpp folder]
# The package fits this release of Ubuntu and newer ones, because it asks for the libraries it was built with: build on the oldest one that should run it.
set -eu
cd "$(dirname "$0")/.."
out="${1:?give an output folder}"
[ -z "${2:-}" ] || [ -f "$2/llama-server" ] || { echo "no llama-server in $2" >&2; exit 1; }
[ -z "${3:-}" ] || [ -f "$3/libtranscribe.so" ] || { echo "no libtranscribe.so in $3" >&2; exit 1; }
mkdir -p "$out" && out=$(cd "$out" && pwd)
name=$(sed -n 's/.*"name": *"\([^"]*\)".*/\1/p' internal/brand/brand.json)
id=$(sed -n 's/.*"id": *"\([^"]*\)".*/\1/p' internal/brand/brand.json)
publisher=$(sed -n 's/.*"publisher": *"\([^"]*\)".*/\1/p' internal/brand/brand.json)
package=$(printf %s "$name" | tr '[:upper:]' '[:lower:]' | tr -cs 'a-z0-9' '-' | sed 's/^-*//; s/-*$//')
version=${VERSION:-0.0.0}
work=$(mktemp -d "$out/.deb-XXXXXX") # in the output folder, because an engine for NVIDIA cards has about 1 GB
trap 'rm -rf "$work"' EXIT
scripts/build-linux.sh "$work"

root="$work/root"
app="$root/usr/lib/$package"
doc="$root/usr/share/doc/$package"
mkdir -p "$app" "$doc" "$root/usr/bin" "$root/usr/share/applications" "$root/usr/share/icons/hicolor/scalable/apps" "$root/usr/share/icons/hicolor/128x128/apps" "$root/DEBIAN"
install -m 755 "$work/LocalAI-linux/localai" "$app/localai"
ln -s "../lib/$package/localai" "$root/usr/bin/$package"
install -m 644 internal/brand/icon.svg "$root/usr/share/icons/hicolor/scalable/apps/$id.svg"
install -m 644 internal/brand/icon.png "$root/usr/share/icons/hicolor/128x128/apps/$id.png"
install -m 644 docs/licences.md "$doc/licences.md"
install -m 644 LICENSE "$doc/LICENSE"
install -m 644 NOTICE "$doc/NOTICE"
# The file is called like the id of the window, so that the desktop puts the two together.
cat > "$root/usr/share/applications/$id.desktop" <<D
[Desktop Entry]
Type=Application
Name=$name
Comment=AI that runs on your own computer
Comment[vi]=AI chạy ngay trên máy của bạn
Exec=/usr/bin/$package
Icon=$id
Categories=Office;
StartupWMClass=$id
D
set -- "${2:-}" "${3:-}"
if [ -n "$1" ]; then
  # Only the server and its libraries go in. The part that shares a model over the network stays out: it has a known flaw, and the app does not use it.
  mkdir -p "$app/engine"
  install -m 755 "$1/llama-server" "$app/engine/"
  for f in "$1"/*.so "$1"/*.so.*; do
    case "${f##*/}" in
      libggml-rpc.so* | '*'*) ;;
      libllama-server-impl.so* | libllama-common.so* | libllama.so* | libggml*.so* | libmtmd.so* | libcu*.so* | libnv*.so*) cp -P "$f" "$app/engine/" ;;
    esac
  done
  install -m 644 "$1/LICENSE" "$doc/llama.cpp-LICENSE.txt"
fi
if [ -n "$2" ]; then
  [ -f "$2/libear.so" ] || { echo "no libear.so in $2: run scripts/build-ear.sh first" >&2; exit 1; }
  mkdir -p "$app/speech"
  cp -P "$2"/*.so* "$app/speech/"
  # The part for CUDA asks for CUDA 12, which no package here brings, and it is 264 MB. Vulkan does the work on every card.
  rm -f "$app"/speech/libggml-rpc.so* "$app"/speech/libggml-cuda.so*
  find "$2/licenses" -type f | sort | while read -r f; do echo "== ${f#"$2/licenses/"}"; cat "$f"; echo; done > "$doc/transcribe.cpp-LICENSE.txt"
  install -m 644 native/tinyasr/LICENSE "$doc/TinyASR-LICENSE.txt"
  [ -s "$doc/transcribe.cpp-LICENSE.txt" ] || { echo "no licences in $2" >&2; exit 1; }
fi

# The system's own tool names the packages of the libraries. It wants a source package around it, so it gets an empty one.
# The graphics driver is not named: its package has a number in its name, and the app also works without a card.
mkdir -p "$work/debian"
printf 'Source: %s\n\nPackage: %s\nArchitecture: any\n' "$package" "$package" > "$work/debian/control"
set -- "$app/localai"
[ ! -d "$app/engine" ] || set -- "$@" "$app/engine/llama-server" "$app"/engine/libllama-*.so "$app"/engine/libggml-cpu*.so
[ ! -d "$app/speech" ] || set -- "$@" "$app/speech/libtranscribe.so" "$app/speech/libear.so" "$app"/speech/libggml-*.so
depends=$(cd "$work" && dpkg-shlibdeps -O --ignore-missing-info -l"$app/engine" -l"$app/speech" "$@" 2>"$work/shlibdeps.log" | sed -n 's/^shlibs:Depends=//p') || { cat "$work/shlibdeps.log" >&2; exit 1; }
[ -n "$depends" ] || { cat "$work/shlibdeps.log" >&2; echo "the needed libraries are not known" >&2; exit 1; }
cat > "$root/DEBIAN/control" <<C
Package: $package
Version: $version
Architecture: $(dpkg --print-architecture)
Maintainer: ${publisher:-$name}
Installed-Size: $(du -sk --exclude=DEBIAN "$root" | cut -f1)
Depends: $depends
Recommends: ffmpeg, gnome-keyring, gstreamer1.0-libav
Section: utils
Priority: optional
Description: AI that runs on your own computer
 Chat, translation, transcription and reports with models that run on this
 computer. Documents and recordings are not sent anywhere.
C
chmod -R u+rwX,go+rX,go-w "$root"
deb="$out/$package-ubuntu-$(dpkg --print-architecture).deb" # the same name in every version, so that a link to the newest one stays valid
dpkg-deb --root-owner-group -Zzstd -z3 --build "$root" "$deb" >&2
echo "$deb"
