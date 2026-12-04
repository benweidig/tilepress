package book

import (
	"testing"
)

const editOPF = `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>T &amp; U</dc:title>
  </metadata>
  <manifest>
    <item id="a" href="a.gif" media-type="image/gif"/>
    <item id="b" href="b.jpg" media-type="image/jpeg"></item>
    <item id="c" href="c.jpg" media-type="image/jpeg" properties="svg"/>
    <item id="d" href="d.xhtml" media-type="application/xhtml+xml" properties="scripted svg"/>
  </manifest>
</package>`

func TestEditPackage(t *testing.T) {
	// ARRANGE
	edit := PackageEdit{
		Items: map[string]ItemEdit{
			"a": {Href: "a.jpg", MediaType: "image/jpeg"},
			"b": {Remove: true},
			"c": {AddProperty: "cover-image", RemoveProperties: []string{"svg"}},
			"d": {RemoveProperties: []string{"svg", "scripted"}},
		},
		Metadata: `<meta name="cover" content="c"/>` + "\n  ",
		Manifest: `  <item id="e" href="e.png" media-type="image/png"/>` + "\n  ",
	}

	// ACT
	got, err := EditPackage([]byte(editOPF), edit)

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	want := `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>T &amp; U</dc:title>
  <meta name="cover" content="c"/>
  </metadata>
  <manifest>
    <item id="a" href="a.jpg" media-type="image/jpeg"/>
    <item id="c" href="c.jpg" media-type="image/jpeg" properties="cover-image"/>
    <item id="d" href="d.xhtml" media-type="application/xhtml+xml"/>
    <item id="e" href="e.png" media-type="image/png"/>
  </manifest>
</package>`
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestEditPackageAddsAMissingPropertiesAttribute(t *testing.T) {
	// ACT
	got, err := EditPackage([]byte(editOPF), PackageEdit{Items: map[string]ItemEdit{"a": {AddProperty: "cover-image"}}})

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := ParsePackage("content.opf", got)
	if err != nil {
		t.Fatal(err)
	}
	if props := pkg.Manifest[0].Properties; len(props) != 1 || props[0] != "cover-image" {
		t.Errorf("properties %v, want cover-image", props)
	}
}

func TestRelativeHref(t *testing.T) {
	tests := []struct{ from, to, want string }{
		{"OEBPS/text/a.xhtml", "OEBPS/images/b.jpg", "../images/b.jpg"},
		{"OEBPS/a.xhtml", "OEBPS/images/b c.jpg", "images/b%20c.jpg"},
		{"OEBPS/content.opf", "OEBPS/b.jpg", "b.jpg"},
		{"content.opf", "img/b.jpg", "img/b.jpg"},
		{"a/b/c.xhtml", "x/y.jpg", "../../x/y.jpg"},
	}
	for _, tt := range tests {
		// ACT
		got := RelativeHref(tt.from, tt.to)

		// ASSERT
		if got != tt.want {
			t.Errorf("RelativeHref(%q, %q) = %q, want %q", tt.from, tt.to, got, tt.want)
		}
		if back := ResolveHref(tt.from, got); back != tt.to {
			t.Errorf("ResolveHref of %q gives %q, want %q", got, back, tt.to)
		}
	}
}

func TestEditPackageChangesSpineAndGuide(t *testing.T) {
	// ARRANGE
	opf := `<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <spine toc="ncx">
    <itemref idref="a"/>
    <itemref idref="b" linear="no"></itemref>
    <itemref idref="c"/>
  </spine>
  <guide>
    <reference type="text" title="Start" href="b.xhtml#x"/>
    <reference type="toc" href="c.xhtml"/>
  </guide>
</package>`
	edit := PackageEdit{
		Spine: map[string]SpineEdit{
			"a": {Remove: true},
			"b": {After: []string{"b2", "b3"}},
		},
		GuideHref: func(h string) string {
			if h == "b.xhtml#x" {
				return "b2.xhtml#x"
			}
			return h
		},
	}

	// ACT
	got, err := EditPackage([]byte(opf), edit)

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	want := `<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <spine toc="ncx">
    <itemref idref="b" linear="no"></itemref>
    <itemref idref="b2" linear="no"/>
    <itemref idref="b3" linear="no"/>
    <itemref idref="c"/>
  </spine>
  <guide>
    <reference type="text" title="Start" href="b2.xhtml#x"/>
    <reference type="toc" href="c.xhtml"/>
  </guide>
</package>`
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
