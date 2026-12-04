package bake

import (
	"bytes"
	"strings"
	"testing"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/container"
	"github.com/benweidig/tilepress/internal/epubtest"
	"github.com/benweidig/tilepress/internal/finding"
)

const opf = `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="id">x</dc:identifier></metadata>
  <manifest>
    <item id="a" href="text/a.xhtml" media-type="application/xhtml+xml"/>
    <item id="b" href="text/b.xhtml" media-type="application/xhtml+xml"/>
    <item id="css" href="styles/book.css" media-type="text/css"/>
    <item id="base" href="styles/base.css" media-type="text/css"/>
  </manifest>
  <spine><itemref idref="a"/><itemref idref="b"/></spine>
</package>`

func page(body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title><link rel="stylesheet" type="text/css" href="../styles/book.css"/></head><body>` + body + `</body></html>`
}

// filler gives the book a common text size, so that the documents under test do not set it.
const filler = `<p>This paragraph sets the size of normal text for the whole book, as most text does.</p>`

// bake runs the stage on a book whose first document has body and whose stylesheet is css.
func bake(t *testing.T, css, body string) (string, book.Book, []finding.Finding) {
	t.Helper()
	b, err := container.Read(epubtest.Build(t, []epubtest.File{
		{Name: "mimetype", Data: "application/epub+zip"},
		{Name: "META-INF/container.xml", Data: epubtest.Container},
		{Name: "OEBPS/content.opf", Data: opf},
		{Name: "OEBPS/text/a.xhtml", Data: page(body)},
		{Name: "OEBPS/text/b.xhtml", Data: page(strings.Repeat(filler, 20))},
		{Name: "OEBPS/styles/book.css", Data: `@import "base.css";` + css},
		{Name: "OEBPS/styles/base.css", Data: `body { margin: 5% }`},
	}))
	if err != nil {
		t.Fatal(err)
	}
	got, findings, err := Apply(b)
	if err != nil {
		t.Fatal(err)
	}
	e, _ := got.Entry("OEBPS/text/a.xhtml")
	s := string(e.Data)
	return s[strings.Index(s, "<body>")+6 : strings.Index(s, "</body>")], got, findings
}

func TestBake(t *testing.T) {
	tests := []struct {
		name, css, body, want string
	}{
		{"italic class", `.it { font-style: italic }`, `<p class="it">a <span>b</span></p>`, `<p><i>a b</i></p>`},
		{"italic block around blocks", `.it { font-style: italic }`, `<div class="it">x<p>a</p></div>`, `<div><i>x</i><p><i>a</i></p></div>`},
		{"bold span", `.bd { font-weight: 700 }`, `<p>a <span class="bd">b</span></p>`, `<p>a <b>b</b></p>`},
		{"existing tag stays", `.it { font-style: italic }`, `<p><em class="it">a</em></p>`, `<p><em>a</em></p>`},
		{"em made roman", `em { font-style: normal }`, `<p>a <em>b</em></p>`, `<p>a b</p>`},
		{"heading is bold already", `h2 { font-weight: bold }`, `<h2>T</h2>`, `<h2>T</h2>`},
		{"several features", `.x { font-weight: bold; font-style: italic; text-decoration: underline }`, `<p class="x">a</p>`, `<p><b><i><u>a</u></i></b></p>`},
		{"superscript", `.ref { vertical-align: super }`, `<p>a<span class="ref">1</span></p>`, `<p>a<sup>1</sup></p>`},
		{"center", `.c { text-align: center }`, `<p class="c">a</p>`, `<p class="center">a</p>`},
		{"center inherited once", `.c { text-align: center }`, `<div class="c"><p>a</p></div>`, `<div class="center"><p>a</p></div>`},
		{"small caps", `.sc { font-variant: small-caps }`, `<p>a <span class="sc">b</span></p>`, `<p>a <span class="sc">b</span></p>`},
		{"small text", `.fn { font-size: 0.8em }`, `<p class="fn">a</p>`, `<p class="small">a</p>`},
		{"white space", `.code { white-space: pre-wrap }`, `<p class="code">a  b</p>`, `<p class="pre">a  b</p>`},
		{"pre element", ``, `<pre>a  b</pre>`, `<div class="pre">a  b</div>`},
		{"list without bullets", `ul.toc { list-style: none }`, `<ul class="toc"><li>a</li></ul>`, `<ul class="nolist"><li>a</li></ul>`},
		{"hidden", `.mobi { display: none } .gone { visibility: hidden }`, `<p>a<span class="mobi">b</span></p><p class="gone">c</p>`, `<p>a</p>`},
		{"block span in a paragraph", `.blk { display: block }`, `<p><span class="blk">a</span></p>`, `<p>a</p>`},
		{"block link in a paragraph", `a.blk { display: block }`, `<p><a class="blk" href="#x">a</a></p>`, `<p><a href="#x">a</a></p>`},
		{"verse lines in a paragraph", `.l { display: block }`, `<p>x<span class="l">one</span> <span class="l">two</span><b>y</b></p>`, `<p>x<br/>one <br/>two<br/><b>y</b></p>`},
		{"block span in a div", `.blk { display: block }`, `<div><span class="blk">a</span>b</div>`, `<div><div>a</div>b</div>`},
		{"block link in a div", `a.blk { display: block }`, `<div><a class="blk" href="#x">a</a></div>`, `<div><div><a href="#x">a</a></div></div>`},
		{"inline-block around blocks", `.it { font-style: italic } .ib { display: inline-block }`, `<div class="it"><blockquote class="ib"><p>a</p></blockquote></div>`, `<div><blockquote><p><i>a</i></p></blockquote></div>`},
		{"bold table head", `thead { font-weight: bold }`, `<table><thead><tr><td>a</td></tr></thead></table>`, `<table><thead><tr><td><b>a</b></td></tr></thead></table>`},
		{"indented quote", `.ext { margin-left: 2em }`, `<p class="ext">a <i>b</i></p>`, `<blockquote><div>a <i>b</i></div></blockquote>`},
		{"indented poem", `.poem { margin-left: 2em }`, `<div class="poem"><p>line one</p><p>line two</p></div>` + strings.Repeat(filler, 3), `<blockquote><p>line one</p><p>line two</p></blockquote>` + strings.Repeat(filler, 3)},
		{"indented chapter wrapper", `.chap { margin-left: 2em }`, `<div class="chap"><h1>T</h1><p>a</p></div>`, `<div><h1>T</h1><p>a</p></div>`},
		{"hanging indent", `.ix { margin-left: 2em; text-indent: -2em }`, `<p class="ix">a</p>`, `<p>a</p>`},
		{"quote with image", `.ext { margin-left: 2em }`, `<p class="ext">a<img src="i.png" alt=""/></p>`, `<p>a<img src="i.png" alt=""/></p>`},
		{"flat blockquote", `blockquote { margin: 0 }`, `<blockquote><p>a</p></blockquote>`, `<div><p>a</p></div>`},
		{"definition with image", ``, `<dl><dd><img src="i.png" alt=""/></dd></dl>`, `<div><div><img src="i.png" alt=""/></div></div>`},
		{"scene break", `.space { margin-top: 2em }`, `<p>a</p><p class="space">b</p>`, `<p>a</p><hr/><p>b</p>`},
		{"no scene break after a heading", `.space { margin-top: 2em }`, `<h2>T</h2><p class="space">b</p>`, `<h2>T</h2><p>b</p>`},
		{"spacer", `.pad { padding-left: 1em }`, `<p>1.<span class="pad"></span>Text</p>`, `<p>1. Text</p>`},
		{"presentational and invalid data attributes", ``, `<p align="center" data-AmznRemoved="x" data-ok="y">a</p>`, `<p data-ok="y">a</p>`},
		{"tt", ``, `<p><tt>x</tt></p>`, `<p><code>x</code></p>`},
		{"samp in a proportional font", `samp { font-family: "LinuxBR", "Verdana", sans-serif }`, `<p><samp>ERSTER TEIL</samp></p>`, `<p>ERSTER TEIL</p>`},
		{"kbd in a proportional font shorthand", `kbd { font: bold 1em Georgia, serif }`, `<p><kbd>x</kbd></p>`, `<p><b>x</b></p>`},
		{"code in a monospace font", `body { font-family: Georgia } code { font-family: "Courier New", monospace }`, `<p><code>x</code></p>`, `<p><code>x</code></p>`},
		{"code inherits no family", `p { font-family: Georgia }`, `<p><code>x</code></p>`, `<p><code>x</code></p>`},
		{"upright em in an italic block", `.it { font-style: italic } .it em { font-style: normal }`, `<p class="it">Read <em>Ulysses</em> now</p>`, `<p><i>Read </i>Ulysses<i> now</i></p>`},
		{"upright span in a bold block", `.bd { font-weight: bold } .lt { font-weight: normal }`, `<p class="bd">a <span class="lt">b</span> c</p>`, `<p><b>a </b>b<b> c</b></p>`},
		{"block em in a div", `em.t { display: block }`, `<div><em class="t">Title</em>text</div>`, `<div><div><em>Title</em></div>text</div>`},
		{"block strong in a div", `strong.t { display: block }`, `<div><strong class="t">Title</strong>text</div>`, `<div><div><strong>Title</strong></div>text</div>`},
		{"scene break in small paragraphs", `p { font-size: 0.8em } .space { margin-top: 2em }`, `<p>a</p><p class="space">b</p>`, `<p>a</p><hr/><p>b</p>`},
		{"indented quote in small paragraphs", `p { font-size: 0.8em } .ext { margin-left: 1.5em }`, `<p class="ext">a</p>`, `<blockquote><div>a</div></blockquote>`},
		{"style element and attribute", `p { color: red }`, `<style>.x { font-style: italic }</style><p class="x" style="font-weight: bold">a</p>`, `<p><b><i>a</i></b></p>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			body, _, _ := bake(t, tt.css, tt.body)

			// ASSERT
			if body != tt.want {
				t.Errorf("body\n %s\nwant\n %s", body, tt.want)
			}
		})
	}
}

func TestHeadingsArePromotedBelowLargerRealHeadings(t *testing.T) {
	// ARRANGE
	css := `h2 { font-size: 2em } .sub { font-size: 1.5em } .subsub { font-size: 1.25em } .big { font-size: 3em }`
	body := `<h2>Chapter</h2><p class="sub">Section</p><p class="subsub">Subsection</p><p class="big">Part</p>` +
		`<p class="sub">` + strings.Repeat("Long large text ", 10) + `</p>`

	// ACT
	got, _, findings := bake(t, css, body)

	// ASSERT
	want := `<h2>Chapter</h2><h3>Section</h3><h4>Subsection</h4><h1>Part</h1><p>` + strings.Repeat("Long large text ", 10) + `</p>`
	if got != want {
		t.Errorf("body\n %s\nwant\n %s", got, want)
	}
	if len(findings) != 1 || findings[0].Code != CodeHeadings {
		t.Errorf("findings %+v", findings)
	}
}

func TestNavLabelSpansStay(t *testing.T) {
	// ARRANGE: a navigation document whose entry without a target has a span as its label.
	navOPF := strings.Replace(opf, `<item id="b" href="text/b.xhtml" media-type="application/xhtml+xml"/>`,
		`<item id="b" href="text/b.xhtml" media-type="application/xhtml+xml" properties="nav"/>`, 1)
	nav := `<nav epub:type="toc"><ol><li><span>(Untitled)</span><ol><li><a href="a.xhtml">A</a></li></ol></li></ol></nav>`
	b, err := container.Read(epubtest.Build(t, []epubtest.File{
		{Name: "mimetype", Data: "application/epub+zip"},
		{Name: "META-INF/container.xml", Data: epubtest.Container},
		{Name: "OEBPS/content.opf", Data: navOPF},
		{Name: "OEBPS/text/a.xhtml", Data: page(strings.Repeat(filler, 20))},
		{Name: "OEBPS/text/b.xhtml", Data: strings.Replace(page(nav), "<html ", `<html xmlns:epub="http://www.idpf.org/2007/ops" `, 1)},
		{Name: "OEBPS/styles/book.css", Data: `p { margin: 0 }`},
		{Name: "OEBPS/styles/base.css", Data: ``},
	}))
	if err != nil {
		t.Fatal(err)
	}

	// ACT
	got, _, err := Apply(b)

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	e, _ := got.Entry("OEBPS/text/b.xhtml")
	if !strings.Contains(string(e.Data), `<li><span>(Untitled)</span><ol>`) {
		t.Errorf("label span lost:\n%s", e.Data)
	}
}

func TestStylesheetsAreReplaced(t *testing.T) {
	// ACT
	_, b, _ := bake(t, `p { color: red }`, `<p>a</p>`)

	// ASSERT
	for _, name := range []string{"OEBPS/styles/book.css", "OEBPS/styles/base.css"} {
		if _, ok := b.Entry(name); ok {
			t.Errorf("%s is still in the book", name)
		}
	}
	css, ok := b.Entry("OEBPS/tilepress.css")
	if !ok || string(css.Data) != Stylesheet {
		t.Fatal("tilepress.css missing")
	}
	var items []string
	for _, it := range b.Package.Manifest {
		items = append(items, it.ID+"="+it.MediaType)
	}
	if got := strings.Join(items, " "); got != "a=application/xhtml+xml b=application/xhtml+xml tilepress-css=text/css" {
		t.Errorf("manifest %s", got)
	}
	e, _ := b.Entry("OEBPS/text/a.xhtml")
	if !strings.Contains(string(e.Data), `<head><title>t</title><link rel="stylesheet" type="text/css" href="../tilepress.css"/></head>`) {
		t.Errorf("head of a.xhtml:\n%s", e.Data)
	}
}

func TestABakedBookStaysAsItIs(t *testing.T) {
	// ARRANGE
	_, once, _ := bake(t, `th { font-weight: bold } .fn { font-size: 0.8em }`,
		`<h1>C<span class="fn">HAPTER</span> 1</h1><table><tr><th>Start</th></tr></table>`)

	// ACT
	twice, findings, err := Apply(once)

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Errorf("findings %v", findings)
	}
	for _, e := range once.Entries {
		if got, _ := twice.Entry(e.Name); !bytes.Equal(got.Data, e.Data) {
			t.Errorf("%s changed:\n%s\n%s", e.Name, e.Data, got.Data)
		}
	}
}

func TestCSSLossesAreReported(t *testing.T) {
	// ACT
	_, _, findings := bake(t, `@media screen { .it { font-style: italic } } p + p { text-indent: 1em }`,
		`<style>p { margin: 0 }</style><p class="it">a</p>`)

	// ASSERT
	want := "CrossInk would lose 1 style block, 1 rule inside @media or @supports, 1 selector it cannot read; the formatting is baked into the markup"
	for _, f := range findings {
		if f.Code == CodeCSS {
			if f.Message != want {
				t.Errorf("message %q", f.Message)
			}
			return
		}
	}
	t.Errorf("no %s finding in %v", CodeCSS, findings)
}
