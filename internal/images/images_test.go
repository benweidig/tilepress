package images

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"strings"
	"testing"
)

func TestFit(t *testing.T) {
	box := image.Pt(458, 760)
	tests := []struct {
		name       string
		size, want image.Point
	}{
		{"small stays", image.Pt(100, 50), image.Pt(100, 50)},
		{"exact box stays", box, box},
		{"wide shrinks to width", image.Pt(916, 100), image.Pt(458, 50)},
		{"tall shrinks to height", image.Pt(100, 1520), image.Pt(50, 760)},
		{"thin line keeps one pixel", image.Pt(5000, 2), image.Pt(458, 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			got := Fit(tt.size, box)

			// ASSERT
			if got != tt.want {
				t.Errorf("Fit(%v) = %v, want %v", tt.size, got, tt.want)
			}
		})
	}
}

func TestClassify(t *testing.T) {
	tests := []struct {
		name string
		img  *image.Gray
		want Kind
	}{
		{"black text on white", twoTone(300, 300), LineArt},
		{"smooth gradient", gradient(300, 300), Photo},
		{"noise", noise(300, 300), Photo},
		{"a formula one line high", gradient(300, 40), LineArt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			got := Classify(Measure(tt.img))

			// ASSERT
			if got != tt.want {
				t.Errorf("Classify = %v, want %v (%+v)", got, tt.want, Measure(tt.img))
			}
		})
	}
}

func TestDecodeFlattensTransparencyOntoWhite(t *testing.T) {
	// ARRANGE
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.Set(1, 0, color.NRGBA{A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}

	// ACT
	g, format, err := Decode(buf.Bytes())

	// ASSERT
	if err != nil || format != "png" {
		t.Fatalf("Decode: %q, %v", format, err)
	}
	if g.GrayAt(0, 0).Y != 255 || g.GrayAt(1, 0).Y != 0 {
		t.Errorf("pixels %d and %d, want 255 and 0", g.GrayAt(0, 0).Y, g.GrayAt(1, 0).Y)
	}
}

func TestDecodeCopiesAPaddedGreyJPEG(t *testing.T) {
	// ARRANGE: the JPEG decoder returns greyscale images with padded rows.
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, gradient(13, 7), nil); err != nil {
		t.Fatal(err)
	}

	// ACT
	g, _, err := Decode(buf.Bytes())

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if g.Stride != 13 || len(g.Pix) != 13*7 {
		t.Errorf("stride %d, %d bytes, want a tight 13x7 image", g.Stride, len(g.Pix))
	}
}

func TestNearestMapsToTheClosestLevel(t *testing.T) {
	// ARRANGE
	g := image.NewGray(image.Rect(0, 0, 6, 1))
	copy(g.Pix, []uint8{0, 42, 43, 128, 212, 255})

	// ACT
	p := nearest(g)

	// ASSERT
	want := []uint8{0, 0, 1, 2, 2, 3}
	if !bytes.Equal(p.Levels, want) {
		t.Errorf("levels %v, want %v", p.Levels, want)
	}
}

func TestFloydSteinbergKeepsTheMeanTone(t *testing.T) {
	// ARRANGE: a flat tone between two levels.
	g := image.NewGray(image.Rect(0, 0, 64, 64))
	for i := range g.Pix {
		g.Pix[i] = 120
	}

	// ACT
	p := floydSteinberg(g)

	// ASSERT
	var sum float64
	for _, l := range p.Levels {
		sum += levels[l]
	}
	if mean := sum / float64(len(p.Levels)); mean < 115 || mean > 125 {
		t.Errorf("mean tone %.1f, want about 120", mean)
	}
	if distinct(p.Levels) != 2 {
		t.Errorf("uses %d levels, want the two around 120", distinct(p.Levels))
	}
}

func TestProcess(t *testing.T) {
	// ARRANGE
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, gradient(916, 400), nil); err != nil {
		t.Fatal(err)
	}
	box := image.Pt(458, 760)

	// ACT
	r, err := Process(buf.Bytes(), box)

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if r.Kind != Photo || r.Pixels.Width != 458 || r.Pixels.Height != 200 {
		t.Errorf("%v %dx%d, want a 458x200 photo", r.Kind, r.Pixels.Width, r.Pixels.Height)
	}
	if !r.Pixels.Fits() {
		t.Error("sidecar does not fit the firmware limits")
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(r.Fallback))
	if err != nil || r.FallbackType != "image/jpeg" || cfg.Width != 458 || cfg.Height != 200 || cfg.ColorModel != color.GrayModel {
		t.Errorf("fallback %s %dx%d %v (%v), want a 458x200 grey JPEG", r.FallbackType, cfg.Width, cfg.Height, cfg.ColorModel, err)
	}
}

func TestProcessWritesLineArtAsPNGWhenSmaller(t *testing.T) {
	// ARRANGE
	var buf bytes.Buffer
	if err := png.Encode(&buf, twoTone(300, 300)); err != nil {
		t.Fatal(err)
	}

	// ACT
	r, err := Process(buf.Bytes(), image.Pt(458, 760))

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if r.Kind != LineArt || r.FallbackType != "image/png" {
		t.Errorf("%v with %s fallback, want line art with a PNG", r.Kind, r.FallbackType)
	}
	if distinct(r.Pixels.Levels) != 2 {
		t.Errorf("uses %d levels, want black and white only", distinct(r.Pixels.Levels))
	}
}

func TestCoverFitsTheBoxWithoutDithering(t *testing.T) {
	// ARRANGE
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, gradient(960, 1600), nil); err != nil {
		t.Fatal(err)
	}

	// ACT
	data, err := Cover(buf.Bytes(), image.Pt(480, 800))

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Size() != image.Pt(480, 800) {
		t.Errorf("cover is %v, want 480x800", img.Bounds().Size())
	}
	if n := distinct(img.(*image.Gray).Pix); n < 64 {
		t.Errorf("cover has %d tones, want a smooth gradient", n)
	}
}

func twoTone(w, h int) *image.Gray {
	g := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			g.Pix[y*w+x] = 255
			if (x/10+y/10)%7 == 0 {
				g.Pix[y*w+x] = 0
			}
		}
	}
	return g
}

func gradient(w, h int) *image.Gray {
	g := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			g.Pix[y*w+x] = uint8((x + y) * 255 / max(1, w+h-2))
		}
	}
	return g
}

func noise(w, h int) *image.Gray {
	rng := rand.New(rand.NewPCG(1, 2))
	g := image.NewGray(image.Rect(0, 0, w, h))
	for i := range g.Pix {
		g.Pix[i] = uint8(rng.IntN(256))
	}
	return g
}

func distinct(v []uint8) int {
	seen := map[uint8]bool{}
	for _, x := range v {
		seen[x] = true
	}
	return len(seen)
}

func TestRasterizeReportsAnSVGThatCrashesTheRenderer(t *testing.T) {
	// ARRANGE: oksvg indexes the last character of an empty colour component and panics.
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10" fill="rgb(,0,0)"/></svg>`

	// ACT
	g, err := Rasterize([]byte(svg), image.Pt(100, 100))

	// ASSERT
	if err == nil || g != nil {
		t.Fatalf("got %v, %v; want an error", g, err)
	}
	if !strings.Contains(err.Error(), "svg renderer failed") {
		t.Errorf("error %q", err)
	}
}

func TestRasterizeTakesTheSizeFromWidthAndHeight(t *testing.T) {
	const shape = `<rect width="100%" height="100%" fill="black"/>`
	tests := []struct {
		name string
		svg  string
		want image.Point
	}{
		{"width and height in px", `<svg xmlns="http://www.w3.org/2000/svg" width="400" height="300" viewBox="0 0 4 3">` + shape + `</svg>`, image.Pt(400, 300)},
		{"width and height in mm", `<svg xmlns="http://www.w3.org/2000/svg" width="210mm" height="148mm" viewBox="0 0 210 148">` + shape + `</svg>`, image.Pt(794, 560)},
		{"width only", `<svg xmlns="http://www.w3.org/2000/svg" width="200" viewBox="0 0 4 3">` + shape + `</svg>`, image.Pt(200, 150)},
		{"percentages", `<svg xmlns="http://www.w3.org/2000/svg" width="100%" height="100%" viewBox="0 0 40 30">` + shape + `</svg>`, image.Pt(40, 30)},
		{"viewBox only", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 30">` + shape + `</svg>`, image.Pt(40, 30)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			g, err := Rasterize([]byte(tt.svg), image.Pt(2000, 2000))

			// ASSERT
			if err != nil {
				t.Fatal(err)
			}
			if got := g.Bounds().Size(); got != tt.want {
				t.Errorf("size %v, want %v", got, tt.want)
			}
		})
	}
}
