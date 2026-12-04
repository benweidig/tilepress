// Package imagestage puts processed images into a book: every content image is replaced by its
// greyscale fallback with a PXC2 sidecar, decorations are simplified, inline SVG becomes an
// image and the cover is declared and converted.
package imagestage

import (
	"bytes"
	"fmt"
	"image"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/finding"
	"github.com/benweidig/tilepress/internal/images"
	"github.com/benweidig/tilepress/internal/marker"
	"github.com/benweidig/tilepress/internal/profile"
	"github.com/benweidig/tilepress/internal/pxc"
	"github.com/benweidig/tilepress/internal/xhtml"
)

// Finding codes of this stage.
const (
	CodeUnreadable   = "image-unreadable"
	CodeDecorations  = "images-decorative"
	CodeUnsupported  = "images-unsupported"
	CodeUnused       = "images-unused"
	CodeCover        = "cover-declared"
	CodeNoCover      = "cover-missing"
	CodeSVG          = "svg-replaced"
	CodeSrcset       = "srcset-resolved"
	CodeSidecarLimit = "sidecar-skipped"
	CodeTooLarge     = "images-too-large"
)

// Thresholds for decorations.
const (
	// blankSide is the largest side of an image too small to show anything.
	blankSide = 4
	// blankStdDev is the tone deviation below which an image is near-uniform.
	blankStdDev = 2.0
	// dropCapHeight is the largest height of an image that a one-letter alt text replaces.
	dropCapHeight = 160
	// ornamentHeight is the largest height of an ornament that becomes a rule.
	ornamentHeight = 120
)

// ref is one attribute of one element that points at a file.
type ref struct {
	doc  string
	node *html.Node
	key  string
}

// stage holds the state of one run over one book. Apply builds it and discards it.
type stage struct {
	b        book.Book
	p        profile.Profile
	docs     map[string]xhtml.Document
	order    []string
	findings []finding.Finding
	edit     book.PackageEdit
	manifest strings.Builder
	sidecars []pxc.Sidecar
	removed  map[string]bool // container paths of entries to delete
	added    int
}

// Apply runs the stage. The book's documents must already be well-formed XHTML.
func Apply(b book.Book, p profile.Profile) (book.Book, []finding.Finding, error) {
	opf, ok := b.Entry(b.Package.Path)
	if !ok {
		return b, nil, fmt.Errorf("package document %s missing", b.Package.Path)
	}
	s := &stage{b: b, p: p, docs: map[string]xhtml.Document{}, removed: map[string]bool{},
		edit: book.PackageEdit{Items: map[string]book.ItemEdit{}}}
	s.parseDocuments()
	for _, d := range s.order {
		s.replaceInlineSVG(d)
	}
	cover := s.cover(opf.Data)
	if done, ok := pxc.Hrefs(b); ok {
		return s.keep(opf, s.references(), done, cover)
	}
	if _, ok := b.Entry(marker.Path); ok {
		return s.keep(opf, s.references(), nil, cover) // optimized before, without a sidecar
	}
	s.resolveSrcsets(cover)
	refs := s.references()
	s.reportUnsupported(refs, cover)
	inSpine := map[string]bool{}
	for _, ref := range b.Package.Spine {
		inSpine[ref.IDRef] = true
	}
	decorative, unused := 0, 0
	for _, it := range b.Package.Manifest {
		if !isImage(it.MediaType) || inSpine[it.ID] {
			continue // an image in the spine is a page of its own, not a picture in a page
		}
		switch {
		case it.ID == cover:
			s.convertCover(it, refs[it.Path])
		case len(refs[it.Path]) == 0:
			s.remove(it)
			unused++
		default:
			decorative += s.convertContent(it, refs[it.Path])
		}
	}
	if decorative > 0 {
		s.report("", CodeDecorations, fmt.Sprintf("%d decorative images removed or replaced", decorative))
	}
	if unused > 0 {
		s.report("", CodeUnused, fmt.Sprintf("%d images not used by any document removed", unused))
	}
	s.stripImageSizes()
	return s.finish(opf)
}

// keep handles a book whose images an optimizer processed before, as its optimizer manifest or the
// tilepress marker shows. Decoding and dithering them again would lose quality, and their scaled
// sizes would read as decorations. The images stay as they are. Two kinds of content image are
// reported. An image without a sidecar shows the fallback. An image larger than the image box
// loses its sidecar too: CrossInk scales it down, and the sidecar no longer fits.
func (s *stage) keep(opf book.Entry, refs map[string][]ref, done map[string]bool, cover string) (book.Book, []finding.Finding, error) {
	without, large := 0, 0
	for _, it := range s.b.Package.Manifest {
		if !isImage(it.MediaType) || it.ID == cover || !slices.ContainsFunc(refs[it.Path], isImageRef) {
			continue
		}
		if !done[it.Path] {
			without++
			continue
		}
		if e, ok := s.b.Entry(it.Path); ok {
			if c, _, err := image.DecodeConfig(bytes.NewReader(e.Data)); err == nil && (c.Width > s.p.ImageBox.X || c.Height > s.p.ImageBox.Y) {
				large++
			}
		}
	}
	if without > 0 {
		s.report("", CodeSidecarLimit, fmt.Sprintf("%d images without sidecar; they show the fallback", without))
	}
	if large > 0 {
		s.report("", CodeTooLarge, fmt.Sprintf("%d images larger than the image box %dx%d show the fallback. Optimize the original book.",
			large, s.p.ImageBox.X, s.p.ImageBox.Y))
	}
	return s.finish(opf)
}

// reportUnsupported counts the used images CrossInk cannot show as they are.
func (s *stage) reportUnsupported(refs map[string][]ref, cover string) {
	counts := make([]int, len(firmwareReasons))
	total := 0
	for _, it := range s.b.Package.Manifest {
		if !isImage(it.MediaType) || it.ID != cover && len(refs[it.Path]) == 0 {
			continue
		}
		e, ok := s.b.Entry(it.Path)
		if !ok {
			continue
		}
		if r := firmwareProblem(it.Path, it.MediaType, e.Data); r >= 0 {
			counts[r]++
			total++
		}
	}
	if total == 0 {
		return
	}
	var parts []string
	for i, n := range counts {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, firmwareReasons[i]))
		}
	}
	noun := "image"
	if total > 1 {
		noun += "s"
	}
	s.report("", CodeUnsupported, fmt.Sprintf("%d %s CrossInk cannot show as they are: %s; converted", total, noun, strings.Join(parts, ", ")))
}

func isImage(mediaType string) bool {
	return strings.HasPrefix(mediaType, "image/")
}

func (s *stage) report(p, code, msg string) {
	s.findings = append(s.findings, finding.Finding{Path: p, Code: code, Message: msg})
}

func (s *stage) parseDocuments() {
	for _, it := range s.b.Package.Manifest {
		if it.MediaType != "application/xhtml+xml" {
			continue
		}
		e, ok := s.b.Entry(it.Path)
		if !ok {
			continue
		}
		doc, _, err := xhtml.Parse(e.Data)
		if err != nil {
			continue // the XHTML stage reported it
		}
		s.docs[it.Path] = doc
		s.order = append(s.order, it.Path)
	}
}

// references maps container paths to the attributes that point at them, in document order.
func (s *stage) references() map[string][]ref {
	refs := map[string][]ref{}
	for _, d := range s.order {
		for _, n := range xhtml.Elements(s.docs[d].Root) {
			for _, key := range []string{"src", "href", "xlink:href", "data", "poster"} {
				if v, ok := xhtml.Attr(n, key); ok && v != "" && !book.IsAbsoluteURL(v) {
					p := book.ResolveHref(d, v)
					refs[p] = append(refs[p], ref{d, n, key})
				}
			}
		}
	}
	return refs
}

// isImageRef reports a reference that shows the image, as opposed to a link to it.
func isImageRef(r ref) bool {
	return r.node.Data == "img" || r.node.Namespace == "svg" && r.node.Data == "image"
}

// decode reads an image item, rasterising SVG at the given box.
func (s *stage) decode(it book.Item, box image.Point) (*image.Gray, error) {
	e, ok := s.b.Entry(it.Path)
	if !ok {
		return nil, fmt.Errorf("file missing")
	}
	if it.MediaType == "image/svg+xml" {
		return images.Rasterize(e.Data, box)
	}
	g, _, err := images.Decode(e.Data)
	return g, err
}

// convertContent handles one content image and returns how many of its uses were decorative.
func (s *stage) convertContent(it book.Item, refs []ref) int {
	g, err := s.decode(it, s.p.DecorationBox)
	if err != nil {
		s.report(it.Path, CodeUnreadable, err.Error())
		return 0
	}
	size := g.Bounds().Size()
	decorative := 0
	if stats := images.Measure(g); size.X <= blankSide || size.Y <= blankSide || stats.StdDev < blankStdDev {
		for _, r := range refs {
			if isImageRef(r) {
				detach(r.node)
				decorative++
			}
		}
	} else {
		uses := 0
		for _, r := range refs {
			if isImageRef(r) {
				uses++ // a link to the image shows nothing
			}
		}
		for _, r := range refs {
			if isImageRef(r) && s.simplify(r, size, uses) {
				decorative++
			}
		}
	}
	if !slices.ContainsFunc(refs, attached) {
		s.remove(it)
		return decorative
	}
	if it.MediaType == "image/svg+xml" && s.p.ImageBox != s.p.DecorationBox {
		if g, err = s.decode(it, s.p.ImageBox); err != nil {
			s.report(it.Path, CodeUnreadable, err.Error())
			return decorative
		}
	}
	res, err := images.ProcessGrey(g, s.p.ImageBox)
	if err != nil {
		s.report(it.Path, CodeUnreadable, err.Error())
		return decorative
	}
	newPath := s.replace(it, res.Fallback, res.FallbackType, refs)
	if slices.ContainsFunc(refs, func(r ref) bool { return attached(r) && isImageRef(r) }) {
		s.sidecars = append(s.sidecars, pxc.Sidecar{Href: newPath, Pixels: res.Pixels, Codec: pxc.Smallest})
	}
	return decorative
}

// simplify replaces a drop-cap image by its letter and a repeated ornament by a rule.
// It reports whether it did.
func (s *stage) simplify(r ref, size image.Point, uses int) bool {
	alt, _ := xhtml.Attr(r.node, "alt")
	alt = strings.TrimSpace(alt)
	if letter, n := utf8.DecodeRuneInString(alt); n == len(alt) && n > 0 && unicode.IsLetter(letter) &&
		size.Y <= dropCapHeight && continuesWord(r.node) {
		r.node.Parent.InsertBefore(&html.Node{Type: html.TextNode, Data: alt}, r.node)
		detach(r.node)
		return true
	}
	flat := size.X >= 4*size.Y || size.X*3 < s.p.Screen.X
	if uses >= 2 && flat && size.Y <= ornamentHeight && r.node.Data == "img" {
		if block := aloneInBlock(r.node); block != nil {
			hr := &html.Node{Type: html.ElementNode, Data: "hr"}
			block.Parent.InsertBefore(hr, block)
			detach(block)
			return true
		}
	}
	return false
}

// continuesWord reports whether the text right after n starts with a letter, as the rest of a
// word after a drop cap does.
func continuesWord(n *html.Node) bool {
	next := n.NextSibling
	if next == nil || next.Type != html.TextNode {
		return false
	}
	r, _ := utf8.DecodeRuneInString(next.Data)
	return unicode.IsLetter(r)
}

// aloneInBlock returns the nearest block around n when that block holds nothing but n and
// whitespace. Inline wrappers such as span or a in between are allowed.
func aloneInBlock(n *html.Node) *html.Node {
	block := n.Parent
	for block != nil && !isBlock(block.Data) {
		block = block.Parent
	}
	if block == nil || block.Data == "body" {
		return nil
	}
	if strings.TrimSpace(xhtml.TextContent(block)) != "" {
		return nil
	}
	for _, e := range xhtml.Elements(block) {
		if e != block && e != n && isBlock(e.Data) || e.Data == "img" && e != n {
			return nil
		}
	}
	return block
}

func isBlock(name string) bool {
	switch name {
	case "p", "div", "blockquote", "figure", "center", "li", "body", "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	}
	return false
}

// attached reports whether a reference is still in its document.
func attached(r ref) bool {
	for n := r.node; n != nil; n = n.Parent {
		if n.Data == "html" && n.Parent == nil {
			return true
		}
	}
	return false
}

func detach(n *html.Node) {
	if n.Parent != nil {
		n.Parent.RemoveChild(n)
	}
}
