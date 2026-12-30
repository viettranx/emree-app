package cuda

import (
	"runtime"

	"localai/internal/fetch"
)

// version is the llama.cpp release that the packages hold too, see scripts/engines.txt. A test compares them.
const version = "b13368"

var program = map[bool]string{true: "llama-server.exe", false: "llama-server"}[runtime.GOOS == "windows"]

const from = "https://github.com/ggml-org/llama.cpp/releases/download/" + version + "/"

// builds holds the engine and NVIDIA's own libraries for each kind of computer that can have an NVIDIA card.
var builds = map[string][]fetch.File{
	"windows/amd64": {
		{Address: from + "llama-" + version + "-bin-win-cuda-13.5-x64.zip", Size: 229711961, SHA256: "587ec596e095bfdfa796197e47a8cd7116e580bf654d853f46fa5dd6e4efe70e"},
		{Address: from + "cudart-llama-bin-win-cuda-13.5-x64.zip", Size: 426314199, SHA256: "c2bf4cc202bfbaaa7a0b75f5082457c3811326947bb216059b72839d844e9cba"},
	},
	"windows/arm64": {
		{Address: from + "llama-" + version + "-bin-win-cuda-13.5-arm64.zip", Size: 216817086, SHA256: "f3c6af15f4eedbeeb960a9c926150a4ef8585be1f25088a3e18315959ecfa53c"},
		{Address: from + "cudart-llama-bin-win-cuda-13.5-arm64.zip", Size: 278821062, SHA256: "f89e7b2457f627d052dd99f42205ddfd01964454809754cdc649cffc74320dca"},
	},
	"linux/amd64": {
		{Address: from + "llama-" + version + "-bin-ubuntu-cuda-13.5-x64.tar.gz", Size: 227579048, SHA256: "5e02a5c20816617e12a1a80bccb28adb796effd60a277280bedece458d7f3ebd"},
		{Address: from + "cudart-llama-" + version + "-bin-ubuntu-cuda-13.5-x64.tar.gz", Size: 444080035, SHA256: "23b3f4a151e762dc15690450a4504b6d0e32cce441a6b6fbe9ae9c5cb3cb875d"},
	},
}
