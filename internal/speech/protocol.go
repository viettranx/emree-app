// Package speech runs the speech engine in a process of its own, so that a crash in it can never take the app down.
package speech

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"time"
)

// Rate is the number of samples in a second. They are 16 bits, one channel, the lowest byte first.
const Rate = 16000

const (
	engineVersion = "0.6.0"          // the only version whose structures this package knows
	maxHead       = 64 << 10         // bytes of one line of a question
	maxSound      = 60 * Rate * 2    // bytes in one question; the caller cuts at pauses long before this
	maxWords      = 100              // names and terms the engine should listen for
	maxReply      = 1 << 20          // bytes of one line of an answer
	maxLoad       = 5 * time.Minute  // a slow disk with the largest model
	maxHear       = 10 * time.Minute // one piece on a slow processor
)

// Error is a failure with a code that the page can explain.
type Error struct{ Code string }

func (e *Error) Error() string { return "speech engine: " + e.Code }

const (
	CodeMissing  = "engine_missing" // the library is not there or is another version
	CodeModel    = "model"          // the model cannot be read
	CodeMemory   = "memory"
	CodeDevice   = "device" // the graphics device refused
	CodeSound    = "sound"
	CodeLanguage = "language" // the model does not know the language
	CodeCrashed  = "crashed"
	CodeTime     = "time"
	CodeFailed   = "failed"
)

// ErrClosed means the engine was closed or lost before the question.
var ErrClosed = errors.New("the speech engine is closed")

// Segment is a part of what was said.
type Segment struct {
	Start time.Duration `json:"start"`
	End   time.Duration `json:"end"`
	Text  string        `json:"text"`
}

// Heard is the answer for one piece of sound.
type Heard struct {
	Segments []Segment `json:"segments"`
	Language string    `json:"language,omitempty"`
	// Cut means the engine stopped because it repeated itself or ran out of room. The segments before that are there.
	Cut bool `json:"cut,omitempty"`
	// Sure is the mean log probability of the words: near 0 is sure. Known is false when the model does not tell.
	Sure  float32 `json:"sure,omitempty"`
	Known bool    `json:"known,omitempty"`
}

// Options say how to listen.
type Options struct {
	Language string   `json:"language,omitempty"` // such as "vi"; empty lets the model find out
	Likely   string   `json:"likely,omitempty"`   // what it probably is, for a model that is not sure
	Words    []string `json:"words,omitempty"`    // names and terms that may come up
}

// A question is one line of JSON and then Sound bytes. An answer is one line of JSON.
type question struct {
	Load    *load   `json:"load,omitempty"`
	Sound   int     `json:"sound,omitempty"`
	Options Options `json:"options"`
}

type load struct {
	Library string `json:"library"` // folder
	Model   string `json:"model"`
	CPU     bool   `json:"cpu,omitempty"`
}

type reply struct {
	Error  string `json:"error,omitempty"`
	Device string `json:"device,omitempty"` // after a load
	Heard  *Heard `json:"heard,omitempty"`
}

// floats turns samples into the form the engine takes.
func floats(sound []byte) []float32 {
	out := make([]float32, len(sound)/2)
	for i := range out {
		out[i] = float32(int16(binary.LittleEndian.Uint16(sound[2*i:]))) / (math.MaxInt16 + 1)
	}
	return out
}

func readLine(r io.ByteReader, most int) ([]byte, error) {
	var line []byte
	for {
		b, err := r.ReadByte()
		if err != nil {
			return nil, err
		}
		if b == '\n' {
			return line, nil
		}
		if line = append(line, b); len(line) > most {
			return nil, errors.New("line too long")
		}
	}
}
