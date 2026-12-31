#!/bin/sh
# Installs the newest Emree - Local AI on a Mac with Apple silicon or on Ubuntu:  curl -fsSL https://emree.app/install.sh | sh
# It fetches the package from GitHub, checks it, and puts it where apps belong. Run it again for a newer version. Chats, settings and models are not touched.
set -eu
name="Emree - Local AI"
slug=emree-local-ai
from=https://github.com/nextlevelbuilder/emree-app/releases/latest/download
case "${LC_ALL:-${LANG:-}}" in vi*) vi=1 ;; *) vi= ;; esac
say() { if [ -n "$vi" ]; then echo "$1"; else echo "$2"; fi; }
stop() { say "$1" "$2" >&2; exit 1; }

# In a function, so that a download that breaks off in the middle runs nothing.
main() {
  case "$(uname -s)-$(uname -m)" in
    Darwin-arm64) file=$slug-mac-arm64.zip ;;
    Linux-x86_64) file=$slug-ubuntu-amd64.deb; command -v apt-get >/dev/null || stop "Hiện chỉ có gói cho Ubuntu và Debian." "There is only a package for Ubuntu and Debian so far." ;;
    Darwin-*) stop "Emree cần máy Mac dùng chip Apple (M1 trở lên)." "Emree needs a Mac with Apple silicon (M1 or newer)." ;;
    *) stop "Chưa có bản cho loại máy này." "There is no version for this kind of computer yet." ;;
  esac
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  chmod 755 "$work" # apt reads the package as another user
  say "Đang tải ${name}…" "Downloading ${name}…"
  curl -fL --progress-bar --retry 3 -o "$work/$file" "$from/$file" || stop "Chưa tải được. Bạn kiểm tra mạng rồi thử lại nhé." "The download failed. Check the network and try again."
  want=$(curl -fsSL --retry 3 "$from/SHA256SUMS" | awk -v f="$file" '$2 == f { print $1 }')
  if command -v sha256sum >/dev/null; then got=$(sha256sum "$work/$file"); else got=$(shasum -a 256 "$work/$file"); fi
  [ -n "$want" ] && [ "${got%% *}" = "$want" ] || stop "Tệp tải về không đúng. Bạn thử lại nhé." "The download is not the file it should be. Please try again."

  if [ "$(uname -s)" = Linux ]; then
    say "Máy có thể hỏi mật khẩu để cài." "Your computer may ask for your password."
    if [ "$(id -u)" = 0 ]; then apt-get install -y "$work/$file"; else sudo apt-get install -y "$work/$file"; fi
    say "Xong. Bạn mở ${name} trong danh sách ứng dụng." "Done. Open ${name} from your list of apps."
    return
  fi

  ditto -x -k "$work/$file" "$work"
  codesign --verify --deep --strict "$work/$name.app" || stop "App tải về không nguyên vẹn. Bạn thử lại nhé." "The app is damaged. Please try again."
  to=/Applications
  [ -w "$to" ] || { to="$HOME/Applications"; mkdir -p "$to"; }
  ! pgrep -qf "$to/$name.app/Contents/MacOS/" || stop "${name} đang mở. Bạn thoát app rồi chạy lại lệnh này nhé." "${name} is open. Quit it, then run this again."
  ditto "$work/$name.app" "$to/$name.app.new"
  rm -rf "$to/$name.app"
  mv "$to/$name.app.new" "$to/$name.app"
  say "Xong, đã cài vào $to." "Done, installed to $to."
  open "$to/$name.app"
}
main
