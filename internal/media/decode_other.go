//go:build !darwin && !windows

package media

import (
	"context"

	"localai/internal/storage"
)

// decode takes only files that already have the right form, because Linux has no decoder of its own.
func decode(_ context.Context, from string, to storage.Scratch, most int64) error {
	if done, err := ready(from, to, most); done || err != nil {
		return err
	}
	return ErrFormat
}
