package images

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// ErrEmptySVG reports an SVG without a usable size.
var ErrEmptySVG = errors.New("svg has no size")

// Rasterize draws an SVG at its own size, shrunk to fit box, and returns it in grey on white.
// The size comes from the viewBox, which oksvg derives from width and height when it is missing.
// oksvg panics on some malformed values, such as an empty colour component. Such an SVG is
// reported as an error, so that one broken image does not stop the run.
func Rasterize(data []byte, box image.Point) (g *image.Gray, err error) {
	defer func() {
		if r := recover(); r != nil {
			g, err = nil, fmt.Errorf("svg renderer failed: %v", r)
		}
	}()
	icon, err := oksvg.ReadIconStream(bytes.NewReader(data), oksvg.IgnoreErrorMode)
	if err != nil {
		return nil, fmt.Errorf("read svg: %w", err)
	}
	w, h := icon.ViewBox.W, icon.ViewBox.H
	if w <= 0 || h <= 0 || math.IsNaN(w) || math.IsNaN(h) {
		return nil, ErrEmptySVG
	}
	size := Fit(image.Pt(int(math.Ceil(w)), int(math.Ceil(h))), box)
	icon.SetTarget(0, 0, float64(size.X), float64(size.Y))
	rgba := image.NewRGBA(image.Rectangle{Max: size})
	scanner := rasterx.NewScannerGV(size.X, size.Y, rgba, rgba.Bounds())
	icon.Draw(rasterx.NewDasher(size.X, size.Y, scanner), 1)
	return Grey(rgba), nil
}
