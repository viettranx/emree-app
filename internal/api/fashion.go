package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"path/filepath"
	"time"

	"localai/internal/engines"
	"localai/internal/fashion"
	"localai/internal/files"
	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/logging"
	"localai/internal/media"
	"localai/internal/workflows/translate"
)

func (c *Core) openFashion(ctx context.Context) (err error) {
	c.shop, err = fashion.New(ctx, fashion.Options{
		Store: c.store,
		Open: func(ctx context.Context, need fashion.Need) (fashion.Engine, error) {
			if err := c.fitsFashion(ctx, need); err != nil {
				return nil, err
			}
			c.makeRoom() // both do not fit into the memory
			l, err := c.comfy.Launch(ctx, c.packs(""))
			if err != nil {
				return nil, err
			}
			l.Work = filepath.Join(c.store.Dir, filepath.FromSlash(fashion.Work))
			began := time.Now()
			e, err := engines.OpenComfy(ctx, l)
			if err != nil {
				return nil, err
			}
			c.log.Info("pictures.opened", logging.Took("open", time.Since(began)))
			return e, nil
		},
		Turn: c.heavy.Take,
		Rest: func(ctx context.Context, took time.Duration) error {
			c.breath.Worked(took)
			return c.breath.Wait(ctx)
		},
		Hold: func() time.Duration {
			return time.Duration(c.settings.Int("scheduler.chat_hold_seconds")) * time.Second
		},
		Emit:     c.emit,
		English:  c.english,
		Describe: func(ctx context.Context, a fashion.Ask) (string, error) { return fashion.Describe(ctx, c.first(), a) },
		Join:     func(ctx context.Context, list, to string) error { return media.Join(ctx, c.ffmpeg.Path(), list, to) },
	})
	return err
}

// english translates a short remark of the person. One that is in English already stays as it is.
func (c *Core) english(ctx context.Context, text string) (string, error) {
	r, err := c.desk.With(c.first()).TranslateText(ctx, text, translate.Options{Target: "en"}, nil)
	if errors.Is(err, translate.ErrSameLanguage) {
		return text, nil
	}
	if err == nil && len(r.Failed) > 0 {
		err = fashion.ErrWish
	}
	return r.Text, err
}

// fitsFashion says why pictures of a kind cannot be made now, or nothing.
func (c *Core) fitsFashion(ctx context.Context, need fashion.Need) error {
	m, here, err := c.packFor(ctx, need)
	if err != nil {
		return err
	}
	if m == nil {
		return llm.ErrNoEngine
	}
	if err := c.mayFetch(m.ID); err != nil {
		return err
	}
	if !here || !c.comfy.Ready(m) {
		return errors.Join(errNoPack, llm.ErrNoEngine)
	}
	if card, ram := fashion.Fits(c.models.Profile(ctx), need); !card || !ram {
		return llm.ErrNoMemory
	}
	return nil
}

// FashionView is everything the page shows, without the pictures.
type FashionView struct {
	// Pack is what has to be fetched first. Card and RAM say whether the machine is strong enough.
	Pack   FashionPack     `json:"pack"`
	Card   bool            `json:"card"`
	RAM    bool            `json:"ram"`
	Looks  []fashion.Look  `json:"looks"`
	Places []fashion.Place `json:"places"`
	Clips  []fashion.Clip  `json:"clips"`
	Now    fashion.Moved   `json:"now"`
}

// FashionService dresses a made-up model in the outfits of a shop.
// Events: fashion.step while a picture is made, fashion.changed when an outfit or its state is another one.
type FashionService struct{ core *Core }

func NewFashionService(c *Core) *FashionService { return &FashionService{c} }

// View returns the outfits and what this machine can do.
func (s *FashionService) View(ctx context.Context) Result[FashionView] {
	return with(s.core, "FashionView", func() (v FashionView, err error) {
		if v.Pack, err = s.core.viewPack(ctx, fashion.NeedFashion); err != nil {
			return v, err
		}
		v.Card, v.RAM = fashion.Fits(s.core.models.Profile(ctx), fashion.NeedFashion)
		if v.Looks, err = s.core.shop.Looks(ctx); err != nil {
			return v, err
		}
		if v.Clips, err = s.core.shop.Clips(ctx); err != nil {
			return v, err
		}
		v.Places, err = s.core.shop.Places(ctx)
		v.Now = s.core.shop.Now()
		return v, err
	})
}

const maxPicked = 12 // photos in one go

// AddOutfits opens the system's dialog and keeps the chosen photos. Data is how many there were.
func (s *FashionService) AddOutfits(ctx context.Context) Result[int] {
	return s.add(ctx, "AddOutfits", lang.T("Chọn ảnh bộ đồ"), s.core.addOutfit)
}

// AddPlaces does the same for photos of empty places.
func (s *FashionService) AddPlaces(ctx context.Context) Result[int] {
	return s.add(ctx, "AddPlaces", lang.T("Chọn ảnh nơi chụp"), s.core.addPlace)
}

func (c *Core) addOutfit(ctx context.Context, name string, b []byte) error {
	return c.shop.AddLook(ctx, name, b)
}

func (c *Core) addPlace(ctx context.Context, name string, b []byte) error {
	return c.shop.AddPlace(ctx, name, b)
}

func (s *FashionService) add(ctx context.Context, call, title string, keep func(context.Context, string, []byte) error) Result[int] {
	return s.core.addPhotos(ctx, call, title, maxPicked, keep)
}

// addPhotos opens the system's dialog and keeps at most so many of the chosen photos.
func (c *Core) addPhotos(ctx context.Context, call, title string, most int, keep func(context.Context, string, []byte) error) Result[int] {
	var paths []string
	var err error
	if c.problem() == nil {
		paths, err = c.System.PickFiles(title, lang.T("Ảnh"), "*.png;*.jpg;*.jpeg;*.webp")
	}
	return with(c, call, func() (int, error) {
		if err != nil {
			return 0, err
		}
		n := 0
		for _, p := range paths[:min(len(paths), most)] {
			b, err := c.readPhoto(ctx, p)
			if err != nil {
				return n, err
			}
			if err := keep(ctx, filepath.Base(p), b); err != nil {
				return n, err
			}
			n++
		}
		return n, nil
	})
}

// readPhoto takes only paths that come from the system's dialog. The file is read apart from the app.
func (c *Core) readPhoto(ctx context.Context, path string) ([]byte, error) {
	f, err := files.OpenPicked(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	worker, err := c.newWorker()
	if err != nil {
		return nil, err
	}
	worker.Limits.Time = readTime
	b, err := io.ReadAll(io.LimitReader(f, worker.Limits.File+1))
	if err != nil {
		return nil, files.ErrUnavailable
	}
	return worker.Picture(ctx, b)
}

// Picture returns a picture as an address that the page can show. kind is face, place, outfit, picture, newer or preview.
func (s *FashionService) Picture(ctx context.Context, kind, id string) Result[string] {
	return with(s.core, "FashionPicture", func() (string, error) {
		b, err := s.core.shop.Picture(ctx, kind, id)
		if err != nil {
			return "", err
		}
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b), nil
	})
}

func (s *FashionService) SetPlace(ctx context.Context, id, place string) Result[bool] {
	return s.do("SetPlace", func() error { return s.core.shop.SetPlace(ctx, id, place) })
}

func (s *FashionService) RemoveOutfit(ctx context.Context, id string) Result[bool] {
	return s.do("RemoveOutfit", func() error { return s.core.shop.RemoveLook(ctx, id) })
}

func (s *FashionService) RemovePlace(ctx context.Context, id string) Result[bool] {
	return s.do("RemovePlace", func() error { return s.core.shop.RemovePlace(ctx, id) })
}

// Make starts a picture for every outfit that has none.
func (s *FashionService) Make(ctx context.Context) Result[bool] {
	return s.do("MakePictures", func() error {
		if err := s.core.fitsFashion(ctx, fashion.NeedFashion); err != nil {
			return err
		}
		return s.core.shop.Make(ctx)
	})
}

// Redo makes another picture beside the one there is.
func (s *FashionService) Redo(ctx context.Context, id string, wish fashion.Wish) Result[bool] {
	return s.do("RedoPicture", func() error {
		if err := s.core.fitsFashion(ctx, fashion.NeedFashion); err != nil {
			return err
		}
		return s.core.shop.Redo(ctx, id, wish)
	})
}

// Choose keeps the newer picture or the one before it, and deletes the other.
func (s *FashionService) Choose(ctx context.Context, id string, newer bool) Result[bool] {
	return s.do("ChoosePicture", func() error { return s.core.shop.Choose(ctx, id, newer) })
}

func (s *FashionService) Approve(ctx context.Context, id string, on bool) Result[bool] {
	return s.do("ApprovePicture", func() error { return s.core.shop.Approve(ctx, id, on) })
}

// Clip returns a finished clip as an address that the page can play.
func (s *FashionService) Clip(ctx context.Context, id string) Result[string] {
	return with(s.core, "FashionClip", func() (string, error) {
		b, err := s.core.shop.Clip(ctx, id)
		if err != nil {
			return "", err
		}
		return "data:video/mp4;base64," + base64.StdEncoding.EncodeToString(b), nil
	})
}

// Film starts a clip for each of these outfits. motion is stand, turn or own, and words are for own.
func (s *FashionService) Film(ctx context.Context, looks []string, motion, words string) Result[bool] {
	return s.do("FilmClips", func() error {
		if err := s.core.fitsFashion(ctx, fashion.NeedFashion); err != nil {
			return err
		}
		return s.core.shop.Film(ctx, looks, motion, words)
	})
}

// FilmAgain makes another clip like this one. The first one stays.
func (s *FashionService) FilmAgain(ctx context.Context, id string) Result[bool] {
	return s.do("FilmAgain", func() error {
		if err := s.core.fitsFashion(ctx, fashion.NeedFashion); err != nil {
			return err
		}
		return s.core.shop.FilmAgain(ctx, id)
	})
}

func (s *FashionService) RemoveClip(ctx context.Context, id string) Result[bool] {
	return s.do("RemoveClip", func() error { return s.core.shop.RemoveClip(ctx, id) })
}

// Stop ends the picture or clip in work. Finished ones stay.
func (s *FashionService) Stop(ctx context.Context) Result[bool] {
	return s.do("StopPictures", func() error { return s.core.shop.Stop(ctx) })
}

// Save asks for a folder and writes what was approved there. Data is how many files, 0 when the person cancelled.
func (s *FashionService) Save(ctx context.Context, parts fashion.Parts) Result[int] {
	dir, err := s.core.pick(lang.T("Chọn nơi lưu"))
	return with(s.core, "SavePictures", func() (int, error) {
		if err != nil || dir == "" {
			return 0, err
		}
		return s.core.shop.Export(ctx, parts, func(name string, b []byte) error {
			_, err := files.SavePicked(dir, name, bytes.NewReader(b))
			return err
		})
	})
}

func (s *FashionService) do(call string, f func() error) Result[bool] {
	return with(s.core, call, func() (bool, error) {
		err := f()
		return err == nil, err
	})
}
