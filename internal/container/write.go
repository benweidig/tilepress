package container

import (
	"archive/zip"
	"compress/flate"
	"hash/crc32"
	"io"
	"time"

	"github.com/benweidig/tilepress/internal/book"
)

// Write writes b as an EPUB container.
//
// The mimetype entry comes first, uncompressed and with the canonical content, whatever the book
// holds. Entries marked Store are written uncompressed without a data descriptor. Everything else
// is deflated.
func Write(w io.Writer, b book.Book) error {
	zw := zip.NewWriter(w)
	zw.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestCompression)
	})
	mimetype := book.Entry{Name: MimetypePath, Data: []byte(Mimetype), Store: true}
	if existing, ok := b.Entry(MimetypePath); ok {
		mimetype.Modified = existing.Modified
	}
	if err := writeEntry(zw, mimetype); err != nil {
		return err
	}
	for _, e := range b.Entries {
		if e.Name == MimetypePath {
			continue
		}
		if err := writeEntry(zw, e); err != nil {
			return err
		}
	}
	return zw.Close()
}

func writeEntry(zw *zip.Writer, e book.Entry) error {
	if e.Store {
		// CreateRaw writes the sizes into the local header, so no data descriptor follows, and it
		// adds no extra field. OCF requires both for the mimetype entry. CreateRaw ignores
		// Modified, so the MS-DOS fields carry the timestamp.
		h := &zip.FileHeader{
			Name:               e.Name,
			Method:             zip.Store,
			CRC32:              crc32.ChecksumIEEE(e.Data),
			CompressedSize64:   uint64(len(e.Data)),
			UncompressedSize64: uint64(len(e.Data)),
		}
		//lint:ignore SA1019 CreateRaw ignores Modified, so only the deprecated fields carry the time
		h.ModifiedDate, h.ModifiedTime = msDosTime(e.Modified)
		fw, err := zw.CreateRaw(h)
		if err != nil {
			return err
		}
		_, err = fw.Write(e.Data)
		return err
	}
	fw, err := zw.CreateHeader(&zip.FileHeader{Name: e.Name, Method: zip.Deflate, Modified: e.Modified})
	if err != nil {
		return err
	}
	_, err = fw.Write(e.Data)
	return err
}

// msDosTime encodes t as MS-DOS date and time, in two-second steps.
// The zero time and times before 1980 give zero, which zip readers show as 1980.
func msDosTime(t time.Time) (date, clock uint16) {
	if t.IsZero() || t.Year() < 1980 {
		return 0, 0
	}
	date = uint16((t.Year()-1980)<<9 | int(t.Month())<<5 | t.Day())
	clock = uint16(t.Hour()<<11 | t.Minute()<<5 | t.Second()/2)
	return date, clock
}
