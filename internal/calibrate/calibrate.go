// Package calibrate builds a test book that measures on the device which image sizes CrossInk
// shows through their PXC2 sidecar.
//
// Every page holds one image. Its sidecar reads "SIDECAR" and its JPEG reads "FALLBACK", both
// with the size. CrossInk shows the sidecar only when the image fits the page unchanged, so the
// largest size that still reads "SIDECAR" is the usable image box.
package calibrate

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/pxc"
	"github.com/benweidig/tilepress/internal/testbook"
)

// Size is one image size to test.
type Size struct{ Width, Height int }

// DefaultSizes probes the width at a safe height, then the height at a safe width.
func DefaultSizes() []Size {
	var sizes []Size
	for w := 456; w <= 470; w += 2 {
		sizes = append(sizes, Size{w, 400})
	}
	for h := 700; h <= 780; h += 10 {
		sizes = append(sizes, Size{456, h})
	}
	return sizes
}

// Build returns the calibration book for the given sizes.
func Build(version string, sizes []Size) (book.Book, error) {
	spec := testbook.Spec{ID: "calibrate", Title: "tilepress calibration", Version: version, Intro: intro(version)}
	for _, s := range sizes {
		label := fmt.Sprintf("%d x %d", s.Width, s.Height)
		jpg, err := encodeJPEG(render(s, "FALLBACK", label, false))
		if err != nil {
			return book.Book{}, err
		}
		sidecar := toPixels(render(s, "SIDECAR", label, true))
		spec.Pages = append(spec.Pages, testbook.Page{Label: label, Image: jpg, MediaType: "image/jpeg", Sidecar: &sidecar})
	}
	return testbook.Build(spec)
}

// render draws one test image: a frame, two lines of text and a strip of the four grey levels.
// The sidecar version shows four flat bands; the JPEG version a smooth gradient, which the device
// dithers itself.
func render(s Size, title, label string, bands bool) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, s.Width, s.Height))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	frame := 3
	fill(img, image.Rect(0, 0, s.Width, frame), 0)
	fill(img, image.Rect(0, s.Height-frame, s.Width, s.Height), 0)
	fill(img, image.Rect(0, 0, frame, s.Height), 0)
	fill(img, image.Rect(s.Width-frame, 0, s.Width, s.Height), 0)

	titleScale := (s.Width - 40) / (7 * len("FALLBACK"))
	labelScale := (s.Width - 40) / (7 * len("456 x 780"))
	drawText(img, title, s.Height/2-13*titleScale-10, titleScale)
	drawText(img, label, s.Height/2+10, labelScale)

	strip := image.Rect(frame+10, s.Height-frame-70, s.Width-frame-10, s.Height-frame-10)
	for x := strip.Min.X; x < strip.Max.X; x++ {
		t := float64(x-strip.Min.X) / float64(strip.Dx()-1)
		v := uint8(t * 255)
		if bands {
			v = uint8(min(3, int(t*4)) * 85)
		}
		fill(img, image.Rect(x, strip.Min.Y, x+1, strip.Max.Y), v)
	}
	return img
}

func fill(img *image.Gray, r image.Rectangle, v uint8) {
	draw.Draw(img, r, &image.Uniform{color.Gray{Y: v}}, image.Point{}, draw.Src)
}

// drawText draws text horizontally centred with its top at y, scaled up by an integer factor.
func drawText(dst *image.Gray, text string, y, scale int) {
	face := basicfont.Face7x13
	small := image.NewGray(image.Rect(0, 0, 7*len(text), 13))
	draw.Draw(small, small.Bounds(), image.White, image.Point{}, draw.Src)
	d := font.Drawer{Dst: small, Src: image.Black, Face: face, Dot: fixed.P(0, face.Ascent)}
	d.DrawString(text)
	x0 := (dst.Bounds().Dx() - small.Bounds().Dx()*scale) / 2
	for sy := range small.Bounds().Dy() {
		for sx := range small.Bounds().Dx() {
			if small.GrayAt(sx, sy).Y < 128 {
				fill(dst, image.Rect(x0+sx*scale, y+sy*scale, x0+(sx+1)*scale, y+(sy+1)*scale), 0)
			}
		}
	}
}

// toPixels maps grey values to the nearest of the four levels.
func toPixels(img *image.Gray) pxc.Pixels {
	b := img.Bounds()
	p := pxc.Pixels{Width: b.Dx(), Height: b.Dy(), Levels: make([]uint8, b.Dx()*b.Dy())}
	for y := range b.Dy() {
		for x := range b.Dx() {
			p.Levels[y*b.Dx()+x] = uint8((int(img.GrayAt(x, y).Y) + 42) / 85)
		}
	}
	return p
}

func encodeJPEG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func intro(version string) string {
	return `<h1>tilepress calibration</h1>
<p>This book measures which image sizes CrossInk shows unchanged. Made by tilepress ` + version + `.</p>
<p>Each following page shows one image. It reads SIDECAR when CrossInk used the pre-dithered pixels. It reads FALLBACK when CrossInk decoded the JPEG instead.</p>
<p>The SIDECAR images end in four flat grey bands. The FALLBACK images end in a smooth gradient.</p>
<p>The first pages vary the width, the later pages the height. Note the largest width and the largest height that still read SIDECAR.</p>
<p>Use your normal margins and status bar. Set the reader setting Images to Display, not Display (B&amp;W). Turn dark mode off. Both settings make CrossInk ignore the sidecars.</p>
`
}
