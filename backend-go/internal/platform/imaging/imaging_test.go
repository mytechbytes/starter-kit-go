package imaging

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

var (
	red  = color.RGBA{R: 255, A: 255}
	blue = color.RGBA{B: 255, A: 255}
)

// halves is a picture red on the left and blue on the right.
func halves(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := red
			if x >= w/2 {
				c = blue
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func isRed(c color.Color) bool  { r, _, b, _ := c.RGBA(); return r > 0xC000 && b < 0x4000 }
func isBlue(c color.Color) bool { r, _, b, _ := c.RGBA(); return b > 0xC000 && r < 0x4000 }

// withOrientation puts an EXIF block saying how the camera was held at the front of a JPEG, with a comment that must not
// survive.
func withOrientation(data []byte, orientation uint16) []byte {
	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01")
	tiff = binary.BigEndian.AppendUint16(tiff, 0x0112)
	tiff = binary.BigEndian.AppendUint16(tiff, 3)
	tiff = binary.BigEndian.AppendUint32(tiff, 1)
	tiff = binary.BigEndian.AppendUint16(tiff, orientation)
	tiff = append(tiff, 0, 0, 0, 0, 0, 0)
	tiff = append(tiff, "SECRET LOCATION"...)
	block := append([]byte("Exif\x00\x00"), tiff...)
	out := []byte{0xFF, 0xD8, 0xFF, 0xE1}
	out = binary.BigEndian.AppendUint16(out, uint16(len(block)+2))
	return append(append(out, block...), data[2:]...)
}

func decode(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestSquareCropsAndScales(t *testing.T) {
	var source bytes.Buffer
	if err := png.Encode(&source, halves(600, 300)); err != nil {
		t.Fatal(err)
	}
	out, err := Square(source.Bytes(), 64)
	if err != nil {
		t.Fatal(err)
	}
	img := decode(t, out)
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 || !isRed(img.At(5, 32)) || !isBlue(img.At(58, 32)) {
		t.Errorf("bounds %v, left %v, right %v", img.Bounds(), img.At(5, 32), img.At(58, 32))
	}
}

func TestSquareTurnsPhotographsUpright(t *testing.T) {
	var source bytes.Buffer
	if err := jpeg.Encode(&source, halves(100, 100), nil); err != nil {
		t.Fatal(err)
	}
	// Where red, stored on the left, is shown.
	for orientation, at := range map[uint16]image.Point{1: {5, 32}, 3: {58, 32}, 6: {32, 5}, 8: {32, 58}} {
		out, err := Square(withOrientation(source.Bytes(), orientation), 64)
		if err != nil {
			t.Fatal(err)
		}
		if c := decode(t, out).At(at.X, at.Y); !isRed(c) {
			t.Errorf("orientation %d: %v at %v, want red", orientation, c, at)
		}
		if bytes.Contains(out, []byte("SECRET")) || bytes.Contains(out, []byte("Exif")) {
			t.Error("the original's details were kept")
		}
	}
}

func TestSquareRefuses(t *testing.T) {
	// A PNG header claiming a vast picture.
	huge := []byte("\x89PNG\r\n\x1a\n")
	header := []byte("IHDR")
	header = binary.BigEndian.AppendUint32(header, 100_000)
	header = binary.BigEndian.AppendUint32(header, 100_000)
	header = append(header, 8, 2, 0, 0, 0)
	huge = binary.BigEndian.AppendUint32(huge, 13)
	huge = append(huge, header...)
	huge = binary.BigEndian.AppendUint32(huge, crc32.ChecksumIEEE(header))
	if _, err := Square(huge, 64); !errors.Is(err, ErrTooLarge) {
		t.Errorf("huge picture: %v", err)
	}
	for name, data := range map[string][]byte{
		"nothing": nil, "text": []byte("hello"), "a GIF": []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"),
		"an SVG": []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "cut short": []byte("\xff\xd8\xff"),
	} {
		if _, err := Square(data, 64); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
