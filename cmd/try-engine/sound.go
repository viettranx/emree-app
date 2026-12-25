package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"localai/internal/ffmpeg"
	"localai/internal/media"
	"localai/internal/storage"
)

// decode takes the sound out of a file and says how long and how loud it is. It prints nothing of what the file is called or says.
func decode(from, to string) error {
	from, err := filepath.Abs(from)
	if err != nil {
		return err
	}
	if to == "" {
		dir, err := os.MkdirTemp("", "try-engine")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		to = filepath.Join(dir, "sound.wav")
	} else if _, err := os.Stat(to); err == nil {
		return errors.New("the file for -wav is there already")
	}
	began := time.Now()
	s, err := media.Decode(context.Background(), from, storage.Scratch{Path: to}, ffmpeg.Installed())
	if err != nil {
		return err
	}
	defer s.Close()
	took := time.Since(began)
	loudest := 0
	buf := make([]byte, 1<<20)
	for at := int64(0); at < s.Size(); {
		n, err := s.ReadAt(buf, at)
		for i := 0; i+1 < n; i += 2 {
			v := int(int16(binary.LittleEndian.Uint16(buf[i:])))
			loudest = max(loudest, v, -v)
		}
		if at += int64(n); err != nil && !errors.Is(err, io.EOF) || n == 0 {
			return errors.Join(errors.New("the decoded sound cannot be read"), err)
		}
	}
	fmt.Printf("length %s, decoded in %.1fs, loudest %d%% of the most\n", s.Length().Round(10*time.Millisecond), took.Seconds(), loudest*100/32768)
	if loudest < 300 {
		fmt.Println("  THERE IS HARDLY ANY SOUND in the result.")
	}
	return nil
}
