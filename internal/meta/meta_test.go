package meta

import (
	"strings"
	"testing"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/container"
	"github.com/benweidig/tilepress/internal/epubtest"
	"github.com/benweidig/tilepress/internal/finding"
)

const english = `It was a cold morning when she left the house and walked down to the harbour. The boats were still
in the water, and the men were loading the nets for the day. She had not been there for many years, but
everything looked as it had when she was a child. He was waiting for her at the end of the pier, with his
hands in the pockets of a coat that was too big for him. They did not speak for a long time.`

const german = `Es war einmal ein Mann, der in einem kleinen Haus am Rande des Waldes wohnte. Er hatte nicht viel,
aber er war mit seinem Leben zufrieden. Jeden Morgen ging er in den Wald und sammelte Holz für den Winter.
Die Kinder aus dem Dorf kamen oft zu ihm, und er erzählte ihnen Geschichten von früher. Sie hörten ihm gern zu,
denn er wusste viel über die Tiere und die Pflanzen, die im Wald lebten. Auch die alten Leute mochten ihn.`

// opf returns a package document with the given metadata children.
func opf(metadata string) string {
	return `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" xmlns:opf="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:isbn:9780000000001</dc:identifier>
    <dc:title>T</dc:title>` + metadata + `
  </metadata>
  <manifest>
    <item id="a" href="a.xhtml" media-type="application/xhtml+xml"/>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
  </manifest>
  <spine toc="ncx"><itemref idref="a"/></spine>
</package>`
}

const ncxDoc = `<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/"><head>
<meta content="calibre:1234" name="dtb:uid"/>
<meta name="dtb:depth" content="1"/>
</head><navMap/></ncx>`

func apply(t *testing.T, metadata, text string, o Options) (book.Book, []finding.Finding) {
	t.Helper()
	bk, err := container.Read(epubtest.Build(t, []epubtest.File{
		{Name: "mimetype", Data: "application/epub+zip"},
		{Name: "META-INF/container.xml", Data: epubtest.Container},
		{Name: "OEBPS/content.opf", Data: opf(metadata)},
		{Name: "OEBPS/toc.ncx", Data: ncxDoc},
		{Name: "OEBPS/a.xhtml", Data: `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>a</title></head><body><p>` + text + `</p></body></html>`},
	}))
	if err != nil {
		t.Fatal(err)
	}
	bk, findings, err := Apply(bk, o)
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

func codes(findings []finding.Finding) string {
	var c []string
	for _, f := range findings {
		c = append(c, f.Code)
	}
	return strings.Join(c, " ")
}

func TestTheNCXIdentifierFollowsThePackage(t *testing.T) {
	// ACT
	bk, findings := apply(t, `<dc:language>en</dc:language>`, english, Options{})

	// ASSERT
	if n := entry(t, bk, "OEBPS/toc.ncx"); !strings.Contains(n, `<meta content="urn:isbn:9780000000001" name="dtb:uid"/>`) {
		t.Errorf("ncx:\n%s", n)
	}
	if codes(findings) != CodeNCX {
		t.Errorf("findings %v", findings)
	}
}

func TestABookWithoutProblemsStays(t *testing.T) {
	// ARRANGE
	in := opf(`<dc:language>en-GB</dc:language><dc:creator>A</dc:creator>`)

	// ACT
	bk, findings := apply(t, `<dc:language>en-GB</dc:language><dc:creator>A</dc:creator>`, english, Options{})

	// ASSERT
	if got := entry(t, bk, "OEBPS/content.opf"); got != in {
		t.Errorf("package changed:\n%s", got)
	}
	if codes(findings) != CodeNCX {
		t.Errorf("findings %v", findings)
	}
}

func TestOtherCreatorsBecomeContributors(t *testing.T) {
	// ARRANGE
	metadata := `
    <dc:creator opf:role="aut">Author</dc:creator>
    <dc:creator opf:role="trl">Translator</dc:creator>
    <dc:creator id="e">Editor</dc:creator>
    <meta refines="#e" property="role" scheme="marc:relators">edt</meta>
    <dc:language>en</dc:language>`

	// ACT
	bk, findings := apply(t, metadata, english, Options{})

	// ASSERT
	o := entry(t, bk, "OEBPS/content.opf")
	for _, want := range []string{
		`<dc:creator opf:role="aut">Author</dc:creator>`,
		`<dc:contributor opf:role="trl">Translator</dc:contributor>`,
		`<dc:contributor id="e">Editor</dc:contributor>`,
	} {
		if !strings.Contains(o, want) {
			t.Errorf("package lacks %s:\n%s", want, o)
		}
	}
	if !strings.Contains(codes(findings), CodeCreators) {
		t.Errorf("findings %v", findings)
	}
}

func TestCreatorsStayWithoutAnAuthor(t *testing.T) {
	// ACT
	bk, _ := apply(t, `<dc:creator opf:role="edt">Editor</dc:creator><dc:language>en</dc:language>`, english, Options{})

	// ASSERT
	if o := entry(t, bk, "OEBPS/content.opf"); !strings.Contains(o, `<dc:creator opf:role="edt">Editor</dc:creator>`) {
		t.Errorf("package:\n%s", o)
	}
}

func TestLanguage(t *testing.T) {
	tests := []struct {
		name     string
		metadata string
		text     string
		opts     Options
		want     string // the dc:language elements of the result
		code     string
	}{
		{"missing is detected", ``, german, Options{}, `<dc:language>de</dc:language>`, CodeLanguage},
		{"und is detected", `<dc:language>und</dc:language>`, german, Options{}, `<dc:language>de</dc:language>`, CodeLanguage},
		{"unreadable is replaced", `<dc:language>German</dc:language>`, german, Options{}, `<dc:language>de</dc:language>`, CodeLanguage},
		{"undetectable is reported", ``, "Kurz.", Options{}, ``, CodeUnknown},
		{"the detected one of several is kept", `<dc:language>en</dc:language><dc:language>de</dc:language>`, german, Options{}, `<dc:language>de</dc:language>`, CodeLanguages},
		{"the first of several is kept", `<dc:language>fr</dc:language><dc:language>it</dc:language>`, "Kurz.", Options{}, `<dc:language>fr</dc:language>`, CodeLanguages},
		{"a mismatch is reported", `<dc:language>en</dc:language>`, german, Options{}, `<dc:language>en</dc:language>`, CodeMismatch},
		{"another language is left alone", `<dc:language>nl</dc:language>`, german, Options{}, `<dc:language>nl</dc:language>`, ""},
		{"--lang replaces all", `<dc:language>en</dc:language><dc:language>fr</dc:language>`, english, Options{Lang: "de"}, `<dc:language>de</dc:language>`, CodeLanguage},
		{"--lang adds one", ``, english, Options{Lang: "de"}, `<dc:language>de</dc:language>`, CodeLanguage},
		{"--lang equal to the book", `<dc:language>de</dc:language>`, english, Options{Lang: "de"}, `<dc:language>de</dc:language>`, ""},
	}
	languages := func(o string) string {
		var out []string
		for _, part := range strings.Split(o, "<dc:language>")[1:] {
			v, _, _ := strings.Cut(part, "</dc:language>")
			out = append(out, "<dc:language>"+v+"</dc:language>")
		}
		return strings.Join(out, "")
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			bk, findings := apply(t, tt.metadata, tt.text, tt.opts)

			// ASSERT
			if got := languages(entry(t, bk, "OEBPS/content.opf")); got != tt.want {
				t.Errorf("languages %s, want %s", got, tt.want)
			}
			got := strings.TrimSpace(strings.TrimSuffix(codes(findings), CodeNCX))
			if got != tt.code {
				t.Errorf("findings %v", findings)
			}
		})
	}
}

func TestAnAddedLanguageIsIndentedLikeItsSiblings(t *testing.T) {
	// ACT
	bk, _ := apply(t, ``, german, Options{})

	// ASSERT
	if o := entry(t, bk, "OEBPS/content.opf"); !strings.Contains(o, "<dc:title>T</dc:title>\n    <dc:language>de</dc:language>\n  </metadata>") {
		t.Errorf("package:\n%s", o)
	}
}
