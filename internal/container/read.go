// Package container reads and writes the EPUB zip container.
package container

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/benweidig/tilepress/internal/book"
)

// MimetypePath is the entry that must come first, uncompressed.
const MimetypePath = "mimetype"

// Mimetype is the only valid content of the mimetype entry.
const Mimetype = "application/epub+zip"

// ErrNotEPUB reports a zip file without a container document or package document.
var ErrNotEPUB = errors.New("not an EPUB")

// Read parses an EPUB from its bytes.
func Read(data []byte) (book.Book, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return book.Book{}, fmt.Errorf("%w: %v", ErrNotEPUB, err)
	}
	var b book.Book
	seen := map[string]bool{}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		if seen[f.Name] {
			return book.Book{}, fmt.Errorf("duplicate entry %q", f.Name)
		}
		seen[f.Name] = true
		content, err := readEntry(f)
		if err != nil {
			return book.Book{}, fmt.Errorf("read %s: %w", f.Name, err)
		}
		b.Entries = append(b.Entries, book.Entry{
			Name:     f.Name,
			Data:     content,
			Modified: f.Modified,
			Store:    f.Method == zip.Store, // CrossInk reads its sidecars only when stored
		})
	}

	containerDoc, ok := b.Entry(book.ContainerPath)
	if !ok {
		return book.Book{}, fmt.Errorf("%w: %s is missing", ErrNotEPUB, book.ContainerPath)
	}
	opfPath, err := book.ParseContainer(containerDoc.Data)
	if err != nil {
		return book.Book{}, fmt.Errorf("%w: %v", ErrNotEPUB, err)
	}
	opf, ok := b.Entry(opfPath)
	if !ok {
		return book.Book{}, fmt.Errorf("%w: package document %s is missing", ErrNotEPUB, opfPath)
	}
	pkg, err := book.ParsePackage(opfPath, opf.Data)
	if err != nil {
		return book.Book{}, fmt.Errorf("%w: %v", ErrNotEPUB, err)
	}
	b.Package = pkg
	return b, nil
}

func readEntry(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}
