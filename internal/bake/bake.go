// Package bake turns the publisher's CSS into markup that CrossInk renders without it, then
// deletes every publisher stylesheet and links one small generated stylesheet instead.
package bake

import (
	"bytes"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/css"
	"github.com/benweidig/tilepress/internal/finding"
	"github.com/benweidig/tilepress/internal/xhtml"
)

// Stylesheet is the generated stylesheet. CrossInk reads every property in it.
const Stylesheet = `.center { text-align: center }
.right { text-align: right }
.sc { font-variant: small-caps }
.small { font-size: 0.85em }
.pre { white-space: pre-wrap }
.nolist { list-style-type: none }
blockquote { margin-left: 1.5em; margin-right: 1.5em }
`

// StylesheetName is the file name of the generated stylesheet, next to the package document.
const StylesheetName = "tilepress.css"

// Classes the stage writes. Every other class attribute is removed.
const (
	classCenter = "center"
	classRight  = "right"
	classSC     = "sc"
	classSmall  = "small"
	classPre    = "pre"
	classNoList = "nolist"
)

// Thresholds of the SPEC.
const (
	// quoteIndent is the left indent in em from which a block of text becomes a blockquote.
	quoteIndent = 1.5
	// keepQuoteIndent is the least indent an existing blockquote needs to stay one.
	keepQuoteIndent = 1.0
	// sceneBreakMargin is the top margin in em from which a block starts a new scene.
	sceneBreakMargin = 2.0
	// headingSize is the font size relative to the body from which a short block is a heading.
	headingSize = 1.2
	// headingText is the longest text in characters that a promoted heading may have.
	headingText = 80
	// smallSize is the font size relative to the body below which text gets the small class.
	smallSize = 0.9
)

// Finding codes of this stage.
const (
	CodeHeadings = "headings-promoted"
	CodeCSS      = "css-lost"
)

// doc is one content document during the run.
type doc struct {
	path   string
	isNav  bool
	d      xhtml.Document
	styles map[*html.Node]css.Style
	body   *html.Node
	base   float64 // font size of most of the book's text, in root em
}

// candidate is a block that looks like a heading.
type candidate struct {
	n    *html.Node
	size float64
}

// Apply bakes and strips the CSS of every content document.
func Apply(b book.Book) (book.Book, []finding.Finding, error) {
	if baked(b) {
		return b, nil, nil
	}
	var findings []finding.Finding
	var docs []*doc
	sizes := map[float64]int{}
	styleBlocks := 0
	for _, it := range b.Package.Manifest {
		if it.MediaType != "application/xhtml+xml" {
			continue
		}
		e, ok := b.Entry(it.Path)
		if !ok {
			continue
		}
		parsed, _, err := xhtml.Parse(e.Data)
		if err != nil {
			continue // the XHTML stage reported it
		}
		for _, n := range xhtml.Elements(parsed.Root) {
			if n.Data == "style" {
				styleBlocks++
			}
		}
		d := &doc{path: it.Path, isNav: slices.Contains(it.Properties, "nav"), d: parsed}
		d.styles = css.Compute(parsed.Root, sheets(b, it.Path, parsed.Root))
		d.body = find(parsed.Root, "body")
		if d.body == nil {
			continue
		}
		d.countSizes(d.body, sizes)
		docs = append(docs, d)
	}
	if f, ok := losses(b, styleBlocks); ok {
		findings = append(findings, f)
	}
	base := commonSize(sizes)
	var candidates []candidate
	existing := map[int]float64{} // heading level to the largest size it has in the book
	for _, d := range docs {
		d.base = base
		d.headingSizes(existing)
		candidates = append(candidates, d.bake()...)
	}
	if n := promote(candidates, existing); n > 0 {
		findings = append(findings, finding.Finding{Code: CodeHeadings, Message: fmt.Sprintf("%d headings promoted from large text", n)})
	}

	cssPath := uniquePath(b, path.Join(path.Dir(b.Package.Path), StylesheetName))
	for _, d := range docs {
		xhtml.Rename(d.d, d.isNav)
		linkStylesheet(d.d.Root, book.RelativeHref(d.path, cssPath))
		e, _ := b.Entry(d.path)
		e.Data = xhtml.Write(d.d)
		b = b.WithEntry(e)
	}
	b, err := replaceStylesheets(b, cssPath)
	return b, findings, err
}

// sheets returns the author stylesheets of a document in cascade order: linked files and style
// elements as they appear.
func sheets(b book.Book, docPath string, root *html.Node) []css.Sheet {
	var out []css.Sheet
	for _, n := range xhtml.Elements(root) {
		switch n.Data {
		case "link":
			rel, _ := xhtml.Attr(n, "rel")
			href, _ := xhtml.Attr(n, "href")
			fields := strings.Fields(strings.ToLower(rel))
			if !slices.Contains(fields, "stylesheet") || slices.Contains(fields, "alternate") || href == "" {
				continue
			}
			p := book.ResolveHref(docPath, href)
			if e, ok := b.Entry(p); ok {
				out = append(out, css.Parse(string(e.Data), importer(b, p)))
			}
		case "style":
			if t, _ := xhtml.Attr(n, "type"); t == "" || strings.EqualFold(t, "text/css") {
				out = append(out, css.Parse(xhtml.TextContent(n), importer(b, docPath)))
			}
		}
	}
	return out
}

// importer resolves @import relative to the file at base.
func importer(b book.Book, base string) css.Importer {
	return func(href string) (string, css.Importer, bool) {
		p := book.ResolveHref(base, href)
		e, ok := b.Entry(p)
		if !ok {
			return "", nil, false
		}
		return string(e.Data), importer(b, p), true
	}
}

// bake changes one document and returns its heading candidates.
func (d *doc) bake() []candidate {
	d.removeHidden(d.body)
	d.inline(d.body, markup{})
	classes := map[*html.Node][]string{}
	d.classes(d.body, inherited{}, classes)
	cands := d.blocks()
	d.spacers()
	d.strip(classes)
	return cands
}

// countSizes adds the characters of every text to the count of its font size.
func (d *doc) countSizes(n *html.Node, sizes map[float64]int) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			if s, ok := d.style(n); ok {
				sizes[math.Round(s.FontSize*100)/100] += len(strings.TrimSpace(c.Data))
			}
		case html.ElementNode:
			d.countSizes(c, sizes)
		}
	}
}

// commonSize returns the font size of most of the text: the size of normal paragraphs.
func commonSize(sizes map[float64]int) float64 {
	best, count := 1.0, -1
	for s, c := range sizes {
		if c > count || c == count && s < best {
			best, count = s, c
		}
	}
	return best
}

func find(root *html.Node, name string) *html.Node {
	for _, n := range xhtml.Elements(root) {
		if n.Data == name {
			return n
		}
	}
	return nil
}

func (d *doc) style(n *html.Node) (css.Style, bool) {
	s, ok := d.styles[n]
	return s, ok
}

// removeHidden deletes elements with display: none or visibility: hidden.
func (d *doc) removeHidden(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.ElementNode {
			if s, ok := d.style(c); ok && (s.Display == "none" || s.Hidden) {
				n.RemoveChild(c)
			} else {
				d.removeHidden(c)
			}
		}
		c = next
	}
}

func isBlock(s css.Style) bool {
	return s.Display != "inline" && s.Display != "inline-block" && s.Display != "contents"
}

// losses reports what CrossInk would lose from the publisher CSS if it read the book as it is.
func losses(b book.Book, styleBlocks int) (finding.Finding, bool) {
	var total css.Losses
	large := 0
	for _, it := range b.Package.Manifest {
		if it.MediaType != "text/css" {
			continue
		}
		if e, ok := b.Entry(it.Path); ok {
			l := css.CrossInkLosses(string(e.Data))
			total.Nested += l.Nested
			total.Selectors += l.Selectors
			if l.TooLarge {
				large++
			}
		}
	}
	var parts []string
	for _, p := range []struct {
		n           int
		one, plural string
	}{
		{styleBlocks, "style block", "style blocks"},
		{total.Nested, "rule inside @media or @supports", "rules inside @media or @supports"},
		{total.Selectors, "selector it cannot read", "selectors it cannot read"},
		{large, "stylesheet over its limits", "stylesheets over its limits"},
	} {
		switch {
		case p.n == 1:
			parts = append(parts, "1 "+p.one)
		case p.n > 1:
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.plural))
		}
	}
	if len(parts) == 0 {
		return finding.Finding{}, false
	}
	return finding.Finding{Code: CodeCSS, Message: "CrossInk would lose " + strings.Join(parts, ", ") +
		"; the formatting is baked into the markup"}, true
}

// baked reports whether the only stylesheet of b is the one this version writes. The markup of
// such a book carries its formatting already, and baking it again would change it.
func baked(b book.Book) bool {
	n, own := 0, false
	for _, it := range b.Package.Manifest {
		if it.MediaType != "text/css" {
			continue
		}
		n++
		e, ok := b.Entry(it.Path)
		own = ok && path.Base(it.Path) == StylesheetName && bytes.HasPrefix(e.Data, []byte(Stylesheet))
	}
	return n == 1 && own
}

// uniquePath returns p, or p with a number before the extension when p is taken. A stylesheet of
// the book does not count as taken, because replaceStylesheets removes it.
func uniquePath(b book.Book, p string) string {
	ext := path.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		if _, taken := b.Entry(p); !taken || slices.ContainsFunc(b.Package.Manifest, func(it book.Item) bool {
			return it.MediaType == "text/css" && it.Path == p
		}) {
			return p
		}
		p = fmt.Sprintf("%s-%d%s", stem, i, ext)
	}
}

// headingSizes records the largest font size of every heading level the document uses.
func (d *doc) headingSizes(out map[int]float64) {
	for _, n := range xhtml.Elements(d.body) {
		if level := slices.Index(headings, n.Data) + 1; level > 0 {
			if s, ok := d.style(n); ok && d.base > 0 {
				out[level] = max(out[level], s.FontSize/d.base)
			}
		}
	}
}

// promote renames heading candidates book-wide. A candidate ranks below every existing heading
// level that is larger than it, and among the candidates in that range by size: the largest
// gets the next level, the next size one more, down to h6. It returns the number of promotions.
func promote(cands []candidate, existing map[int]float64) int {
	round := func(s float64) float64 { return math.Round(s*20) / 20 }
	for _, c := range cands {
		above, ceiling := 0, math.Inf(1)
		for level, size := range existing {
			if round(size) > round(c.size) {
				above = max(above, level)
			}
		}
		for _, size := range existing {
			if round(size) > round(c.size) {
				ceiling = min(ceiling, round(size))
			}
		}
		var larger []float64
		for _, o := range cands {
			r := round(o.size)
			if r > round(c.size) && r < ceiling && !slices.Contains(larger, r) {
				larger = append(larger, r)
			}
		}
		c.n.Data = fmt.Sprintf("h%d", min(6, above+1+len(larger)))
		c.n.DataAtom = 0
	}
	return len(cands)
}

// linkStylesheet adds the generated stylesheet to the head.
func linkStylesheet(root *html.Node, href string) {
	head := find(root, "head")
	if head == nil {
		head = &html.Node{Type: html.ElementNode, Data: "head"}
		root.InsertBefore(head, root.FirstChild)
	}
	link := &html.Node{Type: html.ElementNode, Data: "link"}
	xhtml.SetAttr(link, "rel", "stylesheet")
	xhtml.SetAttr(link, "type", "text/css")
	xhtml.SetAttr(link, "href", href)
	head.AppendChild(link)
}

// replaceStylesheets deletes every CSS file and adds the generated one.
func replaceStylesheets(b book.Book, cssPath string) (book.Book, error) {
	opf, ok := b.Entry(b.Package.Path)
	if !ok {
		return b, fmt.Errorf("package document %s missing", b.Package.Path)
	}
	edit := book.PackageEdit{Items: map[string]book.ItemEdit{}}
	removed := map[string]bool{}
	for _, it := range b.Package.Manifest {
		if it.MediaType == "text/css" {
			edit.Items[it.ID] = book.ItemEdit{Remove: true}
			removed[it.Path] = true
		}
	}
	id := "tilepress-css"
	for slices.ContainsFunc(b.Package.Manifest, func(it book.Item) bool { return it.ID == id && it.MediaType != "text/css" }) {
		id += "-x"
	}
	edit.Manifest = fmt.Sprintf("  <item id=\"%s\" href=\"%s\" media-type=\"text/css\"/>\n  ", id,
		html.EscapeString(book.RelativeHref(b.Package.Path, cssPath)))
	data, err := book.EditPackage(opf.Data, edit)
	if err != nil {
		return b, fmt.Errorf("edit package document: %w", err)
	}
	pkg, err := book.ParsePackage(opf.Name, data)
	if err != nil {
		return b, fmt.Errorf("edited package document: %w", err)
	}
	opf.Data = data
	b = b.WithEntry(opf)
	b.Package = pkg
	b.Entries = slices.DeleteFunc(slices.Clone(b.Entries), func(e book.Entry) bool { return removed[e.Name] })
	b = b.WithEntry(book.Entry{Name: cssPath, Data: []byte(Stylesheet), Modified: opf.Modified})
	return b, nil
}
