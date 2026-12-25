package parsers

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // registers the format
	"path"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // registers the format
)

// Picture is a photo, a screenshot or a scan. What is really inside is told by its bytes, not by its name.
const Picture Format = "picture"

const (
	pictureSide    = 1600 // of the longer side; the models see less than this
	thumbSide      = 400
	picturePixels  = 60_000_000 // above the cameras of phones; one of this size needs about 240 MB when unpacked
	pictureQuality = 90
)

// IsPicture tells from the name whether a file is a picture this package reads.
func IsPicture(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp":
		return true
	}
	return false
}

// Picture returns the picture upright, on white and at most 1600 dots long, as a new JPEG. Nothing else of the file is kept, such as the place where a photo was taken.
func (w *Worker) Picture(ctx context.Context, file []byte) ([]byte, error) {
	_, out, err := w.ask(ctx, request{Format: Picture, Limits: w.Limits}, file)
	return out, err
}

// Thumb is a Picture that is just large enough to be known again.
func (w *Worker) Thumb(ctx context.Context, file []byte) ([]byte, error) {
	_, out, err := w.ask(ctx, request{Format: Picture, Limits: w.Limits, Side: thumbSide}, file)
	return out, err
}

func smallPicture(file []byte, side int) ([]byte, error) {
	p, err := openPicture(file, side)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, p, &jpeg.Options{Quality: pictureQuality}); err != nil {
		return nil, &Error{Code: CodePicture}
	}
	return out.Bytes(), nil
}

// openPicture returns the picture upright and on white. Its longer side has at most this many dots.
func openPicture(file []byte, side int) (*image.RGBA, error) {
	size, _, err := image.DecodeConfig(bytes.NewReader(file))
	if err != nil || size.Width <= 0 || size.Height <= 0 {
		return nil, &Error{Code: CodePicture}
	}
	if int64(size.Width)*int64(size.Height) > picturePixels {
		return nil, &Error{Code: CodePixels, Value: picturePixels}
	}
	from, _, err := image.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, &Error{Code: CodePicture}
	}
	b := from.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > side {
		w, h = max(1, w*side/long), max(1, h*side/long)
	}
	to := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(to, to.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(to, to.Bounds(), from, b, draw.Over, nil)
	return upright(to, orientation(file)), nil
}

// upright undoes how the camera was held. The numbers are those of the EXIF standard.
func upright(p *image.RGBA, turned int) *image.RGBA {
	if turned < 2 || turned > 8 {
		return p
	}
	w, h := p.Rect.Dx(), p.Rect.Dy()
	size := image.Rect(0, 0, w, h)
	if turned >= 5 {
		size = image.Rect(0, 0, h, w)
	}
	out := image.NewRGBA(size)
	for y := range h {
		for x := range w {
			var tx, ty int
			switch turned {
			case 2:
				tx, ty = w-1-x, y
			case 3:
				tx, ty = w-1-x, h-1-y
			case 4:
				tx, ty = x, h-1-y
			case 5:
				tx, ty = y, x
			case 6:
				tx, ty = h-1-y, x
			case 7:
				tx, ty = h-1-y, w-1-x
			case 8:
				tx, ty = y, w-1-x
			}
			out.SetRGBA(tx, ty, p.RGBAAt(x, y))
		}
	}
	return out
}

// orientation reads how a photo has to be turned from the EXIF part of a JPEG. 1 means not at all, also when nothing is said.
func orientation(file []byte) int {
	if len(file) < 4 || file[0] != 0xFF || file[1] != 0xD8 {
		return 1
	}
	for rest := file[2:]; len(rest) >= 4 && rest[0] == 0xFF && rest[1] != 0xDA; {
		n := 2 + int(binary.BigEndian.Uint16(rest[2:]))
		if n < 4 || n > len(rest) {
			return 1
		}
		if part := rest[4:n]; rest[1] == 0xE1 && bytes.HasPrefix(part, []byte("Exif\x00\x00")) {
			return exifOrientation(part[6:])
		}
		rest = rest[n:]
	}
	return 1
}

func exifOrientation(tiff []byte) int {
	var order binary.ByteOrder = binary.LittleEndian
	if bytes.HasPrefix(tiff, []byte("MM")) {
		order = binary.BigEndian
	}
	if len(tiff) < 8 {
		return 1
	}
	at := int64(order.Uint32(tiff[4:]))
	if at+2 > int64(len(tiff)) {
		return 1
	}
	list := tiff[at+2:]
	for range order.Uint16(tiff[at:]) {
		if len(list) < 12 {
			break
		}
		if order.Uint16(list) == 0x0112 {
			return int(order.Uint16(list[8:]))
		}
		list = list[12:]
	}
	return 1
}
