package speech

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ebitengine/purego"
)

// TinyASR is a second engine for small models that are fast on the processor alone. Its library is native/ear; the functions here are declared in its lib.rs.

const (
	tinyVersion = 1
	tinySuffix  = ".tzf.gz"        // of its models
	tinyMost    = 200 << 20        // bytes of one unpacked file
	tinyThreads = 4                // more do not make it faster
	apart       = time.Second      // a pause this long ends a line
	lineLong    = 12 * time.Second // from here on a comma ends it too
	lineLongest = 20 * time.Second
)

// The files beside the main one, which is the Vietnamese model.
var tinyModels, tinyVoice, tinyTell = []string{"en-ru-uk.tzf.gz"}, "silero_vad.onnx.gz", "tinylid.bin.gz"

// tinyLanguages are told apart when the person did not name one. The files know more, but nobody here expects them, and each more makes a wrong guess likelier.
const tinyLanguages = "vi,en"

type tinyLibrary struct {
	version func() uint32
	open    func(files **byte, sizes *uintptr, count uintptr, voice *byte, voiceSize uintptr, tell *byte, tellSize uintptr, threads uint32) uintptr
	hear    func(ear uintptr, sound *float32, size uintptr, language, languages, likely, words string) *byte
	forget  func(*byte)
}

type tinyEar struct {
	l   *tinyLibrary
	ear uintptr
}

func tinyName() string {
	switch runtime.GOOS {
	case "windows":
		return "ear.dll"
	case "darwin":
		return "libear.dylib"
	}
	return "libear.so"
}

func loadTiny(q load) (*tinyEar, string, error) {
	h, err := openShared(filepath.Join(q.Library, tinyName()))
	if err != nil {
		return nil, "", &Error{CodeMissing}
	}
	l := &tinyLibrary{}
	for name, f := range map[string]any{"ear_version": &l.version, "ear_open": &l.open, "ear_hear": &l.hear, "ear_forget": &l.forget} {
		at, err := symbol(h, name)
		if err != nil || at == 0 {
			return nil, "", &Error{CodeMissing}
		}
		purego.RegisterFunc(f, at)
	}
	if l.version() != tinyVersion {
		return nil, "", &Error{CodeMissing}
	}
	var files [][]byte
	for _, name := range slices.Concat([]string{filepath.Base(q.Model)}, tinyModels, []string{tinyVoice, tinyTell}) {
		b, err := unpacked(filepath.Join(filepath.Dir(q.Model), name))
		if err != nil {
			return nil, "", &Error{CodeModel}
		}
		files = append(files, b)
	}
	n := len(files) - 2
	voice, tell := files[n], files[n+1]
	var pin runtime.Pinner // the library follows the pointers in the list
	defer pin.Unpin()
	at, sizes := make([]*byte, n), make([]uintptr, n)
	for i, b := range files[:n] {
		pin.Pin(&b[0])
		at[i], sizes[i] = &b[0], uintptr(len(b))
	}
	ear := l.open(&at[0], &sizes[0], uintptr(n), &voice[0], uintptr(len(voice)), &tell[0], uintptr(len(tell)), uint32(min(tinyThreads, max(1, runtime.NumCPU()/2))))
	if ear == 0 {
		return nil, "", &Error{CodeModel}
	}
	return &tinyEar{l, ear}, "cpu", nil
}

// audible raises a very quiet recording: below this the model hears nobody at all. Others stay as they are.
func audible(pcm []float32) {
	const quiet, wanted, most = 0.03, 0.6, 200
	var peak float32
	for _, v := range pcm {
		peak = max(peak, v, -v)
	}
	if peak == 0 || peak >= quiet {
		return
	}
	gain := min(wanted/peak, most)
	for i := range pcm {
		pcm[i] *= gain
	}
}

// unpacked reads a file that the app fetched and checked. The limit is for one that was swapped since.
func unpacked(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(z, tinyMost+1))
	if err == nil && (len(b) == 0 || len(b) > tinyMost) {
		err = errors.New("not a model")
	}
	return b, err
}

func (e *tinyEar) hear(sound []byte, o Options) (*Heard, error) {
	pcm := floats(sound)
	if len(pcm) == 0 {
		return &Heard{}, nil
	}
	audible(pcm)
	plain := func(s string) string { return strings.ReplaceAll(s, "\x00", "") }
	p := e.l.hear(e.ear, &pcm[0], uintptr(len(pcm)), plain(o.Language), tinyLanguages, plain(o.Likely), plain(strings.Join(o.Words, "\n")))
	if p == nil {
		return nil, &Error{CodeLanguage}
	}
	text := goString(p)
	e.l.forget(p)
	var a struct {
		Language string
		Words    []tinyWord
	}
	if err := json.Unmarshal([]byte(text), &a); err != nil {
		return nil, &Error{CodeFailed}
	}
	return &Heard{Language: a.Language, Segments: tinyLines(a.Words)}, nil
}

// tinyWord comes as ["Chào",0.12,0.3,0].
type tinyWord struct {
	text       string
	start, end time.Duration
	join       bool // no space goes before it
}

func (w *tinyWord) UnmarshalJSON(b []byte) error {
	var from, to, join float64
	if err := json.Unmarshal(b, &[]any{&w.text, &from, &to, &join}); err != nil {
		return err
	}
	at := func(s float64) time.Duration { return time.Duration(s*1000) * time.Millisecond }
	w.start, w.end, w.join = at(from), at(to), join != 0
	return nil
}

// tinyLines puts the words together to lines of about a sentence, as the other engine gives them.
func tinyLines(words []tinyWord) []Segment {
	var out []Segment
	open := false
	for _, w := range words {
		if open && w.start-out[len(out)-1].End >= apart {
			open = false
		}
		if !open {
			out = append(out, Segment{Start: w.start, End: w.end, Text: strings.TrimSpace(w.text)})
		} else {
			l := &out[len(out)-1]
			if !w.join {
				l.Text += " "
			}
			l.Text, l.End = l.Text+w.text, max(l.End, w.end)
		}
		l := out[len(out)-1]
		long := l.End - l.Start
		open = !strings.ContainsAny(w.text[max(0, len(w.text)-1):], ".?!") && !(long >= lineLong && strings.HasSuffix(w.text, ",")) && long < lineLongest
	}
	return slices.DeleteFunc(out, func(l Segment) bool { return l.Text == "" })
}
