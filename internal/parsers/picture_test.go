package parsers

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func small(t *testing.T, file []byte) image.Image {
	t.Helper()
	out, err := worker("worker").Picture(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	p, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func bright(c color.Color) bool { r, _, _, _ := c.RGBA(); return r > 0x8000 }

func TestAScreenshotIsMadeSmallAndGetsAWhiteGround(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 3200, 800))); err != nil {
		t.Fatal(err)
	}
	p := small(t, b.Bytes())
	if p.Bounds().Dx() != 1600 || p.Bounds().Dy() != 400 || !bright(p.At(10, 10)) {
		t.Fatal(p.Bounds(), p.At(10, 10))
	}
}

func TestAPhotoIsTurnedUpright(t *testing.T) {
	// White on the left, black on the right, 80 by 40.
	from := image.NewGray(image.Rect(0, 0, 80, 40))
	for y := range 40 {
		for x := range 40 {
			from.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, from, nil); err != nil {
		t.Fatal(err)
	}
	// Orientation 6: the camera was held upright, and the left side of the file is the top.
	exif := "\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"
	p := small(t, []byte("\xff\xd8"+exif+string(b.Bytes()[2:])))
	if p.Bounds().Dx() != 40 || p.Bounds().Dy() != 80 || !bright(p.At(20, 10)) || bright(p.At(20, 70)) {
		t.Fatal(p.Bounds(), p.At(20, 10), p.At(20, 70))
	}
}

func TestABadPictureIsRefused(t *testing.T) {
	var e *Error
	if _, err := worker("worker").Picture(t.Context(), []byte("<svg/>")); !errors.As(err, &e) || e.Code != CodePicture {
		t.Fatal(err)
	}
	// A small file may hold far more dots than the computer should unpack.
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 9000, 9000))); err != nil {
		t.Fatal(err)
	}
	if _, err := worker("worker").Picture(t.Context(), b.Bytes()); !errors.As(err, &e) || e.Code != CodePixels {
		t.Fatal(err)
	}
}
