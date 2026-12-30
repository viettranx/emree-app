//go:build !windows

package engines

import (
	"os/exec"
	"strings"
)

// keyFile is where Basalt reads its key.
func keyFile(string) string { return "/dev/stdin" }

// hand gives the engine its key before it starts.
func hand(c *exec.Cmd, key string) error {
	c.Stdin = strings.NewReader(key + "\n")
	return nil
}
