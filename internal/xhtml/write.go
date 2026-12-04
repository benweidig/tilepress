package xhtml

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
)

// Write serializes a document as well-formed XHTML in UTF-8.
//
// Entities are written as characters, except the five XML ones. Void elements and empty SVG or
// MathML elements are self-closed. Attributes with an invalid name or an undeclared prefix are
// dropped, and the epub and xlink namespaces are declared where they are used.
func Write(doc Document) []byte {
	declareNamespaces(doc.Root)
	var w bytes.Buffer
	w.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	if doc.Doctype != "" {
		w.WriteString("<!DOCTYPE " + doc.Doctype + ">\n")
	}
	writeNode(&w, doc.Root, declaredPrefixes(doc.Root))
	w.WriteString("\n")
	return w.Bytes()
}

// declareNamespaces adds the namespace declarations that the HTML parser does not keep.
func declareNamespaces(root *html.Node) {
	if _, ok := attr(root, "xmlns"); !ok {
		setAttr(root, "xmlns", nsXHTML)
	}
	for _, n := range elements(root) {
		if n.Namespace == "svg" && (n.Parent == nil || n.Parent.Namespace != "svg") {
			if _, ok := attr(n, "xmlns"); !ok && !strings.Contains(n.Data, ":") {
				setAttr(n, "xmlns", nsSVG)
			}
		}
		if n.Namespace == "math" && (n.Parent == nil || n.Parent.Namespace != "math") {
			if _, ok := attr(n, "xmlns"); !ok && !strings.Contains(n.Data, ":") {
				setAttr(n, "xmlns", nsMath)
			}
		}
		for _, a := range n.Attr {
			switch prefix(qualified(a)) {
			case "epub":
				if _, ok := attr(root, "xmlns:epub"); !ok {
					setAttr(root, "xmlns:epub", nsEPUB)
				}
			case "xlink":
				if _, ok := attr(root, "xmlns:xlink"); !ok {
					setAttr(root, "xmlns:xlink", nsXLink)
				}
			}
		}
	}
}

// declaredPrefixes collects every prefix declared anywhere in the document.
// Declarations are taken as document-wide, which holds for content documents in practice.
func declaredPrefixes(root *html.Node) map[string]bool {
	p := map[string]bool{"xml": true, "xmlns": true}
	for _, n := range elements(root) {
		for _, a := range n.Attr {
			if k := qualified(a); strings.HasPrefix(k, "xmlns:") {
				p[strings.TrimPrefix(k, "xmlns:")] = true
			}
		}
	}
	return p
}

func prefix(name string) string {
	if i := strings.IndexByte(name, ':'); i > 0 {
		return name[:i]
	}
	return ""
}

func writeNode(w *bytes.Buffer, n *html.Node, prefixes map[string]bool) {
	switch n.Type {
	case html.TextNode:
		escape(w, n.Data, false)
	case html.ElementNode:
		if !validName(n.Data) {
			// Only the HTML parser yields such names. The content is kept.
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				writeNode(w, c, prefixes)
			}
			return
		}
		w.WriteString("<" + n.Data)
		seen := map[string]bool{}
		for _, a := range n.Attr {
			k := qualified(a)
			if seen[k] || !validName(k) || prefix(k) != "" && !prefixes[prefix(k)] {
				continue
			}
			seen[k] = true
			w.WriteString(" " + k + `="`)
			escape(w, a.Val, true)
			w.WriteString(`"`)
		}
		if n.FirstChild == nil && (voidElements[n.Data] || n.Namespace != "") {
			w.WriteString("/>")
			return
		}
		w.WriteString(">")
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			writeNode(w, c, prefixes)
		}
		w.WriteString("</" + n.Data + ">")
	}
}

// escape writes s with the XML special characters escaped and invalid XML characters removed.
func escape(w *bytes.Buffer, s string, attribute bool) {
	for _, r := range s {
		switch {
		case r == '&':
			w.WriteString("&amp;")
		case r == '<':
			w.WriteString("&lt;")
		case r == '>':
			w.WriteString("&gt;")
		case r == '"' && attribute:
			w.WriteString("&quot;")
		case attribute && (r == '\n' || r == '\t' || r == '\r'):
			// A literal line break in an attribute value is normalised to a space by XML parsers.
			w.WriteString(map[rune]string{'\n': "&#10;", '\t': "&#9;", '\r': "&#13;"}[r])
		case r == '\r':
			w.WriteString("&#13;")
		case validChar(r):
			w.WriteRune(r)
		}
	}
}

func validChar(r rune) bool {
	return r == '\t' || r == '\n' || r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD ||
		r >= 0x10000 && r <= 0x10FFFF
}

// validName reports whether s is an XML name with at most one colon, not at either end.
func validName(s string) bool {
	if s == "" || strings.Count(s, ":") > 1 || s[0] == ':' || s[len(s)-1] == ':' {
		return false
	}
	for i, r := range s {
		letter := r == '_' || r == ':' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= 0xC0 && r != 0xD7 && r != 0xF7
		if i == 0 && !letter {
			return false
		}
		if !letter && r != '-' && r != '.' && !(r >= '0' && r <= '9') && r != 0xB7 {
			return false
		}
	}
	return true
}
