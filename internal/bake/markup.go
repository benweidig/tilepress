package bake

import (
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"

	"github.com/benweidig/tilepress/internal/css"
	"github.com/benweidig/tilepress/internal/xhtml"
)

// markup is the formatting that tags around a text already give it in CrossInk.
type markup struct {
	italic, bold, underline, strike, sup, sub bool
}

// feature is one formatting that a tag can carry.
type feature struct {
	tag  string
	tags []string // tags that CrossInk reads as this formatting
	want func(css.Style) bool
	has  func(*markup) *bool
}

var features = []feature{
	{"b", []string{"b", "strong"}, func(s css.Style) bool { return s.Bold }, func(m *markup) *bool { return &m.bold }},
	{"i", []string{"i", "em"}, func(s css.Style) bool { return s.Italic }, func(m *markup) *bool { return &m.italic }},
	{"u", []string{"u", "ins"}, func(s css.Style) bool { return s.Underline }, func(m *markup) *bool { return &m.underline }},
	{"s", []string{"s", "strike", "del"}, func(s css.Style) bool { return s.Strike }, func(m *markup) *bool { return &m.strike }},
	{"sup", []string{"sup"}, func(s css.Style) bool { return s.VAlign == "super" }, func(m *markup) *bool { return &m.sup }},
	{"sub", []string{"sub"}, func(s css.Style) bool { return s.VAlign == "sub" }, func(m *markup) *bool { return &m.sub }},
}

// headings carry bold in CrossInk.
var headings = []string{"h1", "h2", "h3", "h4", "h5", "h6"}

// inline wraps text in b, i, u, s, sup and sub where the CSS formats it and no tag does yet.
// A formatting tag whose CSS removes its formatting is unwrapped.
func (d *doc) inline(n *html.Node, have markup) {
	st, ok := d.style(n)
	if !ok {
		for _, c := range children(n) {
			d.inline(c, have)
		}
		return
	}
	if slices.Contains(codeTags, n.Data) && st.FontFamily != "" && !css.Monospace(st.FontFamily) {
		unwrapLater(n) // a publisher's display font, not code
	}
	var need []feature
	for _, f := range features {
		if slices.Contains(f.tags, n.Data) {
			if !f.want(st) && f.tag != "sup" && f.tag != "sub" {
				unwrapLater(n)
				continue
			}
			*f.has(&have) = true
		}
		if f.tag == "b" && slices.Contains(headings, n.Data) {
			have.bold = true
		}
		if f.want(st) && !*f.has(&have) {
			need = append(need, f)
		}
	}
	if len(need) == 0 {
		for _, c := range children(n) {
			d.inline(c, have)
		}
		return
	}
	inner := have
	for _, f := range need {
		*f.has(&inner) = true
	}
	// Only runs of inline content can be wrapped. Child blocks format themselves, and so does
	// a child whose CSS takes away bold or italic.
	var run []*html.Node
	flush := func() {
		if hasText(run) {
			w := wrap(run, need)
			for _, c := range children(w) {
				d.inline(c, inner)
			}
		} else {
			for _, c := range run {
				d.inline(c, have)
			}
		}
		run = nil
	}
	block := d.blockLike(n, st)
	for _, c := range children(n) {
		if cs, ok := d.style(c); ok && (block && d.blockLike(c, cs) || refuses(cs, need)) {
			flush()
			d.inline(c, have)
			continue
		}
		run = append(run, c)
	}
	flush()
}

// refuses reports whether an element's own style takes away bold or italic that need would
// add around it. Those two inherit, so a wrapper would give them back. The other features
// cannot be taken away by a child.
func refuses(st css.Style, need []feature) bool {
	return slices.ContainsFunc(need, func(f feature) bool { return (f.tag == "b" || f.tag == "i") && !f.want(st) })
}

// codeTags are the elements CrossInk and the fonts stage set in a monospace font.
var codeTags = []string{"code", "kbd", "samp"}

// blockLike reports a block, or an inline block that holds blocks. Neither can sit inside b or i.
func (d *doc) blockLike(n *html.Node, st css.Style) bool {
	return isBlock(st) || containsBlock(d, n)
}

// unwrapLater marks a formatting tag whose formatting the CSS removed. strip unwraps it.
func unwrapLater(n *html.Node) {
	xhtml.SetAttr(n, "data-tp-unwrap", "")
}

// wrap moves nodes, which are adjacent siblings, into nested new elements, one per feature.
// It returns the innermost wrapper.
func wrap(nodes []*html.Node, fs []feature) *html.Node {
	if len(nodes) == 0 {
		return nil
	}
	parent := nodes[0].Parent
	var outer, inner *html.Node
	for _, f := range fs {
		e := &html.Node{Type: html.ElementNode, Data: f.tag}
		if outer == nil {
			outer = e
		} else {
			inner.AppendChild(e)
		}
		inner = e
	}
	parent.InsertBefore(outer, nodes[0])
	for _, c := range nodes {
		parent.RemoveChild(c)
		inner.AppendChild(c)
	}
	return inner
}

func children(n *html.Node) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		out = append(out, c)
	}
	return out
}

func hasText(nodes []*html.Node) bool {
	for _, n := range nodes {
		if n.Type == html.TextNode && strings.TrimSpace(n.Data) != "" ||
			n.Type == html.ElementNode && (strings.TrimSpace(xhtml.TextContent(n)) != "" || n.Data == "img") {
			return true
		}
	}
	return false
}

// inherited is what generated classes on ancestors already give an element.
type inherited struct {
	align                 string
	smallCaps, small, pre bool
}

// classes decides the generated classes of every element.
func (d *doc) classes(n *html.Node, have inherited, out map[*html.Node][]string) {
	st, ok := d.style(n)
	if ok {
		add := func(c string) { out[n] = append(out[n], c) }
		if isBlock(st) && (st.Align == "center" || st.Align == "right") && st.Align != have.align {
			add(map[string]string{"center": classCenter, "right": classRight}[st.Align])
			have.align = st.Align
		}
		if st.SmallCaps && !have.smallCaps {
			add(classSC)
			have.smallCaps = true
		}
		if d.base > 0 && st.FontSize/d.base < smallSize && !have.small && n.Data != "sup" && n.Data != "sub" &&
			!slices.Contains(headings, n.Data) && hasText([]*html.Node{n}) {
			add(classSmall)
			have.small = true
		}
		if st.Pre && !have.pre {
			add(classPre)
			have.pre = true
		}
		if (n.Data == "ul" || n.Data == "ol") && st.ListNone {
			add(classNoList)
		}
	}
	for _, c := range children(n) {
		if c.Type == html.ElementNode {
			d.classes(c, have, out)
		}
	}
}

// blocks turns indented text into blockquotes, large top margins into scene breaks and
// display: block on inline elements into div. It returns the heading candidates.
func (d *doc) blocks() []candidate {
	var cands []candidate
	bodyText := len(strings.TrimSpace(xhtml.TextContent(d.body)))
	for _, n := range xhtml.Elements(d.body) {
		st, ok := d.style(n)
		if !ok || n == d.body || n.Parent == nil {
			continue
		}
		switch {
		case n.Data == "blockquote":
			if d.em(st.Indent()) < keepQuoteIndent || containsImage(n) || insideQuote(n) {
				n.Data = "div"
			}
		case n.Data == "dd" && containsImage(n):
			// Rename would make it a blockquote, whose inset would shrink the image.
			n.Data = "div"
		case quotable(n.Data) && d.em(st.Indent()) >= quoteIndent && st.Align != "center" && st.Align != "right" &&
			!containsImage(n) && !insideQuote(n) && hasText([]*html.Node{n}) && d.passage(n, bodyText):
			if !containsBlock(d, n) {
				wrapChildren(n, "div") // EPUB 2 allows no text directly in a blockquote
			}
			n.Data = "blockquote"
		case st.Display == "block" && inlineElements[n.Data] && phrasingOnly(n.Parent):
			// A div is not allowed here. Line breaks give the same lines.
			d.breakAround(n)
		case st.Display == "block" && inlineElements[n.Data]:
			if n.Data == "a" || formattingTag(n.Data) {
				// The tag carries a link or formatting, so it stays inside a new div.
				div := &html.Node{Type: html.ElementNode, Data: "div"}
				n.Parent.InsertBefore(div, n)
				n.Parent.RemoveChild(n)
				div.AppendChild(n)
			} else {
				n.Data = "div"
			}
		}
		n.DataAtom = 0
		if quotable(n.Data) && d.em(st.MarginTop) >= sceneBreakMargin && st.FontSize/d.base < headingSize && d.followsText(n) {
			n.Parent.InsertBefore(&html.Node{Type: html.ElementNode, Data: "hr"}, n)
		}
		if c, ok := d.headingCandidate(n, st); ok {
			cands = append(cands, c)
		}
	}
	return cands
}

// em converts a length in root em into em of the book's common text size, which CrossInk
// shows at its own font size.
func (d *doc) em(v float64) float64 {
	if d.base <= 0 {
		return v
	}
	return v / d.base
}

// formattingTag reports a tag that CrossInk shows as bold, italic, underlined, struck through
// or in its monospace font.
func formattingTag(name string) bool {
	return slices.ContainsFunc(features, func(f feature) bool { return slices.Contains(f.tags, name) }) ||
		slices.Contains(codeTags, name) || name == "tt"
}

// phrasingOnly reports an element whose content may only be text and inline elements.
func phrasingOnly(n *html.Node) bool {
	switch n.Data {
	case "p", "h1", "h2", "h3", "h4", "h5", "h6", "pre", "dt", "caption", "label", "legend", "summary":
		return true
	}
	return inlineElements[n.Data] || n.Data == "sup" || n.Data == "sub"
}

// breakAround puts a line break before n when content precedes it, and after n when content
// other than another such line follows it.
func (d *doc) breakAround(n *html.Node) {
	if contentSibling(n, func(c *html.Node) *html.Node { return c.PrevSibling }) != nil {
		n.Parent.InsertBefore(&html.Node{Type: html.ElementNode, Data: "br"}, n)
	}
	next := contentSibling(n, func(c *html.Node) *html.Node { return c.NextSibling })
	if next == nil {
		return
	}
	if st, ok := d.style(next); ok && st.Display == "block" && inlineElements[next.Data] {
		return // the next line breaks before itself
	}
	n.Parent.InsertBefore(&html.Node{Type: html.ElementNode, Data: "br"}, n.NextSibling)
}

// contentSibling returns the nearest sibling in the direction of step that is an element or
// text other than white space.
func contentSibling(n *html.Node, step func(*html.Node) *html.Node) *html.Node {
	for c := step(n); c != nil; c = step(c) {
		if c.Type == html.ElementNode || c.Type == html.TextNode && strings.TrimSpace(c.Data) != "" {
			return c
		}
	}
	return nil
}

// wrapChildren moves the children of n into a new element called name.
func wrapChildren(n *html.Node, name string) {
	w := &html.Node{Type: html.ElementNode, Data: name}
	for c := n.FirstChild; c != nil; c = n.FirstChild {
		n.RemoveChild(c)
		w.AppendChild(c)
	}
	n.AppendChild(w)
}

// quotable elements become a blockquote when indented. Lists, tables and figures are indented
// by their nature and stay what they are.
func quotable(name string) bool {
	return name == "p" || name == "div" || name == "section" || name == "article" || name == "aside"
}

var inlineElements = map[string]bool{
	"span": true, "a": true, "em": true, "i": true, "b": true, "strong": true, "small": true, "cite": true,
	"code": true, "tt": true, "u": true, "s": true, "q": true, "abbr": true, "dfn": true, "var": true, "big": true,
}

// passage reports whether an indented block is a quote or a poem rather than a wrapper around a
// whole chapter: a block with child blocks may hold no heading and at most a quarter of the text.
func (d *doc) passage(n *html.Node, bodyText int) bool {
	if !containsBlock(d, n) {
		return true
	}
	if slices.ContainsFunc(xhtml.Elements(n), func(e *html.Node) bool { return slices.Contains(headings, e.Data) }) {
		return false
	}
	return len(strings.TrimSpace(xhtml.TextContent(n)))*4 <= bodyText
}

func insideQuote(n *html.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Data == "blockquote" {
			return true
		}
	}
	return false
}

func containsImage(n *html.Node) bool {
	return slices.ContainsFunc(xhtml.Elements(n), func(e *html.Node) bool { return e.Data == "img" || e.Data == "svg" })
}

func containsBlock(d *doc, n *html.Node) bool {
	for _, e := range xhtml.Elements(n) {
		if s, ok := d.style(e); ok && e != n && isBlock(s) {
			return true
		}
	}
	return false
}

// followsText reports whether the previous sibling element is a block of text other than a
// heading, so that a gap before n separates two runs of text.
func (d *doc) followsText(n *html.Node) bool {
	prev := n.PrevSibling
	for prev != nil && prev.Type != html.ElementNode {
		if strings.TrimSpace(prev.Data) != "" {
			return false
		}
		prev = prev.PrevSibling
	}
	if prev == nil || prev.Data == "hr" || slices.Contains(headings, prev.Data) {
		return false
	}
	ps, ok := d.style(prev)
	if !ok || !isBlock(ps) || ps.FontSize/d.base >= headingSize {
		return false
	}
	return strings.TrimSpace(xhtml.TextContent(prev)) != ""
}

// headingCandidate reports a short block of large text that is no heading yet.
func (d *doc) headingCandidate(n *html.Node, st css.Style) (candidate, bool) {
	if n.Data != "p" && n.Data != "div" || d.base <= 0 || st.FontSize/d.base < headingSize {
		return candidate{}, false
	}
	if containsImage(n) || containsBlock(d, n) || insideHeading(n) {
		return candidate{}, false
	}
	text := strings.Join(strings.Fields(xhtml.TextContent(n)), " ")
	if text == "" || utf8.RuneCountInString(text) > headingText {
		return candidate{}, false
	}
	return candidate{n, st.FontSize / d.base}, true
}

func insideHeading(n *html.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if slices.Contains(headings, p.Data) {
			return true
		}
	}
	return false
}

// spacers replaces empty inline elements that take up width through CSS by a space.
func (d *doc) spacers() {
	for _, n := range xhtml.Elements(d.body) {
		st, ok := d.style(n)
		if !ok || n.FirstChild != nil || n.Parent == nil || isBlock(st) || n.Data == "img" || n.Data == "br" {
			continue
		}
		if st.Width+st.MarginLeft+st.MarginRight+st.PaddingLeft+st.PaddingRight > 0 {
			n.Parent.InsertBefore(&html.Node{Type: html.TextNode, Data: " "}, n)
		}
	}
}

// strip removes all publisher styling and sets the generated classes.
func (d *doc) strip(classes map[*html.Node][]string) {
	for _, n := range xhtml.Elements(d.d.Root) {
		if n.Parent == nil {
			continue
		}
		switch n.Data {
		case "style":
			n.Parent.RemoveChild(n)
			continue
		case "link":
			rel, _ := xhtml.Attr(n, "rel")
			if slices.Contains(strings.Fields(strings.ToLower(rel)), "stylesheet") {
				n.Parent.RemoveChild(n)
				continue
			}
		}
		if n.Namespace != "" {
			continue
		}
		n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool {
			return a.Namespace == "" && (a.Key == "style" || a.Key == "class" || presentational[a.Key] ||
				strings.HasPrefix(a.Key, "data-") && !validDataName(a.Key) && a.Key != "data-tp-unwrap")
		})
		if c := classes[n]; len(c) > 0 {
			xhtml.SetAttr(n, "class", strings.Join(c, " "))
		}
	}
	for _, n := range xhtml.Elements(d.d.Root) {
		_, marked := xhtml.Attr(n, "data-tp-unwrap")
		label := d.isNav && n.Parent != nil && n.Parent.Data == "li" // a nav entry without a link
		if n.Parent != nil && (marked || n.Data == "span" && len(n.Attr) == 0 && !label) {
			unwrap(n)
		}
	}
}

// presentational attributes are HTML's styling without CSS. They go with the CSS.
var presentational = map[string]bool{
	"align": true, "valign": true, "bgcolor": true, "border": true, "cellpadding": true, "cellspacing": true,
	"color": true, "face": true, "hspace": true, "vspace": true, "nowrap": true, "background": true,
}

// validDataName reports a custom data attribute name that HTML accepts: lower case after data-.
func validDataName(k string) bool {
	rest := strings.TrimPrefix(k, "data-")
	return rest != "" && rest == strings.ToLower(rest) && !strings.ContainsAny(rest, ":")
}

func unwrap(n *html.Node) {
	for c := n.FirstChild; c != nil; c = n.FirstChild {
		n.RemoveChild(c)
		n.Parent.InsertBefore(c, n)
	}
	n.Parent.RemoveChild(n)
}
