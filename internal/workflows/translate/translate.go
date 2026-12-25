// Package translate translates documents and short texts with a local model. Code splits, checks and writes; the model only sees one paragraph at a time.
package translate

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"localai/internal/files"
	"localai/internal/llm"
	"localai/internal/parsers"
	"localai/internal/storage"
)

// Job is the id of this work in the run table.
const Job = "translate-document"

var (
	// ErrPause and ErrInterrupt are given to context.CancelCauseFunc. With ErrPause the paragraph in work is finished first; anything else stops at once.
	ErrPause     = errors.New("paused")
	ErrInterrupt = errors.New("the app is closing")

	ErrLanguage     = errors.New("unknown language")
	ErrSameLanguage = errors.New("the text is in the target language already")
	ErrEmpty        = errors.New("there is no text to translate")
	ErrTooBig       = errors.New("the text is too big")
	ErrNoRun        = errors.New("no such translation")
	ErrOutput       = errors.New("unknown kind of result")
	ErrRunState     = errors.New("the translation is running, finished or cancelled")
)

// Code turns an error into a fixed word for the page and the database. The values of a file error are in parsers.Error.
func Code(err error) string {
	var p *parsers.Error
	if errors.As(err, &p) {
		return p.Code
	}
	for _, k := range []struct {
		err  error
		code string
	}{
		{ErrPause, "paused"}, {ErrInterrupt, "interrupted"}, {context.Canceled, "cancelled"},
		{ErrLanguage, "language_unknown"}, {ErrSameLanguage, "language_same"}, {ErrEmpty, "text_empty"}, {ErrTooBig, "text_too_big"},
		{ErrNoRun, "run_gone"}, {ErrRunState, "run_state"}, {ErrOutput, "output_unknown"}, {ErrBadTerm, "term_invalid"},
		{llm.ErrNoModel, "no_model"}, {llm.ErrNoEngine, "no_engine"}, {llm.ErrNoMemory, "no_memory"}, {llm.ErrTooLong, "too_long"}, {llm.ErrEngine, "engine"},
	} {
		if errors.Is(err, k.err) {
			return k.code
		}
	}
	return "unexpected"
}

// Options is what the person chose.
type Options struct {
	Source  string         `json:"source"` // empty: found out from the text
	Target  string         `json:"target"`
	Outputs []parsers.Mode `json:"outputs"`        // empty: both
	Role    llm.Role       `json:"role,omitempty"` // empty: the translation model
	// Grant is the folder that gets a copy of the results. Empty: they only stay in the data folder.
	Grant  string `json:"grant,omitempty"`
	Folder string `json:"folder,omitempty"` // inside the grant
}

func (o *Options) check() error {
	if Languages[o.Target] == "" || o.Source != "" && Languages[o.Source] == "" {
		return ErrLanguage
	}
	if o.Source == o.Target {
		return ErrSameLanguage
	}
	if len(o.Outputs) == 0 {
		o.Outputs = []parsers.Mode{parsers.Translated, parsers.Bilingual}
	}
	for _, m := range o.Outputs {
		if m != parsers.Translated && m != parsers.Bilingual {
			return ErrOutput
		}
	}
	if o.Role == "" {
		o.Role = llm.Translate
	}
	return nil
}

// Translator does the work. Mark is put where a paragraph has no translation; the words are up to the caller.
type Translator struct {
	db     *sql.DB
	store  *storage.Store
	files  *files.Files
	models llm.Source
	worker *parsers.Worker
	mark   string
}

// New opens the translations. Runs that were cut off by the end of the app are marked; they wait for the person, because a long run heats the computer.
func New(ctx context.Context, store *storage.Store, f *files.Files, models llm.Source, worker *parsers.Worker, mark string) (*Translator, error) {
	if _, err := store.DB.ExecContext(ctx, `UPDATE run SET state = 'interrupted' WHERE job_id = ? AND state IN ('running', 'queued')`, Job); err != nil {
		return nil, err
	}
	if mark == "" {
		mark = "[?]"
	}
	return &Translator{store.DB, store, f, models, worker, mark}, nil
}

// With returns the same translations with another source of models.
func (t *Translator) With(models llm.Source) *Translator {
	c := *t
	c.models = models
	return &c
}

type input struct {
	Path string `json:"path"` // in the data folder
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Create copies a file into the data folder and prepares a run. The original is only read here and never again.
func (t *Translator) Create(ctx context.Context, name string, from io.Reader, o Options) (string, error) {
	if err := o.check(); err != nil {
		return "", err
	}
	name, err := files.CleanName(path.Base(strings.ReplaceAll(name, `\`, "/")))
	if err != nil {
		return "", err
	}
	if _, err := parsers.FormatOf(name); err != nil {
		return "", err
	}
	most := t.worker.Limits.File
	b, err := io.ReadAll(io.LimitReader(from, most+1))
	if err != nil {
		return "", err
	}
	if int64(len(b)) > most {
		return "", &parsers.Error{Code: parsers.CodeTooBig, Value: most}
	}
	id := rand.Text()
	in := input{Path: "runs/" + id + "/input/" + name, Name: name, Size: int64(len(b))}
	if err := t.writeOwn(in.Path, b); err != nil {
		return "", err
	}
	options, err := json.Marshal(o)
	if err != nil {
		return "", err
	}
	refs, err := json.Marshal([]input{in})
	if err != nil {
		return "", err
	}
	_, err = t.db.ExecContext(ctx, `INSERT INTO run (id, job_id, origin, state, options_json, input_refs_json, created_at) VALUES (?, ?, 'ui', 'queued', ?, ?, ?)`, id, Job, string(options), string(refs), time.Now().Unix())
	return id, err
}

func (t *Translator) load(ctx context.Context, id string) (o Options, in input, err error) {
	var options, refs string
	err = t.db.QueryRowContext(ctx, `SELECT options_json, input_refs_json FROM run WHERE id = ? AND job_id = ?`, id, Job).Scan(&options, &refs)
	if errors.Is(err, sql.ErrNoRows) {
		return o, in, ErrNoRun
	}
	var list []input
	if err == nil {
		err = errors.Join(json.Unmarshal([]byte(options), &o), json.Unmarshal([]byte(refs), &list))
	}
	if err == nil && len(list) != 1 {
		err = ErrNoRun
	}
	if err != nil {
		return o, in, err
	}
	return o, list[0], o.check()
}

func (t *Translator) read(ctx context.Context, in input) (parsers.Document, []byte, error) {
	format, err := parsers.FormatOf(in.Name)
	if err != nil {
		return parsers.Document{}, nil, err
	}
	b, err := t.readOwn(in.Path, t.worker.Limits.File)
	if err != nil {
		return parsers.Document{}, nil, err
	}
	d, err := t.worker.Read(ctx, format, b)
	return d, b, err
}

// Counts is the size of the work. Tokens is a rough count that needs no model.
type Counts struct {
	Segments int            `json:"segments"`
	Tokens   int            `json:"tokens"`
	Source   string         `json:"source"` // found in the text; empty if it is not clear
	Notes    []parsers.Note `json:"notes"`
}

// Speed is what this computer reaches with the model, in tokens per second.
type Speed struct{ Read, Write float64 }

// Look reads the file of a run and counts, before any model is loaded.
func (t *Translator) Look(ctx context.Context, id string) (Counts, error) {
	_, in, err := t.load(ctx, id)
	if err != nil {
		return Counts{}, err
	}
	d, _, err := t.read(ctx, in)
	if err != nil {
		return Counts{}, err
	}
	c := Counts{Source: detect(d.Blocks), Notes: d.Notes}
	for _, b := range d.Blocks {
		if m := measure(b.Text()); m.letters() > 0 {
			c.Segments++
			c.Tokens += roughTokens(b.Text(), m)
		}
	}
	return c, nil
}

func roughTokens(s string, m counts) int {
	asian := m.han + m.kana + m.hangul
	return asian + (len([]rune(s))-asian)/3 + 1
}

// Estimate is the time for a run. Each paragraph brings about 250 tokens of instructions and background, and a translation is about 1.4 times as long as the text.
func (c Counts) Estimate(s Speed) time.Duration {
	if s.Read <= 0 || s.Write <= 0 {
		return 0
	}
	n := float64(c.Tokens)
	return time.Duration(((float64(c.Segments)*250+n)/s.Read + n*1.4/s.Write) * float64(time.Second))
}

func detect(blocks []parsers.Block) string {
	var b strings.Builder
	for _, x := range blocks {
		if b.Len() > 20_000 {
			break
		}
		b.WriteString(x.Text() + "\n")
	}
	return Detect(b.String())
}

// Artifact is a finished file of a run.
type Artifact struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // translated, bilingual or simple
	Path string `json:"path"` // in the data folder
	Size int64  `json:"size"`
}

// Simple is the kind of an artifact that is a new plain DOCX, because the original could not be changed.
const Simple = "simple"

// Save copies an artifact into a folder the person allowed and returns the name it got there.
func (t *Translator) Save(ctx context.Context, artifact, grant, folder string) (string, error) {
	rel, err := t.ArtifactPath(ctx, artifact)
	if err != nil {
		return "", err
	}
	root, err := t.store.Root()
	if err != nil {
		return "", err
	}
	defer root.Close()
	f, err := root.Open(rel)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return t.files.Create(ctx, grant, path.Join(folder, path.Base(rel)), f)
}

func outputName(in, source, target string, mode parsers.Mode, simple bool) string {
	ext := path.Ext(in)
	name := strings.TrimSuffix(in, ext) + "."
	switch { // the three names must always differ
	case simple:
		name += "simple."
	case mode == parsers.Bilingual && source != "":
		name += source + "-"
	case mode == parsers.Bilingual:
		name += "bilingual."
	}
	return name + target + ext
}

func wants(o Options, m parsers.Mode) bool { return slices.Contains(o.Outputs, m) }
