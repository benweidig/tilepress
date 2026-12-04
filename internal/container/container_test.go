package container

import (
	"archive/zip"
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/epubtest"
)

func TestRoundTripKeepsEveryFile(t *testing.T) {
	// ARRANGE
	files := epubtest.Minimal()
	src := epubtest.Build(t, files)

	// ACT
	b, err := Read(src)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Write(&out, b); err != nil {
		t.Fatal(err)
	}
	again, err := Read(out.Bytes())

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Entries) != len(files) {
		t.Fatalf("got %d entries, want %d", len(again.Entries), len(files))
	}
	for _, f := range files {
		e, ok := again.Entry(f.Name)
		if !ok {
			t.Errorf("missing %s", f.Name)
			continue
		}
		if string(e.Data) != f.Data {
			t.Errorf("%s changed", f.Name)
		}
	}
}

func TestWriteStoresMimetypeFirstWithoutDataDescriptor(t *testing.T) {
	// ARRANGE: mimetype last and deflated in the source
	files := epubtest.Minimal()
	files = append(files[1:], files[0])
	b, err := Read(epubtest.Build(t, files))
	if err != nil {
		t.Fatal(err)
	}
	// Real books carry timestamps; Go's writer turns a set Modified into an extra field.
	modified := time.Date(2024, 5, 17, 10, 30, 0, 0, time.UTC)
	mt, _ := b.Entry(MimetypePath)
	mt.Modified = modified
	b = b.WithEntry(mt)

	// ACT
	var out bytes.Buffer
	if err := Write(&out, b); err != nil {
		t.Fatal(err)
	}

	// ASSERT
	zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	first := zr.File[0]
	if first.Name != MimetypePath {
		t.Fatalf("first entry = %s", first.Name)
	}
	if first.Method != zip.Store {
		t.Errorf("mimetype method = %d, want stored", first.Method)
	}
	if first.Flags&0x8 != 0 {
		t.Error("mimetype has a data descriptor")
	}
	if len(first.Extra) != 0 {
		t.Errorf("mimetype has %d bytes of extra field", len(first.Extra))
	}
	// The local header ends with "mimetype" followed directly by the content.
	if got := out.Bytes()[30 : 38+len(Mimetype)]; string(got) != MimetypePath+Mimetype {
		t.Errorf("local header = %q", got)
	}
	if !first.Modified.Equal(modified) {
		t.Errorf("mimetype modified = %v, want %v", first.Modified, modified)
	}
}

func TestWriteAddsAMissingMimetype(t *testing.T) {
	// ARRANGE
	b, err := Read(epubtest.Build(t, epubtest.Minimal()[1:]))
	if err != nil {
		t.Fatal(err)
	}

	// ACT
	var out bytes.Buffer
	if err := Write(&out, b); err != nil {
		t.Fatal(err)
	}
	again, err := Read(out.Bytes())

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := again.Entry(MimetypePath); !ok || string(e.Data) != Mimetype {
		t.Errorf("mimetype = %q, %v", e.Data, ok)
	}
}

func TestWriteKeepsStoredEntriesUncompressed(t *testing.T) {
	// ARRANGE
	b, err := Read(epubtest.Build(t, epubtest.Minimal()))
	if err != nil {
		t.Fatal(err)
	}
	b = b.WithEntry(book.Entry{Name: "META-INF/crossink/pxc/a.pxc2", Data: []byte("PXC2...."), Store: true})

	// ACT
	var out bytes.Buffer
	if err := Write(&out, b); err != nil {
		t.Fatal(err)
	}

	// ASSERT
	zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		wantStored := f.Name == MimetypePath || f.Name == "META-INF/crossink/pxc/a.pxc2"
		if (f.Method == zip.Store) != wantStored {
			t.Errorf("%s method = %d", f.Name, f.Method)
		}
	}
}

func TestReadRejectsNonEPUBs(t *testing.T) {
	tests := []struct {
		name  string
		files []epubtest.File
	}{
		{"no container.xml", []epubtest.File{{Name: "mimetype", Data: Mimetype}}},
		{"missing package document", epubtest.Minimal()[:2]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			_, err := Read(epubtest.Build(t, tt.files))

			// ASSERT
			if !errors.Is(err, ErrNotEPUB) {
				t.Errorf("err = %v, want ErrNotEPUB", err)
			}
		})
	}
	t.Run("not a zip", func(t *testing.T) {
		// ACT
		_, err := Read([]byte("plain text"))

		// ASSERT
		if !errors.Is(err, ErrNotEPUB) {
			t.Errorf("err = %v, want ErrNotEPUB", err)
		}
	})
}

func TestCheckDRM(t *testing.T) {
	encryption := func(algorithms ...string) epubtest.File {
		doc := `<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:enc="http://www.w3.org/2001/04/xmlenc#">`
		for _, a := range algorithms {
			doc += `<enc:EncryptedData><enc:EncryptionMethod Algorithm="` + a + `"/></enc:EncryptedData>`
		}
		return epubtest.File{Name: encryptionPath, Data: doc + `</encryption>`}
	}
	tests := []struct {
		name    string
		extra   []epubtest.File
		wantDRM bool
	}{
		{"no encryption", nil, false},
		{"IDPF font obfuscation", []epubtest.File{encryption("http://www.idpf.org/2008/embedding")}, false},
		{"Adobe font obfuscation", []epubtest.File{encryption("http://ns.adobe.com/pdf/enc#RC")}, false},
		{"AES content", []epubtest.File{encryption("http://www.idpf.org/2008/embedding", "http://www.w3.org/2001/04/xmlenc#aes128-cbc")}, true},
		{"Adobe ADEPT rights", []epubtest.File{{Name: "META-INF/rights.xml", Data: "<rights/>"}}, true},
		{"Apple FairPlay", []epubtest.File{{Name: "META-INF/sinf.xml", Data: "<sinf/>"}}, true},
		{"unreadable encryption.xml", []epubtest.File{{Name: encryptionPath, Data: "<broken"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ARRANGE
			b, err := Read(epubtest.Build(t, append(epubtest.Minimal(), tt.extra...)))
			if err != nil {
				t.Fatal(err)
			}

			// ACT
			err = CheckDRM(b)

			// ASSERT
			if got := errors.Is(err, ErrDRM); got != tt.wantDRM {
				t.Errorf("DRM = %v (%v), want %v", got, err, tt.wantDRM)
			}
		})
	}
}

func TestStoredEntriesStayStoredAfterAReadBack(t *testing.T) {
	// ARRANGE: a written book with a sidecar, read back as a second run reads it
	b, err := Read(epubtest.Build(t, epubtest.Minimal()))
	if err != nil {
		t.Fatal(err)
	}
	b = b.WithEntry(book.Entry{Name: "META-INF/crossink/pxc/a.pxc2", Data: []byte("PXC2...."), Store: true})
	var once bytes.Buffer
	if err := Write(&once, b); err != nil {
		t.Fatal(err)
	}
	again, err := Read(once.Bytes())
	if err != nil {
		t.Fatal(err)
	}

	// ACT
	var twice bytes.Buffer
	if err := Write(&twice, again); err != nil {
		t.Fatal(err)
	}

	// ASSERT
	zr, err := zip.NewReader(bytes.NewReader(twice.Bytes()), int64(twice.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		wantStored := f.Name == MimetypePath || f.Name == "META-INF/crossink/pxc/a.pxc2"
		if (f.Method == zip.Store) != wantStored {
			t.Errorf("%s: method %d, stored wanted: %v", f.Name, f.Method, wantStored)
		}
	}
}
