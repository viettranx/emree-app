//go:build !windows

package files

import (
	"errors"
	"os"
	"strconv"
	"syscall"
)

// identity names the folder itself, not its path.
func identity(root *os.Root) (volume, folder string, err error) {
	st, err := root.Stat(".")
	if err != nil {
		return "", "", err
	}
	s, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return "", "", errors.New("folder has no identity")
	}
	return strconv.FormatUint(uint64(s.Dev), 10), strconv.FormatUint(uint64(s.Ino), 10), nil
}
