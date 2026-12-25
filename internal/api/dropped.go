package api

import (
	"crypto/rand"
	"path/filepath"
)

// maxDropped is how many files of one drop are kept.
const maxDropped = 20

// DroppedFile stands for a file that was dropped on the window. The page never learns the path from it.
type DroppedFile struct {
	Token string `json:"token"`
	Name  string `json:"name"`
}

// Dropped takes files that the person let go over a part of the page. The paths stay here until the page hands a token back.
// Event: file.dropped with {part, files}. The next drop takes the place of this one.
func (c *Core) Dropped(part string, paths []string) {
	if len(paths) == 0 || c.problem() != nil {
		return
	}
	kept, out := map[string]string{}, []DroppedFile{}
	for _, path := range paths[:min(len(paths), maxDropped)] {
		token := rand.Text()
		kept[token] = path
		out = append(out, DroppedFile{token, filepath.Base(path)})
	}
	c.mu.Lock()
	c.dropped = kept
	c.mu.Unlock()
	c.emit("file.dropped", map[string]any{"part": part, "files": out})
}

// takeDropped gives the path of a dropped file, once.
func (c *Core) takeDropped(token string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	path := c.dropped[token]
	delete(c.dropped, token)
	if path == "" {
		return "", errNoFile
	}
	return path, nil
}
