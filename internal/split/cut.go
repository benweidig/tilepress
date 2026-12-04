package split

import (
	"slices"

	"golang.org/x/net/html"

	"github.com/benweidig/tilepress/internal/xhtml"
)

// Sizes of the SPEC, in bytes of serialized XHTML.
const (
	// splitAbove is the document size above which a document is split.
	splitAbove = 32 * 1024
	// naturalUpTo is the part size up to which a split waits for a heading or a scene break.
	naturalUpTo = 48 * 1024
	// minTail is the least text after a cut. A smaller rest stays with the part before it.
	minTail = 4 * 1024
)

// containers are blocks whose children may start a new part.
var containers = []string{"body", "div", "section", "article", "main"}

// headings start a new part where possible.
var headings = []string{"h1", "h2", "h3", "h4", "h5", "h6"}

// node is one node of the body in document order.
type node struct {
	n *html.Node
	// start is the estimated size of the serialized document before the node.
	start int
	// index is the position in document order. end is the index after the last descendant.
	index, end int
}

// tree numbers the nodes below body in document order.
type tree struct {
	nodes []node
	pos   map[*html.Node]int
	size  int
}

func number(body *html.Node) *tree {
	t := &tree{pos: map[*html.Node]int{}}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		i := len(t.nodes)
		t.pos[n] = i
		t.nodes = append(t.nodes, node{n: n, start: t.size, index: i})
		t.size += ownSize(n)
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode {
			t.size += len(n.Data) + 3 // the end tag
		}
		t.nodes[i].end = len(t.nodes)
	}
	walk(body)
	return t
}

// scale corrects the estimated offsets to a document of size bytes. The estimate leaves out the
// head, escapes and namespace declarations.
func (t *tree) scale(size int) {
	if t.size == 0 {
		return
	}
	f := float64(size) / float64(t.size)
	for i := range t.nodes {
		t.nodes[i].start = int(float64(t.nodes[i].start) * f)
	}
	t.size = size
}

// ownSize estimates the bytes a node writes before its children.
func ownSize(n *html.Node) int {
	switch n.Type {
	case html.TextNode:
		return len(n.Data)
	case html.ElementNode:
		s := len(n.Data) + 2
		for _, a := range n.Attr {
			s += len(a.Key) + len(a.Val) + 4
		}
		return s
	}
	return 0
}

// candidate is a block before which a part may start.
type candidate struct {
	n       *html.Node
	natural bool
}

// candidates lists the blocks that may start a part, in document order. A first child is left
// out, because a cut before its parent is the same cut.
func candidates(body *html.Node) []candidate {
	var out []candidate
	var walk func(*html.Node)
	walk = func(parent *html.Node) {
		first := true
		for c := parent.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				if c.Type == html.TextNode && !blank(c.Data) {
					first = false
				}
				continue
			}
			if !first {
				out = append(out, candidate{n: c, natural: natural(c)})
			}
			first = false
			if slices.Contains(containers, c.Data) {
				walk(c)
			}
		}
	}
	walk(body)
	return out
}

// natural reports whether a part would start well before n: at a heading, a scene break, or a
// block that opens with a heading.
func natural(n *html.Node) bool {
	for n != nil {
		if slices.Contains(headings, n.Data) || n.Data == "hr" || n.Data == "header" {
			return true
		}
		if !slices.Contains(containers, n.Data) {
			return false
		}
		n = firstElement(n)
	}
	return false
}

func firstElement(n *html.Node) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			return c
		}
		if c.Type == html.TextNode && !blank(c.Data) {
			return nil
		}
	}
	return nil
}

func blank(s string) bool {
	for _, r := range s {
		if r != ' ' && r != '\t' && r != '\n' && r != '\r' {
			return false
		}
	}
	return true
}

// cuts chooses where parts start. Each result is the document-order index of a node.
//
// A part ends before the first heading or scene break after splitAbove. Without one it ends at the
// last block boundary that keeps it within naturalUpTo, or at the first one after when there is
// none. That holds for the end of the document too.
func cuts(t *tree, cands []candidate) []int {
	var out []int
	start := 0
	last := -1 // the latest boundary that keeps the current part within naturalUpTo
	for _, c := range cands {
		nd := t.nodes[t.pos[c.n]]
		part := nd.start - start
		if t.size-nd.start < minTail {
			break
		}
		switch {
		case part >= splitAbove && part <= naturalUpTo && c.natural:
			out, start, last = append(out, nd.index), nd.start, -1
			continue
		case part > naturalUpTo:
			cut := nd
			if last >= 0 {
				cut = t.nodes[last]
			}
			out, start, last = append(out, cut.index), cut.start, -1
			if part = nd.start - start; part <= 0 {
				continue
			}
			if part > naturalUpTo { // a single block longer than a part
				out, start = append(out, nd.index), nd.start
				continue
			}
		}
		if part >= splitAbove/2 {
			last = nd.index
		}
	}
	// The rest is too long, but no boundary lies beyond naturalUpTo: end the part at the last one.
	if t.size-start > naturalUpTo && last >= 0 {
		out = append(out, t.nodes[last].index)
	}
	return out
}

// parts copies the document once per range between cuts. Every part keeps the head. An element
// that spans a cut is copied into each part it reaches, but keeps its id only in the part where
// it starts.
func parts(doc xhtml.Document, body *html.Node, t *tree, cutAt []int) []xhtml.Document {
	bounds := append(append([]int{0}, cutAt...), len(t.nodes))
	var out []xhtml.Document
	for i := range len(bounds) - 1 {
		lo, hi := bounds[i], bounds[i+1]
		root := shallow(doc.Root)
		for c := doc.Root.FirstChild; c != nil; c = c.NextSibling {
			if c == body {
				root.AppendChild(t.copyRange(body, lo, hi))
			} else {
				root.AppendChild(deep(c))
			}
		}
		out = append(out, xhtml.Document{Doctype: doc.Doctype, Root: root})
	}
	return out
}

// copyRange copies n with the descendants whose index lies in [lo, hi).
func (t *tree) copyRange(n *html.Node, lo, hi int) *html.Node {
	nd := t.nodes[t.pos[n]]
	c := shallow(n)
	if nd.index < lo {
		c.Attr = slices.DeleteFunc(c.Attr, func(a html.Attribute) bool { return a.Namespace == "" && a.Key == "id" })
	}
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		kd := t.nodes[t.pos[k]]
		if kd.end <= lo || kd.index >= hi {
			continue
		}
		c.AppendChild(t.copyRange(k, lo, hi))
	}
	return c
}

func shallow(n *html.Node) *html.Node {
	return &html.Node{Type: n.Type, DataAtom: n.DataAtom, Data: n.Data, Namespace: n.Namespace, Attr: slices.Clone(n.Attr)}
}

func deep(n *html.Node) *html.Node {
	c := shallow(n)
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		c.AppendChild(deep(k))
	}
	return c
}
