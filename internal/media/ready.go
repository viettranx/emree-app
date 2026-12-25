//go:build !darwin

package media

import (
	"errors"
	"io"

	"localai/internal/files"
	"localai/internal/storage"
)

// ready copies a file that has the right form already. done is false for any other file.
func ready(from string, to storage.Scratch, most int64) (done bool, err error) {
	in, err := files.OpenPicked(from)
	if err != nil {
		return false, errors.Join(ErrFormat, err) // as on macOS, where the converter cannot tell either
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return false, err
	}
	at, size, err := samples(in, st.Size())
	if err != nil {
		return false, nil
	}
	if size > most {
		return false, ErrLong
	}
	return true, to.Write(io.LimitReader(in, at+size))
}
