package xhtml

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"

	"github.com/benweidig/tilepress/internal/container"
	"github.com/benweidig/tilepress/internal/epubtest"
)

const head = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>t</title></head><body>`

const tail = `</body></html>`

// process parses, cleans and writes a document and returns the written body content.
func process(t *testing.T, src string, isNav bool) (body string, repaired bool) {
	t.Helper()
	doc, repaired, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	Clean(doc)
	Rename(doc, isNav)
	out := Write(doc)
	assertStrict(t, out)
	s := string(out)
	start := strings.Index(s, "<body>") + len("<body>")
	end := strings.LastIndex(s, "</body>")
	return s[start:end], repaired
}

// assertStrict fails unless data parses as XML without knowing any HTML entity, like expat.
func assertStrict(t *testing.T, data []byte) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	for {
		_, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("output is not well-formed: %v\n%s", err, data)
		}
	}
}

func TestParseKeepsAWellFormedDocumentAsWritten(t *testing.T) {
	// ARRANGE: HTML5 would close the p before the div.
	src := head + `<p class="a">x<div>y</div>&nbsp;z</p>` + tail

	// ACT
	body, repaired := process(t, src, false)

	// ASSERT
	if repaired {
		t.Error("reported as repaired")
	}
	if want := `<p class="a">x<div>y</div>` + "\u00a0" + `z</p>`; body != want {
		t.Errorf("body %q, want %q", body, want)
	}
}

func TestParseRepairsBrokenMarkup(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"unclosed paragraphs", `<p>one<p>two`, `<p>one</p><p>two</p>`},
		{"void element without slash", `<p>a<br>b</p>`, `<p>a<br/>b</p>`},
		{"self-closed anchor keeps the following text outside", `<p><a id="n1"/>text</p><p>x &amp y</p>`, `<p><a id="n1"></a>text</p><p>x &amp; y</p>`},
		{"HTML entity", `<p>a&nbsp;b&mdash;c</p><br>`, "<p>a\u00a0b\u2014c</p><br/>"},
		{"upper-case tags", `<P>a</P><BR>`, `<p>a</p><br/>`},
		{"unquoted attribute", `<p class=x>a</p><br>`, `<p class="x">a</p><br/>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			body, repaired := process(t, head+tt.body+tail, false)

			// ASSERT
			if !repaired {
				t.Error("not reported as repaired")
			}
			if body != tt.want {
				t.Errorf("body %q, want %q", body, tt.want)
			}
		})
	}
}

func TestParseConvertsUTF16(t *testing.T) {
	src := strings.Replace(head, "UTF-8", "UTF-16", 1) + "<p>Gr\u00fc\u00dfe</p>" + tail
	for _, tc := range []struct {
		name string
		enc  encoding.Encoding
	}{
		{"little endian with BOM", unicode.UTF16(unicode.LittleEndian, unicode.UseBOM)},
		{"big endian with BOM", unicode.UTF16(unicode.BigEndian, unicode.UseBOM)},
		{"little endian without BOM", unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// ARRANGE
			encoded, err := tc.enc.NewEncoder().Bytes([]byte(src))
			if err != nil {
				t.Fatal(err)
			}

			// ACT
			doc, repaired, err := Parse(encoded)
			if err != nil {
				t.Fatal(err)
			}
			out := string(Write(doc))

			// ASSERT
			if repaired || !strings.Contains(out, "<p>Gr\u00fc\u00dfe</p>") || !strings.HasPrefix(out, `<?xml version="1.0" encoding="UTF-8"?>`) {
				t.Errorf("repaired %v, output %q", repaired, out)
			}
		})
	}
}

func TestParseConvertsADeclaredEncoding(t *testing.T) {
	// ARRANGE
	src := strings.Replace(head, "UTF-8", "windows-1252", 1) + "<p>caf\u00e9 \u2013 \u201cx\u201d</p>" + tail
	encoded, err := charmap.Windows1252.NewEncoder().Bytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}

	// ACT
	doc, _, err := Parse(encoded)
	if err != nil {
		t.Fatal(err)
	}
	out := string(Write(doc))

	// ASSERT
	if !strings.Contains(out, "<p>caf\u00e9 \u2013 \u201cx\u201d</p>") || !strings.HasPrefix(out, `<?xml version="1.0" encoding="UTF-8"?>`) {
		t.Errorf("output %q, want UTF-8 text and declaration", out)
	}
}

func TestClean(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"script", `<p>a</p><script>alert(1)</script>`, `<p>a</p>`},
		{"comment", `<p>a<!-- note --></p>`, `<p>a</p>`},
		{"bare empty span", `<p>a<span></span>b</p>`, `<p>ab</p>`},
		{"empty span inside an empty span", `<p>a<span><span></span></span>b</p>`, `<p>ab</p>`},
		{"empty span with an id is a link target", `<p><span id="n"></span>b</p>`, `<p><span id="n"></span>b</p>`},
		{"empty span with a class can be a spacer", `<p>1.<span class="pad"/>b</p>`, `<p>1.<span class="pad"></span>b</p>`},
		{"section", `<section epub:type="chapter"><p>a</p></section>`, `<div epub:type="chapter"><p>a</p></div>`},
		{"header, footer, aside, nav", `<header>h</header><footer>f</footer><aside>a</aside><nav>n</nav>`, `<div>h</div><div>f</div><div>a</div><div>n</div>`},
		{"figcaption", `<figure><img src="a.jpg" alt=""/><figcaption>c</figcaption></figure>`, `<figure><img src="a.jpg" alt=""/><div>c</div></figure>`},
		{"definition list", `<dl><dt>term <i>x</i></dt><dd>def</dd></dl>`, `<div><p><b>term <i>x</i></b></p><blockquote>def</blockquote></div>`},
		{"pre", `<pre class="code">a  b</pre>`, `<div class="code pre">a  b</div>`},
		{"tt", `<p><tt>x</tt></p>`, `<p><code>x</code></p>`},
		{"koboSpan", `<p><span class="koboSpan" id="kobo.1.1">a</span> <span class="koboSpan">b</span></p>`, `<p>a b</p>`},
		{"kobo wrappers", `<div id="book-columns"><div id="book-inner"><p>a</p></div></div>`, `<p>a</p>`},
		{"MathML with alttext", `<p><math xmlns="http://www.w3.org/1998/Math/MathML" alttext="x^2"><mi>x</mi></math></p>`, `<p>x^2</p>`},
		{"MathML with TeX", `<p><math xmlns="http://www.w3.org/1998/Math/MathML"><semantics><mi>x</mi><annotation encoding="application/x-tex">\alpha</annotation></semantics></math></p>`, `<p>\alpha</p>`},
		{"MathML text", `<math xmlns="http://www.w3.org/1998/Math/MathML" display="block"><mi>a</mi> <mo>+</mo> <mi>b</mi></math>`, `<div>a + b</div>`},
		{"inline SVG stays", `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><image xlink:href="a.jpg"/></svg>`, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><image xlink:href="a.jpg"/></svg>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			body, _ := process(t, head+tt.body+tail, false)

			// ASSERT
			if body != tt.want {
				t.Errorf("body\n %q\nwant\n %q", body, tt.want)
			}
		})
	}
}

func TestCleanKeepsTheNavigationDocument(t *testing.T) {
	// ARRANGE
	src := head + `<nav epub:type="toc"><ol><li><a href="a.xhtml">A</a></li></ol></nav>` + tail

	// ACT
	body, _ := process(t, src, true)

	// ASSERT
	if !strings.HasPrefix(body, `<nav epub:type="toc">`) {
		t.Errorf("body %q, want the nav element kept", body)
	}
}

func TestWriteDeclaresNamespacesOfARepairedDocument(t *testing.T) {
	// ARRANGE: no namespace declarations at all, and a broken paragraph.
	src := `<html><body><p epub:type="note">a<p><svg><image xlink:href="a.jpg"/></svg></body></html>`

	// ACT
	doc, _, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	out := Write(doc)

	// ASSERT
	assertStrict(t, out)
	for _, want := range []string{`xmlns="http://www.w3.org/1999/xhtml"`, `xmlns:epub="http://www.idpf.org/2007/ops"`,
		`xmlns:xlink="http://www.w3.org/1999/xlink"`, `<svg xmlns="http://www.w3.org/2000/svg">`, `xlink:href="a.jpg"`} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("output lacks %s:\n%s", want, out)
		}
	}
}

func TestWriteDropsWhatXMLCannotHold(t *testing.T) {
	// ARRANGE
	src := head + "<p foo:bar=\"x\" a@b=\"y\" title=\"t\">a\x01b</p><br>" + tail

	// ACT
	body, _ := process(t, src, false)

	// ASSERT
	if body != `<p title="t">ab</p><br/>` {
		t.Errorf("body %q", body)
	}
}

func TestApply(t *testing.T) {
	// ARRANGE
	opf := strings.Replace(epubtest.OPF, `<item id="ch1" href="text/chapter%201.xhtml" media-type="application/xhtml+xml"/>`,
		`<item id="a" href="a.xhtml" media-type="application/xhtml+xml"/>
    <item id="b" href="b.xhtml" media-type="application/xhtml+xml" properties="scripted"/>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>`, 1)
	b, err := container.Read(epubtest.Build(t, []epubtest.File{
		{Name: "mimetype", Data: "application/epub+zip"},
		{Name: "META-INF/container.xml", Data: epubtest.Container},
		{Name: "OEBPS/content.opf", Data: opf},
		{Name: "OEBPS/a.xhtml", Data: head + `<p>broken<br></p>` + tail},
		{Name: "OEBPS/b.xhtml", Data: head + `<section><p>fine</p></section><script>x()</script>` + tail},
		{Name: "OEBPS/nav.xhtml", Data: head + `<nav epub:type="toc"><ol><li><a href="a.xhtml">A</a></li></ol></nav>` + tail},
	}))
	if err != nil {
		t.Fatal(err)
	}

	// ACT
	got, findings, err := Apply(b)
	if err != nil {
		t.Fatal(err)
	}

	// ASSERT
	if len(findings) != 1 || findings[0].Path != "OEBPS/a.xhtml" || findings[0].Code != CodeRepaired {
		t.Errorf("findings %+v, want one repair of a.xhtml", findings)
	} else if want := "not well-formed XML (line 3: element <br> closed by </p>)"; !strings.HasPrefix(findings[0].Message, want) {
		t.Errorf("message %q, want the line", findings[0].Message)
	}
	for name, want := range map[string]string{"OEBPS/a.xhtml": "<br/>", "OEBPS/b.xhtml": "<section><p>fine</p></section>", "OEBPS/nav.xhtml": "<nav "} {
		e, _ := got.Entry(name)
		if !bytes.Contains(e.Data, []byte(want)) {
			t.Errorf("%s lacks %q:\n%s", name, want, e.Data)
		}
	}
	for _, it := range got.Package.Manifest {
		if it.ID == "b" && len(it.Properties) != 0 {
			t.Errorf("b.xhtml keeps properties %v after its script was removed", it.Properties)
		}
	}
	if orig, _ := b.Entry("OEBPS/b.xhtml"); bytes.Contains(orig.Data, []byte("<script>")) == false {
		t.Error("Apply changed its argument")
	}
}

func TestFlattenedTables(t *testing.T) {
	tests := []struct {
		name, table string
		want        int // index in tableReasons, or -1
	}{
		{"simple", `<table><tr><th>a</th><td>b</td></tr></table>`, -1},
		{"eight columns", `<table><tr>` + strings.Repeat(`<td>x</td>`, 8) + `</tr></table>`, -1},
		{"nine columns", `<table><tr>` + strings.Repeat(`<td>x</td>`, 9) + `</tr></table>`, 0},
		{"colspan counts", `<table><tbody><tr><td colspan="5">x</td><td colspan="4">y</td></tr></tbody></table>`, 0},
		{"long cell", `<table><tr><td>` + strings.Repeat("word ", 161) + `</td></tr></table>`, 1},
		{"rowspan", `<table><tr><td rowspan="2">x</td></tr><tr><td>y</td></tr></table>`, 2},
		{"rowspan of one", `<table><tr><td rowspan="1">x</td></tr></table>`, -1},
		{"nested", `<table><tr><td><table><tr><td>x</td></tr></table></td></tr></table>`, 3},
		{"image", `<table><tr><td><img src="a.png" alt=""/></td></tr></table>`, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ARRANGE
			doc, _, err := Parse([]byte(`<html xmlns="http://www.w3.org/1999/xhtml"><body>` + tt.table + `</body></html>`))
			if err != nil {
				t.Fatal(err)
			}

			// ACT
			got := flattenedTables(doc.Root)

			// ASSERT
			switch {
			case tt.want < 0 && len(got) != 0:
				t.Errorf("flattened for %q", tableReasons[got[0]])
			case tt.want >= 0 && (len(got) != 1 || got[0] != tt.want):
				t.Errorf("got %v, want [%d]", got, tt.want)
			}
		})
	}
}
