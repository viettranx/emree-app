#!/bin/sh
# Builds a Windows x64 folder on any system, unsigned, for trying the app out. Usage: [VERSION=1.2.3] scripts/build-windows.sh <output folder>
# The engines are not part of it: unpack llama-server into the folder "engine" and transcribe.cpp into the folder "speech", next to the program.
set -eu
cd "$(dirname "$0")/.."
out="${1:?give an output folder}/LocalAI-windows"
version=${VERSION:-0.0.0-dev} # without a version the app never updates itself
numbers=${version%%-*}
scripts/make-bindings.sh
(cd frontend && pnpm install --frozen-lockfile && pnpm run build)
mkdir -p "$out/engine" "$out/speech"
field() { sed -n "s/.*\"$1\": *\"\([^\"]*\)\".*/\1/p" internal/brand/brand.json; }
name=$(field name)
# Go puts a file with this ending into the program: the icon, the name that Windows shows (it reads none without the two versions), and the manifest.
made="$(mktemp -d)"
resources=cmd/localai/resources_windows_amd64.syso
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
go run github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0 generate syso -arch amd64 -icon internal/brand/icon.ico -manifest "$made/app.manifest" -info "$made/info.json" -out "$resources"
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
go build -tags production -trimpath -ldflags "-s -w -H windowsgui -X localai/internal/brand.Version=$version" -o "$out/$name.exe" ./cmd/localai
go build -trimpath -ldflags "-s -w" -o "$out/try-engine.exe" ./cmd/try-engine
echo "$out"
