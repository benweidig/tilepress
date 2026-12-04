package imagestage

import (
	"encoding/xml"
	"fmt"
	"html"
	"path"
	"regexp"
	"slices"
	"strings"

	nethtml "golang.org/x/net/html"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/finding"
	"github.com/benweidig/tilepress/internal/images"
	"github.com/benweidig/tilepress/internal/pxc"
	"github.com/benweidig/tilepress/internal/xhtml"
)

// editItem changes the pending edit of a manifest item.
func (s *stage) editItem(id string, f func(*book.ItemEdit)) {
	e := s.edit.Items[id]
	f(&e)
	s.edit.Items[id] = e
}

func (s *stage) remove(it book.Item) {
	s.removed[it.Path] = true
	s.editItem(it.ID, func(e *book.ItemEdit) { e.Remove = true })
}

// replace stores new image data for an item. A changed format renames the file and rewrites
// the manifest and every reference. It returns the container path of the image.
func (s *stage) replace(it book.Item, data []byte, mediaType string, refs []ref) string {
	old, _ := s.b.Entry(it.Path)
	newPath := it.Path
	if !matchesType(it.Path, mediaType) {
		newPath = s.uniquePath(strings.TrimSuffix(it.Path, path.Ext(it.Path)), extension(mediaType))
		s.removed[it.Path] = true
		s.editItem(it.ID, func(e *book.ItemEdit) {
			e.Href = book.RelativeHref(s.b.Package.Path, newPath)
			e.MediaType = mediaType
		})
		for _, r := range refs {
			if attached(r) {
				xhtml.SetAttr(r.node, r.key, book.RelativeHref(r.doc, newPath))
			}
		}
	} else if it.MediaType != mediaType {
		s.editItem(it.ID, func(e *book.ItemEdit) { e.MediaType = mediaType })
	}
	s.b = s.b.WithEntry(book.Entry{Name: newPath, Data: data, Modified: old.Modified})
	return newPath
}

func matchesType(name, mediaType string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".jpe":
		return mediaType == "image/jpeg"
	case ".png":
		return mediaType == "image/png"
	}
	return false
}

func extension(mediaType string) string {
	if mediaType == "image/png" {
		return ".png"
	}
	return ".jpg"
}

// uniquePath returns stem+ext, or a variant of it that names no existing entry.
func (s *stage) uniquePath(stem, ext string) string {
	p := stem + ext
	for i := 2; ; i++ {
		if _, taken := s.b.Entry(p); !taken {
			return p
		}
		p = fmt.Sprintf("%s-%d%s", stem, i, ext)
	}
}

// replaceInlineSVG turns every top-level svg of a document into an img.
// An svg that only wraps one image points the img at that image. An svg that holds images among
// other shapes becomes those images and its text, because the renderer draws no <image>.
// Any other svg is rasterised.
// The document's manifest item loses its svg property.
func (s *stage) replaceInlineSVG(docPath string) {
	doc := s.docs[docPath]
	for _, n := range xhtml.Elements(doc.Root) {
		if n.Namespace != "svg" || n.Parent == nil || n.Parent.Namespace == "svg" || !attachedNode(n) {
			continue
		}
		s.dropSVGProperty(docPath)
		title := svgTitle(n)
		img := &nethtml.Node{Type: nethtml.ElementNode, Data: "img"}
		if href, ok := wrappedImage(n); ok {
			xhtml.SetAttr(img, "src", href)
			xhtml.SetAttr(img, "alt", title)
		} else if hrefs := svgImages(n); len(hrefs) > 0 {
			for _, href := range hrefs {
				e := &nethtml.Node{Type: nethtml.ElementNode, Data: "img"}
				xhtml.SetAttr(e, "src", href)
				xhtml.SetAttr(e, "alt", title)
				n.Parent.InsertBefore(e, n)
			}
			if text := svgText(n); text != "" {
				n.Parent.InsertBefore(&nethtml.Node{Type: nethtml.ElementNode, Data: "br"}, n)
				n.Parent.InsertBefore(&nethtml.Node{Type: nethtml.TextNode, Data: text}, n)
			}
			img = nil
			s.report(docPath, CodeSVG, "inline SVG with images kept as its images and text; shapes dropped")
		} else if src, ok := s.rasterizeInline(docPath, n); ok {
			xhtml.SetAttr(img, "src", src)
			xhtml.SetAttr(img, "alt", title)
			s.report(docPath, CodeSVG, "inline SVG rasterised")
		} else {
			img = nil
			if title != "" {
				n.Parent.InsertBefore(&nethtml.Node{Type: nethtml.TextNode, Data: title}, n)
			}
			s.report(docPath, CodeSVG, "inline SVG could not be rasterised; replaced by its title")
		}
		if img != nil {
			n.Parent.InsertBefore(img, n)
		}
		detach(n)
	}
}

func (s *stage) dropSVGProperty(docPath string) {
	for _, it := range s.b.Package.Manifest {
		if it.Path == docPath && slices.Contains(it.Properties, "svg") {
			s.editItem(it.ID, func(e *book.ItemEdit) {
				if !slices.Contains(e.RemoveProperties, "svg") {
					e.RemoveProperties = append(e.RemoveProperties, "svg")
				}
			})
		}
	}
}

func attachedNode(n *nethtml.Node) bool { return attached(ref{node: n}) }

// wrappedImage returns the href of the single image an svg consists of.
func wrappedImage(svg *nethtml.Node) (string, bool) {
	href, images := "", 0
	for _, e := range xhtml.Elements(svg) {
		switch e.Data {
		case "image":
			images++
			href = imageHref(e)
		case "path", "rect", "circle", "ellipse", "line", "polyline", "polygon", "text", "use":
			return "", false
		}
	}
	return href, images == 1 && href != ""
}

// imageHref returns the href of an svg image element.
func imageHref(e *nethtml.Node) string {
	if v, ok := xhtml.Attr(e, "xlink:href"); ok {
		return v
	}
	v, _ := xhtml.Attr(e, "href")
	return v
}

// svgImages returns the hrefs of the image elements of an svg, in document order.
func svgImages(svg *nethtml.Node) []string {
	var hrefs []string
	for _, e := range xhtml.Elements(svg) {
		if e.Data == "image" {
			if href := imageHref(e); href != "" {
				hrefs = append(hrefs, href)
			}
		}
	}
	return hrefs
}

// svgText returns the text of the text elements of an svg, joined by spaces.
func svgText(svg *nethtml.Node) string {
	var parts []string
	for _, e := range xhtml.Elements(svg) {
		if e.Data == "text" {
			if t := strings.Join(strings.Fields(xhtml.TextContent(e)), " "); t != "" {
				parts = append(parts, t)
			}
		}
	}
	return strings.Join(parts, " ")
}

func svgTitle(svg *nethtml.Node) string {
	for _, e := range xhtml.Elements(svg) {
		if e.Data == "title" {
			return strings.Join(strings.Fields(xhtml.TextContent(e)), " ")
		}
	}
	return ""
}

// rasterizeInline renders an inline svg into a new image file next to the document and returns
// the href to it.
func (s *stage) rasterizeInline(docPath string, svg *nethtml.Node) (string, bool) {
	g, err := images.Rasterize(xhtml.Fragment(svg), s.p.ImageBox)
	if err != nil {
		return "", false
	}
	res, err := images.ProcessGrey(g, s.p.ImageBox)
	if err != nil {
		return "", false
	}
	s.added++
	id := fmt.Sprintf("tilepress-svg-%d", s.added)
	p := s.uniquePath(path.Join(path.Dir(docPath), id), extension(res.FallbackType))
	s.b = s.b.WithEntry(book.Entry{Name: p, Data: res.Fallback})
	fmt.Fprintf(&s.manifest, "    <item id=\"%s\" href=\"%s\" media-type=\"%s\"/>\n",
		id, html.EscapeString(book.RelativeHref(s.b.Package.Path, p)), res.FallbackType)
	s.sidecars = append(s.sidecars, pxc.Sidecar{Href: p, Pixels: res.Pixels, Codec: pxc.Smallest})
	return book.RelativeHref(docPath, p), true
}

// cover finds the cover image, declares it the way CrossInk and EPUB readers look for it, and
// returns its manifest ID. It returns "" when the book has no recognisable cover.
func (s *stage) cover(opf []byte) string {
	byID := map[string]book.Item{}
	for _, it := range s.b.Package.Manifest {
		byID[it.ID] = it
	}
	metaID := metaCover(opf)
	id := ""
	switch {
	case isImage(byID[metaID].MediaType):
		id = metaID
	default:
		for _, it := range s.b.Package.Manifest {
			if slices.Contains(it.Properties, "cover-image") && isImage(it.MediaType) {
				id = it.ID
				break
			}
		}
	}
	guessed := false
	if id == "" {
		id, guessed = s.guessCover(), true
	}
	if id == "" {
		s.report("", CodeNoCover, "no cover image found")
		return ""
	}
	var added []string
	if metaID != id {
		if metaID == "" {
			s.edit.Metadata += fmt.Sprintf("  <meta name=\"cover\" content=\"%s\"/>\n  ", html.EscapeString(id))
			added = append(added, `meta name="cover"`)
		}
	}
	if strings.HasPrefix(s.b.Package.Version, "3") && !slices.Contains(byID[id].Properties, "cover-image") {
		s.editItem(id, func(e *book.ItemEdit) { e.AddProperty = "cover-image" })
		added = append(added, `properties="cover-image"`)
	}
	if guessed || len(added) > 0 {
		msg := "cover " + byID[id].Path
		if guessed {
			msg += " guessed"
		}
		if len(added) > 0 {
			msg += "; added " + strings.Join(added, " and ")
		}
		s.report("", CodeCover, msg)
	}
	return id
}

// metaCover returns the content of <meta name="cover">.
func metaCover(opf []byte) string {
	var pkg struct {
		Meta []struct {
			Name    string `xml:"name,attr"`
			Content string `xml:"content,attr"`
		} `xml:"metadata>meta"`
	}
	if xml.Unmarshal(opf, &pkg) != nil {
		return ""
	}
	for _, m := range pkg.Meta {
		if m.Name == "cover" {
			return m.Content
		}
	}
	return ""
}

// guessCover picks the only image of a first spine page without text, or else an image whose
// ID or file name has the word cover.
func (s *stage) guessCover() string {
	if id := s.coverPageImage(); id != "" {
		return id
	}
	for _, it := range s.b.Package.Manifest {
		if isImage(it.MediaType) && (isCoverName(it.ID) || isCoverName(path.Base(it.Path))) {
			return it.ID
		}
	}
	return ""
}

var (
	// coverName matches cover as a word, also as coverimage or cover1.
	coverName = regexp.MustCompile(`(?i)(^|[^a-z])cover(image|img|page|art|[0-9])*($|[^a-z])`)
	// backCover matches the back cover, which is no cover image.
	backCover = regexp.MustCompile(`(?i)back[^a-z]?cover`)
)

func isCoverName(name string) bool {
	return coverName.MatchString(name) && !backCover.MatchString(name)
}

// coverPageImage returns the only image of a first spine page without text.
func (s *stage) coverPageImage() string {
	if len(s.b.Package.Spine) == 0 {
		return ""
	}
	var first book.Item
	for _, it := range s.b.Package.Manifest {
		if it.ID == s.b.Package.Spine[0].IDRef {
			first = it
		}
	}
	doc, ok := s.docs[first.Path]
	if !ok {
		return ""
	}
	var body *nethtml.Node
	for _, n := range xhtml.Elements(doc.Root) {
		if n.Data == "body" {
			body = n
		}
	}
	if body == nil || len([]rune(strings.Join(strings.Fields(xhtml.TextContent(body)), ""))) > coverPageText {
		return ""
	}
	var srcs []string
	for _, n := range xhtml.Elements(body) {
		if src, ok := xhtml.Attr(n, "src"); ok && n.Data == "img" {
			srcs = append(srcs, src)
		}
	}
	if len(srcs) != 1 {
		return ""
	}
	p := book.ResolveHref(first.Path, srcs[0])
	for _, it := range s.b.Package.Manifest {
		if it.Path == p && isImage(it.MediaType) {
			return it.ID
		}
	}
	return ""
}

// coverPageText is the most text a page may have to count as a cover page.
const coverPageText = 20

// convertCover writes the cover as an undithered greyscale JPEG that fits the cover box.
func (s *stage) convertCover(it book.Item, refs []ref) {
	g, err := s.decode(it, s.p.CoverBox)
	if err != nil {
		s.report(it.Path, CodeUnreadable, err.Error())
		return
	}
	data, err := images.CoverGrey(g, s.p.CoverBox)
	if err != nil {
		s.report(it.Path, CodeUnreadable, err.Error())
		return
	}
	s.replace(it, data, "image/jpeg", refs)
}

// dropStaleSVGProperties removes the svg property from documents that no longer hold SVG or
// point at an SVG file, for example after their SVG images became PNG.
func (s *stage) dropStaleSVGProperties() {
	svgFiles := map[string]bool{}
	for _, it := range s.b.Package.Manifest {
		if it.MediaType == "image/svg+xml" && !s.removed[it.Path] && !s.edit.Items[it.ID].Remove && s.edit.Items[it.ID].MediaType == "" {
			svgFiles[it.Path] = true
		}
	}
	for _, d := range s.order {
		uses := false
		for _, n := range xhtml.Elements(s.docs[d].Root) {
			if n.Namespace == "svg" {
				uses = true
				break
			}
			for _, key := range []string{"src", "href", "xlink:href", "data"} {
				if v, ok := xhtml.Attr(n, key); ok && svgFiles[book.ResolveHref(d, v)] {
					uses = true
				}
			}
		}
		if !uses {
			s.dropSVGProperty(d)
		}
	}
}

// stripImageSizes removes what would lay an image out at another size than its own.
func (s *stage) stripImageSizes() {
	for _, d := range s.order {
		for _, n := range xhtml.Elements(s.docs[d].Root) {
			if n.Data == "img" {
				for _, k := range []string{"width", "height", "style"} {
					xhtml.RemoveAttr(n, k)
				}
			}
		}
	}
}

func (s *stage) finish(opf book.Entry) (book.Book, []finding.Finding, error) {
	s.dropStaleSVGProperties()
	b := s.b
	for _, d := range s.order {
		e, _ := b.Entry(d)
		e.Data = xhtml.Write(s.docs[d])
		b = b.WithEntry(e)
	}
	s.edit.Manifest = s.manifest.String()
	data, err := book.EditPackage(opf.Data, s.edit)
	if err != nil {
		return s.b, s.findings, fmt.Errorf("edit package document: %w", err)
	}
	opf.Data = data
	b = b.WithEntry(opf)
	b.Entries = slices.DeleteFunc(slices.Clone(b.Entries), func(e book.Entry) bool { return s.removed[e.Name] })
	if b.Package, err = book.ParsePackage(opf.Name, data); err != nil {
		return s.b, s.findings, fmt.Errorf("edited package document: %w", err)
	}
	// CrossInk takes at most 256 sidecars. The largest images gain the most from them.
	slices.SortStableFunc(s.sidecars, func(x, y pxc.Sidecar) int {
		return y.Pixels.Width*y.Pixels.Height - x.Pixels.Width*x.Pixels.Height
	})
	b, skipped, err := pxc.Attach(b, pxc.Target{Device: s.p.Name, Width: s.p.ImageBox.X, Height: s.p.ImageBox.Y}, s.sidecars)
	if err != nil {
		return s.b, s.findings, err
	}
	s.reportSkipped(skipped)
	return b, s.findings, nil
}

// reportSkipped reports left-out sidecars, one finding per reason. Those images use the fallback.
func (s *stage) reportSkipped(skipped []pxc.Skipped) {
	var reasons []string
	count := map[string]int{}
	for _, sk := range skipped {
		if count[sk.Reason] == 0 {
			reasons = append(reasons, sk.Reason)
		}
		count[sk.Reason]++
	}
	for _, r := range reasons {
		s.report("", CodeSidecarLimit, fmt.Sprintf("%d images without sidecar (%s); they show the fallback", count[r], r))
	}
}
