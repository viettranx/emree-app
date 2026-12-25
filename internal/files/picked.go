package files

import (
	"io"
	"os"
	"path/filepath"
)

// OpenPicked opens a file that the person just chose in the system's dialog. Choosing it is the permission, for this one time only.
// The path must come from the dialog and never from the page, a model or a document.
func OpenPicked(path string) (*os.File, error) {
	st, err := os.Stat(path) // before opening: opening a pipe would wait forever
	if err != nil {
		return nil, ErrUnavailable
	}
	if !st.Mode().IsRegular() {
		return nil, ErrBadName
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	return f, nil
}

// SavePicked writes a new file into a folder that the person just chose, under the same rule as OpenPicked. It returns the name the file got.
func SavePicked(dir, name string, from io.Reader) (string, error) {
	name, err := CleanName(filepath.Base(name))
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", ErrUnavailable
	}
	defer root.Close()
	return createIn(root, name, from)
}
