package downloads

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"localai/internal/netgate"
)

// try makes one request and writes what comes. nil means the file has its full length.
func (m *Manager) try(j *job, root *os.Root, dir, url string) error {
	part, size := partOf(j.mod.ID, j.file.Name), j.file.Size
	have := sizeOf(root, part)
	if have > size {
		have = 0
	}
	if have == size {
		return nil
	}
	headers := map[string]string{"Accept-Encoding": "identity"}
	known := url == j.url && j.validator != ""
	if have > 0 {
		switch {
		case known: // the server compares, and sends the whole file if it has changed
			headers["If-Range"] = j.validator
		case strings.Contains(url, j.file.Revision), strings.Contains(url, j.file.SHA256): // the address stands for these exact bytes
		default:
			have = 0
		}
	}
	if have > 0 {
		headers["Range"] = fmt.Sprintf("bytes=%d-", have)
	}
	if err := m.room(dir, size-have, size); err != nil {
		var full *SpaceError
		if errors.As(err, &full) {
			return fail(DiskFull, giveUp)
		}
		return err
	}
	m.set(j, Running, "", have)

	ctx, stop := context.WithCancel(j.ctx)
	defer stop()
	silent := time.AfterFunc(m.o.Stall, stop)
	defer silent.Stop()
	status, header, body, err := m.o.Net.Get(ctx, netgate.Model, url, headers)
	switch {
	case errors.Is(err, netgate.ErrOffline):
		return fail(Offline, giveUp)
	case errors.Is(err, netgate.ErrRefused):
		return fail(SourceRefused, elsewhere)
	case err != nil:
		return fail(NoNetwork, again)
	}
	defer body.Close()
	tag := strong(first(header, "Etag"))
	switch {
	case status == 200:
		have = 0
		if n, err := strconv.ParseInt(first(header, "Content-Length"), 10, 64); err == nil && n != size {
			return fail(HashMismatch, elsewhere) // nothing of it was written, so what is there stays
		}
	case status == 206 && have > 0:
		start, total := contentRange(first(header, "Content-Range"))
		if total >= 0 && total != size {
			return fail(HashMismatch, elsewhere)
		}
		// Joining pieces of two different files would only be found out at the very end.
		if start != have || known && tag != "" && tag != j.validator {
			return m.startOver(root, part)
		}
	case status == 416:
		return m.startOver(root, part)
	case status == 408, status == 429, status >= 500:
		return fail(ServerBusy, again)
	default:
		return fail(NotFound, elsewhere)
	}
	if _, err := m.exec(j.ctx, `UPDATE download SET url = ?, validator = ? WHERE target = ? AND file = ?`, url, tag, j.mod.ID, j.file.Name); err != nil {
		return err
	}
	j.url, j.validator = url, tag

	var f *os.File
	if have == 0 {
		f, err = create(root, part)
	} else {
		f, err = root.OpenFile(part, os.O_WRONLY|os.O_APPEND, 0)
	}
	if err != nil {
		return err
	}
	err = m.write(j, f, body, have, dir, func() { silent.Reset(m.o.Stall) })
	if err == nil {
		err = m.diskError(dir, f.Sync())
	}
	if cerr := f.Close(); err == nil {
		err = m.diskError(dir, cerr)
	}
	return err
}

func (m *Manager) startOver(root *os.Root, part string) error {
	if err := remove(root, part); err != nil {
		return err
	}
	return fail(ServerBusy, again)
}

func (m *Manager) write(j *job, f *os.File, body io.Reader, have int64, dir string, alive func()) error {
	var count atomic.Int64
	var full atomic.Bool
	count.Store(have)
	// Reported by the clock, not by arriving bytes: on a silent connection the speed must fall to zero.
	end, clock := make(chan struct{}), sync.WaitGroup{}
	clock.Go(func() {
		t := time.NewTicker(m.o.Tick)
		defer t.Stop()
		for {
			select {
			case <-end:
				return
			case <-t.C:
				m.tick(j, count.Load())
				if free, err := m.free(dir); err == nil && free < m.o.MinFree() {
					full.Store(true)
				}
			}
		}
	})
	defer func() { close(end); clock.Wait() }()

	buf := make([]byte, 128<<10)
	for have < j.file.Size {
		n, err := body.Read(buf)
		if n > 0 {
			alive()
			if have+int64(n) > j.file.Size {
				return fail(HashMismatch, wrongFile)
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				return m.diskError(dir, werr)
			}
			have += int64(n)
			count.Store(have)
		}
		if full.Load() {
			return fail(DiskFull, giveUp)
		}
		if err != nil && have < j.file.Size {
			return fail(NoNetwork, again)
		}
	}
	return nil
}

func (m *Manager) diskError(dir string, err error) error {
	if err == nil {
		return nil
	}
	// The systems report a full disk in different ways, so the disk itself is asked.
	if free, ferr := m.free(dir); ferr == nil && free < 16<<20 {
		return fail(DiskFull, giveUp)
	}
	return err
}

func first(h map[string][]string, key string) string {
	if v := h[key]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// strong drops a weak tag: it does not promise the same bytes.
func strong(tag string) string {
	if len(tag) > 200 || !strings.HasPrefix(tag, `"`) {
		return ""
	}
	return tag
}

// contentRange reads "bytes 5-9/10". Numbers it cannot read are -1.
func contentRange(s string) (start, total int64) {
	s, _ = strings.CutPrefix(s, "bytes ")
	span, whole, _ := strings.Cut(s, "/")
	low, _, _ := strings.Cut(span, "-")
	number := func(s string) int64 {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n
		}
		return -1
	}
	return number(low), number(whole)
}
