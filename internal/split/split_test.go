package split

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/container"
	"github.com/benweidig/tilepress/internal/epubtest"
	"github.com/benweidig/tilepress/internal/finding"
)

const opf = `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="id">x</dc:identifier></metadata>
  <manifest>
    <item id="a" href="text/a.xhtml" media-type="application/xhtml+xml"/>
    <item id="b" href="text/b.xhtml" media-type="application/xhtml+xml"/>
    <item id="c" href="text/c.xhtml" media-type="application/xhtml+xml"/>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
  </manifest>
  <spine toc="ncx">
    <itemref idref="a"/>
    <itemref idref="b"/>
    <itemref idref="c"/>
  </spine>
  <guide>
    <reference type="text" href="text/b.xhtml#late"/>
  </guide>
</package>`

const ncx = `<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/"><navMap>
<navPoint id="p1"><content src="text/b.xhtml"/></navPoint>
<navPoint id="p2"><content src="text/b.xhtml#late"/></navPoint>
<navPoint id="p3"><content src="text/a.xhtml#anchor"/></navPoint>
</navMap></ncx>`

func page(body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title></head><body>` + body + `</body></html>`
}

// paragraphs returns n paragraphs of about one KB each, numbered from first.
func paragraphs(first, n int) string {
	var b strings.Builder
	for i := first; i < first+n; i++ {
		fmt.Fprintf(&b, "<p>%d %s</p>", i, strings.Repeat("word ", 200))
	}
	return b.String()
}

// apply runs the stage on a book with the documents a, b and c.
func apply(t *testing.T, a, b, c string) (book.Book, []finding.Finding) {
	t.Helper()
	bk, err := container.Read(epubtest.Build(t, []epubtest.File{
		{Name: "mimetype", Data: "application/epub+zip"},
		{Name: "META-INF/container.xml", Data: epubtest.Container},
		{Name: "OEBPS/content.opf", Data: opf},
		{Name: "OEBPS/toc.ncx", Data: ncx},
		{Name: "OEBPS/text/a.xhtml", Data: page(a)},
		{Name: "OEBPS/text/b.xhtml", Data: page(b)},
		{Name: "OEBPS/text/c.xhtml", Data: page(c)},
	}))
	if err != nil {
		t.Fatal(err)
	}
	bk, findings, err := Apply(bk)
	if err != nil {
		t.Fatal(err)
	}
	return bk, findings
}

func entry(t *testing.T, b book.Book, name string) string {
	t.Helper()
	e, ok := b.Entry(name)
	if !ok {
		t.Fatalf("%s missing", name)
	}
	return string(e.Data)
}

func spine(b book.Book) string {
	var ids []string
	for _, r := range b.Package.Spine {
		ids = append(ids, r.IDRef)
	}
	return strings.Join(ids, " ")
}

var firstNumber = regexp.MustCompile(`<p>(\d+) `)

// numbers returns the first and last paragraph number of a document.
func numbers(s string) string {
	m := firstNumber.FindAllStringSubmatch(s, -1)
	if len(m) == 0 {
		return "none"
	}
	return m[0][1] + "-" + m[len(m)-1][1]
}

func message(findings []finding.Finding, code string) string {
	for _, f := range findings {
		if f.Code == code {
			return f.Message
		}
	}
	return ""
}

func TestSplitAtAHeading(t *testing.T) {
	// ARRANGE
	b := `<div id="wrap" class="chapter"><h1>One</h1>` + paragraphs(1, 40) +
		`<h2 id="late">Two</h2>` + paragraphs(41, 20) + `<p><a href="#wrap">top</a> <a href="#late">here</a></p></div>`

	// ACT
	bk, findings := apply(t, `<p id="anchor"><a href="b.xhtml#late">to two</a> <a href="b.xhtml">to b</a></p>`, b, `<p>c</p>`)

	// ASSERT
	if got := spine(bk); got != "a b b-tp2 c" {
		t.Fatalf("spine %s", got)
	}
	first, second := entry(t, bk, "OEBPS/text/b.xhtml"), entry(t, bk, "OEBPS/text/b-tp2.xhtml")
	if numbers(first) != "1-40" || numbers(second) != "41-60" {
		t.Errorf("parts hold %s and %s", numbers(first), numbers(second))
	}
	if !strings.Contains(first, `<div id="wrap" class="chapter"><h1>`) {
		t.Error("first part lost the wrapper")
	}
	if !strings.Contains(second, `<body><div class="chapter"><h2 id="late">Two</h2>`) {
		t.Errorf("second part starts %.120s", second[strings.Index(second, "<body>"):])
	}
	if !strings.Contains(second, `<a href="b.xhtml#wrap">top</a> <a href="#late">here</a>`) {
		t.Error("same-document links not rewritten")
	}
	if a := entry(t, bk, "OEBPS/text/a.xhtml"); !strings.Contains(a, `<a href="b-tp2.xhtml#late">to two</a> <a href="b.xhtml">to b</a>`) {
		t.Errorf("links in a: %s", a)
	}
	n := entry(t, bk, "OEBPS/toc.ncx")
	for _, want := range []string{`src="text/b.xhtml"`, `src="text/b-tp2.xhtml#late"`, `src="text/a.xhtml#anchor"`} {
		if !strings.Contains(n, want) {
			t.Errorf("ncx lacks %s:\n%s", want, n)
		}
	}
	if o := entry(t, bk, "OEBPS/content.opf"); !strings.Contains(o, `<reference type="text" href="text/b-tp2.xhtml#late"/>`) ||
		!strings.Contains(o, `<item id="b-tp2" href="text/b-tp2.xhtml" media-type="application/xhtml+xml"/>`) {
		t.Errorf("package document:\n%s", o)
	}
	if got := message(findings, CodeSplit); got != "1 document split into 2 parts" {
		t.Errorf("finding %q", got)
	}
}

func TestSplitBetweenParagraphsWithoutAHeading(t *testing.T) {
	// ACT
	bk, _ := apply(t, `<p>a</p>`, `<div><div>`+paragraphs(1, 110)+`</div></div>`, `<p>c</p>`)

	// ASSERT
	if got := spine(bk); got != "a b b-tp2 b-tp3 c" {
		t.Fatalf("spine %s", got)
	}
	for _, name := range []string{"OEBPS/text/b.xhtml", "OEBPS/text/b-tp2.xhtml", "OEBPS/text/b-tp3.xhtml"} {
		s := entry(t, bk, name)
		if len(s) > 50*1024 {
			t.Errorf("%s has %d bytes", name, len(s))
		}
		if !strings.Contains(s, "<body><div><div><p>") {
			t.Errorf("%s lost its wrappers", name)
		}
	}
}

func TestShortDocumentsStay(t *testing.T) {
	// ACT
	bk, findings := apply(t, `<p>a</p>`, paragraphs(1, 30), `<p>c</p>`)

	// ASSERT
	if got := spine(bk); got != "a b c" {
		t.Errorf("spine %s", got)
	}
	if len(findings) != 0 {
		t.Errorf("findings %v", findings)
	}
}

func TestASmallRestStaysWithThePartBefore(t *testing.T) {
	// ACT
	bk, _ := apply(t, `<p>a</p>`, paragraphs(1, 36)+`<h2>Short</h2><p>end</p>`, `<p>c</p>`)

	// ASSERT
	if got := spine(bk); got != "a b c" {
		t.Errorf("spine %s", got)
	}
}

func TestADocumentWithoutABreakIsReported(t *testing.T) {
	// ACT
	bk, findings := apply(t, `<p>a</p>`, `<blockquote>`+paragraphs(1, 60)+`</blockquote>`, `<p>c</p>`)

	// ASSERT
	if got := spine(bk); got != "a b c" {
		t.Errorf("spine %s", got)
	}
	if got := message(findings, CodeTooLong); !strings.Contains(got, "without a place to split") {
		t.Errorf("finding %q", got)
	}
}

func TestAnEmptyDocumentIsMergedIntoTheNext(t *testing.T) {
	// ACT
	bk, findings := apply(t, `<div id="anchor"></div>`, `<p id="late">b</p>`, `<p><a href="a.xhtml#anchor">x</a> <a href="a.xhtml">y</a></p>`)

	// ASSERT
	if got := spine(bk); got != "b c" {
		t.Fatalf("spine %s", got)
	}
	if _, ok := bk.Entry("OEBPS/text/a.xhtml"); ok {
		t.Error("a.xhtml still in the book")
	}
	if b := entry(t, bk, "OEBPS/text/b.xhtml"); !strings.Contains(b, `<body><div id="anchor"></div><p id="late">b</p></body>`) {
		t.Errorf("b: %s", b)
	}
	if c := entry(t, bk, "OEBPS/text/c.xhtml"); !strings.Contains(c, `<a href="b.xhtml#anchor">x</a> <a href="b.xhtml">y</a>`) {
		t.Errorf("c: %s", c)
	}
	if n := entry(t, bk, "OEBPS/toc.ncx"); !strings.Contains(n, `src="text/b.xhtml#anchor"`) {
		t.Errorf("ncx: %s", n)
	}
	if got := message(findings, CodeMerged); got == "" {
		t.Error("no finding")
	}
}

func TestAnAnchorMergedIntoASplitDocumentFollowsItsPart(t *testing.T) {
	// ARRANGE
	b := `<h1>One</h1>` + paragraphs(1, 40) + `<h2 id="late">Two</h2>` + paragraphs(41, 20)

	// ACT
	bk, _ := apply(t, `<div id="anchor"></div>`, b, `<p><a href="a.xhtml#anchor">x</a></p>`)

	// ASSERT
	if got := spine(bk); got != "b b-tp2 c" {
		t.Fatalf("spine %s", got)
	}
	if c := entry(t, bk, "OEBPS/text/c.xhtml"); !strings.Contains(c, `<a href="b.xhtml#anchor">x</a>`) {
		t.Errorf("c: %s", c)
	}
}

func TestALongTailIsCutAtItsLastBoundary(t *testing.T) {
	// ARRANGE: 40 KB of paragraphs, then one block of 12 KB. No boundary lies beyond 48 KB.
	b := paragraphs(1, 40) + "<p>41 " + strings.Repeat("long ", 2400) + "</p>"

	// ACT
	bk, findings := apply(t, `<p>a</p>`, b, `<p>c</p>`)

	// ASSERT
	if got := spine(bk); got != "a b b-tp2 c" {
		t.Errorf("spine %s", got)
	}
	if len(findings) != 1 || findings[0].Code != CodeSplit {
		t.Errorf("findings %v", findings)
	}
}

func TestASecondRunFindsNothingToSplit(t *testing.T) {
	// ARRANGE: escapes make the first half longer than the estimate, so the estimated cuts are off.
	escaped := strings.Repeat("<p>"+strings.Repeat("a &amp; b &lt; c ", 60)+"</p>", 40)
	b := `<h1>One</h1>` + escaped + `<h2>Two</h2>` + paragraphs(1, 30) + `<h2>Three</h2>` + paragraphs(100, 45)
	once, _ := apply(t, `<p>a</p>`, b, `<p>c</p>`)

	// ACT
	twice, findings, err := Apply(once)

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Errorf("findings %v", findings)
	}
	if spine(twice) != spine(once) {
		t.Errorf("spine %s, then %s", spine(once), spine(twice))
	}
}

func TestAFragmentWithAColonFollowsItsPart(t *testing.T) {
	// ARRANGE: footnote ids as kramdown writes them
	b := `<h1>One</h1>` + paragraphs(1, 40) + `<h2>Two</h2>` + paragraphs(41, 20) + `<p id="fn:2">note</p>`
	a := `<p><a href="b.xhtml#fn:2">x</a> <a href="http://example.org/b.xhtml#fn:2">y</a></p>`

	// ACT
	bk, _ := apply(t, a, b, `<p>c</p>`)

	// ASSERT
	if got := spine(bk); got != "a b b-tp2 c" {
		t.Fatalf("spine %s", got)
	}
	if a := entry(t, bk, "OEBPS/text/a.xhtml"); !strings.Contains(a, `<a href="b-tp2.xhtml#fn:2">x</a> <a href="http://example.org/b.xhtml#fn:2">y</a>`) {
		t.Errorf("a: %s", a)
	}
}

func TestAPrefixedSVGPageIsNotEmpty(t *testing.T) {
	// ARRANGE: a cover page written with an svg prefix
	cover := `<svg:svg xmlns:svg="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 600 800">` +
		`<svg:image width="600" height="800" xlink:href="../images/cover.jpg"/></svg:svg>`

	// ACT
	bk, findings := apply(t, cover, `<p>b</p>`, `<p>c</p>`)

	// ASSERT
	if got := spine(bk); got != "a b c" {
		t.Errorf("spine %s, want the cover page kept", got)
	}
	if got := message(findings, CodeMerged); got != "" {
		t.Errorf("finding %q", got)
	}
}
