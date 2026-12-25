package api

import (
	"context"
	"slices"
	"strings"

	"localai/internal/catalogue"
	"localai/internal/comfy"
	"localai/internal/downloads"
	"localai/internal/fashion"
	"localai/internal/pykit"
)

const packTerms = "fashion.h3_terms"

// FashionPack is the engine and the models for a kind of pictures, which are fetched when somebody wants them.
type FashionPack struct {
	ID       string `json:"id"` // empty: there is none for this system
	Name     string `json:"name"`
	Size     int64  `json:"size"`  // bytes to fetch
	Terms    bool   `json:"terms"` // the person has to accept them first
	Accepted bool   `json:"accepted"`
	Ready    bool   `json:"ready"`
	// Shared means that the models came for outfits, so they are not removed anywhere else.
	Shared bool `json:"shared"`
	// BetterRAM is how many GB of memory would be better for these models than what is here; 0 when there is enough.
	BetterRAM int `json:"better_ram"`
	// Unpacking comes after the download. Broken means that it did not work, and fetching once more tries it again.
	Unpacking bool                `json:"unpacking"`
	Broken    bool                `json:"broken"`
	Download  *downloads.Progress `json:"download"`
}

// packs returns the packs of this system for a kind of work, or all of them.
func (c *Core) packs(need fashion.Need) []*catalogue.Model {
	return pykit.Find(c.list(), comfy.Kind, string(need), pykit.Here())
}

// packFor returns the pack that is here, or else the smallest one that does the work. It is nil when there is none for this system.
func (c *Core) packFor(ctx context.Context, need fashion.Need) (m *catalogue.Model, here bool, err error) {
	for _, one := range c.packs(need) {
		here, err := c.comfy.Here(ctx, one)
		if err != nil || here {
			return one, here, err
		}
		if m == nil || one.Size() < m.Size() {
			m = one
		}
	}
	return m, false, nil
}

func (c *Core) pack(id string) *catalogue.Model {
	for _, m := range c.packs("") {
		if m.ID == id {
			return m
		}
	}
	return nil
}

func hasTerms(m *catalogue.Model) bool { return strings.Contains(m.Licence.SPDX, "MiniMax") }

// mayFetch refuses a pack until its terms are accepted.
func (c *Core) mayFetch(id string) error {
	if m := c.pack(id); m != nil && hasTerms(m) && !c.settings.Bool(packTerms) {
		return errTerms
	}
	return nil
}

func (c *Core) viewPack(ctx context.Context, need fashion.Need) (FashionPack, error) {
	m, here, err := c.packFor(ctx, need)
	if m == nil || err != nil {
		return FashionPack{}, err
	}
	v, err := c.pictureKit.view(ctx, m, here)
	v.Terms, v.Shared = hasTerms(m), need != fashion.NeedFashion && slices.Contains(m.Roles, string(fashion.NeedFashion))
	if v.Terms { // the large ones
		v.BetterRAM = fashion.BetterRAM(c.models.Profile(ctx))
	}
	v.Accepted = !v.Terms || c.settings.Bool(packTerms)
	return v, err
}

// fetchPack starts a download after the person accepted the terms, if there are any.
func (c *Core) fetchPack(ctx context.Context, need fashion.Need, accepted bool) error {
	m, _, err := c.packFor(ctx, need)
	if err != nil {
		return err
	}
	if m == nil {
		return downloads.ErrNotListed
	}
	if accepted && hasTerms(m) {
		if err := c.settings.Set(ctx, packTerms, []byte("true")); err != nil {
			return err
		}
	}
	if err := c.mayFetch(m.ID); err != nil {
		return err
	}
	if err := c.downloads.Start(ctx, m.ID); err != nil {
		return err
	}
	return c.pictureKit.resume(ctx)
}

func (c *Core) dropPack(ctx context.Context, need fashion.Need) error {
	m, _, err := c.packFor(ctx, need)
	if err != nil || m == nil {
		return err
	}
	return c.pictureKit.remove(ctx, m)
}

// Terms returns the licences of the models in full.
func (s *FashionService) Terms() Result[string] {
	return with(s.core, "FashionTerms", comfy.Terms)
}

// Fetch notes that the person accepted the terms and starts the download. Progress comes as the event download.progress.
func (s *FashionService) Fetch(ctx context.Context, accepted bool) Result[bool] {
	return s.do("FetchFashion", func() error { return s.core.fetchPack(ctx, fashion.NeedFashion, accepted) })
}

// RemovePack deletes the models, and the engine when nothing else needs it. Pictures and clips stay.
func (s *FashionService) RemovePack(ctx context.Context) Result[bool] {
	return s.do("RemoveFashion", func() error { return s.core.dropPack(ctx, fashion.NeedFashion) })
}
