// Package media turns sound and video files into plain samples. The decoder of the system does it, and FFmpeg for what that one cannot read, always in a process of its own.
package media

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"localai/internal/files"
	"localai/internal/storage"
)

// Rate is the number of samples in a second. They are 16 bits, one channel, the lowest byte first.
const Rate = 16000

// Longest is the longest recording that is taken.
const Longest = 8 * time.Hour

var (
	// ErrFormat means the system cannot read the file, or there is no sound in it.
	ErrFormat = errors.New("the sound of this file cannot be read")
	// ErrNoDecoder means the system cannot read the file, and there is no FFmpeg that may be able to.
	ErrNoDecoder = errors.New("no program to read the sound is installed")
	// ErrLong means the recording is longer than Longest.
	ErrLong = errors.New("the recording is too long")
)

// Sound is a decoded recording. It stays on the disk, so its length does not matter for the memory.
type Sound struct {
	file *os.File
	from int64
	size int64 // bytes
}

// Decode reads the sound of the file at path and puts the samples at to. Nothing is left there after an error. ffmpeg is the program for files that the system cannot read, or empty.
func Decode(ctx context.Context, path string, to storage.Scratch, ffmpeg string) (*Sound, error) {
	if !filepath.IsAbs(path) {
		return nil, ErrFormat
	}
	most := int64(Longest/time.Second) * Rate * 2
	err := decode(ctx, path, to, most)
	if errors.Is(err, ErrFormat) && ctx.Err() == nil && recording(path) {
		if ffmpeg == "" {
			err = ErrNoDecoder
		} else {
			err = apart(ctx, ffmpeg, ffmpegArgs(path), path, to, task{Most: most, Time: maxTime})
		}
	}
	var s *Sound
	if err == nil {
		s, err = Load(to)
	}
	if err == nil && s.size == 0 {
		s.Close()
		err = ErrFormat
	}
	if err != nil {
		to.Remove()
		return nil, errors.Join(context.Cause(ctx), err)
	}
	return s, nil
}

// recording says whether FFmpeg may be given a file: one that the system may be given too, or a MKV or WebM.
func recording(path string) bool {
	in, err := files.OpenPicked(path)
	if err != nil {
		return false
	}
	defer in.Close()
	b := make([]byte, 4)
	_, err = in.ReadAt(b, 0)
	return err == nil && string(b) == "\x1a\x45\xdf\xa3" || known(in)
}

// Load opens samples that Decode made.
func Load(from storage.Scratch) (*Sound, error) {
	f, err := from.Open()
	if err != nil {
		return nil, errors.Join(ErrFormat, err)
	}
	s := &Sound{file: f}
	st, err := f.Stat()
	if err == nil {
		s.from, s.size, err = samples(f, st.Size())
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// Length is how long the recording is.
func (s *Sound) Length() time.Duration { return time.Duration(s.size/2) * time.Second / Rate }

// Size is the number of bytes of all samples.
func (s *Sound) Size() int64 { return s.size }

// ReadAt reads samples; off counts bytes from the first sample.
func (s *Sound) ReadAt(b []byte, off int64) (int, error) {
	if off < 0 || off >= s.size {
		return 0, io.EOF
	}
	end := false
	if int64(len(b)) > s.size-off {
		b, end = b[:s.size-off], true
	}
	n, err := s.file.ReadAt(b, s.from+off)
	if err == nil && end {
		err = io.EOF
	}
	return n, err
}

// Close leaves the samples where they are.
func (s *Sound) Close() { _ = s.file.Close() }

// samples finds the samples in a WAV file of whole bytes and checks that they have the one form this package gives. The file may promise more than it has.
func samples(f io.ReaderAt, whole int64) (from, size int64, err error) {
	var head [12]byte
	if _, err := f.ReadAt(head[:], 0); err != nil || string(head[:4]) != "RIFF" || string(head[8:]) != "WAVE" {
		return 0, 0, ErrFormat
	}
	right := false
	for at := int64(12); ; {
		var h [8]byte
		if _, err := f.ReadAt(h[:], at); err != nil {
			return 0, 0, ErrFormat
		}
		n := int64(binary.LittleEndian.Uint32(h[4:]))
		at += 8
		switch string(h[:4]) {
		case "fmt ":
			var w [16]byte
			if _, err := f.ReadAt(w[:], at); err != nil || n < 16 {
				return 0, 0, ErrFormat
			}
			right = binary.LittleEndian.Uint16(w[2:]) == 1 && binary.LittleEndian.Uint32(w[4:]) == Rate && binary.LittleEndian.Uint16(w[14:]) == 16
		case "data":
			if !right {
				return 0, 0, ErrFormat
			}
			return at, min(n, whole-at) &^ 1, nil
		}
		at += n + n&1
	}
}
