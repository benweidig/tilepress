package images

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// ErrEmptySVG reports an SVG without a usable size.
var ErrEmptySVG = errors.New("svg has no size")

// Rasterize draws an SVG at its own size, shrunk to fit box, and returns it in grey on white.
// The size comes from width and height, as in a browser. A missing side follows the viewBox's
// aspect ratio, and without either the viewBox gives the size.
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
	if vp, ok := viewport(data); ok {
		w, h = vp.width, vp.height
		icon.ViewBox.X, icon.ViewBox.Y, icon.ViewBox.W, icon.ViewBox.H = vp.box[0], vp.box[1], vp.box[2], vp.box[3]
	}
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

// svgViewport is the size of an SVG in pixels and the user-space box drawn into it.
type svgViewport struct {
	width, height float64
	box           [4]float64
}

// viewport reads the size of an SVG from its root element. It reports false when neither width
// and height in absolute units nor a viewBox give one.
func viewport(data []byte) (svgViewport, bool) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	for {
		tok, err := d.Token()
		if err != nil {
			return svgViewport{}, false
		}
		root, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attr := map[string]string{}
		for _, a := range root.Attr {
			attr[a.Name.Local] = a.Value
		}
		box, hasBox := viewBox(attr["viewBox"])
		w, hasW := length(attr["width"])
		h, hasH := length(attr["height"])
		switch {
		case hasW && hasH:
		case hasW && hasBox:
			h = w * box[3] / box[2]
		case hasH && hasBox:
			w = h * box[2] / box[3]
		case hasBox:
			w, h = box[2], box[3]
		default:
			return svgViewport{}, false
		}
		if !hasBox {
			box = [4]float64{0, 0, w, h} // without a viewBox, a user unit is a pixel
		}
		return svgViewport{width: w, height: h, box: box}, true
	}
}

// viewBox parses the four numbers of a viewBox attribute. Width and height must be positive.
func viewBox(v string) ([4]float64, bool) {
	var box [4]float64
	f := strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r' })
	if len(f) != 4 {
		return box, false
	}
	for i, s := range f {
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return box, false
		}
		box[i] = n
	}
	return box, box[2] > 0 && box[3] > 0
}

// cssPixels holds the CSS pixels per absolute length unit.
var cssPixels = map[string]float64{"": 1, "px": 1, "pt": 96.0 / 72, "pc": 16, "in": 96, "cm": 96 / 2.54, "mm": 96 / 25.4}

// length parses an absolute SVG length into pixels. Percentages and font-relative units give false.
func length(v string) (float64, bool) {
	v = strings.TrimSpace(v)
	i := strings.LastIndexAny(v, "0123456789.") + 1
	scale, ok := cssPixels[strings.ToLower(v[i:])]
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseFloat(v[:i], 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n * scale, true
}
