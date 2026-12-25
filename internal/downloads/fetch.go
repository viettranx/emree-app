package downloads

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path"
	"slices"
	"time"

	"localai/internal/catalogue"
)

// triesPerSource is how often one address may fail in a row before the next one is used.
const triesPerSource = 3

// job is the file being fetched.
type job struct {
	row
	file catalogue.File
	mod  *catalogue.Model
	ctx  context.Context
	stop context.CancelFunc
	base int64 // bytes of the model that are complete in other files

	shown Progress // guarded by Manager.mu
	last  time.Time
	from  int64 // bytes at the last event
}

// failure ends one try.
type failure struct {
	code Code
	then next
}

type next int

const (
	again     next = iota // wait, then try again
	elsewhere             // this address will not work
	wrongFile             // what was written is not the listed file
	giveUp
)

func (f *failure) Error() string { return string(f.code) }

func fail(code Code, then next) error { return &failure{code, then} }

// next takes the oldest file in the queue.
func (m *Manager) next(ctx context.Context) (*job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.hold > 0 {
		return nil, nil
	}
	var r row
	err := m.o.Store.DB.QueryRowContext(ctx, `SELECT target, file, sha256, url, validator, bad_url, bytes_total FROM download WHERE state = 'queued' ORDER BY id LIMIT 1`).
		Scan(&r.model, &r.file, &r.sha256, &r.url, &r.validator, &r.bad, &r.total)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	j := &job{row: r}
	j.ctx, j.stop = context.WithCancel(ctx)
	m.cur = j
	return j, nil
}

// handle works on one file and notes how it ended. An error means that the note could not be written.
func (m *Manager) handle(j *job) error {
	defer j.stop()
	err := m.process(j)
	ctx := context.WithoutCancel(j.ctx)

	m.mu.Lock()
	m.cur = nil
	stopped := err != nil && j.ctx.Err() != nil
	var noted error
	switch {
	case stopped:
		// A paused file keeps its state. The others wait for their turn again.
		_, noted = m.exec(ctx, `UPDATE download SET state = 'queued' WHERE target = ? AND file = ? AND state IN ('running', 'waiting', 'checking')`, j.model, j.row.file)
	case err != nil:
		code := CannotWrite
		var f *failure
		if errors.As(err, &f) {
			code = f.code
		}
		// The other files of the model would fail the same way, and the person sees one download.
		_, noted = m.exec(ctx, `UPDATE download SET state = 'failed', error = ? WHERE target = ?`, string(code), j.model)
	}
	m.mu.Unlock()
	if stopped {
		return noted // whoever stopped it reports
	}
	if rows, rerr := m.rows(ctx, j.model); err == nil && rerr == nil && len(rows) == 0 {
		m.o.Emit(Progress{ID: j.model, Done: j.mod.Size(), Total: j.mod.Size(), State: Done})
	} else {
		m.report(ctx, j.model)
	}
	return noted
}

// process brings one file to its place. The catalogue is asked again, since it may have changed while the download waited.
func (m *Manager) process(j *job) error {
	j.mod = m.model(j.model)
	if j.mod == nil || j.mod.File(j.row.file) == nil {
		return fail(NotListed, giveUp)
	}
	j.file = *j.mod.File(j.row.file)
	id, part, final := j.mod.ID, partOf(j.mod.ID, j.file.Name), path.Join(j.mod.ID, j.file.Name)

	root, dir, err := m.open()
	if errors.Is(err, ErrFolderMissing) {
		return fail(FolderMissing, giveUp)
	}
	if err != nil {
		return err
	}
	defer root.Close()
	if same, err := m.sameFile(j.ctx, root, j.file); err != nil {
		return err
	} else if same != "" {
		return m.record(j.ctx, id, j.file, same, "download")
	}
	if j.sha256 != j.file.SHA256 || j.total != j.file.Size {
		if err := remove(root, part); err != nil {
			return err
		}
		j.url, j.validator, j.bad = "", "", ""
		if _, err := m.exec(j.ctx, `UPDATE download SET sha256 = ?, bytes_total = ?, bytes_done = 0, url = '', validator = '', bad_url = '' WHERE target = ? AND file = ?`,
			j.file.SHA256, j.file.Size, id, j.file.Name); err != nil {
			return err
		}
	}
	if err := m.takeBack(j, root, part, final); err != nil {
		return err
	}
	if j.base, err = m.complete(j, root); err != nil {
		return err
	}
	if err := m.fetch(j, root, dir); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := j.ctx.Err(); err != nil {
		return err
	}
	if err := root.Rename(part, final); err != nil {
		return err
	}
	return m.record(j.ctx, id, j.file, final, "download")
}

// takeBack handles a stop between the rename and the note in the database: the file is checked again instead of fetched again.
func (m *Manager) takeBack(j *job, root *os.Root, part, final string) error {
	if sizeOf(root, part) > 0 || sizeOf(root, final) != j.file.Size {
		return nil
	}
	list, err := m.records(j.ctx)
	if err != nil || slices.ContainsFunc(list, func(i Installed) bool { return i.rel == final }) {
		return err
	}
	return root.Rename(final, part)
}

// complete adds up the bytes of the model's other files.
func (m *Manager) complete(j *job, root *os.Root) (int64, error) {
	rows, err := m.rows(j.ctx, j.mod.ID)
	if err != nil {
		return 0, err
	}
	n := j.mod.Size()
	for _, r := range rows {
		n -= r.total
		if r.file != j.file.Name {
			n += min(sizeOf(root, partOf(r.model, r.file)), r.total)
		}
	}
	return max(n, 0), nil
}

// fetch returns nil when the unfinished file is whole and its hash is right.
func (m *Manager) fetch(j *job, root *os.Root, dir string) error {
	part := partOf(j.mod.ID, j.file.Name)
	from := m.sources(j.file, j.bad)
	at := max(slices.Index(from, j.url), 0)
	best, tries, misses := sizeOf(root, part), 0, 0
	for {
		err := m.try(j, root, dir, from[at])
		done := sizeOf(root, part)
		if err == nil {
			m.set(j, Checking, "", done)
			var sum string
			if sum, err = hashOf(j.ctx, root, part); err == nil {
				if sum == j.file.SHA256 {
					return nil
				}
				err = fail(HashMismatch, wrongFile)
			}
		}
		if j.ctx.Err() != nil {
			_, _ = m.exec(context.WithoutCancel(j.ctx), `UPDATE download SET bytes_done = ? WHERE target = ? AND file = ?`, done, j.mod.ID, j.file.Name)
			return j.ctx.Err()
		}
		var f *failure
		if !errors.As(err, &f) {
			return err
		}
		if f.then == giveUp {
			m.set(j, Running, "", done)
			return f
		}
		if f.then == wrongFile {
			if err := remove(root, part); err != nil {
				return err
			}
			// One more chance, from another address if there is one. The first one is remembered, so that a restart does not begin the count again.
			if j.bad != "" {
				m.set(j, Running, "", 0)
				return f
			}
			j.bad = from[at]
			if _, err := m.exec(j.ctx, `UPDATE download SET bad_url = ? WHERE target = ? AND file = ?`, j.bad, j.mod.ID, j.file.Name); err != nil {
				return err
			}
			from, at, best, tries, misses = m.sources(j.file, j.bad), 0, 0, 0, 0
			m.set(j, Waiting, f.code, 0)
			continue
		}
		// Only bytes beyond the furthest point so far count as progress. A server that always starts from zero cannot keep this going for ever.
		if done > best && done-best >= j.file.Size/100 {
			best, tries, misses = done, 0, 0
		}
		if tries >= len(m.o.Retry) {
			m.set(j, Running, "", done)
			return f
		}
		wait := m.o.Retry[tries]
		tries++
		misses++
		if f.then == elsewhere {
			if len(from) == 1 {
				m.set(j, Running, "", done)
				return f
			}
			from = slices.Delete(from, at, at+1)
			at, misses, wait = at%len(from), 0, 0
		} else if misses >= triesPerSource {
			at, misses = (at+1)%len(from), 0
		}
		m.set(j, Waiting, f.code, done)
		select {
		case <-j.ctx.Done():
		case <-time.After(wait):
		}
	}
}

// sources lists the addresses in the order the person chose, without one that gave a wrong file, unless it is the only one.
func (m *Manager) sources(f catalogue.File, bad string) []string {
	all := slices.Clone(f.Mirrors)
	if m.o.OriginFirst() {
		all = slices.Insert(all, 0, f.URL)
	} else {
		all = append(all, f.URL)
	}
	if good := slices.DeleteFunc(slices.Clone(all), func(s string) bool { return s == bad }); len(good) > 0 {
		return good
	}
	return all
}

// set stores and reports a new state, unless the job was stopped meanwhile.
func (m *Manager) set(j *job, s State, code Code, done int64) {
	m.mu.Lock()
	if j.ctx.Err() != nil {
		m.mu.Unlock()
		return
	}
	extra := 0
	if s == Waiting {
		extra = 1
	}
	_, _ = m.exec(j.ctx, `UPDATE download SET state = ?, error = ?, bytes_done = ?, attempts = attempts + ? WHERE target = ? AND file = ?`, string(s), string(code), done, extra, j.mod.ID, j.file.Name)
	j.shown = Progress{ID: j.mod.ID, Done: j.base + done, Total: j.mod.Size(), State: s, Code: code}
	j.last, j.from = time.Now(), done
	p := j.shown
	m.mu.Unlock()
	m.o.Emit(p)
}

// tick reports progress and the measured speed.
func (m *Manager) tick(j *job, done int64) {
	now := time.Now()
	m.mu.Lock()
	if j.ctx.Err() != nil {
		m.mu.Unlock()
		return
	}
	speed := int64(float64(done-j.from) / now.Sub(j.last).Seconds())
	if j.shown.Speed > 0 { // smoothed, so that the remaining time does not jump about
		speed = (j.shown.Speed*7 + speed*3) / 10
	}
	j.shown.Done, j.shown.Speed = j.base+done, speed
	j.last, j.from = now, done
	p := j.shown
	m.mu.Unlock()
	m.o.Emit(p)
}
