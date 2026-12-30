# Building Emree

You need Go in the version of `go.mod`, Node 22 or newer and pnpm (`corepack enable` brings it). The engines are not in git: `scripts/get-engines.sh <mac|windows|windows-arm64|linux> <folder>` fetches the versions named in `scripts/engines.txt` and checks them. The small speech engine is in `native/` and needs a current [Rust](https://rustup.rs): `scripts/build-ear.sh <mac|windows|linux> <speech folder>` builds it. For Windows it also needs MinGW-w64 (`apt install gcc-mingw-w64-x86-64`, `brew install mingw-w64`).

`VERSION=1.2.3` before a build command sets the version. Without it the app calls itself a trial build and never looks for updates.

## macOS

Apple silicon and the command line tools of Xcode (`xcode-select --install`).

```sh
scripts/get-engines.sh mac engines
scripts/build-ear.sh mac engines/speech
scripts/build-mac.sh out "$PWD/engines/engine" "$PWD/engines/speech"
open "out/Emree - Local AI.app"
```

`scripts/build-dmg.sh <app> <file.dmg> [file.zip]` signs and packs it for other Macs. That needs a Developer ID certificate.

## Ubuntu

```sh
sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev
scripts/get-engines.sh linux engines
scripts/build-ear.sh linux engines/speech
scripts/build-deb.sh out "$PWD/engines/engine" "$PWD/engines/speech"
sudo apt install ./out/emree-local-ai-ubuntu-amd64.deb
```

- Build on the oldest Ubuntu that should run the package: it asks for the libraries it was built with.
- `scripts/build-linux.sh out` makes a plain folder instead of a package. Put the engines into its `engine/` and `speech/`.
- Remove the app with `sudo apt remove emree-local-ai`. Models and data stay in `~/.local/share/local.localai.desktop`.
- FFmpeg reads recordings, Google Chrome or Chromium makes PDF files, and GNOME Keyring keeps the keys of search services.

## Windows

The program is built without a C compiler, on any system. The installer needs [NSIS](https://nsis.sourceforge.io) (`apt install nsis`, `brew install makensis`). On Windows itself run the scripts in Git Bash.

```sh
scripts/get-engines.sh windows engines
scripts/build-ear.sh windows engines/speech
scripts/build-windows.sh out
VERSION=1.2.3 scripts/build-windows-setup.sh out/LocalAI-windows engines/engine engines/speech out/setup.exe
```

To run it without the installer, put the engines into `out/LocalAI-windows/engine` and `speech`. Windows needs the WebView2 runtime, which Windows 11 has, and the Visual C++ Redistributable (x64), which the app offers to install when it is missing.

### Windows on ARM

For computers with NVIDIA RTX Spark (N1X). transcribe.cpp has no build for Windows on ARM, so the x64 one, and the small engine as well, run in `speech-worker.exe`, a small x64 program that the build script makes too.

```sh
scripts/get-engines.sh windows-arm64 engines
scripts/build-ear.sh windows engines/speech
ARCH=arm64 scripts/build-windows.sh out
VERSION=1.2.3 scripts/build-windows-setup.sh out/LocalAI-windows-arm64 engines/engine engines/speech out/setup.exe
```

To run it without the installer, put the engines into `engine` and `speech` of `out/LocalAI-windows-arm64`, beside `speech-worker.exe`. Reading aloud, pictures and outfits have no pack for Windows on ARM yet.

## NVIDIA cards

The packages hold the Vulkan engine, which is small and runs on cards of every maker. On a computer with an NVIDIA card (GTX 16, RTX 20 or newer, driver 580 or newer) the app fetches the CUDA build of the same [llama.cpp release](https://github.com/ggml-org/llama.cpp/releases/tag/b13368) by itself after the first model, about 500 to 670 MB, and uses it from then on. Its addresses are in `internal/cuda/builds.go`; a new release of llama.cpp has to be entered there and in `scripts/engines.txt`. `LOCALAI_TRY_CUDA=<empty folder> go test -run TestTheRealFiles ./internal/cuda` fetches the files for this system.

## While you work

```sh
scripts/make-bindings.sh                 # writes frontend/src/api; after a checkout and after changing a Go service
cd frontend && pnpm install --frozen-lockfile && pnpm run build && cd ..
go run ./cmd/localai
```

| Variable | What it does |
|---|---|
| `LOCALAI_DATA_DIR` | Uses this folder for chats, settings and models |
| `LOCALAI_ENGINE` | Full path of a `llama-server` |
| `LOCALAI_SPEECH_ENGINE` | Folder with the libraries of transcribe.cpp and `native/ear` |

`go run ./cmd/try-engine -engine <llama-server> -model <file.gguf> -id <id from the catalogue>` loads a model, prints its speed and asks it a few questions, without the window.

## Releases

A tag such as `v1.2.3` on a commit of `main` starts `.github/workflows/release.yml`. It runs the checks, builds the packages, tries them, signs the list for updates and publishes the release. Started by hand under "Actions", the same workflow does everything except publish.

It needs these secrets in the environment `release`:

| Secret | What it is |
|---|---|
| `MAC_CERTIFICATE`, `MAC_CERTIFICATE_PASSWORD` | The Developer ID Application certificate as a P12 file in base64, and its password |
| `APPLE_ID`, `APPLE_PASSWORD` | The Apple account and an app-specific password, for Apple's check |
| `UPDATE_SIGNING_KEY` | The key whose public half is `update_key` in `internal/brand/brand.json`; `go run ./cmd/make-update key <file>` makes a pair |

**Keep a copy of the update key in a safe place.** Without it, installed apps cannot be updated any more.

A fork has to change `id`, `home` and `update_key` in `internal/brand/brand.json`, and the addresses in `scripts/install.sh` and `install.ps1`.
