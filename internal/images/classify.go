package images

import (
	"image"
	"math"
	"slices"
)

// Kind is how an image is toned and dithered.
type Kind int

const (
	// Photo has continuous tones and is dithered.
	Photo Kind = iota
	// LineArt has few flat tones and is mapped to the nearest level without dithering.
	LineArt
)

func (k Kind) String() string {
	if k == LineArt {
		return "lineart"
	}
	return "photo"
}

// Stats describe the tones of an image.
type Stats struct {
	// Peaks is the share of pixels in the four fullest of 32 tone bins.
	Peaks float64
	// Extremes is the share of pixels darker than 48 or lighter than 207.
	Extremes float64
	// StdDev is the standard deviation of the tones.
	StdDev float64
	// Size is the image size the statistics were measured on.
	Size image.Point
}

// Measure computes the tone statistics of g.
func Measure(g *image.Gray) Stats {
	var hist [256]int
	for y := range g.Rect.Dy() {
		for _, v := range g.Pix[y*g.Stride : y*g.Stride+g.Rect.Dx()] {
			hist[v]++
		}
	}
	n := float64(g.Rect.Dx() * g.Rect.Dy())
	if n == 0 {
		return Stats{}
	}
	var bins [32]int
	var sum, extremes float64
	for v, c := range hist {
		bins[v/8] += c
		sum += float64(v * c)
		if v < 48 || v > 207 {
			extremes += float64(c)
		}
	}
	mean := sum / n
	var variance float64
	for v, c := range hist {
		d := float64(v) - mean
		variance += d * d * float64(c)
	}
	sorted := bins[:]
	slices.Sort(sorted)
	peaks := sorted[31] + sorted[30] + sorted[29] + sorted[28]
	return Stats{Peaks: float64(peaks) / n, Extremes: extremes / n, StdDev: math.Sqrt(variance / n), Size: g.Rect.Size()}
}

// Classify decides between line art and photo.
//
// Line art puts most pixels into a few tones. Anti-aliasing and JPEG noise spread diagrams over
// more bins, so a weaker peak counts as line art when the tones also sit at the extremes.
// Photos with a plain background reach high peaks too, but keep many mid-tones.
// An image no higher than a line of text is a formula or a symbol set as an image.
func Classify(s Stats) Kind {
	if s.Size.Y <= textHeight || s.Peaks >= strongPeaks || s.Peaks >= weakPeaks && s.Extremes >= lineArtExtremes {
		return LineArt
	}
	return Photo
}

// Thresholds, tuned by eye on a corpus of 13 books with 1155 images.
const (
	strongPeaks     = 0.9
	weakPeaks       = 0.8
	lineArtExtremes = 0.75
	textHeight      = 48
)
