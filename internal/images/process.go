package images

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"

	"github.com/benweidig/tilepress/internal/pxc"
)

const (
	clipShare       = 0.01
	fallbackQuality = 85
)

// Options control how an image is toned.
type Options struct {
	// Gamma above 1 lifts the mid-tones.
	Gamma float64
	// Sharpen is the strength of the unsharp mask. 0 turns it off.
	Sharpen float64
	// Dither selects Floyd-Steinberg. Without it every pixel takes the nearest level.
	Dither bool
}

// Defaults returns the tone options for a kind of image.
func Defaults(k Kind) Options {
	if k == LineArt {
		return Options{Gamma: 1, Sharpen: 1}
	}
	return Options{Gamma: 1.2, Sharpen: 0.5, Dither: true}
}

// Tone stretches the levels of a scaled image and maps it to the four levels.
func Tone(g *image.Gray, o Options) pxc.Pixels {
	g = autoLevels(g, clipShare)
	if o.Gamma != 1 {
		g = brighten(g, o.Gamma)
	}
	if o.Sharpen > 0 {
		g = sharpen(g, o.Sharpen)
	}
	if o.Dither {
		return floydSteinberg(g)
	}
	return nearest(g)
}

// Result is one processed content image.
type Result struct {
	Kind  Kind
	Stats Stats
	// Scaled is the greyscale image scaled to its final size, before toning.
	Scaled *image.Gray
	// Pixels is the toned and dithered image for the PXC2 sidecar.
	Pixels pxc.Pixels
	// Fallback is the image CrossInk decodes when it does not use the sidecar.
	Fallback []byte
	// FallbackType is "image/jpeg" or "image/png".
	FallbackType string
}

// Process decodes a content image, scales it into box, and produces its sidecar and fallback.
func Process(data []byte, box image.Point) (Result, error) {
	src, _, err := Decode(data)
	if err != nil {
		return Result{}, err
	}
	return ProcessGrey(src, box)
}

// ProcessGrey is Process for an image that is already decoded.
func ProcessGrey(src *image.Gray, box image.Point) (Result, error) {
	stats := Measure(src)
	kind := Classify(stats)
	scaled := Scale(src, Fit(src.Bounds().Size(), box))
	r := Result{Kind: kind, Stats: stats, Scaled: scaled}
	r.Pixels = Tone(scaled, Defaults(kind))
	var err error
	r.Fallback, r.FallbackType, err = fallback(scaled, kind)
	return r, err
}

// Cover scales a cover image into box and encodes it as a baseline greyscale JPEG.
// It is not dithered, because CrossInk dithers covers itself.
func Cover(data []byte, box image.Point) ([]byte, error) {
	src, _, err := Decode(data)
	if err != nil {
		return nil, err
	}
	return CoverGrey(src, box)
}

// CoverGrey is Cover for an image that is already decoded.
func CoverGrey(src *image.Gray, box image.Point) ([]byte, error) {
	return encodeJPEG(Scale(src, Fit(src.Bounds().Size(), box)))
}

// fallback encodes a baseline JPEG. Line art becomes a PNG when that is smaller.
func fallback(g *image.Gray, kind Kind) ([]byte, string, error) {
	j, err := encodeJPEG(g)
	if err != nil || kind != LineArt {
		return j, "image/jpeg", err
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, g); err != nil {
		return nil, "", err
	}
	if buf.Len() < len(j) {
		return buf.Bytes(), "image/png", nil
	}
	return j, "image/jpeg", nil
}

func encodeJPEG(g *image.Gray) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, g, &jpeg.Options{Quality: fallbackQuality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Preview renders pixels at the grey values the device shows, for judging by eye.
func Preview(p pxc.Pixels) *image.Gray {
	g := image.NewGray(image.Rect(0, 0, p.Width, p.Height))
	for i, l := range p.Levels {
		g.Pix[i] = uint8(levels[l])
	}
	return g
}
