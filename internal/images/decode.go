// Package images turns a book's images into what CrossInk shows best: a pre-dithered PXC2
// sidecar in four grey levels and a greyscale fallback that CrossInk decodes itself.
//
// Every function is pure. Reading and writing the book happens elsewhere.
package images

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// Decode reads a JPEG, PNG, GIF, WebP or BMP image and returns it in grey.
// Transparency is flattened onto white. A GIF yields its first frame.
func Decode(data []byte) (*image.Gray, string, error) {
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("decode image: %w", err)
	}
	return Grey(img), format, nil
}

// Grey converts an image to grey, flattening transparency onto white.
func Grey(img image.Image) *image.Gray {
	b := img.Bounds()
	// The pipeline indexes Pix as width x height, so only a tight image is reused.
	if g, ok := img.(*image.Gray); ok && b.Min == (image.Point{}) && g.Stride == b.Dx() && len(g.Pix) == b.Dx()*b.Dy() {
		return g
	}
	out := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Over)
	return out
}
