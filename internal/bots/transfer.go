package bots

import (
	"encoding/json"
)

// MaxFile is far above the largest assistant.
const MaxFile = 64 << 10

const fileKind = "assistant/1"

type file struct {
	Kind string `json:"kind"`
	Character
}

// Export writes an assistant for another machine. The model stays behind, because it may not be installed there.
func (b Bot) Export() ([]byte, error) {
	return json.MarshalIndent(file{fileKind, b.Character}, "", "  ")
}

// Import reads such a file. The result is not saved: the person looks at it first. A file gives no access to folders; the person has to choose it.
func Import(data []byte) (Bot, error) {
	var f file
	if len(data) > MaxFile || json.Unmarshal(data, &f) != nil || f.Kind != fileKind {
		return Bot{}, ErrFile
	}
	c, err := f.clean()
	if err != nil {
		return Bot{}, ErrFile
	}
	return Bot{Character: c, Access: None, Folders: []string{}}, nil
}
