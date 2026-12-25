package api

import (
	"context"
	"sync"

	"localai/internal/catalogue"
	"localai/internal/downloads"
	"localai/internal/pykit"
)

// unpacker looks after a program that arrives with models: it puts it together after the download and deletes it with the last of them.
type unpacker struct {
	core *Core
	kit  *pykit.Kit
	// models lists what comes with the program on this system.
	models func() []*catalogue.Model
	busy   func() bool
	event  string          // tells the page to look again
	life   context.Context // ends when the app closes

	mu        sync.Mutex
	unpacking bool
	broken    bool
}

// packOf finds a model that comes with a program, and who looks after it.
func (c *Core) packOf(id string) (*unpacker, *catalogue.Model) {
	for _, u := range []*unpacker{c.pictureKit, c.voiceKit} {
		for _, m := range u.models() {
			if m.ID == id {
				return u, m
			}
		}
	}
	return nil, nil
}

func (u *unpacker) view(ctx context.Context, m *catalogue.Model, here bool) (FashionPack, error) {
	v := FashionPack{ID: m.ID, Name: m.NameVI, Size: m.Size(), Accepted: true}
	u.mu.Lock()
	v.Unpacking, v.Broken = here && u.unpacking, here && u.broken
	u.mu.Unlock()
	v.Ready = here && !v.Unpacking && u.kit.Ready(m)
	list, err := u.core.downloads.List(ctx)
	for i := range list {
		if list[i].ID == m.ID {
			v.Download = &list[i]
		}
	}
	return v, err
}

// packMoved unpacks a program once all files of a model are here. It must not block.
func (c *Core) packMoved(p downloads.Progress) {
	if u, m := c.packOf(p.ID); m != nil && p.State == downloads.Done {
		c.trying.Go(func() { u.unpack(m) }) // the downloads may be locked now
	}
}

func (u *unpacker) unpack(m *catalogue.Model) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.unpacking || u.life.Err() != nil {
		return
	}
	u.unpacking, u.broken = true, false
	u.core.trying.Go(func() {
		u.core.emit(u.event, nil)
		err := u.kit.Unpack(u.life, m)
		u.mu.Lock()
		u.unpacking, u.broken = false, err != nil && u.life.Err() == nil
		u.mu.Unlock()
		if err != nil && u.life.Err() == nil {
			u.core.log.Fail("program.not_unpacked")
		}
		u.core.emit(u.event, nil)
	})
}

// resume unpacks what was fetched but is not ready, for example because the app was closed.
func (u *unpacker) resume(ctx context.Context) error {
	for _, m := range u.models() {
		if u.kit.Ready(m) {
			continue
		}
		here, err := u.kit.Here(ctx, m)
		if err != nil {
			return err
		}
		if here {
			u.unpack(m)
			break
		}
	}
	return nil
}

// remove deletes a model. The program goes with the last one.
func (u *unpacker) remove(ctx context.Context, m *catalogue.Model) error {
	here, err := u.kit.Here(ctx, m)
	if err != nil {
		return err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if here && (u.unpacking || u.busy()) {
		return errPackBusy
	}
	if err := u.core.downloads.Remove(ctx, m.ID); err != nil {
		return err
	}
	defer u.core.emit(u.event, nil)
	for _, other := range u.models() {
		if here, err := u.kit.Here(ctx, other); err != nil || here {
			return err
		}
	}
	if u.unpacking {
		return nil
	}
	u.broken = false
	return u.kit.Remove()
}
