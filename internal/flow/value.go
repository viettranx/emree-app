// Package flow holds workflows as graphs of nodes: their file format, the checks before a run, and the runner with its stored results.
// The nodes themselves are in the package nodes; this one only knows what they declare.
package flow

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
)

// Kind is what travels through a wire.
type Kind string

const (
	Text       Kind = "text"
	Transcript Kind = "transcript"
	Image      Kind = "image"
	Video      Kind = "video"
	Audio      Kind = "audio"
	Table      Kind = "table"
	JSON       Kind = "json"
	Bool       Kind = "bool"
	Number     Kind = "number"
	File       Kind = "file"
	Any        Kind = "any" // takes every kind
)

var kinds = []Kind{Text, Transcript, Image, Video, Audio, Table, JSON, Bool, Number, File, Any}

// maxDepth allows a list of lists, for example the paragraphs of each file.
const maxDepth = 2

// Type is a kind, or a list of it (depth 1), or a list of such lists (depth 2).
type Type struct {
	Kind  Kind
	Depth int
}

func (t Type) String() string { return string(t.Kind) + strings.Repeat("[]", t.Depth) }

// MarshalText writes a type the way the page names it: "text[]".
func (t Type) MarshalText() ([]byte, error) { return []byte(t.String()), nil }

// Gap says why there is no value.
type Gap string

const (
	GapBranch Gap = "branch" // the other way was taken, or there was nothing to give
	GapFailed Gap = "failed" // an earlier node failed
	GapOff    Gap = "off"    // an earlier node is switched off
	GapAsking Gap = "asking" // an earlier node waits for the person
)

// Value is one thing or a list. A list keeps a gap in the place of a thing that is missing, so that lists made from each other still fit together.
type Value struct {
	Kind  Kind            `json:"kind,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
	List  bool            `json:"list,omitempty"`
	Items []Value         `json:"items,omitempty"`
	Gap   Gap             `json:"gap,omitempty"`
}

func must(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only called with strings, finite numbers and decoded JSON
	}
	return b
}

// TextValue, NumberValue, BoolValue and ListValue make values. A number must be finite.
func TextValue(s string) Value       { return Value{Kind: Text, Data: must(s)} }
func NumberValue(n float64) Value    { return Value{Kind: Number, Data: must(n)} }
func BoolValue(b bool) Value         { return Value{Kind: Bool, Data: must(b)} }
func ListValue(items ...Value) Value { return Value{List: true, Items: items} }
func gapValue(g Gap) Value           { return Value{Gap: g} }

// NewValue checks raw JSON against a kind and brings it into the one form that is stored and compared. Files and pictures cannot be made from what somebody wrote.
func NewValue(k Kind, raw json.RawMessage) (Value, bool) {
	switch k {
	case Text:
		var s *string
		if json.Unmarshal(raw, &s) != nil || s == nil {
			return Value{}, false
		}
		return TextValue(*s), true
	case Number:
		var n *float64
		if json.Unmarshal(raw, &n) != nil || n == nil || math.IsInf(*n, 0) {
			return Value{}, false
		}
		return NumberValue(*n), true
	case Bool:
		var b *bool
		if json.Unmarshal(raw, &b) != nil || b == nil {
			return Value{}, false
		}
		return BoolValue(*b), true
	case Table:
		return newTable(raw)
	case Transcript:
		return newScript(raw)
	case JSON:
		if !json.Valid(raw) {
			return Value{}, false
		}
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber() // long numbers stay as they are
		var v any
		if d.Decode(&v) != nil {
			return Value{}, false
		}
		return Value{Kind: k, Data: must(v)}, true
	}
	return Value{}, false
}

// Text returns the words of a text or a transcript, and the JSON of anything else.
func (v Value) Text() string {
	if s, ok := v.Script(); ok {
		return s.Words()
	}
	var s string
	if json.Unmarshal(v.Data, &s) == nil {
		return s
	}
	return string(v.Data)
}

// Into decodes the data of a single value.
func (v Value) Into(to any) error { return json.Unmarshal(v.Data, to) }

// Field returns a named part of a record.
func (v Value) Field(name string) (json.RawMessage, bool) {
	var m map[string]json.RawMessage
	if v.List || json.Unmarshal(v.Data, &m) != nil {
		return nil, false
	}
	raw, ok := m[name]
	return raw, ok
}

// fits says whether a value has a type. Gaps fit everywhere.
func (v Value) fits(t Type) bool {
	if v.Gap != "" {
		return true
	}
	if t.Depth == 0 {
		return !v.List && len(v.Data) > 0 && (t.Kind == Any || v.Kind == t.Kind)
	}
	for _, i := range v.Items {
		if !i.fits(Type{t.Kind, t.Depth - 1}) {
			return false
		}
	}
	return v.List
}

// has says whether there is such a gap anywhere in the value.
func (v Value) has(g Gap) bool {
	if v.Gap == g {
		return true
	}
	for _, i := range v.Items {
		if i.has(g) {
			return true
		}
	}
	return false
}

// compact leaves the gaps out. A list in which everything is missing becomes a gap itself, and an empty list stays empty.
func (v Value) compact() Value {
	if !v.List || len(v.Items) == 0 {
		return v
	}
	out, why := []Value{}, GapBranch
	for _, i := range v.Items {
		if i = i.compact(); i.Gap == "" {
			out = append(out, i)
		} else if i.Gap == GapFailed {
			why = GapFailed
		}
	}
	if len(out) == 0 {
		return gapValue(why)
	}
	return Value{List: true, Items: out}
}

func (v Value) longest() int {
	n := len(v.Items)
	for _, i := range v.Items {
		n = max(n, i.longest())
	}
	return n
}
