// Package logging writes rotating logs that hold ids, numbers and codes only, never content.
package logging

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"
)

const (
	fileName = "app.log"
	maxSize  = 2 << 20
	keep     = 4 // older files beside the current one
)

// Field is a value that is safe to log. The constructors below are the only way to make one.
type Field struct{ attr slog.Attr }

var (
	codeShape  = regexp.MustCompile(`^[a-z][a-z0-9]*([._-][a-z0-9]+)*$`)
	valueShape = regexp.MustCompile(`^[A-Za-z0-9_:-]{1,64}$`)
)

// ID logs an identifier or a code. Anything that looks like text or a file name is hidden.
func ID(key, value string) Field {
	if !valueShape.MatchString(value) {
		value = "(hidden)"
	}
	return Field{slog.String(key, value)}
}

// Num, Bool and Took log plain measurements.
func Num(key string, n int64) Field          { return Field{slog.Int64(key, n)} }
func Bool(key string, b bool) Field          { return Field{slog.Bool(key, b)} }
func Took(key string, d time.Duration) Field { return Field{slog.Int64(key+"_ms", d.Milliseconds())} }

// Log is safe for use from several goroutines.
type Log struct {
	out *rotating
	log *slog.Logger
}

// Open starts logging into dir.
func Open(dir string) (*Log, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	r := &rotating{dir: dir, max: maxSize}
	if err := r.open(); err != nil {
		return nil, err
	}
	return &Log{r, slog.New(slog.NewJSONHandler(r, nil))}, nil
}

// Info and Fail write one event. code is a fixed word from the source, such as "run.started".
// An error's text is never written because it often holds a path; give its code as a field.
func (l *Log) Info(code string, f ...Field) { l.write(slog.LevelInfo, code, f) }
func (l *Log) Fail(code string, f ...Field) { l.write(slog.LevelError, code, f) }

func (l *Log) write(level slog.Level, code string, fields []Field) {
	if !codeShape.MatchString(code) {
		code = "log.bad_code"
	}
	attrs := make([]slog.Attr, len(fields))
	for i, f := range fields {
		attrs[i] = f.attr
	}
	l.log.LogAttrs(context.Background(), level, code, attrs...)
}

// Close closes the file.
func (l *Log) Close() error { return l.out.close() }

type rotating struct {
	mu   sync.Mutex
	dir  string
	max  int64
	file *os.File
	size int64
}

func (r *rotating) path(n int) string {
	if n == 0 {
		return filepath.Join(r.dir, fileName)
	}
	return filepath.Join(r.dir, fileName+"."+strconv.Itoa(n))
}

func (r *rotating) open() error {
	f, err := os.OpenFile(r.path(0), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		return errors.Join(err, f.Close())
	}
	r.file, r.size = f, st.Size()
	return nil
}

func (r *rotating) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil {
		return 0, fs.ErrClosed
	}
	if r.size > 0 && r.size+int64(len(p)) > r.max {
		_ = r.file.Close()
		r.file = nil
		for n := keep - 1; n >= 0; n-- {
			_ = os.Rename(r.path(n), r.path(n+1)) // the oldest is replaced
		}
		if err := r.open(); err != nil {
			return 0, err
		}
	}
	n, err := r.file.Write(p)
	r.size += int64(n)
	return n, err
}

func (r *rotating) close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil {
		return nil
	}
	err := r.file.Close()
	r.file = nil
	return err
}
