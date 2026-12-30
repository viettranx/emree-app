#!/bin/sh
# Builds the app for this Mac, unsigned for release. Usage: [VERSION=1.2.3] scripts/build-mac.sh <output folder> [unpacked llama.cpp folder] [unpacked transcribe.cpp folder]
set -eu
cd "$(dirname "$0")/.."
out="${1:?give an output folder}"
name=$(sed -n 's/.*"name": *"\([^"]*\)".*/\1/p' internal/brand/brand.json)
id=$(sed -n 's/.*"id": *"\([^"]*\)".*/\1/p' internal/brand/brand.json)
app="$out/$name.app"
version=${VERSION:-0.0.0-dev} # without a version the app never updates itself
scripts/make-bindings.sh
(cd frontend && pnpm install --frozen-lockfile && pnpm run build)
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp internal/brand/icon.icns "$app/Contents/Resources/"
cp LICENSE NOTICE docs/licences.md "$app/Contents/Resources/"
MACOSX_DEPLOYMENT_TARGET=13.0 CGO_CFLAGS=-mmacosx-version-min=13.0 CGO_LDFLAGS=-mmacosx-version-min=13.0 go build -tags production -trimpath -ldflags "-s -w -X localai/internal/brand.Version=$version" -o "$app/Contents/MacOS/localai" ./cmd/localai
cat > "$app/Contents/Info.plist" <<P
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleDevelopmentRegion</key><string>vi</string>
<key>CFBundleName</key><string>$name</string>
<key>CFBundleIdentifier</key><string>$id</string>
<key>CFBundleExecutable</key><string>localai</string>
<key>CFBundleIconFile</key><string>icon</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>${version%%-*}</string>
<key>LSMinimumSystemVersion</key><string>13.0</string>
<key>NSMicrophoneUsageDescription</key><string>Để bạn nói thay cho gõ. Âm thanh được xử lý ngay trên máy và không được lưu lại.</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
P
# macOS asks for the microphone itself, in the language of the system.
mkdir -p "$app/Contents/Resources/vi.lproj" "$app/Contents/Resources/en.lproj"
echo '"NSMicrophoneUsageDescription" = "Để bạn nói thay cho gõ. Âm thanh được xử lý ngay trên máy và không được lưu lại.";' > "$app/Contents/Resources/vi.lproj/InfoPlist.strings"
echo '"NSMicrophoneUsageDescription" = "So you can speak instead of typing. Sound is processed right on this computer and is not kept.";' > "$app/Contents/Resources/en.lproj/InfoPlist.strings"
if [ -n "${2:-}" ]; then
  # Only the server and its libraries go in. The parts are signed first, because the app's signature covers theirs.
  engine="$app/Contents/MacOS/engine"
  rm -rf "$engine"
  mkdir -p "$engine"
  cp -R "$2/llama-server" "$2"/*.dylib "$engine/"
  cp "$2/LICENSE" "$app/Contents/Resources/llama.cpp-LICENSE.txt"
  find "$engine" -type f -exec codesign --force --sign - {} +
fi
if [ -n "${3:-}" ]; then
  [ -f "$3/libear.dylib" ] || { echo "no libear.dylib in $3: run scripts/build-ear.sh first" >&2; exit 1; }
  speech="$app/Contents/MacOS/speech"
  rm -rf "$speech"
  mkdir -p "$speech"
  cp "$3"/*.dylib "$speech/"
  cat "$3/licenses/LICENSE" "$3/licenses/ggml/LICENSE" "$3"/licenses/src/third_party/*/LICENSE > "$app/Contents/Resources/transcribe.cpp-LICENSE.txt"
  cp native/tinyasr/LICENSE "$app/Contents/Resources/TinyASR-LICENSE.txt"
  find "$speech" -type f -exec codesign --force --sign - {} +
fi
codesign --force --sign - "$app"
[ -n "${2:-}" ] && [ -n "${3:-}" ] || echo "WITHOUT ENGINES: no model can run in this app. Give both folders to put them in." >&2
echo "$app"
