package images

import (
	"image"
	"math"

	"github.com/benweidig/tilepress/internal/pxc"
)

// levels are the grey values of CrossInk's four pixel levels.
var levels = [4]float64{0, 85, 170, 255}

// autoLevels stretches the tones so that clip of the pixels at each end become black and white.
func autoLevels(g *image.Gray, clip float64) *image.Gray {
	var hist [256]int
	for _, v := range g.Pix {
		hist[v]++
	}
	limit := int(clip * float64(len(g.Pix)))
	lo, hi, acc := 0, 255, 0
	for v := range 256 {
		if acc += hist[v]; acc > limit {
			lo = v
			break
		}
	}
	acc = 0
	for v := 255; v >= 0; v-- {
		if acc += hist[v]; acc > limit {
			hi = v
			break
		}
	}
	if hi-lo < 16 {
		return g
	}
	return mapTones(g, func(v float64) float64 { return (v - float64(lo)) * 255 / float64(hi-lo) })
}

// brighten lifts the mid-tones with the curve out = in^(1/gamma). E-ink prints mid-tones dark.
func brighten(g *image.Gray, gamma float64) *image.Gray {
	return mapTones(g, func(v float64) float64 { return 255 * math.Pow(v/255, 1/gamma) })
}

func mapTones(g *image.Gray, f func(float64) float64) *image.Gray {
	var table [256]uint8
	for v := range 256 {
		table[v] = clamp(f(float64(v)))
	}
	out := image.NewGray(g.Rect)
	for i, v := range g.Pix {
		out.Pix[i] = table[v]
	}
	return out
}

// sharpen applies an unsharp mask with a 3x3 Gaussian blur.
func sharpen(g *image.Gray, amount float64) *image.Gray {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	at := func(x, y int) float64 {
		return float64(g.Pix[min(max(y, 0), h-1)*g.Stride+min(max(x, 0), w-1)])
	}
	out := image.NewGray(g.Rect)
	for y := range h {
		for x := range w {
			blur := (4*at(x, y) +
				2*(at(x-1, y)+at(x+1, y)+at(x, y-1)+at(x, y+1)) +
				at(x-1, y-1) + at(x+1, y-1) + at(x-1, y+1) + at(x+1, y+1)) / 16
			v := at(x, y)
			out.Pix[y*out.Stride+x] = clamp(v + amount*(v-blur))
		}
	}
	return out
}

// nearest maps every pixel to the closest level.
func nearest(g *image.Gray) pxc.Pixels {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	p := pxc.Pixels{Width: w, Height: h, Levels: make([]uint8, w*h)}
	for y := range h {
		for x := range w {
			p.Levels[y*w+x] = level(float64(g.Pix[y*g.Stride+x]))
		}
	}
	return p
}

// floydSteinberg dithers g to the four levels, alternating the direction per row.
func floydSteinberg(g *image.Gray) pxc.Pixels {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	p := pxc.Pixels{Width: w, Height: h, Levels: make([]uint8, w*h)}
	cur, next := make([]float64, w+2), make([]float64, w+2)
	for y := range h {
		for x := range w {
			cur[x+1] += float64(g.Pix[y*g.Stride+x])
		}
		dir, x0 := 1, 0
		if y%2 == 1 {
			dir, x0 = -1, w-1
		}
		for i := range w {
			x := x0 + i*dir
			v := cur[x+1]
			l := level(v)
			p.Levels[y*w+x] = l
			e := v - levels[l]
			cur[x+1+dir] += e * 7 / 16
			next[x+1-dir] += e * 3 / 16
			next[x+1] += e * 5 / 16
			next[x+1+dir] += e * 1 / 16
		}
		cur, next = next, cur
		clear(next)
	}
	return p
}

func level(v float64) uint8 {
	return uint8(min(3, max(0, int(math.Round(v/85)))))
}

func clamp(v float64) uint8 {
	return uint8(min(255, max(0, math.Round(v))))
}
