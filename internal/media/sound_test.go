package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"localai/internal/storage"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "worker" { // the test program plays the one that decodes
		one := make([]byte, 1000)
		pour = map[string]func(string, io.Writer) error{
			"good":  func(_ string, to io.Writer) error { _, err := to.Write(bytes.Repeat([]byte{1, 2}, Rate)); return err },
			"none":  func(string, io.Writer) error { return nil },
			"bad":   func(string, io.Writer) error { return errors.New("ReadSample: 0xC00D36C4") },
			"crash": func(string, io.Writer) error { panic("a bad file") },
			"half":  func(_ string, to io.Writer) error { _, _ = to.Write(one); os.Exit(1); return nil },
			"hang":  func(string, io.Writer) error { time.Sleep(time.Minute); return nil },
			"secret": func(_ string, to io.Writer) error {
				_, _ = to.Write(one[:len(os.Getenv("LOCALAI_TEST_SECRET"))*2])
				return nil
			},
			"endless": func(_ string, to io.Writer) error {
				for {
					if _, err := to.Write(one); err != nil {
						return err
					}
				}
			},
		}[os.Args[2]]
		if os.Args[2] == "wild" { // one that does not keep to its limits
			for {
				if _, err := os.Stdout.Write(one); err != nil {
					return
				}
			}
		}
		if RunChild(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func wav(rate uint32, channels uint16, samples int) []byte {
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00")
	b = binary.LittleEndian.AppendUint16(b, channels)
	b = binary.LittleEndian.AppendUint32(b, rate)
	b = binary.LittleEndian.AppendUint32(b, rate*2*uint32(channels))
	b = binary.LittleEndian.AppendUint16(b, 2*channels)
	b = binary.LittleEndian.AppendUint16(b, 16)
	b = append(b, "LIST\x03\x00\x00\x00abc\x00data"...) // an odd part, with the byte that fills it up
	b = binary.LittleEndian.AppendUint32(b, uint32(samples)*2*uint32(channels))
	b = append(b, make([]byte, samples*2*int(channels))...)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	return b
}

func TestDecode(t *testing.T) {
	dir := t.TempDir()
	put := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	work := t.TempDir()
	place := storage.Scratch{Path: filepath.Join(work, "sound.wav")}
	s, err := Decode(t.Context(), put("a.wav", wav(Rate, 1, 2*Rate)), place, "")
	if err != nil {
		t.Fatal(err)
	}
	if s.Length() != 2*time.Second {
		t.Error("length", s.Length())
	}
	b := make([]byte, 100)
	if n, _ := s.ReadAt(b, s.Size()-10); n != 10 {
		t.Error("read past the end", n)
	}
	s.Close()
	place.Remove()
	if _, err := Decode(t.Context(), put("a.mkv", []byte("\x1a\x45\xdf\xa3 and no more")), place, ""); !errors.Is(err, ErrNoDecoder) {
		t.Error("a film that only FFmpeg reads gave", err)
	}
	for _, b := range [][]byte{nil, []byte("no sound at all"), wav(Rate, 1, 0)} {
		if _, err := Decode(t.Context(), put("b.wav", b), place, ""); !errors.Is(err, ErrFormat) {
			t.Errorf("%d bytes gave %v", len(b), err)
		}
	}
	if runtime.GOOS == "darwin" {
		s, err := Decode(t.Context(), put("c.wav", wav(44100, 2, 44100)), place, "")
		if err != nil {
			t.Fatal(err)
		}
		if d := s.Length() - time.Second; d.Abs() > 50*time.Millisecond {
			t.Error("converted length", s.Length())
		}
		s.Close()
		place.Remove()
	}
	if left, _ := os.ReadDir(work); len(left) != 0 {
		t.Error("files were left behind:", left)
	}
}

func TestDecodingApart(t *testing.T) {
	t.Setenv("LOCALAI_TEST_SECRET", "x")
	place := storage.Scratch{Path: filepath.Join(t.TempDir(), "sound.wav")}
	run := func(ctx context.Context, how string, limit time.Duration) error {
		return apart(ctx, os.Args[0], []string{"worker", how}, "/x/a.mp3", place, task{Most: 4 * Rate, Time: limit})
	}
	if err := run(t.Context(), "good", 10*time.Second); err != nil {
		t.Fatal(err)
	}
	s, err := Load(place)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 4)
	if _, err := s.ReadAt(b, 0); err != nil || s.Length() != time.Second || !bytes.Equal(b, []byte{1, 2, 1, 2}) {
		t.Error(s.Length(), b, err)
	}
	s.Close()
	for _, how := range []string{"none", "secret"} {
		if err := run(t.Context(), how, 10*time.Second); err != nil {
			t.Fatal(how, err)
		}
		s, err := Load(place)
		if err != nil {
			t.Fatal(how, err)
		}
		if s.Size() != 0 {
			t.Error(how, s.Size())
		}
		s.Close() // Windows deletes no file that is open
	}
	for how, want := range map[string]error{"bad": ErrFormat, "crash": ErrFormat, "half": ErrFormat, "endless": ErrLong, "wild": ErrLong} {
		if err := run(t.Context(), how, 10*time.Second); !errors.Is(err, want) {
			t.Error(how, err)
		}
	}
	if err := run(t.Context(), "bad", 10*time.Second); !strings.Contains(err.Error(), "0xC00D36C4") {
		t.Error("the reason is lost:", err)
	}
	if err := run(t.Context(), "hang", 100*time.Millisecond); !errors.Is(err, ErrFormat) {
		t.Error(err)
	}
	ctx, stop := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer stop()
	if err := run(ctx, "hang", time.Minute); !errors.Is(err, context.DeadlineExceeded) {
		t.Error(err)
	}
}

func TestOnlyRecordingsAreGivenToTheSystem(t *testing.T) {
	for head, want := range map[string]bool{
		"RIFF\x00\x00\x00\x00WAVE": true, "ID3\x04\x00\x00\x00\x00\x00\x00\x00\x00": true, "\xff\xfb\x90\x00aaaaaaaa": true, "\xff\xf1\x50\x80aaaaaaaa": true,
		"\x00\x00\x00\x20ftypM4A ": true, "\x00\x00\x00\x08wide\x00\x00\x00\x00": true, "fLaC\x00\x00\x00\x22aaaa": true, "FORM\x00\x00\x00\x00AIFF": true,
		"RIFF\x00\x00\x00\x00AVI ": false, "#EXTM3U\nhttp://x": false, "\x30\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9\x00\xaa": false, "<asx version=": false, "ID3": false,
	} {
		if known(strings.NewReader(head)) != want {
			t.Errorf("%q", head)
		}
	}
}

func TestAFileThatPromisesMore(t *testing.T) {
	b := append(header(), make([]byte, 101)...)
	if from, size, err := samples(bytes.NewReader(b), int64(len(b))); err != nil || from != 44 || size != 100 {
		t.Error(from, size, err)
	}
}
