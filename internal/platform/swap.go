package platform

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

// Swap unpacks an archive with the app in it, and starts the program that replaces and restarts this one once it has quit. The caller has checked the archive.
func (s *Shell) Swap(ctx context.Context, archive string) error {
	from := &local{path: archive}
	err := s.app.Updater.Init(updater.Config{CurrentVersion: "0", Providers: []updater.Provider{from}, Window: updater.WindowNone})
	if err != nil && !errors.Is(err, updater.ErrAlreadyConfigured) { // from an earlier try, with the same archive
		return err
	}
	if _, err := s.app.Updater.Check(ctx); err != nil {
		return err
	}
	if err := s.app.Updater.DownloadAndInstall(ctx); err != nil {
		return err
	}
	s.quitting.Store(true) // Restart asks the app to quit, and closing the window must not only hide it then
	// Restart only returns once the app has ended, and the app only ends once the caller has let go of the data. So this returns in between.
	failed := make(chan error, 1)
	go func() { failed <- s.app.Updater.Restart(ctx) }()
	select {
	case <-s.leaving:
		return nil
	case err := <-failed:
		if err != nil {
			s.quitting.Store(false)
		}
		return err
	}
}

// local gives the library an archive on this disk in the place of a release on a server.
type local struct{ path string }

func (l *local) Name() string { return "local" }

func (l *local) Check(context.Context, updater.CheckRequest) (*updater.Release, error) {
	f, err := os.Open(l.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sum := sha256.New()
	n, err := io.Copy(sum, f)
	if err != nil {
		return nil, err
	}
	return &updater.Release{Version: "1", Artifact: updater.Artifact{Filename: filepath.Base(l.path), Size: n},
		Verification: &updater.Verification{DigestAlgo: "sha256", Digest: sum.Sum(nil)}}, nil
}

func (l *local) Download(_ context.Context, _ *updater.Release, to io.Writer, _ func(written, total int64)) error {
	f, err := os.Open(l.path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(to, f)
	return err
}
