package imagestage

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

func encoded(t *testing.T, enc func(*bytes.Buffer) error) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := enc(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFirmwareProblem(t *testing.T) {
	small := image.NewGray(image.Rect(0, 0, 8, 8))
	baseline := encoded(t, func(b *bytes.Buffer) error { return jpeg.Encode(b, small, nil) })
	plain := encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, small) })
	deep := encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, image.NewGray16(image.Rect(0, 0, 8, 8))) })
	interlaced := bytes.Clone(plain)
	interlaced[28] = 1
	wide := encoded(t, func(b *bytes.Buffer) error { return png.Encode(b, image.NewGray(image.Rect(0, 0, 2049, 1))) })
	pal := image.NewPaletted(image.Rect(0, 0, 8, 8), []color.Color{color.Black, color.White})
	flat := encoded(t, func(b *bytes.Buffer) error { return gif.Encode(b, pal, nil) })
	laced := bytes.Clone(flat)
	laced[bytes.IndexByte(laced[13:], 0x2C)+13+9] |= 0x40

	tests := []struct {
		name, file, mediaType string
		data                  []byte
		want                  int
	}{
		{"baseline JPEG", "a.jpg", "image/jpeg", baseline, -1},
		{"progressive JPEG", "a.jpeg", "image/jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 4, 0, 0, 0xFF, 0xC2, 0, 4, 0, 0}, 2},
		{"PNG", "a.png", "image/png", plain, -1},
		{"16-bit PNG", "a.png", "image/png", deep, 3},
		{"interlaced PNG", "a.png", "image/png", interlaced, 4},
		{"GIF", "a.gif", "image/gif", flat, -1},
		{"interlaced GIF", "a.gif", "image/gif", laced, 4},
		{"WebP", "a.webp", "image/webp", nil, 1},
		{"PNG named .bmp", "a.bmp", "image/png", plain, 1},
		{"SVG", "a.svg", "image/svg+xml", nil, 0},
		{"too wide", "a.png", "image/png", wide, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			got := firmwareProblem(tt.file, tt.mediaType, tt.data)

			// ASSERT
			if got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}
