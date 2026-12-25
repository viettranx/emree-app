package api

import (
	"context"
	"crypto/rand"
	"io"
	"path/filepath"
	"time"

	"localai/internal/files"
	"localai/internal/lang"
	"localai/internal/parsers"
	"localai/internal/workflows/chat"
)

// Attachment is a file that waits for its message. The path is only shown; the page asks for the file with the token.
type Attachment struct {
	Token string `json:"token"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Size  int64  `json:"size"`
}

const (
	maxWaiting  = 20               // files chosen but not sent; older ones have to be chosen again
	maxChatText = 1 << 20          // bytes of text from one file; far above any window
	maxChatPage = 48 << 10         // of a web page, which can be cut: about 16,000 tokens
	readTime    = 5 * time.Second  // closing the app must not wait longer for a file
	readScan    = 90 * time.Second // a scanned file, page by page; what was read by then is used
	readTimePDF = 30 * time.Second // the very first one has to make the library ready, which is slow on an old computer
)

type waiting struct {
	token string
	file  chat.File
}

// PickFile opens the system's dialog and reads the chosen document. Data is nil when the person cancelled.
func (s *ChatService) PickFile(ctx context.Context) Result[*Attachment] {
	path := ""
	var err error
	if s.core.problem() == nil {
		path, err = s.core.System.PickFile(lang.T("Chọn tệp để hỏi"), lang.T("Tài liệu và ảnh"), "*.docx;*.pdf;*.xlsx;*.xlsm;*.csv;*.tsv;*.html;*.htm;*.txt;*.md;*.png;*.jpg;*.jpeg;*.webp")
	}
	return with(s.core, "PickFile", func() (*Attachment, error) {
		if err != nil || path == "" {
			return nil, err
		}
		return s.core.readForChat(ctx, path)
	})
}

// TakeFile reads a document that was dropped on the message box. Dropped is a token of the event file.dropped, never a path.
func (s *ChatService) TakeFile(ctx context.Context, dropped string) Result[*Attachment] {
	return with(s.core, "TakeFile", func() (*Attachment, error) {
		path, err := s.core.takeDropped(dropped)
		if err != nil {
			return nil, err
		}
		return s.core.readForChat(ctx, path)
	})
}

// readPicked reads a document or a picture. It takes only paths that come from the system: its dialog, or a file dropped on the window.
func (c *Core) readPicked(ctx context.Context, path string) (*chat.File, error) {
	picture := parsers.IsPicture(path)
	var format parsers.Format
	if !picture {
		var err error
		if format, err = parsers.ReadableFormat(path); err != nil {
			return nil, err
		}
	}
	f, err := files.OpenPicked(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	worker, err := c.newWorker()
	if err != nil {
		return nil, err
	}
	worker.Limits.Text, worker.Limits.HTML, worker.Limits.Time = maxChatText, maxChatPage, readTime
	if format == parsers.PDF {
		worker.Limits.Time, worker.Limits.ScanTime = readTimePDF, readScan
	}
	body, err := io.ReadAll(io.LimitReader(f, worker.Limits.File+1))
	if err != nil {
		return nil, files.ErrUnavailable
	}
	file := &chat.File{Name: filepath.Base(path), Path: path, Size: int64(len(body)), IsPicture: picture}
	if picture {
		file.Picture, err = worker.Picture(ctx, body)
	} else {
		file.Text, err = worker.Plain(ctx, format, body)
	}
	return file, err
}

func (c *Core) readForChat(ctx context.Context, path string) (*Attachment, error) {
	file, err := c.readPicked(ctx, path)
	if err != nil {
		return nil, err
	}
	a := &Attachment{rand.Text(), file.Name, path, file.Size}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.waiting = append(c.waiting, waiting{a.Token, *file})
	c.waiting = c.waiting[max(0, len(c.waiting)-maxWaiting):]
	return a, nil
}

// chosen returns the waiting files in the order of the tokens.
func (c *Core) chosen(tokens []string) ([]chat.File, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []chat.File
	for _, t := range tokens {
		n := len(out)
		for _, w := range c.waiting {
			if w.token == t {
				out = append(out, w.file)
			}
		}
		if len(out) != n+1 {
			return nil, errNoFile
		}
	}
	return out, nil
}

// sent forgets files whose message is stored.
func (c *Core) sent(tokens []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var left []waiting
	for _, w := range c.waiting {
		keep := true
		for _, t := range tokens {
			keep = keep && w.token != t
		}
		if keep {
			left = append(left, w)
		}
	}
	c.waiting = left
}
