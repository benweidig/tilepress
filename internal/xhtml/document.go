// Package xhtml reads content documents tolerantly, cleans them for CrossInk and writes them as
// well-formed XHTML that a strict XML parser such as expat accepts.
package xhtml

import "golang.org/x/net/html"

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
