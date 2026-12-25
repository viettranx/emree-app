package api

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"path"
	"strings"

	"localai/internal/fashion"
	"localai/internal/flow"
	"localai/internal/parsers"
)

// painter makes the pictures and clips of workflows. It says what is missing before it starts.
type painter struct{ c *Core }

func (p painter) can(ctx context.Context, need fashion.Need) error {
	n, err := p.c.pictureNeed(ctx, need)
	switch {
	case err != nil:
		return err
	case n.Pack.ID == "":
		return flow.Fail("pictures_nowhere")
	case !n.Fits && need == fashion.NeedMake:
		return flow.Fail("pictures_card", "card", "8", "ram", "16")
	case !n.Fits:
		return flow.Fail("pictures_card", "card", "24", "ram", "32")
	case !n.Pack.Ready || !n.Pack.Accepted:
		return flow.Fail("pictures_get", "name", n.Pack.Name)
	}
	return nil
}

func (p painter) NewPicture(ctx context.Context, words, shape string) ([]byte, error) {
	if err := p.can(ctx, fashion.NeedMake); err != nil {
		return nil, err
	}
	return p.c.shop.NewPicture(ctx, words, shape)
}

func (p painter) ChangePicture(ctx context.Context, words string, photos [][]byte) ([]byte, error) {
	if err := p.can(ctx, fashion.NeedEdit); err != nil {
		return nil, err
	}
	return p.c.shop.ChangePicture(ctx, words, photos)
}

func (p painter) Dress(ctx context.Context, face, outfit, place []byte, spot, note string) ([]byte, error) {
	if err := p.can(ctx, fashion.NeedFashion); err != nil {
		return nil, err
	}
	return p.c.shop.Dress(ctx, face, outfit, place, spot, note)
}

func (p painter) Move(ctx context.Context, first []byte, motion, words string) ([]byte, error) {
	if err := p.can(ctx, fashion.NeedFashion); err != nil {
		return nil, err
	}
	return p.c.shop.Move(ctx, first, motion, words)
}

// PictureNeed is what this machine has for a kind of pictures. Need is the word that nodes use for it. The pack has no ID on a system without one.
type PictureNeed struct {
	Need string      `json:"need"`
	Fits bool        `json:"fits"` // the graphics card and the memory are large enough
	Pack FashionPack `json:"pack"`
}

func (c *Core) pictureNeed(ctx context.Context, need fashion.Need) (n PictureNeed, err error) {
	card, ram := fashion.Fits(c.models.Profile(ctx), need)
	n.Need, n.Fits = string(need), card && ram
	n.Pack, err = c.viewPack(ctx, need)
	return n, err
}

// PictureNeeds says for each kind of pictures whether workflows can make them here. It changes with the event fashion.changed.
func (s *WorkflowService) PictureNeeds(ctx context.Context) Result[[]PictureNeed] {
	return with(s.core, "PictureNeeds", func() ([]PictureNeed, error) {
		var out []PictureNeed
		for _, need := range []fashion.Need{fashion.NeedFashion, fashion.NeedMake, fashion.NeedEdit} {
			n, err := s.core.pictureNeed(ctx, need)
			if err != nil {
				return nil, err
			}
			out = append(out, n)
		}
		return out, nil
	})
}

const (
	mostPicture = 32 << 20
	mostClip    = 64 << 20
)

func readPicture(from io.Reader) ([]byte, error) { return readMost(from, mostPicture) }

func readMost(from io.Reader, most int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(from, most+1))
	if err == nil && int64(len(b)) > most {
		err = flow.Fail("file_too_big")
	}
	return b, err
}

// Picture returns a picture of a run, large, as an address that the page can show.
func (s *WorkflowService) Picture(ctx context.Context, f flow.FileRef) Result[string] {
	return with(s.core, "FlowPicture", func() (string, error) {
		return s.core.showPicture(ctx, f, (*parsers.Worker).Picture)
	})
}

// showPicture reads a picture apart from the app: it may be one that the person chose.
func (c *Core) showPicture(ctx context.Context, f flow.FileRef, read func(*parsers.Worker, context.Context, []byte) ([]byte, error)) (string, error) {
	if !parsers.IsPicture(f.Name) {
		return "", &parsers.Error{Code: parsers.CodePicture}
	}
	worker, err := c.newWorker()
	if err != nil {
		return "", err
	}
	from, err := c.flows.File(f)
	if err != nil {
		return "", err
	}
	defer from.Close()
	b, err := io.ReadAll(io.LimitReader(from, worker.Limits.File+1))
	if err != nil {
		return "", err
	}
	if b, err = read(worker, ctx, b); err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b), nil
}

var errNoClip = errors.New("this is not a clip")

// Clip returns a clip that a run made as an address that the page can play.
func (s *WorkflowService) Clip(f flow.FileRef) Result[string] {
	return with(s.core, "FlowClip", func() (string, error) {
		if !strings.EqualFold(path.Ext(f.Name), ".mp4") {
			return "", errNoClip
		}
		from, err := s.core.flows.File(f)
		if err != nil {
			return "", err
		}
		defer from.Close()
		b, err := readMost(from, mostClip)
		if err != nil {
			return "", err
		}
		return "data:video/mp4;base64," + base64.StdEncoding.EncodeToString(b), nil
	})
}
