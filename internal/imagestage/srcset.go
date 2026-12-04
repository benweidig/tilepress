package imagestage

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/xhtml"
)

// resolveSrcsets points every img with a srcset at its largest candidate and removes srcset and
// sizes. CrossInk reads only src, and the largest candidate gives the dithering the most pixels.
// A source element inside picture is removed; CrossInk shows the img in it. The cover keeps its
// src, so it stays the item the cover was found as.
func (s *stage) resolveSrcsets(cover string) {
	images := map[string]bool{}
	coverPath := ""
	for _, it := range s.b.Package.Manifest {
		if isImage(it.MediaType) {
			images[it.Path] = true
		}
		if it.ID == cover {
			coverPath = it.Path
		}
	}
	moved := 0
	for _, d := range s.order {
		for _, n := range xhtml.Elements(s.docs[d].Root) {
			switch {
			case n.Data == "source" && n.Parent != nil && n.Parent.Data == "picture":
				detach(n)
			case n.Data == "img":
				set, ok := xhtml.Attr(n, "srcset")
				xhtml.RemoveAttr(n, "srcset")
				xhtml.RemoveAttr(n, "sizes")
				if !ok {
					continue
				}
				src, _ := xhtml.Attr(n, "src")
				if book.ResolveHref(d, src) == coverPath && coverPath != "" {
					continue
				}
				if best := largestCandidate(d, set, images); best != "" && best != src {
					xhtml.SetAttr(n, "src", best)
					moved++
				}
			}
		}
	}
	if moved > 0 {
		noun := "image"
		if moved > 1 {
			noun += "s"
		}
		s.report("", CodeSrcset, fmt.Sprintf("%d %s with srcset now use their largest version", moved, noun))
	}
}

// largestCandidate returns the URL in a srcset with the largest width or density descriptor whose
// file is an image of the book, or "". A candidate without a descriptor counts as 1x.
func largestCandidate(doc, srcset string, images map[string]bool) string {
	best, bestSize := "", 0.0
	for _, c := range strings.Split(srcset, ",") {
		f := strings.Fields(c)
		if len(f) == 0 || strings.Contains(f[0], ":") || !images[book.ResolveHref(doc, f[0])] {
			continue
		}
		size := 1.0
		if len(f) > 1 {
			d := f[1]
			v, err := strconv.ParseFloat(d[:len(d)-1], 64)
			if err != nil || (!strings.HasSuffix(d, "x") && !strings.HasSuffix(d, "w")) {
				continue
			}
			size = v
		}
		if size > bestSize {
			best, bestSize = f[0], size
		}
	}
	return best
}
