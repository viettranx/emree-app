package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"localai/internal/storage"
)

// Where the decoder of the system is a library, it runs in a process of its own: a bad file may crash it or use it for something else.
// The process gets one line of JSON and answers with nothing but samples. How it ends says the rest.

type task struct {
	Path string        `json:"path"`
	Most int64         `json:"most"` // bytes of samples
	Time time.Duration `json:"time"`
}

const (
	exitFormat = 10
	exitLong   = 11
	exitTime   = 12

	maxTime = 30 * time.Minute // for one recording; a decoder needs a few minutes for the longest
	maxTask = 256 << 10
	maxWhy  = 1 << 10
)

// pour writes the sound of a file as samples in the form of this package. Tests replace it.
var pour = pourSystem

// RunChild decodes one file. The app calls it in a process of its own, as "worker sound". Without the app its writing fails, and it ends.
func RunChild(stdin io.Reader, stdout io.Writer) error {
	var t task
	if err := json.NewDecoder(io.LimitReader(stdin, maxTask)).Decode(&t); err != nil {
		return err
	}
	time.AfterFunc(t.Time, func() { os.Exit(exitTime) })
	err := pour(t.Path, &atMost{stdout, t.Most})
	if errors.Is(err, ErrLong) {
		os.Exit(exitLong)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitFormat)
	}
	return nil
}

type atMost struct {
	w    io.Writer
	left int64
}

func (a *atMost) Write(b []byte) (int, error) {
	if a.left -= int64(len(b)); a.left < 0 {
		return 0, ErrLong
	}
	return a.w.Write(b)
}

// apart has a program decode a file, and puts the samples at to. The limits hold even when the program no longer does what it should.
func apart(ctx context.Context, program string, args []string, from string, to storage.Scratch, t task) error {
	t.Path = from
	head, err := json.Marshal(t)
	if err != nil {
		return err
	}
	limited, stop := context.WithTimeout(ctx, t.Time+time.Second)
	defer stop()
	c := exec.CommandContext(limited, program, args...)
	c.Env = environment()
	c.WaitDelay = time.Second
	c.Stdin = bytes.NewReader(head)
	why := &beginning{}
	c.Stderr = why
	hideWindow(c)
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	samples := &atMost{io.Discard, t.Most}
	wrote := to.Write(io.MultiReader(bytes.NewReader(header()), io.TeeReader(out, samples)))
	late := limited.Err() != nil
	if wrote != nil {
		stop() // nobody reads what it still writes
	}
	ended := c.Wait()
	code := c.ProcessState.ExitCode()
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(wrote, ErrLong) || code == exitLong:
		return ErrLong
	case late || code == exitTime:
		return fmt.Errorf("%w: it took too long", ErrFormat)
	case wrote != nil:
		return wrote
	case ended != nil:
		return fmt.Errorf("%w: %s, %v", ErrFormat, strings.TrimSpace(why.String()), ended)
	}
	return nil
}

// environment passes only what the libraries of the system need. Everything else may hold secrets.
func environment() []string {
	out := []string{}
	for _, k := range []string{"SystemRoot", "windir", "TEMP", "TMP"} {
		if v, ok := os.LookupEnv(k); ok {
			out = append(out, k+"="+v)
		}
	}
	return out
}

// beginning keeps the first words of what a program complains about.
type beginning struct{ b []byte }

func (s *beginning) Write(b []byte) (int, error) {
	s.b = append(s.b, b[:min(len(b), maxWhy-len(s.b))]...)
	return len(b), nil
}

func (s *beginning) String() string { return strings.ToValidUTF8(string(s.b), "") }

// header begins a WAV file whose length is not known yet: the samples go on to the end of the file.
func header() []byte {
	b := []byte("RIFF\xff\xff\xff\xffWAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00")
	b = binary.LittleEndian.AppendUint32(b, Rate)
	b = binary.LittleEndian.AppendUint32(b, 2*Rate)
	return append(b, "\x02\x00\x10\x00data\xff\xff\xff\xff"...)
}

// known says whether a file begins like a recording that may be given to the decoder of the system.
// Other files are refused before: the decoder also knows lists of addresses and protected films, and would go to the network for them.
func known(from io.ReaderAt) bool {
	b := make([]byte, 12)
	if _, err := from.ReadAt(b, 0); err != nil {
		return false
	}
	switch head := string(b[:4]); {
	case head == "RIFF":
		return string(b[8:]) == "WAVE"
	case head == "FORM":
		return string(b[8:]) == "AIFF" || string(b[8:]) == "AIFC"
	case head == "fLaC", head == "OggS", head[:3] == "ID3", b[0] == 0xff && b[1]&0xe0 == 0xe0: // the last one is MP3 or AAC without a head
		return true
	}
	switch string(b[4:8]) { // parts of MP4 and MOV
	case "ftyp", "moov", "mdat", "free", "skip", "wide", "pnot":
		return true
	}
	return false
}
