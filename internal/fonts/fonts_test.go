package fonts

import (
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
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="tilepress-css" href="tilepress.css" media-type="text/css"/>
    <item id="f1" href="fonts/serif.otf" media-type="application/vnd.ms-opentype"/>
    <item id="f2" href="fonts/sans.woff" media-type="font/woff"/>
  </manifest>
  <spine><itemref idref="a"/></spine>
</package>`

const css = ".center { text-align: center }\n"

func page(body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>❦ t</title></head><body>` + body + `</body></html>`
}

func encryption(uris ...string) string {
	var b strings.Builder
	b.WriteString(`<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:enc="http://www.w3.org/2001/04/xmlenc#">`)
	for _, u := range uris {
		b.WriteString(`<enc:EncryptedData><enc:EncryptionMethod Algorithm="http://www.idpf.org/2008/embedding"/>` +
			`<enc:CipherData><enc:CipherReference URI="` + u + `"/></enc:CipherData></enc:EncryptedData>`)
	}
	b.WriteString(`</encryption>`)
	return b.String()
}

// apply runs the stage on a book whose chapter has body and whose navigation document has nav.
func apply(t *testing.T, body, nav string, extra ...epubtest.File) (book.Book, []finding.Finding) {
	t.Helper()
	files := []epubtest.File{
		{Name: "mimetype", Data: "application/epub+zip"},
		{Name: "META-INF/container.xml", Data: epubtest.Container},
		{Name: "OEBPS/content.opf", Data: opf},
		{Name: "OEBPS/text/a.xhtml", Data: page(body)},
		{Name: "OEBPS/nav.xhtml", Data: page(nav)},
		{Name: "OEBPS/tilepress.css", Data: css},
		{Name: "OEBPS/fonts/serif.otf", Data: "OTTO"},
		{Name: "OEBPS/fonts/sans.woff", Data: "wOFF"},
	}
	b, err := container.Read(epubtest.Build(t, append(files, extra...)))
	if err != nil {
		t.Fatal(err)
	}
	b, findings, err := Apply(b)
	if err != nil {
		t.Fatal(err)
	}
	return b, findings
}

func body(t *testing.T, b book.Book, name string) string {
	t.Helper()
	e, ok := b.Entry(name)
	if !ok {
		t.Fatalf("%s missing", name)
	}
	s := string(e.Data)
	start, end := strings.Index(s, "<body>"), strings.Index(s, "</body>")
	return s[start+len("<body>") : end]
}

func message(findings []finding.Finding, code string) string {
	var out []string
	for _, f := range findings {
		if f.Code == code {
			out = append(out, f.Message)
		}
	}
	return strings.Join(out, " | ")
}

func manifest(b book.Book) string {
	var items []string
	for _, it := range b.Package.Manifest {
		items = append(items, it.ID)
	}
	return strings.Join(items, " ")
}

func TestFontsAreRemoved(t *testing.T) {
	// ARRANGE
	enc := epubtest.File{Name: "META-INF/encryption.xml", Data: encryption("OEBPS/fonts/serif.otf")}

	// ACT
	b, findings := apply(t, `<p>a</p>`, `<p>n</p>`, enc, epubtest.File{Name: "OEBPS/fonts/stray.ttf", Data: "x"})

	// ASSERT
	for _, name := range []string{"OEBPS/fonts/serif.otf", "OEBPS/fonts/sans.woff", "OEBPS/fonts/stray.ttf", "META-INF/encryption.xml"} {
		if _, ok := b.Entry(name); ok {
			t.Errorf("%s is still in the book", name)
		}
	}
	if got := manifest(b); got != "a nav tilepress-css" {
		t.Errorf("manifest %s", got)
	}
	if got := message(findings, CodeRemoved); got != "3 embedded fonts removed: 1 TrueType, 1 OpenType, 1 WOFF; 1 obfuscated" {
		t.Errorf("finding %q", got)
	}
}

func TestEncryptionIsKeptWhenItListsOtherFiles(t *testing.T) {
	// ARRANGE
	enc := epubtest.File{Name: "META-INF/encryption.xml", Data: encryption("OEBPS/fonts/serif.otf", "OEBPS/text/a.xhtml")}

	// ACT
	b, findings := apply(t, `<p>a</p>`, `<p>n</p>`, enc)

	// ASSERT
	e, ok := b.Entry("META-INF/encryption.xml")
	if !ok {
		t.Fatal("encryption.xml removed")
	}
	if strings.Contains(string(e.Data), "serif.otf") || !strings.Contains(string(e.Data), "OEBPS/text/a.xhtml") {
		t.Errorf("encryption.xml should list a.xhtml only:\n%s", e.Data)
	}
	if message(findings, CodeEncryption) == "" {
		t.Error("no finding")
	}
}

func TestEncryptionOfMissingFilesIsRemoved(t *testing.T) {
	// ARRANGE: encryption.xml lists a removed font and fonts the book does not contain.
	enc := epubtest.File{Name: "META-INF/encryption.xml", Data: encryption("OEBPS/fonts/serif.otf", "fonts/00001.otf", "fonts/00002.otf")}

	// ACT
	b, findings := apply(t, `<p>a</p>`, `<p>n</p>`, enc)

	// ASSERT
	if _, ok := b.Entry("META-INF/encryption.xml"); ok {
		t.Error("encryption.xml kept")
	}
	if got := message(findings, CodeEncryption); got != "" {
		t.Errorf("finding %q", got)
	}
}

func TestText(t *testing.T) {
	for _, tc := range []struct {
		name, in, want, missing string
	}{
		{"ornament before a heading", `<h2>❧ Frontmatter</h2>`, `<h2>Frontmatter</h2>`, ""},
		{"ornament between words", `<p>a ❦ b</p>`, `<p>a b</p>`, ""},
		{"ornament block", `<p class="center"><span>❦ ❦ ❦</span></p>`, `<hr/>`, ""},
		{"asterism block", `<div><p>⁂</p></div>`, `<div><hr/></div>`, ""},
		{"ornament heading keeps its id", `<h2 id="c3">❧</h2>`, `<hr id="c3"/>`, ""},
		{"ids inside an ornament block stay", `<p id="s1"><span id="s2">❦</span><a id="s3"></a></p>`, `<div id="s2"></div><div id="s3"></div><hr id="s1"/>`, ""},
		{"ornament beside an image stays a block", `<p>❦<img src="a.png" alt=""/></p>`, `<p><img src="a.png" alt=""/></p>`, ""},
		{"symbol is reported, not removed", `<p>★ ★ ⇨</p>`, `<p>★ ★ ⇨</p>`,
			"3 characters the reader fonts cannot draw: U+2605 ★ (2), U+21E8 ⇨ (1)"},
		{"spaces and Greek drawn without glyphs", "<p>a\u2009b\u00a0ω\u200b</p>", "<p>a\u2009b\u00a0ω\u200b</p>", ""},
		{"non-breaking hyphen becomes a hyphen", "<p>e\u2011mail</p>", "<p>e\u2010mail</p>", ""},
		{"circled numbers", `<p>popped ① captured ⑳ ❿ ➀ ➓ ⓪</p>`, `<p>popped (1) captured (20) (10) (1) (10) (0)</p>`, ""},
		{"arrows", `<p>a → b ← c ↔ d ⇒ e ⇐ f ⇔ g ⟶ h ↦ i</p>`, `<p>a -&gt; b &lt;- c &lt;-&gt; d =&gt; e &lt;= f &lt;=&gt; g -&gt; h |-&gt; i</p>`, ""},
		{"back-link arrows", `<p>a<a href="#n1">↩</a> b ↪</p>`, `<p>a<a href="#n1">&lt;-</a> b -&gt;</p>`, ""},
		{"emoji", `<p>a 💩 b</p>`, `<p>a &lt;pile of poo&gt; b</p>`, ""},
		{"emoji with skin tone and variation selector", "<p>👍🏽 ❤\ufe0f 🚀\ufe0f</p>", "<p>&lt;thumbs up sign&gt; ❤\ufe0f &lt;rocket&gt;</p>", "1 character the reader fonts cannot draw: U+2764 ❤ (1)"},
		{"joined emoji", "<p>👨\u200d💻!</p>", `<p>&lt;man personal computer&gt;!</p>`, ""},
		{"flag", `<p>🇩🇪 🇫🇷</p>`, `<p>&lt;DE&gt; &lt;FR&gt;</p>`, ""},
		{"trademark sign", `<p>Java™ ©2024 Acme® Inc.</p>`, `<p>Java(TM) ©2024 Acme® Inc.</p>`, ""},
		{"trademark sign in code stays", `<p><code>™</code></p>`, `<p><code>™</code></p>`, ""},
		{"arrow in code stays", `<p><code>a → b</code></p>`, `<p><code>a → b</code></p>`, ""},
		{"circled number in code stays", `<p><code>①</code></p>`, `<p><code>①</code></p>`, ""},
		{"code is not cleaned", `<p><code>❦</code></p>`, `<p><code>❦</code></p>`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// ACT
			b, findings := apply(t, tc.in, `<p>n</p>`)

			// ASSERT
			if got := body(t, b, "OEBPS/text/a.xhtml"); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
			if got := message(findings, CodeMissing); got != tc.missing && !strings.Contains(tc.in, "code") {
				t.Errorf("missing %q, want %q", got, tc.missing)
			}
		})
	}
}

func TestReplacementsAreReported(t *testing.T) {
	// ACT
	_, findings := apply(t, "<p>e\u2011mail, x\u2011ray ① → ← ™ 💩 👍🏽</p>", `<p>n</p>`)

	// ASSERT
	want := "replaced with text the reader fonts draw: 2 arrows, 1 circled number, 2 non-breaking hyphens, 1 trademark sign, 2 emoji"
	if got := message(findings, CodeReplaced); got != want {
		t.Errorf("finding %q\nwant    %q", got, want)
	}
}

func TestNavigationKeepsItsEntries(t *testing.T) {
	// ACT
	b, _ := apply(t, `<p>a</p>`, `<ol><li><a href="text/a.xhtml">❦</a></li></ol>`)

	// ASSERT
	if got := body(t, b, "OEBPS/nav.xhtml"); got != `<ol><li><a href="text/a.xhtml"></a></li></ol>` {
		t.Errorf("nav %s", got)
	}
}

func TestMonoIsAddedForCode(t *testing.T) {
	// ACT
	b, findings := apply(t, `<div class="pre">x := 1 ★</div>`, `<p>n</p>`)

	// ASSERT
	if got := manifest(b); got != "a nav tilepress-css tilepress-mono" {
		t.Errorf("manifest %s", got)
	}
	font, ok := b.Entry("OEBPS/DejaVuSansMono.ttf")
	if !ok || len(font.Data) != len(monoFont) {
		t.Error("font missing")
	}
	sheet, _ := b.Entry("OEBPS/tilepress.css")
	if want := css + monoRule("DejaVuSansMono.ttf"); string(sheet.Data) != want {
		t.Errorf("stylesheet\n%s\nwant\n%s", sheet.Data, want)
	}
	if !strings.Contains(string(sheet.Data), `src: url("DejaVuSansMono.ttf")`) {
		t.Error("no font-face")
	}
	if got := message(findings, CodeMissing); got != "" {
		t.Errorf("missing %q: DejaVu Sans Mono draws ★", got)
	}
}

func TestASecondRunKeepsTheMonoFont(t *testing.T) {
	// ARRANGE
	b, _ := apply(t, `<div class="pre">x := 1</div>`, `<p>n</p>`)

	// ACT
	b, findings, err := Apply(b)

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Errorf("findings %v", findings)
	}
	if got := manifest(b); got != "a nav tilepress-css tilepress-mono" {
		t.Errorf("manifest %s", got)
	}
	if sheet, _ := b.Entry("OEBPS/tilepress.css"); strings.Count(string(sheet.Data), "@font-face") != 1 {
		t.Errorf("stylesheet\n%s", sheet.Data)
	}
}

func TestMonoIsLeftOutWithoutCode(t *testing.T) {
	// ACT
	b, findings := apply(t, `<p>a</p>`, `<p><code>n</code></p>`)

	// ASSERT
	if got := manifest(b); got != "a nav tilepress-css" {
		t.Errorf("manifest %s", got)
	}
	if message(findings, CodeMono) != "" {
		t.Error("mono finding")
	}
}

func TestReaderCoverage(t *testing.T) {
	// ASSERT
	for _, r := range "aZäßœ€–—“”…" {
		if !readerDraws(r) {
			t.Errorf("U+%04X %c not covered", r, r)
		}
	}
	for _, r := range "❧❦★" {
		if readerDraws(r) {
			t.Errorf("U+%04X %c covered", r, r)
		}
	}
}
