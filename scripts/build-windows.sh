#!/bin/sh
# Builds a Windows folder on any system, unsigned, for trying the app out. Usage: [VERSION=1.2.3] [ARCH=arm64] scripts/build-windows.sh <output folder>
# ARCH is amd64 (the usual one) or arm64, whose folder is called LocalAI-windows-arm64.
# The engines are not part of it: unpack llama-server into the folder "engine" and transcribe.cpp into the folder "speech", next to the program.
set -eu
cd "$(dirname "$0")/.."
arch=${ARCH:-amd64}
case $arch in amd64) folder=LocalAI-windows ;; arm64) folder=LocalAI-windows-arm64 ;; *) echo "ARCH is amd64 or arm64" >&2; exit 1 ;; esac
out="${1:?give an output folder}/$folder"
version=${VERSION:-0.0.0-dev} # without a version the app never updates itself
numbers=${version%%-*}
scripts/make-bindings.sh
(cd frontend && pnpm install --frozen-lockfile && pnpm run build)
mkdir -p "$out/engine" "$out/speech"
field() { sed -n "s/.*\"$1\": *\"\([^\"]*\)\".*/\1/p" internal/brand/brand.json; }
name=$(field name)
# Go puts a file with this ending into the program: the icon, the name that Windows shows (it reads none without the two versions), and the manifest.
made="$(mktemp -d)"
resources=cmd/localai/resources_windows_$arch.syso
trap 'rm -rf "$made" "$resources"' EXIT
cat > "$made/info.json" <<J
{"fixed": {"file_version": "$numbers"}, "info": {"0409": {"ProductName": "$name", "FileDescription": "$name", "ProductVersion": "$numbers", "FileVersion": "$numbers"}}}
J
cat > "$made/app.manifest" <<X
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly manifestVersion="1.0" xmlns="urn:schemas-microsoft-com:asm.v1" xmlns:asmv3="urn:schemas-microsoft-com:asm.v3">
  <assemblyIdentity type="win32" name="$(field id)" version="$numbers.0" processorArchitecture="*"/>
  <dependency><dependentAssembly>
    <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
  </dependentAssembly></dependency>
  <asmv3:application><asmv3:windowsSettings>
    <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
    <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">permonitorv2,permonitor</dpiAwareness>
  </asmv3:windowsSettings></asmv3:application>
</assembly>
X
go run github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0 generate syso -arch "$arch" -icon internal/brand/icon.ico -manifest "$made/app.manifest" -info "$made/info.json" -out "$resources"
export GOOS=windows GOARCH=$arch CGO_ENABLED=0
go build -tags production -trimpath -ldflags "-s -w -H windowsgui -X localai/internal/brand.Version=$version" -o "$out/$name.exe" ./cmd/localai
go build -trimpath -ldflags "-s -w" -o "$out/try-engine.exe" ./cmd/try-engine
# The speech engine only exists for x64, so there it gets an x64 program of its own.
[ "$arch" = amd64 ] || GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "$out/speech/speech-worker.exe" ./cmd/speech-worker
echo "$out"
