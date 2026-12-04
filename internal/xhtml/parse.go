package xhtml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/unicode"
)

// ErrNoRoot reports a document without an html element.
var ErrNoRoot = errors.New("no html element")

// Parse reads a content document.
// A well-formed document is read as XML and keeps its exact structure. Anything else is read
// by the HTML5 parser, which repairs it the way a browser would; repaired is true then.
func Parse(data []byte) (doc Document, repaired bool, err error) {
	data, err = toUTF8(data)
	if err != nil {
		return Document{}, false, err
	}
	if wellFormed(data) {
		doc, err = parseXML(data)
		return doc, false, err
	}
	doc, err = parseHTML(data)
	return doc, true, err
}

// utf16Label matches the encoding name in the declaration of a UTF-16 document.
var utf16Label = regexp.MustCompile(`(?i)utf-?16(le|be)?`)

var encodingDecl = regexp.MustCompile(`^\s*<\?xml[^>]*encoding\s*=\s*["']([^"']+)["']`)

// utf16 returns the encoding of a UTF-16 document, found from its byte order mark or from the
// first character, which is a "<" in an XML document. It returns nil for any other document.
func utf16(data []byte) encoding.Encoding {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}), bytes.HasPrefix(data, []byte{'<', 0}):
		return unicode.UTF16(unicode.LittleEndian, unicode.UseBOM)
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}), bytes.HasPrefix(data, []byte{0, '<'}):
		return unicode.UTF16(unicode.BigEndian, unicode.UseBOM)
	}
	return nil
}

// toUTF8 converts a UTF-16 document, or one whose XML declaration names another encoding.
func toUTF8(data []byte) ([]byte, error) {
	if enc := utf16(data); enc != nil {
		out, err := enc.NewDecoder().Bytes(data)
		if err != nil {
			return nil, fmt.Errorf("encoding UTF-16: %w", err)
		}
		// The declaration still names UTF-16. The writer replaces it.
		return encodingDecl.ReplaceAllFunc(out, func(d []byte) []byte {
			return utf16Label.ReplaceAll(d, []byte("UTF-8"))
		}), nil
	}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	m := encodingDecl.FindSubmatch(data)
	if m == nil {
		return data, nil
	}
	label := strings.ToLower(string(m[1]))
	if label == "utf-8" || label == "utf8" || label == "us-ascii" {
		return data, nil
	}
	r, err := charset.NewReaderLabel(label, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("encoding %q: %w", label, err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	// The declaration still names the old encoding. The writer replaces it.
	return encodingDecl.ReplaceAllFunc(out, func(d []byte) []byte {
		return bytes.Replace(d, m[1], []byte("UTF-8"), 1)
	}), nil
}

func wellFormed(data []byte) bool { return syntaxError(data) == nil }

// syntaxError returns the first well-formedness error of data, or nil.
func syntaxError(data []byte) error {
	d := newDecoder(data)
	for {
		_, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// problem describes why data is not well-formed, with the line where the XML parser stopped.
func problem(data []byte) string {
	data, err := toUTF8(data)
	if err == nil {
		err = syntaxError(data)
	}
	var se *xml.SyntaxError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &se):
		return fmt.Sprintf("line %d: %s", se.Line, se.Msg)
	}
	return err.Error()
}

func newDecoder(data []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(string, io.Reader) (io.Reader, error) {
		return nil, errors.New("not UTF-8")
	}
	return d
}

// parseXML builds the tree from raw tokens, so prefixes and namespace declarations stay as written.
// The document was checked to be well-formed before.
func parseXML(data []byte) (Document, error) {
	d := newDecoder(data)
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	root := &html.Node{Type: html.DocumentNode}
	cur := root
	var doc Document
	for {
		tok, err := d.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Document{}, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &html.Node{Type: html.ElementNode, Data: rawName(t.Name)}
			n.DataAtom = atom.Lookup([]byte(n.Data))
			for _, a := range t.Attr {
				n.Attr = append(n.Attr, html.Attribute{Key: rawName(a.Name), Val: a.Value})
			}
			n.Namespace = foreignNamespace(cur, n)
			cur.AppendChild(n)
			cur = n
		case xml.EndElement:
			cur = cur.Parent
		case xml.CharData:
			if cur != root {
				cur.AppendChild(&html.Node{Type: html.TextNode, Data: string(t)})
			}
		case xml.Directive:
			if s := string(t); strings.HasPrefix(strings.ToUpper(s), "DOCTYPE") {
				doc.Doctype = strings.TrimSpace(s[len("DOCTYPE"):])
			}
		}
	}
	return withRoot(doc, root)
}

func rawName(n xml.Name) string {
	if n.Space != "" {
		return n.Space + ":" + n.Local
	}
	return n.Local
}

// foreignNamespace marks svg and math subtrees the way the HTML parser does.
func foreignNamespace(parent, n *html.Node) string {
	switch {
	case parent.Namespace != "":
		return parent.Namespace
	case n.Data == "svg" || n.Data == "svg:svg":
		return "svg"
	case n.Data == "math" || n.Data == "m:math" || n.Data == "mml:math":
		return "math"
	}
	return ""
}

func parseHTML(data []byte) (Document, error) {
	root, err := html.Parse(bytes.NewReader(closeSelfClosed(data)))
	if err != nil {
		return Document{}, err
	}
	var doc Document
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.DoctypeNode {
			doc.Doctype = doctypeString(c)
		}
	}
	return withRoot(doc, root)
}

// closeSelfClosed turns <a/> into <a></a> for every element that is not void.
// HTML5 ignores the slash and would leave the element open until its parent ends.
func closeSelfClosed(data []byte) []byte {
	z := html.NewTokenizer(bytes.NewReader(data))
	var out bytes.Buffer
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return out.Bytes()
		}
		raw := z.Raw()
		if tt != html.SelfClosingTagToken {
			out.Write(raw)
			continue
		}
		name, _ := z.TagName()
		if voidElements[string(name)] {
			out.Write(raw)
			continue
		}
		// The slash before > is dropped; the tag then opens the element.
		i := bytes.LastIndexByte(raw, '/')
		out.Write(raw[:i])
		out.WriteString(">")
		out.WriteString("</" + string(name) + ">")
	}
}

func doctypeString(n *html.Node) string {
	s := n.Data
	var public, system string
	for _, a := range n.Attr {
		switch a.Key {
		case "public":
			public = a.Val
		case "system":
			system = a.Val
		}
	}
	switch {
	case public != "":
		s += ` PUBLIC "` + public + `" "` + system + `"`
	case system != "":
		s += ` SYSTEM "` + system + `"`
	}
	return s
}

func withRoot(doc Document, root *html.Node) (Document, error) {
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && (c.Data == "html" || strings.HasSuffix(c.Data, ":html")) {
			root.RemoveChild(c)
			doc.Root = c
			return doc, nil
		}
	}
	return Document{}, ErrNoRoot
}

// voidElements never have content and are written self-closed.
var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true,
	"input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true,
}
