package utils

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"net/http"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	thumbnailMaxDimension = 640
	thumbnailJPEGQuality  = 80
	// Decoded images need roughly 1.5 to 16 bytes per pixel, so this bounds a
	// single decode to a few hundred MB in the worst case and ~40 MB typically.
	maxDecodedPixels = 25_000_000
)

var ErrImageTooLarge = errors.New("image dimensions exceed the decoding limit")

// DetectImageContentType returns the MIME type of raster images that are safe
// to serve inline, or false for anything else (including SVG, which can
// contain scripts).
func DetectImageContentType(data []byte) (string, bool) {
	switch contentType := http.DetectContentType(data); contentType {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp":
		return contentType, true
	}

	// http.DetectContentType does not know the ISO-BMFF based image formats.
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		switch string(data[8:12]) {
		case "avif", "avis":
			return "image/avif", true
		case "heic", "heix", "mif1":
			return "image/heic", true
		}
	}

	return "", false
}

// GenerateThumbnail returns a JPEG that fits into a square of
// thumbnailMaxDimension pixels, with EXIF orientation applied and transparency
// flattened onto white. Images are never scaled up.
func GenerateThumbnail(data []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to read image header: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, errors.New("image has no pixels")
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxDecodedPixels {
		return nil, fmt.Errorf("%w: %dx%d", ErrImageTooLarge, cfg.Width, cfg.Height)
	}

	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	width, height := fitWithin(src.Bounds().Dx(), src.Bounds().Dy(), thumbnailMaxDimension)
	scaled := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(scaled, scaled.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.BiLinear.Scale(scaled, scaled.Bounds(), src, src.Bounds(), draw.Over, nil)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, applyOrientation(scaled, jpegOrientation(data)), &jpeg.Options{Quality: thumbnailJPEGQuality}); err != nil {
		return nil, fmt.Errorf("failed to encode thumbnail: %w", err)
	}
	return out.Bytes(), nil
}

func fitWithin(width, height, limit int) (int, int) {
	longest := max(width, height)
	if longest <= limit {
		return width, height
	}
	return max(1, width*limit/longest), max(1, height*limit/longest)
}

// applyOrientation maps an image stored with the given EXIF orientation (1-8)
// to its upright form.
func applyOrientation(src *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}

	width, height := src.Bounds().Dx(), src.Bounds().Dy()
	dstWidth, dstHeight := width, height
	if orientation >= 5 {
		dstWidth, dstHeight = height, width
	}

	dst := image.NewRGBA(image.Rect(0, 0, dstWidth, dstHeight))
	for y := range height {
		for x := range width {
			dx, dy := x, y
			switch orientation {
			case 2:
				dx = width - 1 - x
			case 3:
				dx, dy = width-1-x, height-1-y
			case 4:
				dy = height - 1 - y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = height-1-y, x
			case 7:
				dx, dy = height-1-y, width-1-x
			case 8:
				dx, dy = y, width-1-x
			}
			dst.SetRGBA(dx, dy, src.RGBAAt(x, y))
		}
	}
	return dst
}

// jpegOrientation returns the EXIF orientation of a JPEG, or 1 (upright) if
// there is none or the metadata is malformed.
func jpegOrientation(data []byte) int {
	const upright = 1
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		return upright
	}

	for pos := 2; pos+4 <= len(data) && data[pos] == 0xFF; {
		marker := data[pos+1]
		if marker == 0xFF {
			pos++
			continue
		}
		const startOfScan = 0xDA
		if marker == startOfScan {
			return upright
		}
		length := int(binary.BigEndian.Uint16(data[pos+2:]))
		end := pos + 2 + length
		if length < 2 || end > len(data) {
			return upright
		}
		const app1 = 0xE1
		if exif, ok := bytes.CutPrefix(data[pos+4:end], []byte("Exif\x00\x00")); ok && marker == app1 {
			return tiffOrientation(exif)
		}
		pos = end
	}
	return upright
}

func tiffOrientation(tiff []byte) int {
	const upright = 1
	if len(tiff) < 8 {
		return upright
	}

	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return upright
	}

	const entrySize = 12
	offset := int64(order.Uint32(tiff[4:]))
	if offset+2 > int64(len(tiff)) {
		return upright
	}
	entries := tiff[offset+2:]
	for range order.Uint16(tiff[offset:]) {
		if len(entries) < entrySize {
			return upright
		}
		const orientationTag = 0x0112
		if order.Uint16(entries) == orientationTag {
			if value := int(order.Uint16(entries[8:])); value >= 1 && value <= 8 {
				return value
			}
			return upright
		}
		entries = entries[entrySize:]
	}
	return upright
}
