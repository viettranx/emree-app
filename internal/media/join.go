package media

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const joinTime = time.Minute

// joinArgs copies the pictures as they are. The list may only name files beside itself.
func joinArgs(list, to string) []string {
	return []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-protocol_whitelist", "file", "-f", "concat", "-safe", "1",
		"-i", "file:" + list, "-map", "0:v:0", "-c", "copy", "-movflags", "+faststart", "-f", "mp4", "file:" + to}
}

// Join puts videos of the same make one after the other. list is a file in the format of FFmpeg's concat.
func Join(ctx context.Context, ffmpeg, list, to string) error {
	return convert(ctx, ffmpeg, joinTime, joinArgs(list, to))
}

// ToM4A makes a small file of a WAV. note is a remark that players show.
func ToM4A(ctx context.Context, ffmpeg, from, to, note string) error {
	return convert(ctx, ffmpeg, 5*joinTime, []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-protocol_whitelist", "file", "-f", "wav", "-i", "file:" + from,
		"-map", "0:a:0", "-c:a", "aac", "-b:a", "128k", "-metadata", "comment=" + note, "-movflags", "+faststart", "-f", "ipod", "file:" + to})
}

func convert(ctx context.Context, ffmpeg string, most time.Duration, args []string) error {
	if ffmpeg == "" {
		return ErrNoDecoder
	}
	limited, stop := context.WithTimeout(ctx, most)
	defer stop()
	c := exec.CommandContext(limited, ffmpeg, args...)
	c.Env = environment()
	c.WaitDelay = time.Second
	why := &beginning{}
	c.Stderr = why
	hideWindow(c)
	if err := c.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %s, %v", ErrFormat, strings.TrimSpace(why.String()), err)
	}
	return nil
}
