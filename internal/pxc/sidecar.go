package pxc

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"hash/fnv"
	"strings"

	"github.com/benweidig/tilepress/internal/book"
)

// Container paths read by the firmware.
const (
	Dir          = "META-INF/crossink/pxc/"
	ManifestPath = "META-INF/crossink/optimizer-v1.json"
	IndexPath    = "META-INF/crossink/optimizer-images-v1.idx"
)

const (
	maxHrefBytes     = 128
	maxPxcHrefBytes  = 64
	maxManifestBytes = 64 * 1024
	recordBytes      = 208
)

// Sidecar is the pre-dithered version of one image in the book.
type Sidecar struct {
	// Href is the container path of the image the sidecar replaces.
	Href   string
	Pixels Pixels
	Codec  Codec
}

// Target describes the device in the manifest. The firmware does not read it.
type Target struct {
	Device        string
	Width, Height int
}

// Skipped is a sidecar that was left out, with the reason.
type Skipped struct {
	Href   string
	Reason string
}

type manifestImage struct {
	Href       string `json:"href"`
	Pxc        string `json:"pxc"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	PxcFormat  string `json:"pxcFormat"`
	PxcBytes   int    `json:"pxcBytes"`
	PixelCrc32 uint32 `json:"pixelCrc32"`
}

type manifest struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	Target  struct {
		Device          string `json:"device"`
		Width           int    `json:"width"`
		Height          int    `json:"height"`
		GrayscaleLevels int    `json:"grayscaleLevels"`
	} `json:"target"`
	Generator string          `json:"generator"`
	Images    []manifestImage `json:"images"`
}

// Attach adds the sidecars, the manifest and the index to b, all stored uncompressed.
//
// A sidecar the firmware would reject is left out and reported: an unsafe or too long href, a
// duplicate href, a size beyond the limits, every sidecar after the 256th, and the last ones when
// the manifest would exceed 64 KiB. Without any accepted sidecar, b is returned unchanged.
func Attach(b book.Book, t Target, sidecars []Sidecar) (book.Book, []Skipped, error) {
	var skipped []Skipped
	type accepted struct {
		image manifestImage
		data  []byte
	}
	var images []accepted
	seenHref := map[string]bool{}
	seenPxc := map[string]bool{}
	for _, s := range sidecars {
		reason := ""
		switch {
		case !safePath(s.Href, maxHrefBytes):
			reason = "image path is unsafe or longer than 128 bytes"
		case seenHref[s.Href]:
			reason = "duplicate image"
		case !s.Pixels.Fits():
			reason = fmt.Sprintf("size %dx%d exceeds the sidecar limits", s.Pixels.Width, s.Pixels.Height)
		case len(images) >= MaxImages:
			reason = "more than 256 sidecars"
		}
		if reason != "" {
			skipped = append(skipped, Skipped{s.Href, reason})
			continue
		}
		data, err := Encode(s.Pixels, s.Codec)
		if err != nil {
			return b, nil, err
		}
		seenHref[s.Href] = true
		pxcPath := uniquePxcPath(s.Href, seenPxc)
		images = append(images, accepted{
			image: manifestImage{
				Href: s.Href, Pxc: pxcPath, Width: s.Pixels.Width, Height: s.Pixels.Height,
				PxcFormat: "pxc2", PxcBytes: len(data), PixelCrc32: binary.LittleEndian.Uint32(data[24:]),
			},
			data: data,
		})
	}

	var manifestData []byte
	for {
		m := manifest{Format: "crossink-optimizer", Version: 1, Generator: "tilepress"}
		m.Target.Device, m.Target.Width, m.Target.Height, m.Target.GrayscaleLevels = t.Device, t.Width, t.Height, 4
		m.Images = make([]manifestImage, len(images))
		for i, a := range images {
			m.Images[i] = a.image
		}
		data, err := json.Marshal(m)
		if err != nil {
			return b, nil, err
		}
		if len(data) <= maxManifestBytes {
			manifestData = data
			break
		}
		last := images[len(images)-1]
		skipped = append(skipped, Skipped{last.image.Href, "manifest would exceed 64 KiB"})
		images = images[:len(images)-1]
	}
	if len(images) == 0 {
		return b, skipped, nil
	}

	records := make([]manifestImage, len(images))
	for i, a := range images {
		b = b.WithEntry(book.Entry{Name: a.image.Pxc, Data: a.data, Store: true})
		records[i] = a.image
	}
	b = b.WithEntry(book.Entry{Name: ManifestPath, Data: manifestData, Store: true})
	b = b.WithEntry(book.Entry{Name: IndexPath, Data: buildIndex(manifestData, records), Store: true})
	return b, skipped, nil
}

// safePath applies the firmware's path rules for index records.
func safePath(p string, limit int) bool {
	if p == "" || len(p) > limit || p[0] == '/' || strings.Contains(p, "..") {
		return false
	}
	for i := 0; i < len(p); i++ {
		if c := p[i]; c < 32 || c == '\\' || c == ':' || c == '%' {
			return false
		}
	}
	return true
}

// uniquePxcPath names a sidecar after the FNV-1a hash of its image path.
func uniquePxcPath(href string, seen map[string]bool) string {
	h := fnv.New32a()
	h.Write([]byte(href))
	base := fmt.Sprintf("%s%08x", Dir, h.Sum32())
	p := base + ".pxc2"
	for n := 2; seen[p]; n++ {
		p = fmt.Sprintf("%s-%d.pxc2", base, n)
	}
	seen[p] = true
	return p
}

// buildIndex writes the COIX index for the manifest and its records.
func buildIndex(manifestData []byte, records []manifestImage) []byte {
	le := binary.LittleEndian
	out := make([]byte, 32+recordBytes*len(records))
	for i, r := range records {
		rec := out[32+recordBytes*i:]
		copy(rec[0:129], r.Href)
		copy(rec[129:194], r.Pxc)
		le.PutUint16(rec[194:], uint16(r.Width))
		le.PutUint16(rec[196:], uint16(r.Height))
		rec[198] = 2 // PXC2
		le.PutUint32(rec[200:], uint32(r.PxcBytes))
		le.PutUint32(rec[204:], r.PixelCrc32)
	}
	copy(out, "COIX")
	le.PutUint16(out[4:], 1)
	le.PutUint16(out[6:], 32)
	le.PutUint16(out[8:], recordBytes)
	le.PutUint16(out[10:], uint16(len(records)))
	le.PutUint32(out[16:], crc32.ChecksumIEEE(manifestData))
	le.PutUint32(out[20:], uint32(len(manifestData)))
	le.PutUint32(out[24:], crc32.ChecksumIEEE(out[32:]))
	le.PutUint32(out[28:], crc32.ChecksumIEEE(out[:28]))
	return out
}

// Hrefs returns the image paths the optimizer manifest of b lists. It reports false when b has no
// readable manifest, that is when no optimizer has processed its images.
func Hrefs(b book.Book) (map[string]bool, bool) {
	e, ok := b.Entry(ManifestPath)
	if !ok {
		return nil, false
	}
	var m manifest
	if err := json.Unmarshal(e.Data, &m); err != nil {
		return nil, false
	}
	hrefs := map[string]bool{}
	for _, img := range m.Images {
		hrefs[img.Href] = true
	}
	return hrefs, true
}
