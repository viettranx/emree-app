package flow

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

const (
	maxSaid   = 50_000 // lines; eight hours of quick talk are far below
	maxLetter = 10_000 // of one line
)

// Script is the data of a Transcript value.
type Script struct {
	Language string `json:"language,omitempty"` // empty when nobody said which
	Lines    []Said `json:"lines"`
}

// Said is one line of a recording. Times are milliseconds from its beginning.
type Said struct {
	Start int64  `json:"start_ms"`
	End   int64  `json:"end_ms"`
	Text  string `json:"text"`
	Heard string `json:"heard,omitempty"` // the words of the speech model, when a correction changed them
	Doubt string `json:"doubt,omitempty"` // unsure, cut, repeated or phantom: worth listening to again
}

// Clock writes the beginning of the line as 01:02:03.
func (l Said) Clock() string {
	s := l.Start / 1000
	return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
}

// Valid says whether the lines follow each other in time, and each has words on one line.
func (s Script) Valid() bool {
	last := int64(0)
	for _, l := range s.Lines {
		if l.Start < last || l.End < l.Start || strings.TrimSpace(l.Text) == "" || strings.ContainsAny(l.Text+l.Heard, "\n\r") || len(l.Text) > maxLetter || len(l.Heard) > maxLetter || !slices.Contains([]string{"", "unsure", "cut", "repeated", "phantom"}, l.Doubt) {
			return false
		}
		last = l.Start
	}
	return len(s.Lines) <= maxSaid && len(s.Language) <= 20
}

// ScriptValue makes a transcript. It returns false for one that is not Valid.
func ScriptValue(s Script) (Value, bool) {
	if !s.Valid() {
		return Value{}, false
	}
	if s.Lines == nil {
		s.Lines = []Said{}
	}
	return Value{Kind: Transcript, Data: must(s)}, true
}

func newScript(raw json.RawMessage) (Value, bool) {
	var s Script
	if json.Unmarshal(raw, &s) != nil {
		return Value{}, false
	}
	return ScriptValue(s)
}

// Script returns the data of a transcript.
func (v Value) Script() (s Script, ok bool) {
	return s, v.Kind == Transcript && json.Unmarshal(v.Data, &s) == nil && s.Valid()
}

// Words are the lines without their times.
func (s Script) Words() string {
	var b strings.Builder
	for i, l := range s.Lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(l.Text)
	}
	return b.String()
}
