package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// A template of a person may come from a stranger. It is read here and nowhere else: every key, kind, metric, role and length is checked,
// and one that has a mistake is refused as a whole.

const (
	// MaxTemplate is how large the file of a template may be.
	MaxTemplate = 256 << 10

	mostSteps    = 40
	mostTables   = 4
	mostFields   = 20
	mostMeasures = 24 // in one block
	longText     = 600
)

// ErrTemplate says that a file is not a template this program can use.
var ErrTemplate = errors.New("not a report template")

// ErrNewer says that a template was made by a newer program.
var ErrNewer = errors.New("the template needs a newer version")

var simpleID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,60}$`)

// Decode reads a template of a person: one the app kept, or one from a file.
func Decode(raw []byte) (Template, error) {
	if len(raw) > MaxTemplate || !utf8.Valid(raw) {
		return Template{}, ErrTemplate
	}
	d := json.NewDecoder(bytes.NewReader(raw)) // something behind the template is a mistake too
	var whole json.RawMessage
	if d.Decode(&whole) != nil || !errors.Is(d.Decode(&struct{}{}), io.EOF) {
		return Template{}, ErrTemplate
	}
	var head struct {
		Format int `json:"format"`
	}
	if json.Unmarshal(whole, &head) == nil && head.Format > Format {
		return Template{}, ErrNewer
	}
	t, err := decodeTemplate(whole)
	if err == nil {
		err = t.Check()
	}
	if err != nil {
		return Template{}, fmt.Errorf("%w: %w", ErrTemplate, err)
	}
	return t, nil
}

// Encode writes a template as a file that Decode takes.
func Encode(t Template) ([]byte, error) {
	if err := t.Check(); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(t, "", "  ")
	if err == nil && len(b) > MaxTemplate {
		err = ErrTemplate
	}
	return b, err
}

// Check says whether a template can be computed and keeps to the limits.
func (t Template) Check() error {
	if t.Format != Format {
		return fmt.Errorf("format %d", t.Format)
	}
	if !t.Auto || len(t.Blocks) > 0 {
		if err := t.valid(); err != nil {
			return err
		}
	}
	if len(t.Tables) == 0 {
		return errors.New("it reads no table")
	}
	if len(t.Blocks) > mostSteps || len(t.Tables) > mostTables || len(t.Fields) > mostFields || len(t.Head) > mostFields || len(t.Needs)+len(t.Wants) > mostFields || len(t.Filters) > mostFields {
		return errors.New("too many parts")
	}
	if t.Accent != "" && !hexColour.MatchString(t.Accent) {
		return fmt.Errorf("%q is no colour", t.Accent)
	}
	ids := map[string]bool{}
	own := func(id string) error {
		if !simpleID.MatchString(id) || ids[id] {
			return fmt.Errorf("the id %q", id)
		}
		ids[id] = true
		return nil
	}
	texts := slices.Concat([]string{t.ID, t.Name, t.About, t.Icon, t.Base, t.Title}, t.Needs, t.Wants)
	for _, s := range t.Tables {
		if err := own("t-" + s.ID); err != nil {
			return err
		}
		texts = append(texts, s.Name, s.About)
	}
	for _, f := range t.Fields {
		if err := own("f-" + f.ID); err != nil {
			return err
		}
		if f.Kind != "text" {
			return fmt.Errorf("a field of the kind %q", f.Kind)
		}
		texts = append(texts, f.Title, f.About)
	}
	for _, f := range t.Head {
		if !ids["f-"+f.Field] {
			return fmt.Errorf("unknown field %q", f.Field)
		}
		texts = append(texts, f.Label)
	}
	for _, s := range t.Blocks {
		if s.ID != "" {
			if err := own("b-" + s.ID); err != nil {
				return err
			}
		}
		if len(s.measures()) > mostMeasures || len(s.By)+len(s.Split)+len(s.Watch)+len(s.Edges)+len(s.Signers) > mostFields || s.Top < 0 || s.Top > 100 || s.Limit < 0 || s.Limit > 1000 {
			return fmt.Errorf("block %q: too much in it", s.Title)
		}
		texts = append(texts, s.Title, s.Tone, s.Unit)
		for _, e := range s.Edges {
			if e < 0 || e > 10_000 {
				return errors.New("an edge outside of the years of a debt")
			}
		}
		for _, x := range slices.Concat(s.By, s.Split, s.Watch) {
			texts = append(texts, x)
		}
		for _, f := range s.Signers {
			texts = append(texts, f.Label)
		}
		for _, m := range s.measures() {
			if len(m.Of) > 10 || len(m.Filter) > 10 {
				return fmt.Errorf("block %q: too much in it", s.Title)
			}
			texts = append(texts, m.Label, m.Unit, m.Role)
			for _, c := range m.Filter {
				texts = append(texts, c.Field, string(c.Value))
			}
			texts = append(texts, m.Of...)
		}
	}
	for _, s := range texts {
		if utf8.RuneCountInString(s) > longText || strings.ContainsFunc(s, func(r rune) bool { return r < ' ' && r != '\n' }) {
			return errors.New("a text that is too long or has signs that cannot be shown")
		}
	}
	return nil
}
