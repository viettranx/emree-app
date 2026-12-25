package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
)

// WriteFile writes a file of the data folder under another name first, so that a crash never leaves half a file.
func (s *Store) WriteFile(rel string, b []byte) error {
	root, err := s.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(path.Dir(rel), 0o700); err != nil {
		return err
	}
	tmp := rel + ".tmp"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err == nil {
		err = root.Rename(tmp, rel)
	}
	if err != nil {
		_ = root.Remove(tmp)
	}
	return err
}

// ErrTooLarge means that there were more bytes than allowed.
var ErrTooLarge = errors.New("too many bytes")

// CopyIn writes what comes from r into a file of the data folder, whatever its size, and returns the SHA-256 in hexadecimal. After an error nothing is left. The caller gives the file its last name.
func (s *Store) CopyIn(rel string, r io.Reader, most int64) (sum string, size int64, err error) {
	root, err := s.Root()
	if err != nil {
		return "", 0, err
	}
	defer root.Close()
	if err := root.MkdirAll(path.Dir(rel), 0o700); err != nil {
		return "", 0, err
	}
	f, err := root.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	size, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(r, most+1))
	if err == nil && size > most {
		err = ErrTooLarge
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		_ = root.Remove(rel)
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), size, nil
}

// ReadFile reads a file of the data folder that has at most the given number of bytes.
func (s *Store) ReadFile(rel string, most int64) ([]byte, error) {
	root, err := s.Root()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, most+1))
	if err == nil && int64(len(b)) > most {
		return nil, errors.New("the file is larger than expected")
	}
	return b, err
}
