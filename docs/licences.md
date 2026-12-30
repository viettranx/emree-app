# Licences of what is linked into the app

A test (`internal/boundaries/licences_test.go`) fails when a dependency has no row here, when a Go module changes version, or when a row names a licence we cannot ship. After an upgrade, read the licence file again before changing the version in the table.

Where the entries come from (2026-12-22):

- Go: modules from `go list -deps ./cmd/localai` for macOS, Windows and Linux. Each licence was read from the files named under "Source", in the module's folder of the Go module cache.
- JavaScript: `dependencies` of `frontend/package.json`. The licence is the one each package declares, as printed by `pnpm licenses list --prod`. The licence texts have not been read.

Every row needs its copyright and licence text in the app's licence page and in the installer.

## Go modules

| Module | Version | Licence | Source |
|---|---|---|---|
| Go standard library | the toolchain's | BSD-3-Clause | `LICENSE` in GOROOT |
| github.com/coder/websocket | v1.8.14 | ISC | `LICENSE.txt` |
| github.com/danieljoos/wincred | v1.2.3 | MIT | `LICENSE` (Windows only) |
| github.com/dustin/go-humanize | v1.1.0 | MIT | `LICENSE` |
| github.com/ebitengine/purego | v0.11.1 | Apache-2.0; BSD-3-Clause for files taken from Go | `LICENSE`, headers of the files |
| github.com/go-ole/go-ole | v1.3.0 | MIT | `LICENSE` (Windows only) |
| github.com/godbus/dbus/v5 | v5.2.2 | BSD-2-Clause | `LICENSE` (Linux only) |
| github.com/google/uuid | v1.6.0 | BSD-3-Clause | `LICENSE` |
| github.com/mattn/go-isatty | v0.0.24 | MIT | `LICENSE` |
| github.com/ncruces/go-strftime | v1.1.0 | MIT | `LICENSE` |
| github.com/remyoudompheng/bigfft | v0.0.0-20230129092748-24d4a6f8daec | BSD-3-Clause | `LICENSE` |
| github.com/wailsapp/wails/v3 | v3.1.0 | MIT; ISC for one part | `LICENSE`, `internal/go-common-file-dialog/LICENSE` (MIT), `internal/webview2/webviewloader/LICENSE` (ISC) |
| github.com/jolestar/go-commons-pool/v2 | v2.1.2 | Apache-2.0 | `LICENSE` |
| github.com/klippa-app/go-pdfium | v1.22.0 | MIT; the embedded PDFium is Apache-2.0 and BSD-3-Clause with parts under other permissive licences | `LICENSE`. The module has no licence file for the embedded `pdfium.wasm`: the texts are in the PDFium project |
| github.com/richardlehane/mscfb | v1.0.9 | Apache-2.0 | `LICENSE.txt` |
| github.com/richardlehane/msoleps | v1.0.6 | Apache-2.0 | `LICENSE.txt` |
| github.com/tetratelabs/wazero | v1.12.0 | Apache-2.0 | `LICENSE`, `NOTICE` |
| github.com/tiendc/go-deepcopy | v1.7.2 | MIT | `LICENSE` |
| github.com/xuri/efp | v0.0.3-0.20260924042702-217b81952dec | BSD-3-Clause | `LICENSE` |
| github.com/xuri/excelize/v2 | v2.11.1 | BSD-3-Clause | `LICENSE` |
| github.com/xuri/nfp | v0.0.2-0.20250530014748-2ddeb826f9a9 | BSD-3-Clause | `LICENSE` |
| github.com/zalando/go-keyring | v0.2.9 | MIT | `LICENSE` |
| golang.org/x/crypto | v0.59.0 | BSD-3-Clause | `LICENSE`, `PATENTS` |
| golang.org/x/net | v0.63.0 | BSD-3-Clause | `LICENSE`, `PATENTS` |
| golang.org/x/image | v0.46.0 | BSD-3-Clause | `LICENSE`, `PATENTS` |
| golang.org/x/sys | v0.51.0 | BSD-3-Clause | `LICENSE`, `PATENTS` |
| golang.org/x/term | v0.48.0 | BSD-3-Clause | `LICENSE`, `PATENTS` |
| golang.org/x/text | v0.45.0 | BSD-3-Clause | `LICENSE`, `PATENTS` |
| modernc.org/libc | v1.80.1 | BSD-3-Clause; MIT and BSD-2-Clause for parts | `LICENSE`, `LICENSE-3RD-PARTY.md` (musl libc, go-netdb and others) |
| modernc.org/mathutil | v1.7.1 | BSD-3-Clause | `LICENSE` |
| modernc.org/memory | v1.12.1 | BSD-3-Clause | `LICENSE`, `LICENSE-GO`, `LICENSE-MMAP-GO` |
| modernc.org/sqlite | v1.64.0 | BSD-3-Clause; SQLite itself is public domain | `LICENSE`, `LICENSE-SQLITE`, `LICENSE-3RD-PARTY.md` |

## JavaScript packages

| Package | Version | Licence | Source |
|---|---|---|---|
| @wailsio/runtime | 3.1.0 | MIT | declared by the package, https://v3.wails.io |
| @xyflow/react | 13.1.0 | MIT | declared by the package, https://reactflow.dev |
| lucide-react | 1.95.0 | ISC | declared by the package, https://lucide.dev |
| marked | 18.4.4 | MIT | declared by the package, https://marked.js.org |
| react | 19.3.1 | MIT | declared by the package, https://react.dev |
| react-dom | 19.3.1 | MIT | declared by the package, https://react.dev |

## Code copied into the app

| What | Taken from | Licence |
|---|---|---|
| `native/tinyasr`: the code that runs TinyASR, without its C interface | github.com/dkaraush/tinyasr at `c2e03f26442ab2e4b9e14c3919a85eede2f86d84` | Apache-2.0, text in `native/tinyasr/LICENSE`. The author changed it from GPL-3.0 on 2026-12-29. The package 0.1.0 on crates.io is older and still under the GPL: do not take code from there |

`native/ear` is our own. The Rust standard library, which is linked into it, is under MIT or Apache-2.0.

## Pictures copied into the app

| What | Taken from | Licence of the drawing |
|---|---|---|
| Marks of Qwen, Gemma, Hunyuan, NVIDIA | @lobehub/icons-static-svg 1.40.0 | MIT, as declared by the package |
| Marks of AMD, Apple, Intel, Telegram | simple-icons 13.21.0 | CC0-1.0, as declared by the package |
| Faces of assistants: `assistant`, `orca-*` | Orca by Stably AI | MIT, text in `frontend/public/avatars/ORCA-LICENSE.txt` |
| Faces of assistants: `person-*` (fictional people) | Made with an AI tool for this project | Approved for use by the maintainers |

These licences cover the drawings only. The marks are trademarks of their owners; they only name whose model or graphics card it is.

## Shipped only in the package for Windows on ARM

| What | From | Licence |
|---|---|---|
| CUDA runtime 13 and cuBLAS (`cudart64_13.dll`, `cublas64_13.dll`, `cublasLt64_13.dll`) | the `cudart` archive of llama.cpp's release, listed in `scripts/engines.txt` | NVIDIA CUDA EULA. All three are in its list of files that may be passed on (Attachment A). The archive holds no licence text, so `scripts/windows/NVIDIA-CUDA-LICENSE.txt` goes into the package; it is the one in NVIDIA's package `nvidia-cublas` 13.11.0.59 on PyPI |

## Fetched when the person asks for it, not shipped

| What | From | Licence |
|---|---|---|
| Basalt 0.11.0 | its releases on GitHub | MIT; third parties in `THIRD_PARTY_LICENSES` of the archive |
| cuBLAS 13.1.1.3 (13.11.0.59 on Windows on ARM) | NVIDIA's package on PyPI | NVIDIA CUDA EULA. The two libraries are in its list of files that may be passed on (Attachment A); the app still takes them from NVIDIA and keeps `License.txt` beside them |
| Python 3.13.18 | python-build-standalone on GitHub | PSF-2.0, with parts under other permissive licences: the texts have not been collected here |
| Python packages for Basalt's server | PyPI, listed in `catalogue/catalogue.json` | As declared by each package: the texts have not been collected here |
| ComfyUI 0.47.0 | its source on GitHub, fetched with the outfit models and run as a program of its own | GPL-3.0 |
| Python packages for ComfyUI | PyPI, and for PyTorch on Windows `download.pytorch.org` (that package holds the CUDA libraries of NVIDIA), listed in `catalogue/catalogue.json` | As declared by each package: the texts have not been collected here |
| MiniMax H3 and MiniMax H3 Image | Hugging Face, `Comfy-Org` | MiniMax H3 Community License Agreement; both texts are in `internal/comfy/terms`, are shown in the app and must be accepted before the download. Not for the EU, the UK, South Korea and the USA. MiniMax H3 is licensed under the MiniMax H3 Community License Agreement, Copyright © 2026 MiniMax. All Rights Reserved. |
| TinyASR: Vietnamese, English with Russian and Ukrainian, telling languages apart | Hugging Face, `TelegramMessenger`, addresses in `catalogue/catalogue.json` | Apache-2.0. Trained on YODAS v3 (CC BY 3.0) |
| Silero VAD, which comes with TinyASR | the same place | MIT |
| Z-Image Turbo | Hugging Face, addresses in `catalogue/catalogue.json` | Apache-2.0 |
| VieNeu-TTS v3 Turbo with its preset voices, its sound codec and `sea-g2p` | Hugging Face and PyPI, addresses in `catalogue/catalogue.json` | Apache-2.0 |
| Python, ONNX Runtime, NumPy and tokenizers for VieNeu-TTS | python-build-standalone and PyPI, listed in `catalogue/catalogue.json` | PSF-2.0, MIT, BSD-3-Clause, Apache-2.0: the texts have not been collected here |
| Visual C++ Redistributable 14.52 (x64, or ARM64 on Windows on ARM) | Microsoft's own download server, only on Windows without it, started as Microsoft's installer | Microsoft Software License Terms: the text has not been collected here |

## Used from the system, not shipped

On Linux the app links to the system's GTK and WebKitGTK as shared libraries. GTK is under the LGPL, WebKitGTK under the LGPL and BSD licences.
