package imagestage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/container"
	"github.com/benweidig/tilepress/internal/epubtest"
	"github.com/benweidig/tilepress/internal/finding"
	"github.com/benweidig/tilepress/internal/marker"
	"github.com/benweidig/tilepress/internal/profile"
	"github.com/benweidig/tilepress/internal/pxc"
)

const page = `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:xlink="http://www.w3.org/1999/xlink"><head><title>t</title></head><body>%s</body></html>`

// fixture builds a book from documents and images. Item IDs are the file names without folder.
type fixture struct {
	version string
	meta    string
	files   map[string]string // container path below OEBPS/ to content
	props   map[string]string // file to properties
	spine   []string
}

func (f fixture) build(t *testing.T) book.Book {
	t.Helper()
	var manifest, spine strings.Builder
	files := []epubtest.File{
		{Name: "mimetype", Data: "application/epub+zip"},
		{Name: "META-INF/container.xml", Data: epubtest.Container},
	}
	for name, data := range f.files {
		mt := map[string]string{".xhtml": "application/xhtml+xml", ".gif": "image/gif", ".png": "image/png",
			".jpg": "image/jpeg", ".svg": "image/svg+xml"}[name[strings.LastIndex(name, "."):]]
		props := ""
		if p := f.props[name]; p != "" {
			props = ` properties="` + p + `"`
		}
		fmt.Fprintf(&manifest, `<item id="%s" href="%s" media-type="%s"%s/>`+"\n", id(name), name, mt, props)
		files = append(files, epubtest.File{Name: "OEBPS/" + name, Data: data})
	}
	for _, s := range f.spine {
		fmt.Fprintf(&spine, `<itemref idref="%s"/>`, id(s))
	}
	version := f.version
	if version == "" {
		version = "3.0"
	}
	opf := `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="` + version + `" unique-identifier="id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="id">x</dc:identifier>` + f.meta + `</metadata>
  <manifest>
` + manifest.String() + `  </manifest>
  <spine>` + spine.String() + `</spine>
</package>`
	files = append(files, epubtest.File{Name: "OEBPS/content.opf", Data: opf})
	b, err := container.Read(epubtest.Build(t, files))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func id(name string) string {
	name = name[strings.LastIndex(name, "/")+1:]
	return strings.NewReplacer(".", "-").Replace(name)
}

func encode(t *testing.T, format string, img image.Image) string {
	t.Helper()
	var buf bytes.Buffer
	var err error
	switch format {
	case "png":
		err = png.Encode(&buf, img)
	case "gif":
		err = gif.Encode(&buf, img, nil)
	default:
		err = jpeg.Encode(&buf, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// photo is a smooth gradient, classified as a photo.
func photo(w, h int) image.Image {
	g := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			g.SetGray(x, y, color.Gray{uint8((x + y) * 255 / (w + h))})
		}
	}
	return g
}

// drawing is black strokes on white, classified as line art.
func drawing(w, h int) image.Image {
	g := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(255)
			if (x/5+y/5)%4 == 0 {
				v = 0
			}
			g.SetGray(x, y, color.Gray{v})
		}
	}
	return g
}

func blank(w, h int) image.Image {
	g := image.NewGray(image.Rect(0, 0, w, h))
	for i := range g.Pix {
		g.Pix[i] = 255
	}
	return g
}

func run(t *testing.T, b book.Book) (book.Book, []finding.Finding) {
	t.Helper()
	out, findings, err := Apply(b, profile.Picco)
	if err != nil {
		t.Fatal(err)
	}
	return out, findings
}

func doc(t *testing.T, b book.Book, name string) string {
	t.Helper()
	e, ok := b.Entry("OEBPS/" + name)
	if !ok {
		t.Fatalf("%s missing", name)
	}
	return string(e.Data)
}

func item(b book.Book, idValue string) (book.Item, bool) {
	for _, it := range b.Package.Manifest {
		if it.ID == idValue {
			return it, true
		}
	}
	return book.Item{}, false
}

func sidecars(t *testing.T, b book.Book) map[string][2]int {
	t.Helper()
	e, ok := b.Entry(pxc.ManifestPath)
	if !ok {
		return nil
	}
	var m struct {
		Images []struct {
			Href          string
			Width, Height int
		}
	}
	if err := json.Unmarshal(e.Data, &m); err != nil {
		t.Fatal(err)
	}
	out := map[string][2]int{}
	for _, i := range m.Images {
		out[i.Href] = [2]int{i.Width, i.Height}
	}
	return out
}

func TestContentImageGetsFallbackAndSidecar(t *testing.T) {
	// ARRANGE: a GIF drawing larger than the box, sized by the publisher.
	b := fixture{files: map[string]string{
		"text/a.xhtml":  fmt.Sprintf(page, `<p>The figure below shows the layout of the parser.</p><p><img src="../img/fig%201.gif" width="900" height="300" style="width:100%" alt="Fig"/></p>`),
		"img/fig 1.gif": encode(t, "gif", drawing(916, 300)),
	}, spine: []string{"text/a.xhtml"}}.build(t)

	// ACT
	got, _ := run(t, b)

	// ASSERT
	html := doc(t, got, "text/a.xhtml")
	if !strings.Contains(html, `<img src="../img/fig%201.png" alt="Fig"/>`) {
		t.Errorf("img not rewritten: %s", html)
	}
	it, ok := item(got, "fig 1-gif")
	if !ok || it.Path != "OEBPS/img/fig 1.png" || it.MediaType != "image/png" {
		t.Errorf("manifest item %+v, want the PNG", it)
	}
	if _, ok := got.Entry("OEBPS/img/fig 1.gif"); ok {
		t.Error("the GIF is still in the book")
	}
	if size := sidecars(t, got)["OEBPS/img/fig 1.png"]; size != [2]int{458, 150} {
		t.Errorf("sidecar %v, want 458x150", size)
	}
}

func TestPhotoKeepsItsJPEGName(t *testing.T) {
	// ARRANGE
	b := fixture{files: map[string]string{
		"a.xhtml": fmt.Sprintf(page, `<p>The photo below shows the building in winter.</p><p><img src="p.jpg" alt=""/></p>`),
		"p.jpg":   encode(t, "jpg", photo(300, 200)),
	}, spine: []string{"a.xhtml"}}.build(t)

	// ACT
	got, _ := run(t, b)

	// ASSERT
	if !strings.Contains(doc(t, got, "a.xhtml"), `src="p.jpg"`) {
		t.Error("the photo was renamed")
	}
	if size := sidecars(t, got)["OEBPS/p.jpg"]; size != [2]int{300, 200} {
		t.Errorf("sidecar %v, want 300x200", size)
	}
}

func TestDecorations(t *testing.T) {
	// ARRANGE
	b := fixture{files: map[string]string{
		"a.xhtml": fmt.Sprintf(page, `<p>x<img src="blank.png" alt=""/>y</p>`+
			`<p><img src="t.png" alt="T"/>he start.</p>`+
			`<p class="break"><img src="orn.png" alt=""/></p><p>middle</p><div><span><img src="orn.png" alt=""/></span></div>`),
		"blank.png":  encode(t, "png", blank(200, 100)),
		"t.png":      encode(t, "png", drawing(60, 60)),
		"orn.png":    encode(t, "png", drawing(200, 30)),
		"unused.png": encode(t, "png", drawing(50, 50)),
	}, spine: []string{"a.xhtml"}}.build(t)

	// ACT
	got, findings := run(t, b)

	// ASSERT
	html := doc(t, got, "a.xhtml")
	want := `<body><p>xy</p><p>The start.</p><hr/><p>middle</p><hr/></body>`
	if !strings.Contains(html, want) {
		t.Errorf("body\n%s\nwant\n%s", html, want)
	}
	for _, name := range []string{"blank.png", "t.png", "orn.png", "unused.png"} {
		if _, ok := got.Entry("OEBPS/" + name); ok {
			t.Errorf("%s is still in the book", name)
		}
		if _, ok := item(got, id(name)); ok {
			t.Errorf("%s is still in the manifest", name)
		}
	}
	if c := codes(findings); c != "cover-missing images-decorative images-unused" {
		t.Errorf("findings %s", c)
	}
}

func TestSrcsetUsesTheLargestCandidate(t *testing.T) {
	// ARRANGE: an img with a 2x version, and a picture whose source CrossInk ignores.
	b := fixture{files: map[string]string{
		"a.xhtml": fmt.Sprintf(page, `<p>The rabbit is late.</p><p><img src="r.png" srcset="r-2x.png 2x, r.png 1x" sizes="50vw" alt="Rabbit"/></p>`+
			`<p>The cat grins.</p><picture><source srcset="c.png 600w"/><img src="c-small.png" srcset="c-small.png 200w, c-big.png 800w" alt="Cat"/></picture>`),
		"r.png":       encode(t, "png", drawing(200, 300)),
		"r-2x.png":    encode(t, "png", drawing(400, 600)),
		"c.png":       encode(t, "png", drawing(600, 300)),
		"c-small.png": encode(t, "png", drawing(200, 100)),
		"c-big.png":   encode(t, "png", drawing(800, 400)),
	}, spine: []string{"a.xhtml"}}.build(t)

	// ACT
	got, findings := run(t, b)

	// ASSERT
	html := doc(t, got, "a.xhtml")
	for _, want := range []string{`<img src="r-2x.png" alt="Rabbit"/>`, `<picture><img src="c-big.png" alt="Cat"/></picture>`} {
		if !strings.Contains(html, want) {
			t.Errorf("want %s in\n%s", want, html)
		}
	}
	for _, name := range []string{"r.png", "c.png", "c-small.png"} {
		if _, ok := got.Entry("OEBPS/" + name); ok {
			t.Errorf("%s is still in the book", name)
		}
	}
	if size := sidecars(t, got)["OEBPS/r-2x.png"]; size != [2]int{400, 600} {
		t.Errorf("sidecar %v, want 400x600 from the 2x image", size)
	}
	if c := codes(findings); c != "cover-missing srcset-resolved images-unused" {
		t.Errorf("findings %s", c)
	}
}

func TestCoverIsDeclaredConvertedAndUnwrapped(t *testing.T) {
	// ARRANGE: an SVG cover page and no cover declaration.
	b := fixture{files: map[string]string{
		"cover.xhtml":      fmt.Sprintf(page, `<div><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 900"><image width="600" height="900" xlink:href="images/front.png"/></svg></div>`),
		"images/front.png": encode(t, "png", photo(600, 900)),
		"a.xhtml":          fmt.Sprintf(page, `<p>text</p>`),
	}, props: map[string]string{"cover.xhtml": "svg"}, spine: []string{"cover.xhtml", "a.xhtml"}}.build(t)

	// ACT
	got, findings := run(t, b)

	// ASSERT
	if html := doc(t, got, "cover.xhtml"); !strings.Contains(html, `<div><img src="images/front.jpg" alt=""/></div>`) {
		t.Errorf("cover page %s", html)
	}
	if page, _ := item(got, "cover-xhtml"); len(page.Properties) != 0 {
		t.Errorf("cover page keeps properties %v", page.Properties)
	}
	it, _ := item(got, "front-png")
	if it.Path != "OEBPS/images/front.jpg" || len(it.Properties) != 1 || it.Properties[0] != "cover-image" {
		t.Errorf("cover item %+v", it)
	}
	opf, _ := got.Entry("OEBPS/content.opf")
	if !bytes.Contains(opf.Data, []byte(`<meta name="cover" content="front-png"/>`)) {
		t.Errorf("no meta cover:\n%s", opf.Data)
	}
	e, _ := got.Entry("OEBPS/images/front.jpg")
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(e.Data))
	if err != nil || cfg.Width != 480 || cfg.Height != 720 || cfg.ColorModel != color.GrayModel {
		t.Errorf("cover %dx%d %v (%v), want a 480x720 grey JPEG", cfg.Width, cfg.Height, cfg.ColorModel, err)
	}
	if len(sidecars(t, got)) != 0 {
		t.Error("the cover got a sidecar")
	}
	if len(findings) != 1 || findings[0].Code != CodeCover {
		t.Errorf("findings %+v, want one cover-declared", findings)
	}
}

func TestEPUB2CoverGetsOnlyTheMeta(t *testing.T) {
	// ARRANGE
	b := fixture{version: "2.0", files: map[string]string{
		"a.xhtml":   fmt.Sprintf(page, `<p>text</p>`),
		"cover.jpg": encode(t, "jpg", photo(100, 150)),
	}, spine: []string{"a.xhtml"}}.build(t)

	// ACT
	got, _ := run(t, b)

	// ASSERT
	opf, _ := got.Entry("OEBPS/content.opf")
	if !bytes.Contains(opf.Data, []byte(`<meta name="cover" content="cover-jpg"/>`)) || bytes.Contains(opf.Data, []byte("cover-image")) {
		t.Errorf("package document:\n%s", opf.Data)
	}
}

func TestSVG(t *testing.T) {
	// ARRANGE
	icon := `<svg xmlns="http://www.w3.org/2000/svg" width="90" height="60"><rect x="10" y="10" width="70" height="40" fill="#000"/></svg>`
	b := fixture{files: map[string]string{
		"a.xhtml": fmt.Sprintf(page, `<p><img src="icon.svg" alt="i"/></p><div>`+
			`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80"><title>Chart</title><circle cx="60" cy="40" r="30"/></svg></div>`),
		"icon.svg": icon,
	}, spine: []string{"a.xhtml"}}.build(t)

	// ACT
	got, _ := run(t, b)

	// ASSERT
	html := doc(t, got, "a.xhtml")
	if !strings.Contains(html, `<img src="icon.png" alt="i"/>`) || !strings.Contains(html, `<div><img src="tilepress-svg-1.png" alt="Chart"/></div>`) {
		t.Errorf("document %s", html)
	}
	sc := sidecars(t, got)
	if sc["OEBPS/icon.png"] != [2]int{90, 60} || sc["OEBPS/tilepress-svg-1.png"] != [2]int{120, 80} {
		t.Errorf("sidecars %v", sc)
	}
	if it, ok := item(got, "tilepress-svg-1"); !ok || it.MediaType != "image/png" {
		t.Errorf("rasterised SVG not in the manifest: %+v", it)
	}
}

func TestTheSVGPropertyGoesWithTheLastSVG(t *testing.T) {
	// ARRANGE: a document declared svg because it shows an SVG image, and one with inline SVG text.
	icon := `<svg xmlns="http://www.w3.org/2000/svg" width="90" height="60"><rect x="10" y="10" width="70" height="40" fill="#000"/></svg>`
	b := fixture{files: map[string]string{
		"a.xhtml":  fmt.Sprintf(page, `<p>The icon:</p><p><img src="icon.svg" alt="i"/></p>`),
		"b.xhtml":  fmt.Sprintf(page, `<p>text</p>`),
		"icon.svg": icon,
	}, props: map[string]string{"a.xhtml": "svg", "b.xhtml": "svg"}, spine: []string{"a.xhtml", "b.xhtml"}}.build(t)

	// ACT
	got, _ := run(t, b)

	// ASSERT
	for _, name := range []string{"a-xhtml", "b-xhtml"} {
		if it, _ := item(got, name); slices.Contains(it.Properties, "svg") {
			t.Errorf("%s keeps the svg property", name)
		}
	}
}

func TestOnlyTheLargestImagesGetSidecars(t *testing.T) {
	// ARRANGE: 257 images, one of them larger than the rest.
	files := map[string]string{}
	var body strings.Builder
	for i := range 257 {
		name := fmt.Sprintf("i%03d.png", i)
		w := 20
		if i == 256 {
			w = 40
		}
		files[name] = encode(t, "png", drawing(w, 20))
		fmt.Fprintf(&body, `<p><img src="%s" alt=""/></p>`, name)
	}
	files["a.xhtml"] = fmt.Sprintf(page, body.String())
	b := fixture{files: files, spine: []string{"a.xhtml"}}.build(t)

	// ACT
	got, findings := run(t, b)

	// ASSERT
	sc := sidecars(t, got)
	if len(sc) != 256 || sc["OEBPS/i256.png"] == [2]int{} {
		t.Errorf("%d sidecars, the large image included: %v", len(sc), sc["OEBPS/i256.png"] != [2]int{})
	}
	if c := codes(findings); c != "cover-missing sidecar-skipped" {
		t.Errorf("findings %s, want one summary of skipped sidecars", c)
	}
}

func codes(findings []finding.Finding) string {
	var c []string
	for _, f := range findings {
		c = append(c, f.Code)
	}
	return strings.Join(c, " ")
}

func TestASecondRunKeepsTheImages(t *testing.T) {
	// ARRANGE: a wide figure used twice. Scaled to the box, it is flat and low like an ornament.
	img := `<p>The figure shows the environment chain.</p><p><img src="env.png" alt="Environments"/></p>`
	b := fixture{files: map[string]string{
		"a.xhtml": fmt.Sprintf(page, img+img),
		"env.png": encode(t, "png", drawing(1152, 237)),
	}, spine: []string{"a.xhtml"}}.build(t)
	once, _ := run(t, b)

	// ACT
	twice, findings := run(t, once)

	// ASSERT
	if html := doc(t, twice, "a.xhtml"); strings.Count(html, `<img src="env.png"`) != 2 {
		t.Errorf("images lost: %s", html)
	}
	before, _ := once.Entry("OEBPS/env.png")
	after, _ := twice.Entry("OEBPS/env.png")
	if !bytes.Equal(before.Data, after.Data) {
		t.Error("the fallback was processed again")
	}
	if len(sidecars(t, twice)) != 1 {
		t.Error("the sidecar was lost")
	}
	if c := codes(findings); c != "cover-missing" {
		t.Errorf("findings %s", c)
	}
}

func TestASecondRunWithASmallerBoxReportsTheImages(t *testing.T) {
	// ARRANGE: a photo processed at the full box
	b := fixture{files: map[string]string{
		"a.xhtml":   fmt.Sprintf(page, `<p><img src="photo.jpg" alt="p"/></p>`),
		"photo.jpg": encode(t, "jpeg", photo(900, 900)),
		"cover.jpg": encode(t, "jpeg", photo(600, 800)),
	}, props: map[string]string{"cover.jpg": "cover-image"}, spine: []string{"a.xhtml"}}.build(t)
	once, _ := run(t, b)

	// ACT
	twice, findings, err := Apply(once, profile.Picco.WithImageBox(300, 0))

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if c := codes(findings); c != "images-too-large" {
		t.Errorf("findings %s, want the photo reported as larger than the box", c)
	}
	before, _ := once.Entry("OEBPS/photo.jpg")
	after, _ := twice.Entry("OEBPS/photo.jpg")
	if !bytes.Equal(before.Data, after.Data) {
		t.Error("the photo was processed again")
	}
}

func TestAnImageWithoutSidecarIsNotAlsoReportedAsTooLarge(t *testing.T) {
	// ARRANGE: a book optimized before, as the marker says, with a large image and no sidecar
	b := fixture{files: map[string]string{
		"a.xhtml":   fmt.Sprintf(page, `<p><img src="photo.jpg" alt="p"/></p>`),
		"photo.jpg": encode(t, "jpeg", photo(900, 900)),
		"cover.jpg": encode(t, "jpeg", photo(600, 800)),
	}, props: map[string]string{"cover.jpg": "cover-image"}, spine: []string{"a.xhtml"}}.build(t)
	b = b.WithEntry(book.Entry{Name: marker.Path, Data: []byte("{}")})

	// ACT
	_, findings := run(t, b)

	// ASSERT
	if c := codes(findings); c != "cover-declared sidecar-skipped" {
		t.Errorf("findings %s, want the image counted once", c)
	}
}

func TestASmallBoxKeepsSVGFigures(t *testing.T) {
	// ARRANGE: an SVG diagram shown twice, each alone in a paragraph. At a box 100 px high it is
	// as small as an ornament, but at the profile's own box it is a figure.
	diagram := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><rect width="400" height="300" fill="white"/>` +
		`<path d="M20 280L200 20L380 280z" fill="none" stroke="black" stroke-width="8"/></svg>`
	b := fixture{files: map[string]string{
		"a.xhtml":   fmt.Sprintf(page, `<p><img src="d.svg" alt="d"/></p><p>Text.</p><p><img src="d.svg" alt="d"/></p>`),
		"d.svg":     diagram,
		"cover.jpg": encode(t, "jpeg", photo(600, 800)),
	}, props: map[string]string{"cover.jpg": "cover-image"}, spine: []string{"a.xhtml"}}.build(t)

	// ACT
	out, findings, err := Apply(b, profile.Picco.WithImageBox(0, 100))

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	html := doc(t, out, "a.xhtml")
	if strings.Contains(html, "<hr") || strings.Count(html, "<img") != 2 {
		t.Errorf("the diagram was taken for an ornament (%s): %s", codes(findings), html)
	}
	for _, e := range out.Entries {
		if strings.HasPrefix(e.Name, "OEBPS/d.") {
			if c, _, err := image.DecodeConfig(bytes.NewReader(e.Data)); err != nil || c.Height > 100 {
				t.Errorf("%s: %dx%d, %v; want at most 100 high", e.Name, c.Width, c.Height, err)
			}
		}
	}
}

func TestAnSVGPageInTheSpineStays(t *testing.T) {
	// ARRANGE: an SVG document read as a page of its own, referenced by no XHTML document
	b := fixture{files: map[string]string{
		"page.svg":  `<svg xmlns="http://www.w3.org/2000/svg" width="300" height="400"><rect width="300" height="400"/></svg>`,
		"a.xhtml":   fmt.Sprintf(page, `<p>text</p>`),
		"cover.jpg": encode(t, "jpeg", photo(600, 800)),
	}, props: map[string]string{"cover.jpg": "cover-image"}, spine: []string{"page.svg", "a.xhtml"}}.build(t)

	// ACT
	got, findings := run(t, b)

	// ASSERT
	if _, ok := got.Entry("OEBPS/page.svg"); !ok {
		t.Error("page.svg was removed")
	}
	if _, ok := item(got, "page-svg"); !ok {
		t.Error("page.svg left the manifest while the spine still names it")
	}
	if strings.Contains(codes(findings), CodeUnused) {
		t.Errorf("findings %s", codes(findings))
	}
}

func TestAnInlineSVGWithAnImageKeepsTheImage(t *testing.T) {
	// ARRANGE: a photo with a caption drawn as SVG text. oksvg draws no <image>.
	b := fixture{files: map[string]string{
		"a.xhtml": fmt.Sprintf(page, `<div><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 500">`+
			`<image width="600" height="450" xlink:href="p.jpg"/><text x="10" y="480">The harbour at dawn</text></svg></div>`),
		"p.jpg":     encode(t, "jpeg", photo(600, 450)),
		"cover.jpg": encode(t, "jpeg", photo(600, 800)),
	}, props: map[string]string{"cover.jpg": "cover-image"}, spine: []string{"a.xhtml"}}.build(t)

	// ACT
	got, _ := run(t, b)

	// ASSERT
	html := doc(t, got, "a.xhtml")
	if !strings.Contains(html, `<img src="p.jpg"`) || !strings.Contains(html, "The harbour at dawn") {
		t.Errorf("photo or caption lost: %s", html)
	}
	if _, ok := got.Entry("OEBPS/p.jpg"); !ok {
		t.Error("p.jpg was removed")
	}
}

func TestALinkToAnImageIsNoSecondUse(t *testing.T) {
	// ARRANGE: a small formula image that links to itself, shown once
	b := fixture{files: map[string]string{
		"a.xhtml":   fmt.Sprintf(page, `<p><a href="eq.png"><img src="eq.png" alt="formula"/></a></p>`),
		"eq.png":    encode(t, "png", drawing(140, 60)),
		"cover.jpg": encode(t, "jpeg", photo(600, 800)),
	}, props: map[string]string{"cover.jpg": "cover-image"}, spine: []string{"a.xhtml"}}.build(t)

	// ACT
	got, _ := run(t, b)

	// ASSERT
	if html := doc(t, got, "a.xhtml"); strings.Contains(html, "<hr") || !strings.Contains(html, `<img src="eq.png"`) {
		t.Errorf("the formula was taken for an ornament: %s", html)
	}
}

func TestCoverGuess(t *testing.T) {
	coverPage := fmt.Sprintf(page, `<div><img src="front.jpg" alt=""/></div>`)
	chapter := fmt.Sprintf(page, `<p>The discovery came late in the voyage.</p><p><img src="discovery.jpg" alt="map"/></p>`)
	tests := []struct {
		name  string
		files map[string]string
		spine []string
		want  string
	}{
		{"the first page wins over a name", map[string]string{
			"front.xhtml": coverPage, "a.xhtml": chapter,
			"front.jpg": encode(t, "jpeg", photo(600, 800)), "discovery.jpg": encode(t, "jpeg", photo(400, 300)),
		}, []string{"front.xhtml", "a.xhtml"}, "front-jpg"},
		{"a word inside a name is no cover", map[string]string{
			"a.xhtml": chapter, "discovery.jpg": encode(t, "jpeg", photo(400, 300)),
		}, []string{"a.xhtml"}, ""},
		{"a back cover is no cover", map[string]string{
			"a.xhtml": chapter, "discovery.jpg": encode(t, "jpeg", photo(400, 300)),
			"back-cover.jpg": encode(t, "jpeg", photo(600, 800)),
		}, []string{"a.xhtml"}, ""},
		{"a name with cover as a word", map[string]string{
			"a.xhtml": chapter, "discovery.jpg": encode(t, "jpeg", photo(400, 300)),
			"img_cover.jpg": encode(t, "jpeg", photo(600, 800)),
		}, []string{"a.xhtml"}, "img_cover-jpg"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ARRANGE
			b := fixture{files: tt.files, spine: tt.spine}.build(t)

			// ACT
			got, _ := run(t, b)

			// ASSERT
			cover := ""
			for _, it := range got.Package.Manifest {
				if slices.Contains(it.Properties, "cover-image") {
					cover = it.ID
				}
			}
			if cover != tt.want {
				t.Errorf("cover %q, want %q", cover, tt.want)
			}
		})
	}
}
