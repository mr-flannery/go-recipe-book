package utils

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

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("failed to encode PNG: %v", err)
	}
	return buf.Bytes()
}

func decodeThumbnail(t *testing.T, data []byte) image.Image {
	t.Helper()
	thumbnail, err := GenerateThumbnail(data)
	if err != nil {
		t.Fatalf("failed to generate thumbnail: %v", err)
	}
	img, format, err := image.Decode(bytes.NewReader(thumbnail))
	if err != nil {
		t.Fatalf("failed to decode thumbnail: %v", err)
	}
	if format != "jpeg" {
		t.Errorf("expected a JPEG thumbnail, got %s", format)
	}
	return img
}

func TestGenerateThumbnail_ScalesDownKeepingAspectRatioWhenImageIsLarge(t *testing.T) {
	bounds := decodeThumbnail(t, encodePNG(t, image.NewRGBA(image.Rect(0, 0, 1600, 900)))).Bounds()
	if bounds.Dx() != 640 || bounds.Dy() != 360 {
		t.Errorf("expected 640x360, got %dx%d", bounds.Dx(), bounds.Dy())
	}
}

func TestGenerateThumbnail_KeepsDimensionsWhenImageIsSmall(t *testing.T) {
	bounds := decodeThumbnail(t, encodePNG(t, image.NewRGBA(image.Rect(0, 0, 100, 50)))).Bounds()
	if bounds.Dx() != 100 || bounds.Dy() != 50 {
		t.Errorf("expected 100x50, got %dx%d", bounds.Dx(), bounds.Dy())
	}
}

func TestGenerateThumbnail_UsesWhiteBackgroundWhenImageIsTransparent(t *testing.T) {
	thumbnail := decodeThumbnail(t, encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 10, 10))))
	if r, g, b, _ := thumbnail.At(5, 5).RGBA(); r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Errorf("expected white, got %d %d %d", r>>8, g>>8, b>>8)
	}
}

func TestGenerateThumbnail_RejectsImageWithoutDecodingWhenDimensionsAreTooLarge(t *testing.T) {
	data := encodePNG(t, image.NewGray(image.Rect(0, 0, 1, 1)))
	const ihdrStart, ihdrEnd = 12, 29
	binary.BigEndian.PutUint32(data[16:], 50_000)
	binary.BigEndian.PutUint32(data[20:], 50_000)
	binary.BigEndian.PutUint32(data[ihdrEnd:], crc32.ChecksumIEEE(data[ihdrStart:ihdrEnd]))

	if _, err := GenerateThumbnail(data); !errors.Is(err, ErrImageTooLarge) {
		t.Errorf("expected ErrImageTooLarge, got %v", err)
	}
}

func TestGenerateThumbnail_ReturnsErrorWhenDataIsNotAnImage(t *testing.T) {
	if _, err := GenerateThumbnail([]byte("Hello World")); err == nil {
		t.Error("expected an error")
	}
}

// jpegWithOrientation returns a 40x20 JPEG that is red on the left half and
// blue on the right half as stored, tagged with the given EXIF orientation.
func jpegWithOrientation(t *testing.T, orientation byte) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := range 20 {
		for x := range 40 {
			c := color.RGBA{R: 255, A: 255}
			if x >= 20 {
				c = color.RGBA{B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("failed to encode JPEG: %v", err)
	}

	exif := append([]byte("Exif\x00\x00MM\x00\x2A\x00\x00\x00\x08\x00\x01"),
		0x01, 0x12, 0x00, 0x03, 0x00, 0x00, 0x00, 0x01, 0x00, orientation, 0x00, 0x00)
	app1 := append([]byte{0xFF, 0xE1, 0x00, byte(len(exif) + 2)}, exif...)
	encoded := buf.Bytes()
	return bytes.Join([][]byte{encoded[:2], app1, encoded[2:]}, nil)
}

func TestGenerateThumbnail_AppliesEXIFOrientationWhenPresent(t *testing.T) {
	tests := []struct {
		name          string
		orientation   byte
		width, height int
		redX, redY    int
	}{
		{"upright", 1, 40, 20, 5, 10},
		{"rotated by 180 degrees", 3, 40, 20, 35, 10},
		{"needs clockwise rotation", 6, 20, 40, 10, 5},
		{"needs counterclockwise rotation", 8, 20, 40, 10, 35},
		{"invalid value", 9, 40, 20, 5, 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			thumbnail := decodeThumbnail(t, jpegWithOrientation(t, tt.orientation))
			if size := thumbnail.Bounds().Size(); size != image.Pt(tt.width, tt.height) {
				t.Fatalf("expected %dx%d, got %v", tt.width, tt.height, size)
			}
			if r, _, b, _ := thumbnail.At(tt.redX, tt.redY).RGBA(); r < b {
				t.Errorf("expected red at %d,%d", tt.redX, tt.redY)
			}
		})
	}
}

func TestJPEGOrientation_ReturnsUprightWhenMetadataIsTruncated(t *testing.T) {
	data := jpegWithOrientation(t, 6)
	for length := range 40 {
		if got := jpegOrientation(data[:length]); got != 1 && got != 6 {
			t.Errorf("unexpected orientation %d for %d bytes", got, length)
		}
	}
}

func TestDetectImageContentType_AcceptsOnlyRasterImages(t *testing.T) {
	tests := []struct {
		name   string
		data   string
		want   string
		wantOK bool
	}{
		{"png", "\x89PNG\r\n\x1a\n", "image/png", true},
		{"jpeg", "\xFF\xD8\xFF\xE0", "image/jpeg", true},
		{"webp", "RIFF\x00\x00\x00\x00WEBPVP8 ", "image/webp", true},
		{"avif", "\x00\x00\x00\x20ftypavif", "image/avif", true},
		{"heic", "\x00\x00\x00\x20ftypheic", "image/heic", true},
		{"mp4", "\x00\x00\x00\x20ftypisom", "", false},
		{"svg", `<svg xmlns="http://www.w3.org/2000/svg"><script/></svg>`, "", false},
		{"html", "<html><script>alert(1)</script></html>", "", false},
		{"empty", "", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DetectImageContentType([]byte(tt.data))
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("got %q, %v; want %q, %v", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
