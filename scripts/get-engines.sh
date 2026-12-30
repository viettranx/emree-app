#!/bin/sh
# Fetches the engines of one system, checks them and unpacks them. Usage: scripts/get-engines.sh <mac|windows|windows-arm64|linux> <folder>
# It makes <folder>/engine and <folder>/speech, which the build scripts take. A second run only fetches what is missing.
set -eu
list="$(cd "$(dirname "$0")" && pwd)/engines.txt"
system="${1:?give mac, windows, windows-arm64 or linux}"
mkdir -p "${2:?give a folder}" && cd "$2"
grep -q "^$system " "$list" || { echo "no engines for $system" >&2; exit 1; }
sum() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }
unzip_to() { # Git for Windows has no unzip, but Windows has a tar that reads zip files
  if command -v unzip >/dev/null; then unzip -q "$1" -d "$2"; else "$(cygpath -S)/tar.exe" -xf "$1" -C "$2"; fi
}
had=
grep "^$system " "$list" | while read -r _ folder address want; do
  file=${address##*/}
  [ -f "$file" ] && [ "$(sum "$file")" = "$want" ] || curl -fsSL --retry 3 -o "$file" "$address"
  [ "$(sum "$file")" = "$want" ] || { echo "$file is not the file it should be" >&2; exit 1; }
  rm -rf "$folder.new" && mkdir "$folder.new"
  case "$file" in *.zip) unzip_to "$file" "$folder.new" ;; *) tar xzf "$file" -C "$folder.new" ;; esac
  # Some archives hold one folder with everything in it, others do not.
  from="$folder.new"
  set -- "$folder.new"/*
  if [ $# -eq 1 ] && [ -d "$1" ]; then from=$1; fi
  case " $had " in *" $folder "*) ;; *) rm -rf "$folder" && mkdir "$folder" ;; esac
  had="$had $folder"
  mv "$from"/* "$folder/" && rm -rf "$folder.new"
done
