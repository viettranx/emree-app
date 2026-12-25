// Package speak reads texts aloud with a voice model on this computer.
package speak

import (
	_ "embed"
	"encoding/json"

	"localai/internal/pykit"
	"localai/internal/storage"
)

// Kind is that of the engine in the catalogue, and Role that of its model.
const (
	Kind = "vieneu"
	Role = "tts"
)

// Kit unpacks the engine once.
type Kit struct{ pykit.Kit }

func New(store *storage.Store, files pykit.Files) *Kit {
	return &Kit{pykit.Kit{Store: store, Files: files, Folder: "engines/voice", Mark: pykit.Interpreter, Most: 1 << 30}} // the parts have about 0.4 GB
}

// Voice is one that comes with the model. Its name is also what the engine knows it by.
type Voice struct {
	Name   string `json:"name"`
	Gender string `json:"gender"` // male or female
	Region string `json:"region"` // north, central or south
	Style  string `json:"style"`  // natural, news or story
}

//go:embed voices.json
var voices []byte

// Voices lists all voices, the best ones first.
func Voices() (out []Voice, err error) { return out, json.Unmarshal(voices, &out) }

func known(name string) bool {
	all, err := Voices()
	if err != nil {
		return false
	}
	for _, v := range all {
		if v.Name == name {
			return true
		}
	}
	return false
}
