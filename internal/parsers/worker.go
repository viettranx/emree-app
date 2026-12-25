package parsers

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime/debug"
	"runtime/metrics"
	"time"

	"localai/internal/lang"
)

// The worker gets everything through its input and answers on its output: one line of JSON, then the bytes of the file.
// It is never told the name of the file. The only folder it knows is the one that keeps the PDF library ready.

type request struct {
	Format  Format   `json:"format"`
	Limits  Limits   `json:"limits"`
	Write   Mode     `json:"write,omitempty"`  // empty: only read
	Plain   bool     `json:"plain,omitempty"`  // only the text, for a model
	Scan    bool     `json:"scan,omitempty"`   // with Plain: read the words in the pages that are pictures
	Draw    bool     `json:"draw,omitempty"`   // with Plain: give those pages back as JPEG files instead
	Side    int      `json:"side,omitempty"`   // of a Picture, when it should be smaller than usual
	Lines   bool     `json:"lines,omitempty"`  // DOCX: the same text with the place of each line
	Sheets  bool     `json:"sheets,omitempty"` // XLSX: the cells as values
	Page    string   `json:"page,omitempty"`   // HTML from the internet: its address
	Changes []Change `json:"changes,omitempty"`
	Mark    string   `json:"mark,omitempty"`
	Cache   string   `json:"cache,omitempty"`
	Lang    string   `json:"lang,omitempty"` // of the app, for the notes that go into a text
}

type response struct {
	Document *Document `json:"document,omitempty"`
	Text     string    `json:"text,omitempty"`
	Pictures int       `json:"pictures,omitempty"` // pages of a PDF without text that can be read
	Pages    []leaf    `json:"pages,omitempty"`    // with Draw; the files follow behind each other
	Lines    []Line    `json:"lines,omitempty"`
	Sheets   []Sheet   `json:"sheets,omitempty"`
	Page     *WebPage  `json:"page,omitempty"`
	Error    *Error    `json:"error,omitempty"`
}

const (
	exitMemory = 3
	exitTime   = 4
)

// RunWorker does one request. The app calls it in a process of its own, as "worker parse".
// It ends the process when the request needs too much memory or time, also when the app that started it is gone.
func RunWorker(stdin io.Reader, stdout io.Writer) error {
	in := bufio.NewReader(stdin)
	head, err := in.ReadBytes('\n')
	if err != nil {
		return err
	}
	var q request
	if err := json.Unmarshal(head, &q); err != nil {
		return err
	}
	lang.Set(q.Lang)
	done := make(chan struct{})
	defer close(done)
	go watch(q.Limits, done)
	file, err := io.ReadAll(io.LimitReader(in, q.Limits.File+1))
	if err != nil {
		return err
	}
	var a response
	doc, out, err := handle(q, file, &a)
	if err != nil {
		var e *Error
		if !errors.As(err, &e) {
			e = &Error{Code: CodeDamaged}
		}
		a.Error = e
	} else if q.Plain && !q.Draw {
		a.Text, out = string(out), nil
	} else if q.Write == "" && !q.Lines && !q.Sheets && q.Page == "" {
		a.Document = &doc
	}
	w := bufio.NewWriter(stdout)
	if err := json.NewEncoder(w).Encode(a); err != nil {
		return err
	}
	if _, err := w.Write(out); err != nil {
		return err
	}
	return w.Flush()
}

func handle(q request, file []byte, a *response) (Document, []byte, error) {
	l := q.Limits
	if int64(len(file)) > l.File {
		return Document{}, nil, &Error{Code: CodeTooBig, Value: l.File}
	}
	if q.Format == Picture && q.Draw {
		p, err := openScan(file)
		if err != nil {
			return Document{}, nil, err
		}
		var out bytes.Buffer
		a.Pages = make([]leaf, 1)
		if err := a.Pages[0].draw(p, &out); err != nil {
			return Document{}, nil, &Error{Code: CodePicture}
		}
		return Document{}, out.Bytes(), nil
	}
	if q.Format == PDF && q.Draw {
		var out []byte
		var err error
		a.Pages, out, err = readPDF(file, q.Cache, drawOnly, l)
		return Document{}, out, err
	}
	if q.Format == Picture && q.Plain {
		text, err := scanPicture(file, l)
		return Document{}, []byte(text), err
	}
	if q.Format == Picture {
		out, err := smallPicture(file, cmp.Or(q.Side, pictureSide))
		return Document{}, out, err
	}
	if q.Sheets && q.Format == XLSX {
		var err error
		a.Sheets, err = readSheets(file, l)
		return Document{}, nil, err
	}
	if q.Page != "" && q.Format == HTML {
		var err error
		a.Page, err = readWebPage(file, q.Page, l)
		return Document{}, nil, err
	}
	if q.Plain && (q.Format == PDF || q.Format == XLSX || q.Format == CSVTable || q.Format == HTML) {
		var text string
		var err error
		switch q.Format {
		case PDF:
			how := leave
			if q.Scan {
				how = scanNow
			}
			var pages []leaf
			if pages, _, err = readPDF(file, q.Cache, how, l); err == nil {
				text, a.Pictures, err = joinPages(pages, l)
			}
		case XLSX:
			text, err = readXLSX(file, l)
		case CSVTable:
			text, err = readCSV(file)
		case HTML:
			text, err = readHTML(file, l)
		}
		return Document{}, []byte(text), err
	}
	if q.Format == DOCX {
		d, err := openDOCX(file, l)
		if err != nil {
			return Document{}, nil, err
		}
		if q.Lines {
			size := int64(0)
			a.Lines = d.lines(mainPart)
			for _, x := range a.Lines {
				size += int64(len(x.Text))
			}
			if size > l.Text {
				a.Lines = nil
				return Document{}, nil, &Error{Code: CodeBlocks, Value: l.Text}
			}
			return Document{}, nil, nil
		}
		if q.Plain {
			text := d.plain()
			if int64(len(text)) > l.Text {
				return Document{}, nil, &Error{Code: CodeBlocks, Value: l.Text}
			}
			return Document{}, []byte(text), nil
		}
		if q.Write != "" {
			out, err := d.write(q.Write, q.Changes, q.Mark, l)
			return Document{}, out, err
		}
		doc := Document{Format: DOCX}
		doc.Blocks, doc.Notes = d.read()
		return doc, nil, check(doc, l)
	}
	if q.Format != TXT && q.Format != MD {
		return Document{}, nil, &Error{Code: CodeFormat}
	}
	text, encoding, err := decode(file)
	if err != nil {
		return Document{}, nil, err
	}
	if int64(len(text)) > l.Text {
		return Document{}, nil, &Error{Code: CodeBlocks, Value: l.Text}
	}
	if q.Plain {
		return Document{}, []byte(text), nil
	}
	read := readTXT
	if q.Format == MD {
		read = readMD
	}
	d := read(text)
	if q.Write != "" {
		out, err := d.write(q.Write, q.Changes, q.Mark)
		if err != nil {
			return Document{}, nil, err
		}
		// The new text may need letters the old encoding does not have, so the result is always UTF-8. The mark in front stays where there was one.
		if encoding == "utf-8-bom" || encoding == "utf-16" {
			out = string(bom) + out
		}
		return Document{}, []byte(out), nil
	}
	doc := Document{Format: q.Format, Encoding: encoding, Blocks: d.blocks(), Notes: d.notes}
	return doc, nil, check(doc, l)
}

func check(d Document, l Limits) error {
	if len(d.Blocks) > l.Blocks {
		return &Error{Code: CodeBlocks, Value: int64(l.Blocks)}
	}
	n := int64(0)
	for _, b := range d.Blocks {
		for _, p := range b.Pieces {
			n += int64(len(p.Text))
		}
	}
	if n > l.Text {
		return &Error{Code: CodeBlocks, Value: l.Text}
	}
	return nil
}

// watch ends the process when a limit is passed. A look every few milliseconds is enough: the size of the input is limited too.
func watch(l Limits, done <-chan struct{}) {
	debug.SetMemoryLimit(l.Memory * 3 / 4) // makes the collector work harder before the hard end
	end := time.After(l.Time)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	use := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	for {
		select {
		case <-done:
			return
		case <-end:
			os.Exit(exitTime)
		case <-tick.C:
			metrics.Read(use)
			if use[0].Value.Uint64()-use[1].Value.Uint64() > uint64(l.Memory) {
				os.Exit(exitMemory)
			}
		}
	}
}

// Worker starts a process for each file, so that a bad file can never take the app down.
type Worker struct {
	Program string
	Args    []string
	Limits  Limits
	Cache   string // a folder that makes reading PDFs start faster, or empty
	NoScan  bool   // leaves pages of a PDF out that are pictures, which take long
	// See reads the words in a picture where the system cannot do it, or is nil. It runs in the app, not in the worker.
	See See
}

// NewWorker uses the app's own program with "worker parse".
func NewWorker(cache string) (*Worker, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &Worker{Program: self, Args: []string{"worker", "parse"}, Limits: DefaultLimits, Cache: cache}, nil
}

// Read returns the text of a file.
func (w *Worker) Read(ctx context.Context, f Format, file []byte) (Document, error) {
	a, _, err := w.ask(ctx, request{Format: f, Limits: w.Limits}, file)
	if err != nil {
		return Document{}, err
	}
	if a.Document == nil {
		return Document{}, &Error{Code: CodeCrashed}
	}
	return *a.Document, nil
}

// Write returns a copy of the file with the changes. mark stands where a block has no new text.
func (w *Worker) Write(ctx context.Context, f Format, file []byte, mode Mode, changes []Change, mark string) ([]byte, error) {
	_, out, err := w.ask(ctx, request{Format: f, Limits: w.Limits, Write: mode, Changes: changes, Mark: mark}, file)
	return out, err
}

func (w *Worker) ask(ctx context.Context, q request, file []byte) (response, []byte, error) {
	if int64(len(file)) > w.Limits.File {
		return response{}, nil, &Error{Code: CodeTooBig, Value: w.Limits.File}
	}
	q.Lang = lang.Code()
	head, err := json.Marshal(q)
	if err != nil {
		return response{}, nil, err
	}
	limited, cancel := context.WithTimeout(ctx, q.Limits.Time+time.Second)
	defer cancel()
	cmd := exec.CommandContext(limited, w.Program, w.Args...)
	cmd.Env = []string{} // it needs none, and they may hold secrets
	cmd.WaitDelay = time.Second
	cmd.Stdin = io.MultiReader(bytes.NewReader(append(head, '\n')), bytes.NewReader(file))
	out := &capped{left: 2*w.Limits.File + 16*w.Limits.Text}
	cmd.Stdout = out
	hideWindow(cmd)
	err = cmd.Run()
	switch {
	case ctx.Err() != nil:
		return response{}, nil, ctx.Err()
	case limited.Err() != nil || cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == exitTime:
		return response{}, nil, &Error{Code: CodeTime, Value: int64(q.Limits.Time / time.Second)}
	case cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == exitMemory:
		return response{}, nil, &Error{Code: CodeMemory, Value: w.Limits.Memory}
	case err != nil:
		return response{}, nil, errors.Join(&Error{Code: CodeCrashed}, err)
	}
	line, rest, _ := bytes.Cut(out.buf.Bytes(), []byte{'\n'})
	var a response
	if err := json.Unmarshal(line, &a); err != nil {
		return response{}, nil, &Error{Code: CodeCrashed}
	}
	if a.Error != nil {
		return response{}, nil, a.Error
	}
	return a, rest, nil
}

// capped stops a worker that writes without end.
type capped struct {
	buf  bytes.Buffer // not embedded: its ReadFrom would go around the limit
	left int64
}

func (c *capped) Write(b []byte) (int, error) {
	if c.left -= int64(len(b)); c.left < 0 {
		return 0, io.ErrShortWrite
	}
	return c.buf.Write(b)
}
