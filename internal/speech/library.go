package speech

import (
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The structures follow transcribe.h and whisper.h of the pinned version. open refuses a library whose sizes differ.

type loadParams struct {
	size         uint64
	backend      int32
	device       uintptr
	noMmap       bool
	metadataOnly bool
}

type sessionParams struct {
	size    uint64
	threads int32
	kv      int32
	context int32
}

type runParams struct {
	size        uint64
	task        int32
	timestamps  int32
	punctuation int32
	numbers     int32
	speakers    int32
	language    *byte
	target      *byte
	keepTags    bool
	family      unsafe.Pointer
	drafts      int32
	words       **byte
	nWords      int32
	prompt      *byte
	prefix      *byte
	style       int32
}

type segment struct {
	size       uint64
	start, end int64 // milliseconds
	firstWord  int32
	words      int32
	firstToken int32
	tokens     int32
	text       *byte
	speaker    int32
}

type chunkTrace struct {
	size        uint64
	start, end  int64
	temperature float32
	compression float32
	logprob     float32
	noSpeech    float32
	silent      bool
	fallbacks   int32
}

const (
	statusOK         = 0
	statusOOM        = 7
	statusBackend    = 8
	statusLanguage   = 10
	statusTruncated  = 18
	statusRepetition = 19
	statusTooShort   = 21

	backendAuto = 0
	backendCPU  = 1

	timesSegment = 2

	abiLoad, abiSession, abiRun, abiSegment = 0, 1, 2, 6
)

// library holds the functions of the engine that are used.
type library struct {
	version      func() string
	structSize   func(int32) uintptr
	logSet       func(uintptr, unsafe.Pointer)
	initBackends func(string) int32
	loadInit     func(*loadParams)
	loadFile     func(string, *loadParams, *uintptr) int32
	backend      func(uintptr) string
	sessionInit  func(*sessionParams)
	sessionNew   func(uintptr, *sessionParams, *uintptr) int32
	runInit      func(*runParams)
	run          func(uintptr, *float32, int32, *runParams) int32
	segments     func(uintptr) int32
	segmentInit  func(*segment)
	segment      func(uintptr, int32, *segment) int32
	language     func(uintptr) string
	chunks       func(uintptr) int32
	traceInit    func(*chunkTrace)
	trace        func(uintptr, int32, *chunkTrace) int32
}

func libraryName() string {
	switch runtime.GOOS {
	case "windows":
		return "transcribe.dll"
	case "darwin":
		return "libtranscribe.dylib"
	}
	return "libtranscribe.so"
}

func openLibrary(dir string) (*library, error) {
	h, err := openShared(filepath.Join(dir, libraryName()))
	if err != nil {
		return nil, &Error{CodeMissing}
	}
	l := &library{}
	for name, f := range map[string]any{
		"transcribe_version": &l.version, "transcribe_abi_struct_size": &l.structSize, "transcribe_log_set": &l.logSet,
		"transcribe_init_backends": &l.initBackends, "transcribe_model_load_params_init": &l.loadInit, "transcribe_model_load_file": &l.loadFile,
		"transcribe_model_backend": &l.backend, "transcribe_session_params_init": &l.sessionInit, "transcribe_session_init": &l.sessionNew,
		"transcribe_run_params_init": &l.runInit, "transcribe_run": &l.run, "transcribe_n_segments": &l.segments,
		"transcribe_segment_init": &l.segmentInit, "transcribe_get_segment": &l.segment, "transcribe_detected_language": &l.language,
		"transcribe_get_whisper_chunk_count": &l.chunks, "transcribe_whisper_chunk_trace_init": &l.traceInit, "transcribe_get_whisper_chunk_trace": &l.trace,
	} {
		at, err := symbol(h, name)
		if err != nil || at == 0 {
			return nil, &Error{CodeMissing}
		}
		purego.RegisterFunc(f, at)
	}
	if v := strings.TrimPrefix(l.version(), "v"); v != engineVersion {
		return nil, &Error{CodeMissing}
	}
	for kind, size := range map[int32]uintptr{
		abiLoad: unsafe.Sizeof(loadParams{}), abiSession: unsafe.Sizeof(sessionParams{}), abiRun: unsafe.Sizeof(runParams{}), abiSegment: unsafe.Sizeof(segment{}),
	} {
		if l.structSize(kind) != size {
			return nil, &Error{CodeMissing}
		}
	}
	// What the engine prints may hold words of the person, so nothing of it is kept.
	l.logSet(purego.NewCallback(func(int32, *byte, unsafe.Pointer) uintptr { return 0 }), nil)
	if s := l.initBackends(dir); s != statusOK {
		return nil, &Error{CodeDevice}
	}
	return l, nil
}

// ear is a loaded model.
type ear struct {
	l       *library
	model   uintptr
	session uintptr
}

func (l *library) load(q load) (*ear, string, error) {
	var p loadParams
	l.loadInit(&p)
	p.backend = backendAuto
	if q.CPU {
		p.backend = backendCPU
	}
	e := &ear{l: l}
	if s := l.loadFile(q.Model, &p, &e.model); s != statusOK {
		return nil, "", failure(s, CodeModel)
	}
	var sp sessionParams
	l.sessionInit(&sp)
	if s := l.sessionNew(e.model, &sp, &e.session); s != statusOK {
		return nil, "", failure(s, CodeFailed)
	}
	return e, l.backend(e.model), nil
}

func failure(status int32, other string) error {
	switch status {
	case statusOOM:
		return &Error{CodeMemory}
	case statusBackend:
		return &Error{CodeDevice}
	}
	return &Error{other}
}

func (e *ear) hear(sound []byte, o Options) (*Heard, error) {
	pcm := floats(sound)
	if len(pcm) == 0 {
		return &Heard{}, nil
	}
	var pin runtime.Pinner // the engine follows pointers inside the structure
	defer pin.Unpin()
	text := func(s string) *byte {
		b := append([]byte(strings.ReplaceAll(s, "\x00", "")), 0)
		pin.Pin(&b[0])
		return &b[0]
	}
	var p runParams
	e.l.runInit(&p)
	p.timestamps = timesSegment
	if o.Language != "" {
		p.language = text(o.Language)
	}
	if len(o.Words) > 0 {
		words := make([]*byte, len(o.Words))
		for i, w := range o.Words {
			words[i] = text(w)
		}
		pin.Pin(&words[0])
		p.words, p.nWords = &words[0], int32(len(words))
	}
	s := e.l.run(e.session, &pcm[0], int32(len(pcm)), &p)
	switch s {
	case statusOK, statusTruncated, statusRepetition:
	case statusTooShort:
		return &Heard{}, nil
	case statusLanguage:
		return nil, &Error{CodeLanguage}
	default:
		return nil, failure(s, CodeFailed)
	}
	h := &Heard{Cut: s != statusOK, Language: e.l.language(e.session)}
	for i := range e.l.segments(e.session) {
		var g segment
		e.l.segmentInit(&g)
		if e.l.segment(e.session, i, &g) != statusOK {
			return nil, &Error{CodeFailed}
		}
		if t := strings.TrimSpace(strings.ToValidUTF8(goString(g.text), "")); t != "" {
			h.Segments = append(h.Segments, Segment{Start: time.Duration(g.start) * time.Millisecond, End: time.Duration(g.end) * time.Millisecond, Text: t})
		}
	}
	h.Sure, h.Known = e.sure()
	return h, nil
}

// sure returns the worst of the engine's own windows.
func (e *ear) sure() (float32, bool) {
	n := e.l.chunks(e.session)
	worst := float32(math.Inf(1))
	for i := range n {
		var t chunkTrace
		e.l.traceInit(&t)
		if t.size != uint64(unsafe.Sizeof(t)) || e.l.trace(e.session, i, &t) != statusOK {
			return 0, false
		}
		if !t.silent {
			worst = min(worst, t.logprob)
		}
	}
	if math.IsInf(float64(worst), 0) || worst != worst {
		return 0, false
	}
	return worst, true
}

func goString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
