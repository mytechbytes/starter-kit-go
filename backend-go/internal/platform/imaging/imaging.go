// Package imaging turns an uploaded picture into the one the application keeps. Pictures are decoded and written anew,
// so that nothing else in the file, such as where a photograph was taken, is kept or served.
package imaging

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // accepted as input

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // accepted as input
)

var (
	ErrUnsupported = errors.New("the file is not a JPEG, PNG or WebP picture")
	ErrTooLarge    = errors.New("the picture has too many pixels")
)

// maxPixels bounds the memory decoding takes: a small file can describe an enormous picture.
const maxPixels = 40_000_000

// Decoding is heavy, so only a few run at once.
var slots = make(chan struct{}, 4)

// Square returns the middle square of a picture, upright, size pixels each way, as a JPEG.
func Square(data []byte, size int) ([]byte, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") {
		return nil, ErrUnsupported
	}
	if config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > maxPixels {
		return nil, ErrTooLarge
	}
	slots <- struct{}{}
	defer func() { <-slots }()
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrUnsupported
	}

	bounds := source.Bounds()
	side := min(bounds.Dx(), bounds.Dy())
	crop := image.Rect(0, 0, side, side).Add(bounds.Min).Add(image.Pt((bounds.Dx()-side)/2, (bounds.Dy()-side)/2))
	square := image.NewRGBA(image.Rect(0, 0, size, size))
	// See-through parts become white, as JPEG has no transparency.
	draw.Draw(square, square.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(square, square.Bounds(), source, crop, draw.Over, nil)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, turned(square, orientation(data)), &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// turned applies an EXIF orientation to a square picture. Turning after cropping gives the same result, as the middle
// square stays the middle square.
func turned(img *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return img
	}
	n := img.Bounds().Dx()
	out := image.NewRGBA(img.Bounds())
	for y := range n {
		for x := range n {
			// Where in the stored picture the pixel shown at (x, y) is.
			var sx, sy int
			switch orientation {
			case 2: // mirrored
				sx, sy = n-1-x, y
			case 3: // upside down
				sx, sy = n-1-x, n-1-y
			case 4:
				sx, sy = x, n-1-y
			case 5:
				sx, sy = y, x
			case 6: // stored turned left: show it turned right
				sx, sy = y, n-1-x
			case 7:
				sx, sy = n-1-y, n-1-x
			case 8: // stored turned right
				sx, sy = n-1-y, x
			}
			out.SetRGBA(x, y, img.RGBAAt(sx, sy))
		}
	}
	return out
}

// orientation reads how a camera held a JPEG, from its EXIF block; 1, upright, if it does not say.
func orientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	for at := 2; at+4 <= len(data) && data[at] == 0xFF; {
		marker, length := data[at+1], int(binary.BigEndian.Uint16(data[at+2:]))
		if length < 2 || at+2+length > len(data) || marker == 0xDA {
			break
		}
		block := data[at+4 : at+2+length]
		if marker == 0xE1 && len(block) >= 14 && string(block[:6]) == "Exif\x00\x00" {
			return tiffOrientation(block[6:])
		}
		at += 2 + length
	}
	return 1
}

func tiffOrientation(tiff []byte) int {
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	start := int64(order.Uint32(tiff[4:]))
	if start+2 > int64(len(tiff)) {
		return 1
	}
	count := int(order.Uint16(tiff[start:]))
	for i := range count {
		entry := start + 2 + int64(i)*12
		if entry+12 > int64(len(tiff)) {
			break
		}
		if order.Uint16(tiff[entry:]) == 0x0112 {
			if value := int(order.Uint16(tiff[entry+8:])); value >= 1 && value <= 8 {
				return value
			}
		}
	}
	return 1
}
