package api

import (
	"context"
	"errors"
	"os"
	"time"

	"localai/internal/brand"
	"localai/internal/update"
)

const (
	firstLook = 20 * time.Second // after the start, when the app has done its own work
	nextLook  = 24 * time.Hour
)

var errWorking = errors.New("the app is at work")

// UpdateService brings a newer version of the app.
// Event: update.state while it is fetched, and whenever something about it changed.
type UpdateService struct{ core *Core }

func NewUpdateService(c *Core) *UpdateService { return &UpdateService{c} }

func (c *Core) openUpdate() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	source := update.Source{Home: brand.Current.Home, Key: brand.Current.UpdateKey, Version: brand.Version}
	c.update = update.New(source, c.store, c.gate, update.NewInstaller(self, func(ctx context.Context, file string) error { return c.System.Swap(ctx, file) }))
	if !c.update.Status().Trial {
		go c.lookForUpdates()
	}
	return nil
}

// lookForUpdates asks once a day, as long as the person has not switched it off. A failure is not worth a word: it asks again.
func (c *Core) lookForUpdates() {
	wait := time.NewTimer(firstLook)
	defer wait.Stop()
	for {
		select {
		case <-c.listening.Done():
			return
		case <-wait.C:
			wait.Reset(nextLook)
		}
		if !c.use.TryRLock() {
			continue
		}
		if c.problem() == nil && c.settings.Bool("updates.auto_check") {
			if c.update.Check(c.listening) == nil {
				c.emit("update.state", c.update.Status())
			}
		}
		c.use.RUnlock()
	}
}

func (s *UpdateService) Status() Result[update.Status] {
	return with(s.core, "Status", func() (update.Status, error) { return s.core.update.Status(), nil })
}

// Check looks for a newer version now.
func (s *UpdateService) Check(ctx context.Context) Result[update.Status] {
	return with(s.core, "Check", func() (update.Status, error) {
		err := s.core.update.Check(ctx)
		now := s.core.update.Status()
		s.core.emit("update.state", now)
		return now, err
	})
}

// Fetch answers when the update is ready to be installed.
func (s *UpdateService) Fetch(ctx context.Context) Result[bool] {
	return with(s.core, "Fetch", func() (bool, error) {
		ctx, stop := s.core.whileListening(ctx)
		defer stop()
		tell := func(now update.Status) { s.core.emit("update.state", now) }
		err := s.core.update.Fetch(ctx, tell)
		if !errors.Is(err, update.ErrBusy) {
			tell(s.core.update.Status())
		}
		return err == nil, err
	})
}

func (s *UpdateService) Stop() Result[bool] {
	return with(s.core, "Stop", func() (bool, error) { s.core.update.Stop(); return true, nil })
}

// Install replaces the app and starts it again. It refuses while a model is at work, because that work would be lost.
func (s *UpdateService) Install(ctx context.Context) Result[bool] {
	return with(s.core, "Install", func() (bool, error) {
		if s.core.chat.Busy() || s.core.heavy.Busy() {
			return false, errWorking
		}
		err := s.core.update.Install(ctx)
		s.core.emit("update.state", s.core.update.Status())
		if err != nil {
			return false, err
		}
		s.core.quitSoon()
		return true, nil
	})
}

// OpenPage shows the page of the newest version in the browser.
func (s *UpdateService) OpenPage() Result[bool] {
	return with(s.core, "OpenPage", func() (bool, error) {
		return true, s.core.System.OpenPage(brand.Current.Home + "releases/latest")
	})
}
