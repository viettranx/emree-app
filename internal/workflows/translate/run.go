package translate

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"strings"
	"time"

	"localai/internal/lang"
	"localai/internal/parsers"
)

// Progress is told after every paragraph.
type Progress struct {
	Run      string  `json:"run"`
	Done     int     `json:"done"`
	Total    int     `json:"total"`
	Fraction float64 `json:"fraction"` // by length of text, so that it moves evenly
	Problems int     `json:"problems"`
}

// Issue is a paragraph the person should look at.
type Issue struct {
	Block   int      `json:"block"`
	Part    string   `json:"part,omitempty"`
	Excerpt string   `json:"excerpt"` // start of the original
	Codes   []string `json:"codes,omitempty"`
}

// Result says what came out. It is kept with the run.
type Result struct {
	Source    string         `json:"source"`
	Target    string         `json:"target"`
	Segments  int            `json:"segments"`
	Cached    int            `json:"cached"` // known from earlier runs or from the same text in this one
	Resumed   int            `json:"resumed"`
	Kept      int            `json:"kept"`   // paragraphs that were in the target language already
	Plain     []Issue        `json:"plain"`  // translated, but formatting inside the paragraph was lost
	Failed    []Issue        `json:"failed"` // not translated; the original text is there, with a mark
	Notes     []parsers.Note `json:"notes"`
	Simple    bool           `json:"simple"` // the layout of the original could not be kept
	Artifacts []Artifact     `json:"artifacts"`
	Saved     []string       `json:"saved"`                // in the folder the person allowed
	SaveError error          `json:"-"`                    // the results are safe in the data folder all the same
	SaveCode  string         `json:"save_error,omitempty"` // "save_failed"
}

// Run translates a document, or goes on where an earlier Run stopped. It ends early with the cause of ctx.
func (t *Translator) Run(ctx context.Context, id string, onProgress func(Progress)) (Result, error) {
	o, in, err := t.load(ctx, id)
	if err != nil {
		return Result{}, err
	}
	// Only one caller can move the run to "running", so no paragraph is worked on twice at the same time.
	res, err := t.db.ExecContext(ctx, `UPDATE run SET state = 'running', error_code = NULL, started_at = coalesce(started_at, ?) WHERE id = ? AND state IN ('queued', 'paused', 'interrupted', 'failed')`, time.Now().Unix(), id)
	if err != nil {
		return Result{}, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return Result{}, errors.Join(ErrRunState, err)
	}
	r, err := t.run(ctx, id, o, in, onProgress)
	if err == nil {
		return r, nil
	}
	state, code := "failed", Code(err)
	var finished any = time.Now().Unix()
	if ctx.Err() != nil {
		err = context.Cause(ctx)
		switch {
		case errors.Is(err, ErrPause):
			state, code, finished = "paused", "", nil
		case errors.Is(err, ErrInterrupt):
			state, code, finished = "interrupted", "", nil
		default:
			state, code = "cancelled", ""
		}
	}
	_, dbErr := t.db.ExecContext(context.WithoutCancel(ctx), `UPDATE run SET state = ?, error_code = nullif(?, ''), finished_at = ? WHERE id = ?`, state, code, finished, id)
	return Result{}, errors.Join(err, dbErr)
}

func (t *Translator) run(ctx context.Context, id string, o Options, in input, onProgress func(Progress)) (Result, error) {
	doc, raw, err := t.read(ctx, in)
	if err != nil {
		return Result{}, err
	}
	// Empty lists instead of null, for the page.
	r := Result{Source: o.Source, Target: o.Target, Plain: []Issue{}, Failed: []Issue{}, Notes: append([]parsers.Note{}, doc.Notes...), Artifacts: []Artifact{}, Saved: []string{}}
	if r.Source == "" {
		if r.Source = detect(doc.Blocks); r.Source == o.Target {
			return Result{}, ErrSameLanguage
		}
	}
	changes, err := t.document(ctx, id, o, doc, &r, onProgress)
	if err != nil {
		return Result{}, err
	}
	if err := t.output(ctx, id, o, in, doc, raw, changes, &r); err != nil {
		return Result{}, err
	}
	if o.Grant != "" {
		if err := t.saveAll(ctx, id, o, &r); err != nil {
			r.SaveError, r.SaveCode = err, "save_failed"
		}
	}
	b, err := json.Marshal(r)
	if err != nil {
		return Result{}, err
	}
	if err := t.writeOwn(resultPath(id), b); err != nil {
		return Result{}, err
	}
	_, err = t.db.ExecContext(ctx, `UPDATE run SET state = 'done', progress = 1, finished_at = ? WHERE id = ?`, time.Now().Unix(), id)
	return r, err
}

// saveAll copies the results into the folder of the person. It writes down each copy, so that a run that was cut off right after does not make another.
func (t *Translator) saveAll(ctx context.Context, id string, o Options, r *Result) error {
	list := "runs/" + id + "/work/saved.json"
	done := map[string]string{} // what was copied, by content, and the name it got
	if b, err := t.readOwn(list, 1<<20); err == nil {
		_ = json.Unmarshal(b, &done) // a damaged list means one more copy at worst
	}
	for _, a := range r.Artifacts {
		b, err := t.readOwn(a.Path, math.MaxInt64-1)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		key := a.Kind + " " + hex.EncodeToString(sum[:])
		name, ok := done[key]
		if !ok {
			if name, err = t.Save(ctx, a.ID, o.Grant, o.Folder); err != nil {
				return err
			}
			done[key] = name
			if b, err = json.Marshal(done); err == nil {
				err = t.writeOwn(list, b)
			}
			if err != nil {
				return err
			}
		}
		r.Saved = append(r.Saved, name)
	}
	return nil
}

func resultPath(id string) string { return "runs/" + id + "/work/result.json" }

// Result returns what an earlier run gave.
func (t *Translator) Result(ctx context.Context, id string) (Result, error) {
	if _, _, err := t.load(ctx, id); err != nil {
		return Result{}, err
	}
	b, err := t.readOwn(resultPath(id), 64<<20)
	if errors.Is(err, fs.ErrNotExist) {
		return Result{}, ErrRunState
	}
	var r Result
	if err == nil {
		err = json.Unmarshal(b, &r)
	}
	return r, err
}

// document translates all segments and returns the new text of each block.
func (t *Translator) document(ctx context.Context, id string, o Options, doc parsers.Document, r *Result, onProgress func(Progress)) ([]parsers.Change, error) {
	if !hasText(doc.Blocks) {
		return nil, ErrEmpty
	}
	m, release, err := t.models.Use(ctx, o.Role)
	if err != nil {
		return nil, err
	}
	defer release()
	s, err := t.session(ctx, m, r.Source, r.Target)
	if err != nil {
		return nil, err
	}
	list, kept, err := s.segments(ctx, doc.Blocks)
	if err != nil {
		return nil, err
	}
	r.Segments, r.Kept = len(list), kept
	before, err := t.steps(ctx, id)
	if err != nil {
		return nil, err
	}
	total, done := 0, 0
	for _, g := range list {
		total += len(parsers.Plain(g.pieces))
	}

	// A pause lets the paragraph in work finish; every other end stops the model at once.
	work, stop := context.WithCancelCause(context.WithoutCancel(ctx))
	defer stop(nil)
	defer context.AfterFunc(ctx, func() {
		if cause := context.Cause(ctx); !errors.Is(cause, ErrPause) {
			stop(cause)
		}
	})()
	if hard, ok := ctx.Value(hardKey{}).(context.Context); ok { // a pause that is already under way must not hold up the end of the app
		defer context.AfterFunc(hard, func() { stop(context.Cause(hard)) })()
	}

	var changes []parsers.Change
	var parts [][]parsers.Piece
	issue := Issue{Block: -1}
	plain, failed := false, false
	for i, g := range list {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		if g.block != issue.Block {
			issue = Issue{Block: g.block, Part: doc.Blocks[g.block].Part, Excerpt: excerpt(doc.Blocks[g.block].Text())}
			parts, plain, failed = nil, false, false
		}
		hash, err := s.key(g)
		if err != nil {
			return nil, err
		}
		done += len(parsers.Plain(g.pieces))
		fraction := float64(done) / float64(total)
		old := before[i]
		same := old.hash == hash
		out, hit := outcome{Failed: true, Codes: strings.Split(old.codes, ",")}, same && old.state == "failed"
		if !hit {
			if out, hit, err = t.cached(work, hash); err != nil {
				return nil, err
			}
		}
		switch {
		case hit && same:
			r.Resumed++
		case hit:
			r.Cached++
			err = t.finishStep(work, id, i, hash, m.ID(), out, true, 0, fraction)
		default:
			start := time.Now()
			if out, err = s.translate(work, g, func() {}, nil); err == nil {
				err = t.finishStep(work, id, i, hash, m.ID(), out, false, time.Since(start), fraction)
			}
		}
		if err != nil {
			return nil, err
		}
		parts = append(parts, out.Pieces)
		plain, failed = plain || out.Plain, failed || out.Failed
		if out.Failed {
			issue.Codes = append(issue.Codes, out.Codes...)
		}
		if i+1 == len(list) || list[i+1].block != g.block {
			c := parsers.Change{Block: g.block, Failed: failed}
			if failed { // half a paragraph in each language would be worse than the original
				r.Failed = append(r.Failed, issue)
			} else {
				c.Pieces = join(parts, r.Target)
				if plain {
					r.Plain = append(r.Plain, issue)
				}
			}
			changes = append(changes, c)
		}
		if onProgress != nil {
			onProgress(Progress{id, i + 1, len(list), fraction, len(r.Failed) + len(r.Plain)})
		}
	}
	return changes, nil
}

func hasText(blocks []parsers.Block) bool {
	for _, b := range blocks {
		if measure(b.Text()).letters() > 0 {
			return true
		}
	}
	return false
}

func excerpt(s string) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	return string(r[:min(len(r), 80)])
}

// output writes the files into the run's folder.
func (t *Translator) output(ctx context.Context, id string, o Options, in input, doc parsers.Document, raw []byte, changes []parsers.Change, r *Result) error {
	type file struct {
		kind, name string
		data       []byte
	}
	var list []file
	for _, mode := range []parsers.Mode{parsers.Translated, parsers.Bilingual} {
		if !wants(o, mode) {
			continue
		}
		b, err := t.worker.Write(ctx, doc.Format, raw, mode, changes, lang.T(t.mark))
		var bad *parsers.Error
		if doc.Format == parsers.DOCX && errors.As(err, &bad) {
			// The translation is worth keeping even if this file cannot be changed.
			if b, err = parsers.SimpleDOCX(doc, changes, lang.T(t.mark)); err != nil {
				return err
			}
			r.Simple = true
			list = append(list, file{Simple, outputName(in.Name, r.Source, r.Target, parsers.Bilingual, true), b})
			break
		}
		if err != nil {
			return err
		}
		list = append(list, file{string(mode), outputName(in.Name, r.Source, r.Target, mode, false), b})
	}
	for _, f := range list {
		a := Artifact{ID: rand.Text(), Kind: f.kind, Path: "runs/" + id + "/output/" + f.name, Size: int64(len(f.data))}
		if err := t.writeOwn(a.Path, f.data); err != nil {
			return err
		}
		r.Artifacts = append(r.Artifacts, a)
	}
	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// A run that stopped right here before has written the same files.
	if _, err := tx.ExecContext(ctx, `DELETE FROM artifact WHERE run_id = ?`, id); err != nil {
		return err
	}
	for _, a := range r.Artifacts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO artifact (id, run_id, kind, path, size, created_at) VALUES (?, ?, ?, ?, ?, ?)`, a.ID, id, a.Kind, a.Path, a.Size, time.Now().Unix()); err != nil {
			return err
		}
	}
	return tx.Commit()
}
