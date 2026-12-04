package book

import (
	"errors"
	"slices"
	"testing"

	"github.com/benweidig/tilepress/internal/epubtest"
)

func TestParseContainer(t *testing.T) {
	tests := []struct {
		name    string
		doc     string
		want    string
		wantErr error
	}{
		{"package rootfile", epubtest.Container, "OEBPS/content.opf", nil},
		{"rootfile without media type", `<container><rootfiles><rootfile full-path="a.opf"/></rootfiles></container>`, "a.opf", nil},
		{"only other media types", `<container><rootfiles><rootfile full-path="a.pdf" media-type="application/pdf"/></rootfiles></container>`, "", ErrNoPackage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			got, err := ParseContainer([]byte(tt.doc))

			// ASSERT
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("path = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParsePackage(t *testing.T) {
	// ACT
	pkg, err := ParsePackage("OEBPS/content.opf", []byte(epubtest.OPF))

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Version != "3.0" {
		t.Errorf("version = %q", pkg.Version)
	}
	wantManifest := []Item{
		{ID: "ch1", Href: "text/chapter%201.xhtml", Path: "OEBPS/text/chapter 1.xhtml", MediaType: "application/xhtml+xml"},
		{ID: "img", Href: "images/a.jpg", Path: "OEBPS/images/a.jpg", MediaType: "image/jpeg", Properties: []string{"cover-image"}},
	}
	if !slices.EqualFunc(pkg.Manifest, wantManifest, itemEqual) {
		t.Errorf("manifest = %+v\nwant %+v", pkg.Manifest, wantManifest)
	}
	if !slices.Equal(pkg.Spine, []ItemRef{{IDRef: "ch1", Linear: true}}) {
		t.Errorf("spine = %+v", pkg.Spine)
	}
}

func TestParsePackageReadsNonLinearSpineItems(t *testing.T) {
	// ARRANGE
	opf := `<package><spine><itemref idref="a"/><itemref idref="b" linear="no"/></spine></package>`

	// ACT
	pkg, err := ParsePackage("content.opf", []byte(opf))

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	want := []ItemRef{{IDRef: "a", Linear: true}, {IDRef: "b", Linear: false}}
	if !slices.Equal(pkg.Spine, want) {
		t.Errorf("spine = %+v, want %+v", pkg.Spine, want)
	}
}

func TestResolveHref(t *testing.T) {
	tests := []struct{ base, href, want string }{
		{"OEBPS/content.opf", "text/a.xhtml", "OEBPS/text/a.xhtml"},
		{"content.opf", "a.xhtml", "a.xhtml"},
		{"OEBPS/text/a.xhtml", "../images/b%20c.jpg", "OEBPS/images/b c.jpg"},
		{"OEBPS/text/a.xhtml", "b.xhtml#note1", "OEBPS/text/b.xhtml"},
	}
	for _, tt := range tests {
		t.Run(tt.href, func(t *testing.T) {
			// ACT
			got := ResolveHref(tt.base, tt.href)

			// ASSERT
			if got != tt.want {
				t.Errorf("ResolveHref(%q, %q) = %q, want %q", tt.base, tt.href, got, tt.want)
			}
		})
	}
}

func TestWithEntryLeavesTheOriginalUnchanged(t *testing.T) {
	// ARRANGE
	b := Book{Entries: []Entry{{Name: "a", Data: []byte("1")}}}

	// ACT
	replaced := b.WithEntry(Entry{Name: "a", Data: []byte("2")})
	appended := b.WithEntry(Entry{Name: "b", Data: []byte("3")})

	// ASSERT
	if e, _ := b.Entry("a"); string(e.Data) != "1" {
		t.Errorf("original changed: %q", e.Data)
	}
	if e, _ := replaced.Entry("a"); string(e.Data) != "2" || len(replaced.Entries) != 1 {
		t.Errorf("replace failed: %+v", replaced.Entries)
	}
	if len(appended.Entries) != 2 {
		t.Errorf("append failed: %+v", appended.Entries)
	}
}

func itemEqual(a, b Item) bool {
	return a.ID == b.ID && a.Href == b.Href && a.Path == b.Path && a.MediaType == b.MediaType &&
		slices.Equal(a.Properties, b.Properties)
}

func TestIsAbsoluteURL(t *testing.T) {
	tests := []struct {
		href string
		want bool
	}{
		{"http://example.org/a.xhtml", true},
		{"mailto:someone@example.org", true},
		{"urn:isbn:123", true},
		{"b.xhtml#fn:2", false},
		{"#fn:2", false},
		{"text/b.xhtml", false},
		{"../a:b/c.xhtml", false},
		{"1a:b", false},
		{"", false},
	}
	for _, tt := range tests {
		// ACT
		got := IsAbsoluteURL(tt.href)

		// ASSERT
		if got != tt.want {
			t.Errorf("IsAbsoluteURL(%q) = %v, want %v", tt.href, got, tt.want)
		}
	}
}
