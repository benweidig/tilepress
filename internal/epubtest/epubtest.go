// Package epubtest builds small EPUB files for tests.
package epubtest

import (
	"archive/zip"
	"bytes"
	"testing"
)

// Container is a container.xml pointing at OEBPS/content.opf.
const Container = `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`

// OPF is a package document with one chapter and one image.
const OPF = `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="id">urn:uuid:test</dc:identifier>
    <dc:title>Test</dc:title>
    <dc:language>en</dc:language>
  </metadata>
  <manifest>
    <item id="ch1" href="text/chapter%201.xhtml" media-type="application/xhtml+xml"/>
    <item id="img" href="images/a.jpg" media-type="image/jpeg" properties="cover-image"/>
  </manifest>
  <spine>
    <itemref idref="ch1"/>
  </spine>
</package>`

// File is one container entry.
type File struct {
	Name string
	Data string
}

// Minimal returns the files of a valid one-chapter EPUB.
func Minimal() []File {
	return []File{
		{"mimetype", "application/epub+zip"},
		{"META-INF/container.xml", Container},
		{"OEBPS/content.opf", OPF},
		{"OEBPS/text/chapter 1.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>Hello</p></body></html>`},
		{"OEBPS/images/a.jpg", "\xff\xd8\xff\xe0not really a jpeg"},
	}
}

// Build zips files in the given order, all deflated.
func Build(t testing.TB, files []File) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range files {
		fw, err := w.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(f.Data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
