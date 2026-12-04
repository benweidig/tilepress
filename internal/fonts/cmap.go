package fonts

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"golang.org/x/image/font/sfnt"
)

// Range is an inclusive range of code points.
type Range struct{ Lo, Hi rune }

// Ranges reads the code points a TrueType font maps to a glyph.
func Ranges(data []byte) ([]Range, error) {
	f, err := sfnt.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse font: %w", err)
	}
	var buf sfnt.Buffer
	var out []Range
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		i, err := f.GlyphIndex(&buf, r)
		if err != nil || i == 0 {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Hi == r-1 {
			out[n-1].Hi = r
		} else {
			out = append(out, Range{r, r})
		}
	}
	return out, nil
}

// Intersect returns the code points that a and b both cover.
func Intersect(a, b []Range) []Range {
	var out []Range
	for i, j := 0, 0; i < len(a) && j < len(b); {
		lo, hi := max(a[i].Lo, b[j].Lo), min(a[i].Hi, b[j].Hi)
		if lo <= hi {
			out = append(out, Range{lo, hi})
		}
		if a[i].Hi < b[j].Hi {
			i++
		} else {
			j++
		}
	}
	return out
}

// covers reports whether the sorted ranges contain r.
func covers(ranges []Range, r rune) bool {
	i, found := slices.BinarySearchFunc(ranges, r, func(x Range, r rune) int {
		switch {
		case x.Hi < r:
			return -1
		case x.Lo > r:
			return 1
		}
		return 0
	})
	_ = i
	return found
}
