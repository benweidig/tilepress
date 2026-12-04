// Package testbook builds small EPUBs for checking image output on the device.
// Every page holds one image, optionally with a PXC2 sidecar and a caption.
package testbook

import (
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/container"
	"github.com/benweidig/tilepress/internal/pxc"
)

// Spec describes a test book.
type Spec struct {
	// ID becomes part of the book's identifier, so books of different IDs get separate caches.
	ID      string
	Title   string
	Version string
	// Intro is the XHTML body of the first page.
	Intro string
	Pages []Page
}

// Page is one image page.
type Page struct {
	// Label names the page in the table of contents.
	Label string
	// Caption is a line of text above the image. Empty means none.
	Caption string
	// Image is a JPEG or PNG.
	Image     []byte
	MediaType string
	// Sidecar holds the pre-dithered pixels. Nil means the page has none.
	Sidecar *pxc.Pixels
}

const (
	opfPath   = "OEBPS/content.opf"
	navPath   = "OEBPS/nav.xhtml"
	introPath = "OEBPS/intro.xhtml"
)

// Build returns the book. It fails when the firmware would reject a sidecar.
func Build(s Spec) (book.Book, error) {
	modified := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	entry := func(name string, data []byte) book.Entry {
		return book.Entry{Name: name, Data: data, Modified: modified}
	}
	b := book.Book{Entries: []book.Entry{
		{Name: container.MimetypePath, Data: []byte(container.Mimetype), Modified: modified, Store: true},
		entry(book.ContainerPath, []byte(containerXML)),
		entry(introPath, []byte(xhtml(s.Title, s.Intro))),
	}}

	var manifest, spine, nav strings.Builder
	var sidecars []pxc.Sidecar
	for i, p := range s.Pages {
		id := fmt.Sprintf("p%03d", i+1)
		ext := ".jpg"
		if p.MediaType == "image/png" {
			ext = ".png"
		}
		imgHref := "images/" + id + ext
		pageHref := id + ".xhtml"
		b.Entries = append(b.Entries,
			entry("OEBPS/"+pageHref, []byte(pageXHTML(p, imgHref))),
			entry("OEBPS/"+imgHref, p.Image))
		if p.Sidecar != nil {
			sidecars = append(sidecars, pxc.Sidecar{Href: "OEBPS/" + imgHref, Pixels: *p.Sidecar, Codec: pxc.Smallest})
		}
		fmt.Fprintf(&manifest, "    <item id=\"%s\" href=\"%s\" media-type=\"application/xhtml+xml\"/>\n", id, pageHref)
		fmt.Fprintf(&manifest, "    <item id=\"%s-img\" href=\"%s\" media-type=\"%s\"/>\n", id, imgHref, p.MediaType)
		fmt.Fprintf(&spine, "    <itemref idref=\"%s\"/>\n", id)
		fmt.Fprintf(&nav, "      <li><a href=\"%s\">%s</a></li>\n", pageHref, html.EscapeString(p.Label))
	}
	opfData := []byte(opf(s, manifest.String(), spine.String()))
	b.Entries = append(b.Entries,
		entry(navPath, []byte(navXHTML(s.Title, nav.String()))),
		entry(opfPath, opfData))

	pkg, err := book.ParsePackage(opfPath, opfData)
	if err != nil {
		return book.Book{}, err
	}
	b.Package = pkg

	b, skipped, err := pxc.Attach(b, pxc.Target{Device: "picco"}, sidecars)
	if err != nil {
		return book.Book{}, err
	}
	if len(skipped) > 0 {
		return book.Book{}, fmt.Errorf("testbook: sidecar for %s rejected: %s", skipped[0].Href, skipped[0].Reason)
	}
	return b, nil
}

const containerXML = `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>
`

func opf(s Spec, manifest, spine string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid" xml:lang="en">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:tilepress:` + s.ID + `:` + s.Version + `</dc:identifier>
    <dc:title>` + html.EscapeString(s.Title) + `</dc:title>
    <dc:creator>tilepress</dc:creator>
    <dc:language>en</dc:language>
    <meta property="dcterms:modified">2026-01-01T00:00:00Z</meta>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="intro" href="intro.xhtml" media-type="application/xhtml+xml"/>
` + manifest + `  </manifest>
  <spine>
    <itemref idref="intro"/>
` + spine + `  </spine>
</package>
`
}

func xhtml(title, body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="en" lang="en">
<head><title>` + html.EscapeString(title) + `</title></head>
<body>
` + body + `</body>
</html>
`
}

func pageXHTML(p Page, imgHref string) string {
	var body strings.Builder
	if p.Caption != "" {
		fmt.Fprintf(&body, "<p>%s</p>\n", html.EscapeString(p.Caption))
	}
	fmt.Fprintf(&body, "<div><img src=\"%s\" alt=\"%s\"/></div>\n", imgHref, html.EscapeString(p.Label))
	return xhtml(p.Label, body.String())
}

func navXHTML(title, items string) string {
	return xhtml("Contents", `<nav epub:type="toc" id="toc">
  <h1>Contents</h1>
  <ol>
    <li><a href="intro.xhtml">`+html.EscapeString(title)+`</a></li>
`+items+`  </ol>
</nav>
`)
}
