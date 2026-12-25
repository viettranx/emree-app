package media

import (
	"context"
	"os"
	"os/exec"
	"time"

	"localai/internal/storage"
)

// decode uses the converter that is part of macOS. It reads MP3, M4A, WAV, OGG, FLAC, MP4 and MOV.
func decode(ctx context.Context, from string, to storage.Scratch, most int64) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	c := exec.CommandContext(ctx, "/usr/bin/afconvert", "-f", "WAVE", "-d", "LEI16@16000", "-c", "1", from, to.Path)
	c.Env = []string{}
	c.WaitDelay = time.Second
	if err := c.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() { // the length of the recording is not known before
		t := time.NewTicker(200 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if i, err := os.Stat(to.Path); err == nil && i.Size() > most {
					stop(ErrLong)
					return
				}
			}
		}
	}()
	if c.Wait() != nil {
		if context.Cause(ctx) == ErrLong {
			return ErrLong
		}
		return ErrFormat
	}
	if i, err := os.Stat(to.Path); err != nil || i.Size() > most+4096 {
		return ErrLong
	}
	return nil
}
