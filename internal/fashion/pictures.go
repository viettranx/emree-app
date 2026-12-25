package fashion

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"slices"
)

// Kinds of pictures that the page can ask for.
const (
	KindFace    = "face"
	KindPlace   = "place"
	KindOutfit  = "outfit"
	KindPicture = "picture"
	KindNewer   = "newer"
	KindPreview = "preview"
)

const (
	viewQuality = 90
	saveQuality = 95
	labelEdge   = 24 // dots between the label and the corner
)

func (d *Desk) place(ctx context.Context, id string) ([]byte, error) {
	if slices.ContainsFunc(places, func(p Place) bool { return p.ID == id }) {
		return stock.ReadFile("stock/" + id + ".jpg")
	}
	var file string
	err := d.o.Store.DB.QueryRowContext(ctx, `SELECT file FROM fashion_place WHERE id = ?`, id).Scan(&file)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrGone
	}
	if err != nil {
		return nil, err
	}
	return d.o.Store.ReadFile(file, maxPicture)
}

// Picture returns a JPEG for the page. id is that of an outfit or a place.
func (d *Desk) Picture(ctx context.Context, kind, id string) ([]byte, error) {
	switch kind {
	case KindFace:
		return stock.ReadFile("stock/mai.jpg")
	case KindPlace:
		return d.place(ctx, id)
	case KindPreview:
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.shown == nil || d.now.ID != id {
			return nil, ErrGone
		}
		return d.shown, nil
	}
	l, err := d.look(ctx, id)
	if err != nil {
		return nil, err
	}
	file := ""
	switch kind {
	case KindOutfit:
		return d.o.Store.ReadFile(l.outfit, maxPicture)
	case KindPicture:
		file = l.Picture
	case KindNewer:
		file = l.Newer
	}
	if file == "" {
		return nil, ErrGone
	}
	return d.jpeg(file, viewQuality, false)
}

func (d *Desk) jpeg(file string, quality int, labelled bool) ([]byte, error) {
	b, err := d.o.Store.ReadFile(render(file), maxPicture)
	if err != nil {
		return nil, err
	}
	return toJPEG(b, quality, labelled)
}

func toJPEG(picture []byte, quality int, labelled bool) ([]byte, error) {
	p, _, err := image.Decode(bytes.NewReader(picture))
	if err != nil {
		return nil, err
	}
	if labelled {
		if p, err = label(p); err != nil {
			return nil, err
		}
	}
	var out bytes.Buffer
	err = jpeg.Encode(&out, p, &jpeg.Options{Quality: quality})
	return out.Bytes(), err
}

// Label returns a picture of an outfit with the words that it was made by AI, as it is given out.
func Label(picture []byte) ([]byte, error) { return toJPEG(picture, saveQuality, true) }

// label writes into the corner that the picture was made by AI.
func label(p image.Image) (image.Image, error) {
	b, err := stock.ReadFile("stock/label.png")
	if err != nil {
		return nil, err
	}
	mark, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	out := image.NewRGBA(p.Bounds())
	draw.Draw(out, out.Bounds(), p, p.Bounds().Min, draw.Src)
	at := image.Pt(out.Bounds().Min.X+labelEdge, out.Bounds().Max.Y-labelEdge-mark.Bounds().Dy())
	draw.Draw(out, mark.Bounds().Add(at), mark, image.Point{}, draw.Over)
	return out, nil
}

// Parts says what to save. Joined is one more video with all clips in it.
type Parts struct {
	Pictures bool `json:"pictures"`
	Clips    bool `json:"clips"`
	Joined   bool `json:"joined"`
}

// Export gives what was approved to save, with the words that it was made by AI. It returns the number of files.
func (d *Desk) Export(ctx context.Context, want Parts, save func(name string, b []byte) error) (int, error) {
	n := 0
	if want.Clips || want.Joined {
		var err error
		if n, err = d.exportClips(ctx, want, save); err != nil {
			return n, err
		}
	}
	all, err := d.Looks(ctx)
	if err != nil {
		return n, err
	}
	for _, l := range all {
		if !want.Pictures || !l.Approved || l.Picture == "" {
			continue
		}
		b, err := d.jpeg(l.Picture, saveQuality, true)
		if err != nil {
			return n, err
		}
		if err := save(l.Name+".jpg", b); err != nil {
			return n, err
		}
		n++
	}
	if n == 0 {
		return 0, ErrState
	}
	return n, nil
}
