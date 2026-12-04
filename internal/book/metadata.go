package book

import (
	"bytes"
	"encoding/xml"
	"html"
	"io"
	"strings"
)

// MetaElement is one child element of the package metadata.
type MetaElement struct {
	// Prefix is the namespace prefix as written, e.g. "dc".
	Prefix string
	// Name is the local name, e.g. "creator".
	Name  string
	Attrs []xml.Attr
	// Text is the character data of the element, with entities decoded.
	Text string

	start, end int64 // byte span of the element in the package document
}

// Attr returns the value of the attribute with the given local name, whatever its prefix.
func (m MetaElement) Attr(local string) string {
	for _, a := range m.Attrs {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// MetaEdit changes one metadata element. Empty fields keep the current value.
type MetaEdit struct {
	// Name is the new local name. The prefix stays.
	Name string
	// Text replaces the character data. Child elements are dropped.
	Text   string
	Remove bool
}

// Metadata returns the child elements of the metadata element in document order.
func Metadata(data []byte) ([]MetaElement, error) {
	els, _, err := scanMetadata(data)
	return els, err
}

// EditMetadata changes the metadata elements at the indices of Metadata. Appended is raw XML,
// written as the last child of the metadata element. Everything else stays byte for byte.
func EditMetadata(data []byte, edits map[int]MetaEdit, appended string) ([]byte, error) {
	els, closing, err := scanMetadata(data)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	last := int64(0)
	for i, el := range els {
		e, ok := edits[i]
		if !ok {
			continue
		}
		out.Write(data[last:el.start])
		last = el.end
		if e.Remove {
			removeLine(&out)
			continue
		}
		out.WriteString(metaElement(el, e))
	}
	if appended != "" && closing >= 0 {
		at := closing
		if i := bytes.LastIndexByte(data[:closing], '\n'); i >= int(last) && len(bytes.TrimLeft(data[i+1:closing], " \t")) == 0 {
			at = int64(i) // before the line break of the closing tag
		}
		indent := " "
		if len(els) > 0 {
			indent = indentation(data[:els[len(els)-1].start])
		}
		out.Write(data[last:at])
		out.WriteString(indent + appended)
		last = at
	}
	out.Write(data[last:])
	return out.Bytes(), nil
}

// metaElement writes el with the edit applied.
func metaElement(el MetaElement, e MetaEdit) string {
	name := el.Name
	if e.Name != "" {
		name = e.Name
	}
	if el.Prefix != "" {
		name = el.Prefix + ":" + name
	}
	text := el.Text
	if e.Text != "" {
		text = e.Text
	}
	var b strings.Builder
	b.WriteString("<" + name)
	for _, a := range el.Attrs {
		b.WriteString(" " + rawName(a.Name) + `="` + html.EscapeString(a.Value) + `"`)
	}
	if text == "" {
		b.WriteString("/>")
		return b.String()
	}
	b.WriteString(">" + html.EscapeString(text) + "</" + name + ">")
	return b.String()
}

// scanMetadata finds the children of the metadata element and the offset of its closing tag, or
// -1 when there is none.
func scanMetadata(data []byte) ([]MetaElement, int64, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	var els []MetaElement
	depth := 0 // 1 inside metadata, 2 inside one of its children
	for {
		start := d.InputOffset()
		tok, err := d.RawToken()
		if err == io.EOF {
			return els, -1, nil
		}
		if err != nil {
			return nil, -1, err
		}
		end := d.InputOffset()
		switch t := tok.(type) {
		case xml.StartElement:
			// A self-closed tag counts like any other: the decoder reports its end element next.
			switch {
			case depth == 0 && t.Name.Local == "metadata":
				depth = 1
			case depth == 1:
				els = append(els, MetaElement{Prefix: t.Name.Space, Name: t.Name.Local, Attrs: t.Attr, start: start, end: end})
				depth++
			case depth > 1:
				depth++
			}
		case xml.EndElement:
			switch {
			case depth == 1 && t.Name.Local == "metadata":
				return els, start, nil
			case depth == 2:
				els[len(els)-1].end = end
				depth--
			case depth > 2:
				depth--
			}
		case xml.CharData:
			if depth >= 2 {
				els[len(els)-1].Text += string(t)
			}
		}
	}
}
