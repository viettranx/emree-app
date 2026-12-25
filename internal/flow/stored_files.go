package flow

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"localai/internal/files"
	"localai/internal/storage"
)

const (
	// MaxFile is the most bytes of a file that a node reads into the memory, or makes.
	MaxFile = 200 << 20
	// MaxMedia is the most bytes of a recording. It is only ever copied and read in pieces.
	MaxMedia = 4 << 30
	maxMade  = 1 << 30 // bytes of all files that the nodes make in one pass: a small text can be written to many files
)

// FileRef is the data of a File, Image or Video value. The app keeps a copy of its own, named by its content. A path is never in here, and a workflow file cannot make such a value.
type FileRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	// Mark means that the words "made by AI" are put on the picture when it is given out.
	Mark bool `json:"mark,omitempty"`
}

var (
	refShape = regexp.MustCompile(`^[0-9a-f]{64}$`)
	refInRow = regexp.MustCompile(`"id":"([0-9a-f]{64})"`)
)

func idsIn(raw string) (out []string) {
	for _, m := range refInRow.FindAllStringSubmatch(raw, -1) {
		out = append(out, m[1])
	}
	return out
}

// isFile says whether values of the kind are files that the app keeps.
func (k Kind) isFile() bool { return k == File || k == Image || k == Video }

// refs returns the files that a value names.
func (v Value) refs() []FileRef {
	var out []FileRef
	if v.Kind.isFile() {
		var f FileRef
		if v.Into(&f) == nil {
			out = append(out, f)
		}
	}
	for _, i := range v.Items {
		out = append(out, i.refs()...)
	}
	return out
}

func (o outputs) refs() []FileRef {
	var out []FileRef
	for _, v := range o {
		out = append(out, v.refs()...)
	}
	return out
}

func cleanName(name string) (string, error) {
	name, err := files.CleanName(path.Base(strings.ReplaceAll(name, `\`, "/")))
	if err != nil {
		return "", Fail("file_name")
	}
	return name, nil
}

// keep stores a copy. It cannot be swept away until letGo.
func (r *results) keep(name string, from io.Reader, most int64) (f FileRef, err error) {
	if f.Name, err = cleanName(name); err != nil {
		return f, err
	}
	tmp := path.Join(filesDir, rand.Text()+".tmp")
	if f.ID, f.Size, err = r.store.CopyIn(tmp, from, most); errors.Is(err, storage.ErrTooLarge) {
		return f, Fail("file_too_big")
	} else if err != nil {
		return f, err
	}
	root, err := r.store.Root()
	if err != nil {
		return f, err
	}
	defer root.Close()
	defer func() { _ = root.Remove(tmp) }() // it is gone when all went well
	r.mu.Lock()
	defer r.mu.Unlock()
	if there, err := r.present(f); err != nil {
		return f, err
	} else if !there {
		if err := root.MkdirAll(path.Dir(filePath(f.ID)), 0o700); err != nil {
			return f, err
		}
		if err := root.Rename(tmp, filePath(f.ID)); err != nil {
			return f, err
		}
	}
	r.held[f.ID]++
	return f, nil
}

// letGo ends the hold on files that a call made. What no result names is removed.
func (r *results) letGo(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range ids {
		if r.held[id]--; r.held[id] <= 0 {
			delete(r.held, id)
		}
	}
	return r.unlink(ctx, ids)
}

func (r *results) present(list ...FileRef) (bool, error) {
	if len(list) == 0 {
		return true, nil
	}
	root, err := r.store.Root()
	if err != nil {
		return false, err
	}
	defer root.Close()
	for _, f := range list {
		if !refShape.MatchString(f.ID) {
			return false, nil
		}
		st, err := root.Stat(filePath(f.ID))
		if errors.Is(err, fs.ErrNotExist) || err == nil && st.Size() != f.Size {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

// named returns the files that pins and unfinished runs still need. Those of results are in result_file. r.mu is held.
func (r *results) named(ctx context.Context) (map[string]bool, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT outputs_json FROM node_pin WHERE outputs_json GLOB '*"kind":"file"*' OR outputs_json GLOB '*"kind":"image"*' OR outputs_json GLOB '*"kind":"video"*'
		UNION ALL SELECT options_json FROM run WHERE job_id = '`+Job+`' AND state IN (`+unfinished+`)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		for _, id := range idsIn(raw) {
			out[id] = true
		}
	}
	return out, rows.Err()
}

func (r *results) read(f FileRef) ([]byte, error) {
	if !refShape.MatchString(f.ID) {
		return nil, Fail("file_gone")
	}
	if f.Size > MaxFile {
		return nil, Fail("file_too_big")
	}
	b, err := r.store.ReadFile(filePath(f.ID), MaxFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, Fail("file_gone")
	}
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != f.ID {
		return nil, Fail("file_gone")
	}
	return b, nil
}

// source remembers why it could not be read, so that this is not taken for a full disk. It ends with ctx.
type source struct {
	io.Reader
	ctx context.Context
	err error
}

func (s *source) Read(b []byte) (int, error) {
	if s.ctx.Err() != nil {
		return 0, context.Cause(s.ctx)
	}
	n, err := s.Reader.Read(b)
	if err != nil && err != io.EOF {
		s.err = err
	}
	return n, err
}

// Import takes a copy of a file of size bytes that the person chose. The page puts what it returns into the form of a run. A copy that no run uses goes away with Forget or the next start of the app.
func (e *Engine) Import(ctx context.Context, name string, from io.Reader, size int64) (FileRef, error) {
	if size > MaxMedia {
		return FileRef{}, Fail("file_too_big")
	}
	if free, err := storage.FreeSpace(e.store.Dir); err == nil && free < size+e.o.MinFree() {
		return FileRef{}, Fail("disk_full")
	}
	s := &source{Reader: from, ctx: ctx}
	f, err := e.keep(name, s, MaxMedia)
	if s.err != nil {
		return FileRef{}, Fail("file_unreadable")
	}
	if err != nil {
		return FileRef{}, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.picked[f.ID] = true
	if e.held[f.ID]--; e.held[f.ID] <= 0 {
		delete(e.held, f.ID)
	}
	return f, nil
}

// Forget removes the copy of a file that was chosen, unless something else needs it.
func (e *Engine) Forget(ctx context.Context, id string) error {
	if !refShape.MatchString(id) {
		return ErrNoResult
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.picked[id] {
		return nil
	}
	delete(e.picked, id)
	return e.unlink(ctx, []string{id})
}

// Files returns the files in a value that Outputs gave.
func (v Value) Files() []FileRef { return v.refs() }

// File opens such a file, for saving it where the person wants.
func (e *Engine) File(f FileRef) (io.ReadCloser, error) {
	if ok, err := e.present(f); err != nil {
		return nil, err
	} else if !ok {
		return nil, Fail("file_gone")
	}
	root, err := e.store.Root()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Open(filePath(f.ID))
}

// desk is where one call of a node gets its files.
type desk struct {
	r    *results
	run  string
	hash string // of the input; empty while a form is only tried out
	left *int64
	made []string
}

// Open returns the content of a File value.
func (c *Call) Open(v Value) (FileRef, []byte, error) {
	list := v.refs()
	if c.desk == nil || v.List || len(list) != 1 {
		return FileRef{}, nil, Fail("file_gone")
	}
	b, err := c.desk.r.read(list[0])
	return list[0], b, err
}

// Path gives a program of the system the place of a File value, with the ending of its name. It holds until done is called.
func (c *Call) Path(v Value) (f FileRef, place string, done func(), err error) {
	list := v.refs()
	if c.desk == nil || v.List || len(list) != 1 {
		return f, "", nil, Fail("file_gone")
	}
	if ok, err := c.desk.r.present(list[0]); err != nil {
		return f, "", nil, err
	} else if !ok {
		return f, "", nil, Fail("file_gone")
	}
	place, done, err = c.desk.r.store.Named(filePath(list[0].ID), path.Ext(list[0].Name))
	return list[0], place, done, err
}

// Save stores a file that the node made. The name is only shown.
func (c *Call) Save(name string, b []byte) (Value, error) { return c.SaveAs(File, name, b, false) }

// SaveAs stores a file, a picture or a clip. mark is that of a FileRef.
func (c *Call) SaveAs(kind Kind, name string, b []byte, mark bool) (Value, error) {
	if c.desk == nil {
		return Value{}, Fail("unexpected")
	}
	if *c.desk.left -= int64(len(b)); *c.desk.left < 0 {
		return Value{}, Fail("value_too_big")
	}
	f, err := c.desk.r.keep(name, bytes.NewReader(b), MaxFile)
	if err != nil {
		return Value{}, err
	}
	c.desk.made = append(c.desk.made, f.ID)
	f.Mark = mark
	return Value{Kind: kind, Data: must(f)}, nil
}

// Chosen checks what the form holds for a file. It must be something that Import returned.
func (c *Call) Chosen(raw json.RawMessage) (Value, error) {
	var f FileRef
	if json.Unmarshal(raw, &f) != nil || !refShape.MatchString(f.ID) || c.desk == nil {
		return Value{}, Fail("file_gone")
	}
	name, err := cleanName(f.Name)
	if err != nil {
		return Value{}, err
	}
	f.Name, f.Mark = name, false // it is the person's own
	if ok, err := c.desk.r.present(f); err != nil {
		return Value{}, err
	} else if !ok {
		return Value{}, Fail("file_gone")
	}
	return Value{Kind: File, Data: must(f)}, nil
}

func dedupe(list []string) []string {
	slices.Sort(list)
	return slices.Compact(list)
}
