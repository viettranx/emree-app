package transcribe

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"localai/internal/media"
)

// Listen writes down the recording at path for other work of the app. It is not in the list, and nothing of it is kept: with OnProgress and From the caller can go on after a stop. The caller has the turn for heavy work already.
// Like the desk's own recordings it leaves the memory for the person, and then goes on where it was.
func (d *Desk) Listen(ctx context.Context, path string, o Options) error {
	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)
	defer context.AfterFunc(d.life, func() { end(errClosing) })()
	place, err := d.o.Store.Scratch(rand.Text())
	if err != nil {
		return err
	}
	defer place.Remove()
	sound, err := media.Decode(ctx, path, place, d.ffmpeg())
	if err != nil {
		return err
	}
	defer sound.Close()
	tell := o.OnProgress
	o.OnProgress = func(p Progress) error {
		o.From = p.Done
		if tell == nil {
			return nil
		}
		return tell(p)
	}
	return d.Borrow(ctx, func(ctx context.Context, model Hearer) error {
		now := o
		now.OnProgress = d.paced(ctx, o.OnProgress)
		return Run(ctx, model, sound, now)
	})
}

// Borrow opens the model for other work of the app, which has the turn for heavy work already. use runs again from where it was when the person needed the memory in between, so it keeps what it has done.
func (d *Desk) Borrow(ctx context.Context, use func(ctx context.Context, model Hearer) error) error {
	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)
	defer context.AfterFunc(d.life, func() { end(errClosing) })()
	for {
		run, stop := context.WithCancelCause(ctx)
		l, err := d.lend(run, stop)
		if err == nil {
			var model Model
			if model, _, err = d.o.Open(run); err == nil {
				err = use(run, model)
				model.Close()
			}
			d.mu.Lock()
			delete(d.lent, l)
			close(l.idle)
			d.mu.Unlock()
		}
		if err != nil && run.Err() != nil {
			err = context.Cause(run)
		}
		stop(nil)
		if !errors.Is(err, errRoom) {
			return err
		}
	}
}

// lend waits until the person needs no memory, and then notes that a recording is in work.
func (d *Desk) lend(ctx context.Context, stop context.CancelCauseFunc) (*loan, error) {
	for {
		d.mu.Lock()
		left := time.Until(d.quiet)
		if d.guests == 0 && left <= 0 {
			l := &loan{stop, make(chan struct{})}
			d.lent[l] = true
			d.mu.Unlock()
			return l, nil
		}
		free := d.free
		var later <-chan time.Time
		if d.guests == 0 {
			later = time.After(left)
		}
		d.mu.Unlock()
		select {
		case <-free:
		case <-later:
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}
}
