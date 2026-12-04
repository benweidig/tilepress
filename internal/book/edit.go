package book

import (
	"bytes"
	"encoding/xml"
	"html"
	"io"
	"net/url"
	"path"
	"slices"
	"strings"
)

// ItemEdit changes one manifest item. Empty fields keep the current value.
type ItemEdit struct {
	Href      string
	MediaType string
	// AddProperty is appended to the properties attribute unless it is already there.
	AddProperty string
	// RemoveProperties are taken out of the properties attribute. An empty attribute is dropped.
	RemoveProperties []string
	Remove           bool
}

// PackageEdit is a set of changes to a package document.
type PackageEdit struct {
	// Items maps manifest item IDs to their changes.
	Items map[string]ItemEdit
	// Metadata is raw XML appended at the end of the metadata element.
	Metadata string
	// Manifest is raw XML appended at the end of the manifest element.
	Manifest string
	// Spine maps itemref idrefs to their changes.
	Spine map[string]SpineEdit
	// GuideHref rewrites the href of every guide reference. Nil keeps them.
	GuideHref func(href string) string
}

// SpineEdit changes one spine itemref.
type SpineEdit struct {
	Remove bool
	// After are idrefs inserted after the itemref, with the same linear attribute.
	After []string
}

// EditPackage applies edits to a package document. Everything not edited stays byte for byte.
func EditPackage(data []byte, edit PackageEdit) ([]byte, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	var out bytes.Buffer
	last := int64(0) // data before this offset is copied
	removing := 0    // depth inside a removed item
	after := ""      // itemrefs written at the end of the current itemref
	for {
		start := d.InputOffset()
		tok, err := d.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		end := d.InputOffset()
		switch t := tok.(type) {
		case xml.StartElement:
			if removing > 0 {
				removing++
				continue
			}
			selfClosed := bytes.HasSuffix(data[start:end], []byte("/>"))
			switch t.Name.Local {
			case "itemref":
				se, ok := edit.Spine[attrValue(t.Attr, "idref")]
				if !ok {
					continue
				}
				if !se.Remove {
					after = spineItems(se.After, attrValue(t.Attr, "linear"), indentation(data[:start]))
					continue
				}
				out.Write(data[last:start])
				last = end
				removeLine(&out)
				removing = 1
				continue
			case "reference":
				href := attrValue(t.Attr, "href")
				if edit.GuideHref == nil || href == "" || edit.GuideHref(href) == href {
					continue
				}
				out.Write(data[last:start])
				last = end
				out.WriteString(startTag(t, ItemEdit{Href: edit.GuideHref(href)}, selfClosed))
				continue
			}
			id := attrValue(t.Attr, "id")
			e, ok := edit.Items[id]
			if t.Name.Local != "item" || id == "" || !ok {
				continue
			}
			out.Write(data[last:start])
			last = end
			if e.Remove {
				removeLine(&out)
				// A self-closed item ends at once; the decoder reports its end element next.
				removing = 1
				continue
			}
			out.WriteString(startTag(t, e, selfClosed))
		case xml.EndElement:
			if removing > 0 {
				removing--
				last = end
				continue
			}
			if t.Name.Local == "itemref" && after != "" {
				out.Write(data[last:end])
				out.WriteString(after)
				last, after = end, ""
				continue
			}
			appended := map[string]string{"metadata": edit.Metadata, "manifest": edit.Manifest}[t.Name.Local]
			if appended != "" {
				out.Write(data[last:start])
				out.WriteString(appended)
				last = start
			}
		}
	}
	out.Write(data[last:])
	return out.Bytes(), nil
}

// removeLine drops the indentation and line break written before a removed element.
func removeLine(out *bytes.Buffer) {
	trimmed := bytes.TrimRight(out.Bytes(), " \t")
	if bytes.HasSuffix(trimmed, []byte("\n")) {
		out.Truncate(len(trimmed) - 1)
	}
}

// indentation returns the line break and white space before the element that starts after data.
func indentation(data []byte) string {
	i := bytes.LastIndexByte(data, '\n')
	if i < 0 || len(bytes.TrimLeft(data[i+1:], " \t")) > 0 {
		return " "
	}
	return string(data[i:])
}

// spineItems writes itemrefs, each after indent.
func spineItems(idrefs []string, linear, indent string) string {
	var b strings.Builder
	for _, id := range idrefs {
		b.WriteString(indent + `<itemref idref="` + html.EscapeString(id) + `"`)
		if linear != "" {
			b.WriteString(` linear="` + html.EscapeString(linear) + `"`)
		}
		b.WriteString("/>")
	}
	return b.String()
}

func attrValue(attrs []xml.Attr, local string) string {
	for _, a := range attrs {
		if a.Name.Space == "" && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func startTag(t xml.StartElement, e ItemEdit, selfClosed bool) string {
	var b strings.Builder
	b.WriteString("<" + rawName(t.Name))
	hasProps := false
	for _, a := range t.Attr {
		v := a.Value
		if a.Name.Space == "" {
			switch a.Name.Local {
			case "href":
				if e.Href != "" {
					v = e.Href
				}
			case "media-type":
				if e.MediaType != "" {
					v = e.MediaType
				}
			case "properties":
				hasProps = true
				props := slices.DeleteFunc(strings.Fields(v), func(p string) bool { return slices.Contains(e.RemoveProperties, p) })
				if e.AddProperty != "" && !slices.Contains(props, e.AddProperty) {
					props = append(props, e.AddProperty)
				}
				if len(props) == 0 {
					continue
				}
				v = strings.Join(props, " ")
			}
		}
		b.WriteString(" " + rawName(a.Name) + `="` + html.EscapeString(v) + `"`)
	}
	if !hasProps && e.AddProperty != "" {
		b.WriteString(` properties="` + html.EscapeString(e.AddProperty) + `"`)
	}
	if selfClosed {
		b.WriteString("/>")
	} else {
		b.WriteString(">")
	}
	return b.String()
}

func rawName(n xml.Name) string {
	if n.Space != "" {
		return n.Space + ":" + n.Local
	}
	return n.Local
}

// RelativeHref returns the href that leads from the document at from to the container path to.
// Each segment is percent-escaped.
func RelativeHref(from, to string) string {
	fromDir := strings.Split(path.Dir(from), "/")
	if path.Dir(from) == "." {
		fromDir = nil
	}
	parts := strings.Split(to, "/")
	i := 0
	for i < len(fromDir) && i < len(parts)-1 && fromDir[i] == parts[i] {
		i++
	}
	var segs []string
	for range fromDir[i:] {
		segs = append(segs, "..")
	}
	for _, p := range parts[i:] {
		segs = append(segs, url.PathEscape(p))
	}
	return strings.Join(segs, "/")
}
