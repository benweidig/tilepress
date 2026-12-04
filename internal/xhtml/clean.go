package xhtml

import (
	"strings"

	"golang.org/x/net/html"
)

// Change counts what Clean did to a document.
type Change struct {
	Scripts, Comments, EmptySpans, KoboSpans, MathML int
}

// blockRenames maps elements that CrossInk does not treat as blocks to a block it knows.
var blockRenames = map[string]string{
	"section": "div", "article": "div", "header": "div", "footer": "div", "nav": "div",
	"aside": "div", "main": "div", "address": "div", "figcaption": "div", "dl": "div",
	"dd": "blockquote",
}

// PreClass marks a former pre element. The generated stylesheet keeps its whitespace.
const PreClass = "pre"

// Clean removes what CrossInk cannot use. Renames are left to Rename, so that the CSS stage can
// still match the publisher's selectors against the original element names.
func Clean(doc Document) Change {
	var c Change
	c.Comments = removeComments(doc.Root)
	clean(doc.Root, &c)
	return c
}

// Rename turns elements that CrossInk does not treat as blocks into ones it does, and tt into
// code. In the navigation document nothing is renamed, because EPUB requires its nav element.
// It returns the number of renamed elements.
func Rename(doc Document, isNav bool) int {
	if isNav {
		return 0
	}
	count := 0
	for _, n := range elements(doc.Root) {
		if n.Namespace != "" {
			continue
		}
		switch {
		case n.Data == "pre":
			n.Data = "div"
			addClass(n, PreClass)
		case n.Data == "tt":
			n.Data = "code"
		case n.Data == "dt":
			// A term becomes a bold paragraph.
			n.Data = "p"
			b := &html.Node{Type: html.ElementNode, Data: "b"}
			for ch := n.FirstChild; ch != nil; ch = n.FirstChild {
				n.RemoveChild(ch)
				b.AppendChild(ch)
			}
			n.AppendChild(b)
		case blockRenames[n.Data] != "":
			n.Data = blockRenames[n.Data]
		default:
			continue
		}
		n.DataAtom = 0
		count++
	}
	return count
}

// clean handles the children of n before n itself, so an unwrapped or emptied child is final
// when its parent is looked at.
func clean(n *html.Node, c *Change) {
	for ch := n.FirstChild; ch != nil; {
		next := ch.NextSibling
		if ch.Type == html.ElementNode {
			clean(ch, c)
		}
		ch = next
	}
	if n.Parent == nil {
		return
	}
	switch {
	case n.Data == "script" && n.Namespace == "":
		n.Parent.RemoveChild(n)
		c.Scripts++
	case n.Namespace == "math" && n.Parent.Namespace != "math":
		replaceMath(n)
		c.MathML++
	case n.Namespace != "":
	case n.Data == "span" && hasClass(n, "koboSpan"):
		unwrap(n)
		c.KoboSpans++
	case n.Data == "div" && isKoboWrapper(n):
		unwrap(n)
	case n.Data == "span" && n.FirstChild == nil && bare(n):
		n.Parent.RemoveChild(n)
		c.EmptySpans++
	}
}

func removeComments(n *html.Node) int {
	count := 0
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.CommentNode {
			n.RemoveChild(c)
			count++
		} else {
			count += removeComments(c)
		}
		c = next
	}
	return count
}

// replaceMath replaces a MathML formula with its alternative text, its TeX annotation, or its
// text content. A display formula becomes a block.
func replaceMath(n *html.Node) {
	text, ok := attr(n, "alttext")
	if !ok {
		for _, e := range elements(n) {
			if enc, _ := attr(e, "encoding"); localName(e.Data) == "annotation" && enc == "application/x-tex" {
				text, ok = textContent(e), true
				break
			}
		}
	}
	if !ok {
		text = strings.Join(strings.Fields(textContent(n)), " ")
	}
	repl := &html.Node{Type: html.TextNode, Data: text}
	if d, _ := attr(n, "display"); d == "block" {
		div := &html.Node{Type: html.ElementNode, Data: "div"}
		div.AppendChild(repl)
		repl = div
	}
	n.Parent.InsertBefore(repl, n)
	n.Parent.RemoveChild(n)
}

func localName(s string) string {
	if i := strings.IndexByte(s, ':'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// isKoboWrapper reports the page wrappers that Kobo adds to a KEPUB.
func isKoboWrapper(n *html.Node) bool {
	id, _ := attr(n, "id")
	return id == "book-columns" || id == "book-inner"
}

// bare reports an element without id, class or style. An empty span with a class can be a
// spacer whose width comes from CSS, so it is left to the CSS stage.
func bare(n *html.Node) bool {
	for _, k := range []string{"id", "class", "style"} {
		if _, ok := attr(n, k); ok {
			return false
		}
	}
	return true
}

func hasClass(n *html.Node, class string) bool {
	v, _ := attr(n, "class")
	for _, c := range strings.Fields(v) {
		if c == class {
			return true
		}
	}
	return false
}

func addClass(n *html.Node, class string) {
	if hasClass(n, class) {
		return
	}
	v, _ := attr(n, "class")
	setAttr(n, "class", strings.TrimSpace(v+" "+class))
}
