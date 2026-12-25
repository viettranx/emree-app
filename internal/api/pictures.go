package api

import (
	"bytes"
	"context"
	"encoding/base64"

	"localai/internal/fashion"
	"localai/internal/files"
	"localai/internal/lang"
)

// PicturesView is everything the pages for making and editing pictures show, without the pictures.
type PicturesView struct {
	Make   PictureWork     `json:"make"`
	Edit   PictureWork     `json:"edit"`
	Photos []fashion.Photo `json:"photos"` // chosen for the next edit
	Now    fashion.Moved   `json:"now"`
}

// PictureWork is one of the two kinds of work.
type PictureWork struct {
	Pack FashionPack `json:"pack"`
	// Fits is false when the graphics card or the memory is too small.
	Fits     bool              `json:"fits"`
	Drawings []fashion.Drawing `json:"drawings"` // the newest order first
}

// PicturesService makes pictures from words and edits photos. kind is always make or edit.
// Its events are those of FashionService, because one engine does all of it.
type PicturesService struct{ core *Core }

func NewPicturesService(c *Core) *PicturesService { return &PicturesService{c} }

func needOf(kind string) fashion.Need {
	if kind == fashion.DrawMake {
		return fashion.NeedMake
	}
	return fashion.NeedEdit
}

func (s *PicturesService) View(ctx context.Context) Result[PicturesView] {
	return with(s.core, "PicturesView", func() (v PicturesView, err error) {
		profile := s.core.models.Profile(ctx)
		for kind, w := range map[string]*PictureWork{fashion.DrawMake: &v.Make, fashion.DrawEdit: &v.Edit} {
			if w.Pack, err = s.core.viewPack(ctx, needOf(kind)); err != nil {
				return v, err
			}
			card, ram := fashion.Fits(profile, needOf(kind))
			w.Fits = card && ram
			if w.Drawings, err = s.core.shop.Drawings(ctx, kind); err != nil {
				return v, err
			}
		}
		v.Photos, err = s.core.shop.Photos(ctx)
		v.Now = s.core.shop.Now()
		return v, err
	})
}

// Draw starts new pictures. It answers once the words are understood.
func (s *PicturesService) Draw(ctx context.Context, order fashion.Order) Result[bool] {
	return s.do("Draw", func() error {
		if err := s.core.fitsFashion(ctx, fashion.NeedMake); err != nil {
			return err
		}
		return s.core.shop.Draw(ctx, order)
	})
}

// Edit changes the chosen photos as words say. mine is the person's word that the photos may be used, sure that they go on after the warning about somebody who exists.
func (s *PicturesService) Edit(ctx context.Context, words string, mine, sure bool) Result[bool] {
	return s.do("EditPhotos", func() error {
		if err := s.core.fitsFashion(ctx, fashion.NeedEdit); err != nil {
			return err
		}
		return s.core.shop.Edit(ctx, words, mine, sure)
	})
}

// AddPhotos opens the system's dialog. Data is how many photos were taken.
func (s *PicturesService) AddPhotos(ctx context.Context) Result[int] {
	return s.core.addPhotos(ctx, "AddPhotos", lang.T("Chọn ảnh cần sửa"), fashion.MaxPhotos, func(ctx context.Context, name string, b []byte) error {
		return s.core.shop.AddPhoto(ctx, name, b)
	})
}

func (s *PicturesService) RemovePhoto(ctx context.Context, id string) Result[bool] {
	return s.do("RemovePhoto", func() error { return s.core.shop.RemovePhoto(ctx, id) })
}

// EditMore chooses a finished picture for the next edit.
func (s *PicturesService) EditMore(ctx context.Context, id string) Result[bool] {
	return s.do("EditMore", func() error { return s.core.shop.EditDrawing(ctx, id) })
}

// Picture returns a finished picture as an address that the page can show, or with n from 1 on a photo it was made of.
func (s *PicturesService) Picture(ctx context.Context, id string, n int) Result[string] {
	return s.address("Drawing", func() ([]byte, error) { return s.core.shop.DrawingPicture(ctx, id, n) })
}

// Photo returns a chosen photo in the same way.
func (s *PicturesService) Photo(ctx context.Context, id string) Result[string] {
	return s.address("DrawingPhoto", func() ([]byte, error) { return s.core.shop.PhotoPicture(ctx, id) })
}

func (s *PicturesService) address(call string, read func() ([]byte, error)) Result[string] {
	return with(s.core, call, func() (string, error) {
		b, err := read()
		if err != nil {
			return "", err
		}
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b), nil
	})
}

func (s *PicturesService) Remove(ctx context.Context, id string) Result[bool] {
	return s.do("RemoveDrawing", func() error { return s.core.shop.RemoveDrawing(ctx, id) })
}

// Stop ends the picture in work and drops those that wait. Finished ones stay.
func (s *PicturesService) Stop(ctx context.Context, kind string) Result[bool] {
	return s.do("StopDrawing", func() error { return s.core.shop.StopDrawing(ctx, kind) })
}

const maxOver = 24 << 20 // letters of a picture with nothing but words on it

// Save asks for a folder and writes these pictures there. over is a PNG in base64 with words to put on them, or empty. Data is how many files, 0 when the person cancelled.
func (s *PicturesService) Save(ctx context.Context, ids []string, over string) Result[int] {
	dir, err := s.core.pick(lang.T("Chọn nơi lưu"))
	return with(s.core, "SaveDrawings", func() (int, error) {
		if err != nil || dir == "" {
			return 0, err
		}
		if len(over) > maxOver {
			return 0, fashion.ErrWish
		}
		words, err := base64.StdEncoding.DecodeString(over)
		if err != nil {
			return 0, fashion.ErrWish
		}
		for n, id := range ids {
			name, b, err := s.core.shop.ExportDrawing(ctx, id, words)
			if err != nil {
				return n, err
			}
			if _, err := files.SavePicked(dir, name, bytes.NewReader(b)); err != nil {
				return n, err
			}
		}
		return len(ids), nil
	})
}

// Fetch starts the download of the models. accepted notes that the person accepted their terms.
func (s *PicturesService) Fetch(ctx context.Context, kind string, accepted bool) Result[bool] {
	return s.do("FetchPictures", func() error { return s.core.fetchPack(ctx, needOf(kind), accepted) })
}

// RemovePack deletes the models. Pictures stay.
func (s *PicturesService) RemovePack(ctx context.Context, kind string) Result[bool] {
	return s.do("RemovePictures", func() error { return s.core.dropPack(ctx, needOf(kind)) })
}

func (s *PicturesService) do(call string, f func() error) Result[bool] {
	return with(s.core, call, func() (bool, error) {
		err := f()
		return err == nil, err
	})
}
