// Package xhtml reads content documents tolerantly, cleans them for CrossInk and writes them as
// well-formed XHTML that a strict XML parser such as expat accepts.
package xhtml

import (
	"bytes"
	"slices"

	"golang.org/x/net/html"
)

// Document is a parsed content document.
type Document struct {
	// Doctype is the inside of the DOCTYPE declaration, e.g. "html". Empty means none.
	Doctype string
	// Root is the html element.
	Root *html.Node
}

// Namespaces used in content documents.
const (
	nsXHTML = "http://www.w3.org/1999/xhtml"
	nsSVG   = "http://www.w3.org/2000/svg"
	nsMath  = "http://www.w3.org/1998/Math/MathML"
	nsEPUB  = "http://www.idpf.org/2007/ops"
	nsXLink = "http://www.w3.org/1999/xlink"
)

// attr returns the value of an attribute by its qualified name.
func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if qualified(a) == key {
			return a.Val, true
		}
	}
	return "", false
}

func setAttr(n *html.Node, key, val string) {
	for i, a := range n.Attr {
		if qualified(a) == key {
			n.Attr[i].Val = val
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: key, Val: val})
}

// qualified returns the attribute name as written in XML, with its prefix.
// The HTML parser keeps the prefix of xlink and xml attributes in Namespace.
func qualified(a html.Attribute) string {
	if a.Namespace != "" {
		return a.Namespace + ":" + a.Key
	}
	return a.Key
}

// elements returns every element below n in document order, n included.
func elements(n *html.Node) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			out = append(out, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out
}

// unwrap replaces n by its children.
func unwrap(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		n.RemoveChild(c)
		n.Parent.InsertBefore(c, n)
		c = next
	}
	n.Parent.RemoveChild(n)
}

// textContent concatenates all text below n.
func textContent(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var s string
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		s += textContent(c)
	}
	return s
}

// Attr returns the value of an attribute by its qualified name, e.g. "xlink:href".
func Attr(n *html.Node, key string) (string, bool) { return attr(n, key) }

// SetAttr sets an attribute by its qualified name.
func SetAttr(n *html.Node, key, val string) { setAttr(n, key, val) }

// RemoveAttr removes an attribute by its qualified name.
func RemoveAttr(n *html.Node, key string) {
	n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool { return qualified(a) == key })
}

// Elements returns every element below n in document order, n included.
func Elements(n *html.Node) []*html.Node { return elements(n) }

// TextContent concatenates all text below n.
func TextContent(n *html.Node) string { return textContent(n) }

// Fragment writes an element and its content as a standalone XML document.
// It is used to hand an inline SVG to a rasteriser.
func Fragment(n *html.Node) []byte {
	var w bytes.Buffer
	if _, ok := attr(n, "xmlns"); !ok && n.Namespace == "svg" {
		defer func(a []html.Attribute) { n.Attr = a }(n.Attr)
		n.Attr = append(append([]html.Attribute(nil), n.Attr...), html.Attribute{Key: "xmlns", Val: nsSVG})
	}
	prefixes := declaredPrefixes(n)
	prefixes["xlink"] = true
	if _, ok := attr(n, "xmlns:xlink"); !ok {
		defer func(a []html.Attribute) { n.Attr = a }(n.Attr)
		n.Attr = append(append([]html.Attribute(nil), n.Attr...), html.Attribute{Key: "xmlns:xlink", Val: nsXLink})
	}
	writeNode(&w, n, prefixes)
	return w.Bytes()
}
