// Package downloads fetches model files, checks them against the catalogue and keeps track of what is installed.
package downloads

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"localai/internal/catalogue"
	"localai/internal/storage"
)

// State is where a download is.
type State string

const (
	Queued    State = "queued"
	Running   State = "running"
	Waiting   State = "waiting" // before the next try
	Checking  State = "checking"
	Paused    State = "paused"
	Failed    State = "failed"
	Importing State = "importing" // only in events
	Done      State = "done"      // only in events
	Cancelled State = "cancelled" // only in events
)

// Code says why a download failed or waits. The page turns it into a sentence.
type Code string

const (
	Offline       Code = "offline"
	NoNetwork     Code = "no_network"
	ServerBusy    Code = "server_busy"
	NotFound      Code = "not_found"
	SourceRefused Code = "source_refused" // the address is not one the app may reach
	DiskFull      Code = "disk_full"
	HashMismatch  Code = "hash_mismatch"
	FolderMissing Code = "folder_missing"
	CannotWrite   Code = "cannot_write"
	NotListed     Code = "not_in_catalogue"
)

var (
	// ErrNotListed means the catalogue does not offer the model, or its entry is not fully checked.
	ErrNotListed = errors.New("this model cannot be downloaded")
	// ErrNoDownload means there is nothing to pause, resume or cancel.
	ErrNoDownload = errors.New("there is no such download")
	// ErrFolderMissing means the chosen models folder is not there, for example on an unplugged disk.
	ErrFolderMissing = errors.New("the models folder is missing")
)

// SpaceError says how much room is needed. It is also a storage.ErrNoSpace.
type SpaceError struct{ Need, Free int64 }

func (e *SpaceError) Error() string { return fmt.Sprintf("%d bytes needed, %d free", e.Need, e.Free) }
func (e *SpaceError) Unwrap() error { return storage.ErrNoSpace }

// Progress describes the download of one model, all files together. It is also the event the page gets.
type Progress struct {
	ID    string `json:"id"` // the model
	Done  int64  `json:"bytes_done"`
	Total int64  `json:"bytes_total"`
	Speed int64  `json:"speed"` // bytes per second, measured
	State State  `json:"state"`
	Code  Code   `json:"code,omitempty"`
}

// Options is what the manager needs from the rest of the app. The functions are asked each time, so a changed setting counts at once.
type Options struct {
	Store     *storage.Store
	Net       catalogue.Net
	Catalogue func() *catalogue.List
	// Folder is the models folder the person chose. Empty: inside the data folder.
	Folder func() string
	// OriginFirst tries the publisher's address before the mirrors.
	OriginFirst func() bool
	// MinFree is the number of bytes that must stay free on the disk.
	MinFree func() int64
	// Emit gets a few events a second at most. It must not block.
	Emit func(Progress)

	// Retry holds the waits between tries that bring nothing new. After the last one the download fails. Stall ends a silent connection.
	// Tick is the time between two events. Zero values get good defaults.
	Retry []time.Duration
	Stall time.Duration
	Tick  time.Duration
}

var defaultRetry = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second, time.Minute, time.Minute, 2 * time.Minute}

// Manager fetches one file at a time. It is safe for use from several goroutines.
type Manager struct {
	o    Options
	free func(dir string) (int64, error)
	wake chan struct{}

	// work is held while files of the models folder change. It is always taken before mu.
	work sync.Mutex

	mu   sync.Mutex
	hold int // above zero no new job starts
	cur  *job
}

// New returns a manager. Nothing is fetched until Run.
func New(o Options) *Manager {
	if len(o.Retry) == 0 {
		o.Retry = defaultRetry
	}
	if o.Stall == 0 {
		o.Stall = time.Minute
	}
	if o.Tick == 0 {
		o.Tick = 500 * time.Millisecond
	}
	return &Manager{o: o, free: storage.FreeSpace, wake: make(chan struct{}, 1)}
}

// Run works through the queue until ctx ends. Downloads that an earlier run of the app left unfinished go on from where they stopped.
// The database must stay open until Run has returned.
func (m *Manager) Run(ctx context.Context) error {
	if _, err := m.o.Store.DB.ExecContext(ctx, `UPDATE download SET state = 'queued' WHERE state IN ('running', 'waiting', 'checking')`); err != nil {
		return fmt.Errorf("read the downloads: %w", err)
	}
	for {
		m.work.Lock()
		j, err := m.next(ctx)
		var trouble error
		if j != nil {
			trouble = m.handle(j)
		}
		m.work.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("read the downloads: %w", err)
		}
		var later <-chan time.Time
		if trouble != nil { // the result could not be noted, for example on a full disk: without a wait the same file would come up at once
			later = time.After(m.o.Retry[len(m.o.Retry)-1])
		} else if j != nil {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-m.wake:
		case <-later:
		}
	}
}

func (m *Manager) nudge() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// exclusive stops the running job, which stays in the queue, and keeps new ones from starting until the returned function is called.
func (m *Manager) exclusive() (release func()) {
	m.mu.Lock()
	m.hold++
	if m.cur != nil {
		m.cur.stop()
	}
	m.mu.Unlock()
	m.work.Lock()
	return func() {
		m.work.Unlock()
		m.mu.Lock()
		m.hold--
		m.mu.Unlock()
		m.nudge()
	}
}

// Start queues the files of a model that are not installed yet. Files that are already complete are not fetched again.
func (m *Manager) Start(ctx context.Context, id string) error {
	mod := m.model(id)
	if mod == nil {
		return ErrNotListed
	}
	root, dir, err := m.open()
	if err != nil {
		return err
	}
	defer root.Close()
	var missing []catalogue.File
	need := int64(0)
	for _, f := range mod.Files {
		have, err := m.installed(ctx, root, id, f)
		if err != nil {
			return err
		}
		if have {
			continue
		}
		missing = append(missing, f)
		same, err := m.sameFile(ctx, root, f)
		if err != nil {
			return err
		}
		if same == "" {
			need += f.Size - min(sizeOf(root, partOf(id, f.Name)), f.Size)
		}
	}
	if need > 0 {
		if err := m.room(dir, need, mod.Size()); err != nil {
			return err
		}
	}
	if err := m.enqueue(ctx, id, missing); err != nil {
		return err
	}
	if len(missing) == 0 {
		m.o.Emit(Progress{ID: id, Done: mod.Size(), Total: mod.Size(), State: Done})
		return nil
	}
	m.report(ctx, id)
	m.nudge()
	return nil
}

// model returns an entry that may be fetched, or nil. The names are checked here once more, because they become paths.
func (m *Manager) model(id string) *catalogue.Model {
	mod := m.o.Catalogue().Find(id)
	if mod == nil || !mod.Downloadable() || !catalogue.SafeName(mod.ID) ||
		slices.ContainsFunc(mod.Files, func(f catalogue.File) bool { return !catalogue.SafeName(f.Name) }) {
		return nil
	}
	return mod
}

func (m *Manager) enqueue(ctx context.Context, id string, files []catalogue.File) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx, err := m.o.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, f := range files {
		// A file that is being fetched is left alone.
		if _, err := tx.ExecContext(ctx, `INSERT INTO download (target, file, sha256, bytes_total, state) VALUES (?, ?, ?, ?, 'queued')
			ON CONFLICT (target, file) DO UPDATE SET state = 'queued', error = '', attempts = 0, bad_url = CASE WHEN state = 'failed' THEN '' ELSE bad_url END
			WHERE state IN ('paused', 'failed')`, id, f.Name, f.SHA256, f.Size); err != nil {
			return fmt.Errorf("queue a download: %w", err)
		}
	}
	return tx.Commit()
}

// room checks for the bytes that are still missing plus 10% of the whole. The reserve the person set must stay free too, or the download would stop halfway.
func (m *Manager) room(dir string, missing, whole int64) error {
	free, err := m.free(dir)
	if err != nil {
		return fmt.Errorf("measure free space: %w", err)
	}
	if need := missing + max(whole/10, m.o.MinFree()); free < need {
		return &SpaceError{Need: need, Free: free}
	}
	return nil
}

// Pause stops a download and keeps what is there.
func (m *Manager) Pause(ctx context.Context, id string) error {
	m.mu.Lock()
	n, err := m.exec(ctx, `UPDATE download SET state = 'paused', error = '' WHERE target = ? AND state <> 'failed'`, id)
	if err == nil && m.cur != nil && m.cur.model == id {
		m.cur.stop()
	}
	m.mu.Unlock()
	return m.changed(ctx, id, n, err)
}

// Resume goes on with a paused download, or tries a failed one again.
func (m *Manager) Resume(ctx context.Context, id string) error {
	m.mu.Lock()
	n, err := m.exec(ctx, `UPDATE download SET state = 'queued', error = '', attempts = 0, bad_url = CASE WHEN state = 'failed' THEN '' ELSE bad_url END
		WHERE target = ? AND state IN ('paused', 'failed')`, id)
	m.mu.Unlock()
	m.nudge()
	return m.changed(ctx, id, n, err)
}

func (m *Manager) changed(ctx context.Context, id string, n int64, err error) error {
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoDownload
	}
	m.report(ctx, id)
	return nil
}

func (m *Manager) exec(ctx context.Context, query string, args ...any) (int64, error) {
	res, err := m.o.Store.DB.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("change a download: %w", err)
	}
	return res.RowsAffected()
}

// Cancel gives a download up and removes its unfinished files. Files that are complete stay.
func (m *Manager) Cancel(ctx context.Context, id string) error {
	defer m.exclusive()()
	rows, err := m.rows(ctx, id)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return ErrNoDownload
	}
	root, _, err := m.open()
	if err != nil && !errors.Is(err, ErrFolderMissing) {
		return err
	}
	if root != nil {
		defer root.Close()
		for _, r := range rows {
			if err := remove(root, partOf(id, r.file)); err != nil {
				return err
			}
		}
		_ = root.Remove(id) // only works when it is empty
	}
	if _, err := m.exec(ctx, `DELETE FROM download WHERE target = ?`, id); err != nil {
		return err
	}
	m.o.Emit(Progress{ID: id, State: Cancelled})
	return nil
}
