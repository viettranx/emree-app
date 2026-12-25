//go:build !darwin

package pdf

import (
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// browsers are looked for only where their installers put them, never in the search path, which others may change.
func browser() string {
	list := []string{"/usr/bin/google-chrome", "/usr/bin/google-chrome-stable", "/usr/bin/microsoft-edge", "/usr/bin/microsoft-edge-stable", "/usr/bin/chromium", "/usr/bin/chromium-browser"}
	if runtime.GOOS == "windows" {
		list = nil
		for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
			if base != "" {
				list = append(list, filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"), filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"))
			}
		}
	}
	for _, p := range list {
		if s, err := os.Stat(p); err == nil && s.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

// Ready tells whether this computer can make a PDF.
func Ready() bool { return browser() != "" }

// print uses Edge, which is part of Windows, or a browser of the same family. It gets a profile of its own and no way to the network.
func print(ctx context.Context, page []byte) ([]byte, error) {
	program := browser()
	if program == "" {
		return nil, ErrNoPrinter
	}
	dir, err := os.MkdirTemp("", "print-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	from, to := filepath.Join(dir, "in.html"), filepath.Join(dir, "out.pdf")
	if err := os.WriteFile(from, page, 0o600); err != nil {
		return nil, err
	}
	address := url.URL{Scheme: "file", Path: filepath.ToSlash(from)}
	if runtime.GOOS == "windows" {
		address.Path = "/" + address.Path
	}
	cmd := exec.CommandContext(ctx, program, "--headless", "--disable-gpu", "--no-first-run", "--disable-extensions", "--disable-background-networking",
		"--host-resolver-rules=MAP * ~NOTFOUND", "--no-pdf-header-footer", "--user-data-dir="+filepath.Join(dir, "profile"), "--print-to-pdf="+to, address.String())
	if err := run(cmd, nil); err != nil {
		return nil, err
	}
	return os.ReadFile(to)
}

// RunChild is only needed on macOS.
func RunChild(io.Reader, io.Writer) error { return errors.New("not on this system") }

// fromWord has no help from the system here, so that the plain way is taken.
func fromWord(context.Context, []byte) ([]byte, error) { return nil, errors.ErrUnsupported }
