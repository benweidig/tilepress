package images

import (
	"image"
	"math"

	"golang.org/x/image/draw"
)

// Fit returns the largest size with the aspect ratio of size that fits into box.
// A size that already fits is returned unchanged: images are never enlarged.
func Fit(size, box image.Point) image.Point {
	if size.X <= box.X && size.Y <= box.Y {
		return size
	}
	r := math.Min(float64(box.X)/float64(size.X), float64(box.Y)/float64(size.Y))
	w := min(box.X, max(1, int(math.Round(float64(size.X)*r))))
	h := min(box.Y, max(1, int(math.Round(float64(size.Y)*r))))
	return image.Pt(w, h)
}

// Scale resizes g to size with a Catmull-Rom filter.
func Scale(g *image.Gray, size image.Point) *image.Gray {
	if g.Bounds().Size() == size {
		return g
	}
	out := image.NewGray(image.Rectangle{Max: size})
	draw.CatmullRom.Scale(out, out.Bounds(), g, g.Bounds(), draw.Src, nil)
	return out
}
