// Package calibrate builds a test book that measures on the device which image sizes CrossInk
// shows through their PXC2 sidecar.
//
// Every page holds one image. Its sidecar reads "SIDECAR" and its JPEG reads "FALLBACK", both
// with the size. CrossInk shows the sidecar only when the image fits the page unchanged, so the
// largest size that still reads "SIDECAR" is the usable image box.
package calibrate

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"tilepress/internal/book"
	"tilepress/internal/container"
	"tilepress/internal/pxc"
)

// Size is one image size to test.
type Size struct{ Width, Height int }

// DefaultSizes probes the width at a safe height, then the height at a safe width.
func DefaultSizes() []Size {
	var sizes []Size
	for w := 456; w <= 470; w += 2 {
		sizes = append(sizes, Size{w, 400})
	}
	for h := 700; h <= 780; h += 10 {
		sizes = append(sizes, Size{456, h})
	}
	return sizes
}

const (
	opfPath   = "OEBPS/content.opf"
	navPath   = "OEBPS/nav.xhtml"
	introPath = "OEBPS/intro.xhtml"
)

// Build returns the calibration book for the given sizes.
func Build(version string, sizes []Size) (book.Book, error) {
	modified := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	entry := func(name string, data []byte) book.Entry {
		return book.Entry{Name: name, Data: data, Modified: modified}
	}
	b := book.Book{Entries: []book.Entry{
		{Name: container.MimetypePath, Data: []byte(container.Mimetype), Modified: modified, Store: true},
		entry(book.ContainerPath, []byte(containerXML)),
		entry(introPath, []byte(introXHTML(version))),
	}}

	var manifest, spine, nav strings.Builder
	var sidecars []pxc.Sidecar
	for i, s := range sizes {
		id := fmt.Sprintf("p%02d", i+1)
		label := fmt.Sprintf("%d x %d", s.Width, s.Height)
		imgHref := fmt.Sprintf("images/w%d-h%d.jpg", s.Width, s.Height)
		pageHref := id + ".xhtml"

		jpg, err := encodeJPEG(render(s, "FALLBACK", label, false))
		if err != nil {
			return book.Book{}, err
		}
		b.Entries = append(b.Entries,
			entry("OEBPS/"+pageHref, []byte(pageXHTML(label, imgHref))),
			entry("OEBPS/"+imgHref, jpg))
		sidecars = append(sidecars, pxc.Sidecar{
			Href:   "OEBPS/" + imgHref,
			Pixels: toPixels(render(s, "SIDECAR", label, true)),
			Codec:  pxc.Smallest,
		})
		fmt.Fprintf(&manifest, "    <item id=\"%s\" href=\"%s\" media-type=\"application/xhtml+xml\"/>\n", id, pageHref)
		fmt.Fprintf(&manifest, "    <item id=\"%s-img\" href=\"%s\" media-type=\"image/jpeg\"/>\n", id, imgHref)
		fmt.Fprintf(&spine, "    <itemref idref=\"%s\"/>\n", id)
		fmt.Fprintf(&nav, "      <li><a href=\"%s\">%s</a></li>\n", pageHref, label)
	}
	b.Entries = append(b.Entries,
		entry(navPath, []byte(navXHTML(nav.String()))),
		entry(opfPath, []byte(opf(version, manifest.String(), spine.String()))))

	pkg, err := book.ParsePackage(opfPath, []byte(opf(version, manifest.String(), spine.String())))
	if err != nil {
		return book.Book{}, err
	}
	b.Package = pkg

	b, skipped, err := pxc.Attach(b, pxc.Target{Device: "picco"}, sidecars)
	if err != nil {
		return book.Book{}, err
	}
	if len(skipped) > 0 {
		return book.Book{}, fmt.Errorf("calibrate: sidecar for %s rejected: %s", skipped[0].Href, skipped[0].Reason)
	}
	return b, nil
}

// render draws one test image: a frame, two lines of text and a strip of the four grey levels.
// The sidecar version shows four flat bands; the JPEG version a smooth gradient, which the device
// dithers itself.
func render(s Size, title, label string, bands bool) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, s.Width, s.Height))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	frame := 3
	fill(img, image.Rect(0, 0, s.Width, frame), 0)
	fill(img, image.Rect(0, s.Height-frame, s.Width, s.Height), 0)
	fill(img, image.Rect(0, 0, frame, s.Height), 0)
	fill(img, image.Rect(s.Width-frame, 0, s.Width, s.Height), 0)

	titleScale := (s.Width - 40) / (7 * len("FALLBACK"))
	labelScale := (s.Width - 40) / (7 * len("456 x 780"))
	drawText(img, title, s.Height/2-13*titleScale-10, titleScale)
	drawText(img, label, s.Height/2+10, labelScale)

	strip := image.Rect(frame+10, s.Height-frame-70, s.Width-frame-10, s.Height-frame-10)
	for x := strip.Min.X; x < strip.Max.X; x++ {
		t := float64(x-strip.Min.X) / float64(strip.Dx()-1)
		v := uint8(t * 255)
		if bands {
			v = uint8(min(3, int(t*4)) * 85)
		}
		fill(img, image.Rect(x, strip.Min.Y, x+1, strip.Max.Y), v)
	}
	return img
}

func fill(img *image.Gray, r image.Rectangle, v uint8) {
	draw.Draw(img, r, &image.Uniform{color.Gray{Y: v}}, image.Point{}, draw.Src)
}

// drawText draws text horizontally centred with its top at y, scaled up by an integer factor.
func drawText(dst *image.Gray, text string, y, scale int) {
	face := basicfont.Face7x13
	small := image.NewGray(image.Rect(0, 0, 7*len(text), 13))
	draw.Draw(small, small.Bounds(), image.White, image.Point{}, draw.Src)
	d := font.Drawer{Dst: small, Src: image.Black, Face: face, Dot: fixed.P(0, face.Ascent)}
	d.DrawString(text)
	x0 := (dst.Bounds().Dx() - small.Bounds().Dx()*scale) / 2
	for sy := range small.Bounds().Dy() {
		for sx := range small.Bounds().Dx() {
			if small.GrayAt(sx, sy).Y < 128 {
				fill(dst, image.Rect(x0+sx*scale, y+sy*scale, x0+(sx+1)*scale, y+(sy+1)*scale), 0)
			}
		}
	}
}

// toPixels maps grey values to the nearest of the four levels.
func toPixels(img *image.Gray) pxc.Pixels {
	b := img.Bounds()
	p := pxc.Pixels{Width: b.Dx(), Height: b.Dy(), Levels: make([]uint8, b.Dx()*b.Dy())}
	for y := range b.Dy() {
		for x := range b.Dx() {
			p.Levels[y*b.Dx()+x] = uint8((int(img.GrayAt(x, y).Y) + 42) / 85)
		}
	}
	return p
}

func encodeJPEG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const containerXML = `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>
`

func opf(version, manifest, spine string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid" xml:lang="en">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:tilepress:calibrate:` + version + `</dc:identifier>
    <dc:title>tilepress calibration</dc:title>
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
<head><title>` + title + `</title></head>
<body>
` + body + `</body>
</html>
`
}

func introXHTML(version string) string {
	return xhtml("tilepress calibration", `<h1>tilepress calibration</h1>
<p>This book measures which image sizes CrossInk shows unchanged. Made by tilepress `+version+`.</p>
<p>Each following page shows one image. It reads SIDECAR when CrossInk used the pre-dithered pixels. It reads FALLBACK when CrossInk decoded the JPEG instead.</p>
<p>The SIDECAR images end in four flat grey bands. The FALLBACK images end in a smooth gradient.</p>
<p>The first pages vary the width, the later pages the height. Note the largest width and the largest height that still read SIDECAR.</p>
<p>Use your normal margins and status bar. Set the reader setting Images to Display, not Display (B&amp;W). Turn dark mode off. Both settings make CrossInk ignore the sidecars.</p>
`)
}

func pageXHTML(label, imgHref string) string {
	return xhtml(label, `<div><img src="`+imgHref+`" alt="`+label+`"/></div>
`)
}

func navXHTML(items string) string {
	return xhtml("Contents", `<nav epub:type="toc" id="toc">
  <h1>Contents</h1>
  <ol>
    <li><a href="intro.xhtml">Calibration</a></li>
`+items+`  </ol>
</nav>
`)
}
