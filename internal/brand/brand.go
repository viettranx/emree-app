// Package brand holds the product name in one file, so that it can change without touching code.
package brand

import (
	_ "embed"
	"encoding/json"
)

//go:embed brand.json
var raw []byte

// Icon is the app's icon as a PNG of 128 pixels, for places that take neither the drawing nor the Mac format.
//
//go:embed icon.png
var Icon []byte

// Brand is what the person sees as the product.
type Brand struct {
	Name      string `json:"name"`
	ID        string `json:"id"`
	Publisher string `json:"publisher"`
	// Home is the page of the project, with a slash at the end. Empty: the app has no page, and never looks for a newer version.
	Home string `json:"home"`
	// UpdateKey is the public half of the key that signs the releases, in base64.
	UpdateKey string `json:"update_key"`
}

// Current is the brand built into this program.
var Current = read()

// Version is set by the release build, with -ldflags "-X localai/internal/brand.Version=1.2.3".
var Version = "0.0.0-dev"

func read() Brand {
	var b Brand
	if err := json.Unmarshal(raw, &b); err != nil || b.Name == "" || b.ID == "" {
		panic("brand.json is not valid")
	}
	return b
}
