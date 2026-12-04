package pxc

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/benweidig/tilepress/internal/book"
)

func golden(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// goldenPixels reads testdata/pixels.pxc: two u16 dimensions, then packed rows.
// Unpacking drops the padding bits.
func goldenPixels(t *testing.T) Pixels {
	t.Helper()
	data := golden(t, "pixels.pxc")
	w, h := int(binary.LittleEndian.Uint16(data)), int(binary.LittleEndian.Uint16(data[2:]))
	return Unpack(w, h, data[4:])
}

func TestPackBitsEncodingMatchesCrossInkBrowserEncoder(t *testing.T) {
	// ARRANGE: the golden rows carry non-zero padding bits, so they are encoded as they are
	data := golden(t, "pixels.pxc")
	w, h := int(binary.LittleEndian.Uint16(data)), int(binary.LittleEndian.Uint16(data[2:]))

	// ACT
	got := encodePacked(w, h, data[4:], PackBits)

	// ASSERT
	for _, name := range []string{"packbits.pxc2", "browser.pxc2"} {
		if !bytes.Equal(got, golden(t, name)) {
			t.Errorf("output differs from %s", name)
		}
	}
}

func TestDecodeAcceptsEveryCrossInkCodec(t *testing.T) {
	// ARRANGE
	want := goldenPixels(t)

	for _, name := range []string{"packbits.pxc2", "deflate.pxc2", "mixed.pxc2", "raw.pxc2"} {
		t.Run(name, func(t *testing.T) {
			// ACT
			got, err := Decode(golden(t, name))

			// ASSERT
			if err != nil {
				t.Fatal(err)
			}
			if got.Width != want.Width || got.Height != want.Height || !bytes.Equal(got.Levels, want.Levels) {
				t.Error("pixels differ from pixels.pxc")
			}
		})
	}
}

func TestEncodeRoundTrips(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	noise := func(w, h int) Pixels {
		p := Pixels{Width: w, Height: h, Levels: make([]uint8, w*h)}
		for i := range p.Levels {
			p.Levels[i] = uint8(rng.IntN(4))
		}
		return p
	}
	flat := func(w, h int) Pixels {
		return Pixels{Width: w, Height: h, Levels: bytes.Repeat([]byte{White}, w*h)}
	}
	tests := []struct {
		name   string
		pixels Pixels
	}{
		{"one pixel", flat(1, 1)},
		{"odd width with padding", noise(5, 7)},
		{"noise over many blocks", noise(456, 720)},
		{"flat over many blocks", flat(456, 720)},
		{"largest square within limits", noise(724, 724)},
	}
	for _, tt := range tests {
		for _, codec := range []Codec{Smallest, PackBits, Deflate} {
			t.Run(tt.name, func(t *testing.T) {
				// ACT
				data, err := Encode(tt.pixels, codec)
				if err != nil {
					t.Fatal(err)
				}
				got, err := Decode(data)

				// ASSERT
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got.Levels, tt.pixels.Levels) {
					t.Errorf("codec %d: pixels changed", codec)
				}
			})
		}
	}
}

func TestSmallestIsNeverLargerThanPackBits(t *testing.T) {
	// ARRANGE: a dithered-looking pattern, where DEFLATE wins
	p := Pixels{Width: 400, Height: 300, Levels: make([]uint8, 400*300)}
	for i := range p.Levels {
		p.Levels[i] = uint8((i/400 + i%400) % 4)
	}

	// ACT
	smallest, _ := Encode(p, Smallest)
	packbits, _ := Encode(p, PackBits)

	// ASSERT
	if len(smallest) > len(packbits) {
		t.Errorf("smallest %d > packbits %d", len(smallest), len(packbits))
	}
}

func TestEncodeRejectsSizesBeyondTheLimits(t *testing.T) {
	for _, size := range [][2]int{{0, 1}, {1025, 1}, {1024, 513}} {
		// ARRANGE
		p := Pixels{Width: size[0], Height: size[1], Levels: make([]uint8, size[0]*size[1])}

		// ACT
		_, err := Encode(p, Smallest)

		// ASSERT
		if err == nil {
			t.Errorf("%dx%d accepted", size[0], size[1])
		}
	}
}

func TestDecodeRejectsCorruption(t *testing.T) {
	tests := []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{"pixel CRC", func(d []byte) []byte { d[24] ^= 1; return d }},
		{"block data", func(d []byte) []byte { d[50] ^= 1; return d }},
		{"trailing byte", func(d []byte) []byte { return append(d, 0) }},
		{"truncated", func(d []byte) []byte { return d[:len(d)-1] }},
		{"magic", func(d []byte) []byte { d[0] = 'X'; return d }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ARRANGE
			data := tt.mutate(golden(t, "deflate.pxc2"))

			// ACT
			_, err := Decode(data)

			// ASSERT
			if !errors.Is(err, ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestBuildIndexMatchesCrossInkBrowserEncoder(t *testing.T) {
	// ARRANGE
	manifestData := golden(t, "index-manifest.json")
	var m struct{ Images []manifestImage }
	if err := json.Unmarshal(manifestData, &m); err != nil {
		t.Fatal(err)
	}

	// ACT
	got := buildIndex(manifestData, m.Images)

	// ASSERT
	if !bytes.Equal(got, golden(t, "index.coix")) {
		t.Error("index differs from index.coix")
	}
}

func TestAttach(t *testing.T) {
	// ARRANGE
	pixels := func(w, h int) Pixels {
		return Pixels{Width: w, Height: h, Levels: bytes.Repeat([]byte{White}, w*h)}
	}
	sidecars := []Sidecar{
		{Href: "OEBPS/images/a.jpg", Pixels: pixels(456, 720)},
		{Href: "OEBPS/images/a.jpg", Pixels: pixels(10, 10)},
		{Href: "OEBPS/images/b:c.jpg", Pixels: pixels(10, 10)},
		{Href: "../x.jpg", Pixels: pixels(10, 10)},
		{Href: "OEBPS/" + strings.Repeat("x", 130) + ".jpg", Pixels: pixels(10, 10)},
		{Href: "OEBPS/images/huge.jpg", Pixels: pixels(1024, 1024)},
	}

	// ACT
	b, skipped, err := Attach(book.Book{}, Target{Device: "picco", Width: 456, Height: 720}, sidecars)

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 5 {
		t.Errorf("skipped %d, want 5: %+v", len(skipped), skipped)
	}
	for _, name := range []string{ManifestPath, IndexPath} {
		e, ok := b.Entry(name)
		if !ok || !e.Store {
			t.Errorf("%s missing or compressed", name)
		}
	}
	m, _ := b.Entry(ManifestPath)
	var doc manifest
	if err := json.Unmarshal(m.Data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Format != "crossink-optimizer" || doc.Version != 1 || len(doc.Images) != 1 {
		t.Fatalf("manifest = %s", m.Data)
	}
	img := doc.Images[0]
	sidecar, ok := b.Entry(img.Pxc)
	if !ok || !sidecar.Store || len(sidecar.Data) != img.PxcBytes || !strings.HasPrefix(img.Pxc, Dir) {
		t.Errorf("sidecar entry %s: ok=%v", img.Pxc, ok)
	}
	if _, err := Decode(sidecar.Data); err != nil {
		t.Errorf("sidecar does not decode: %v", err)
	}
	idx, _ := b.Entry(IndexPath)
	if len(idx.Data) != 32+recordBytes || binary.LittleEndian.Uint32(idx.Data[16:]) != crc32.ChecksumIEEE(m.Data) {
		t.Error("index does not describe the manifest")
	}
}

func TestAttachLimitsTheCount(t *testing.T) {
	// ARRANGE
	var sidecars []Sidecar
	for i := range 300 {
		sidecars = append(sidecars, Sidecar{
			Href:   "OEBPS/images/" + strconv.Itoa(i) + ".gif",
			Pixels: Pixels{Width: 1, Height: 1, Levels: []uint8{Black}},
		})
	}

	// ACT
	b, skipped, err := Attach(book.Book{}, Target{}, sidecars)

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 44 {
		t.Errorf("skipped %d, want 44", len(skipped))
	}
	m, _ := b.Entry(ManifestPath)
	var doc manifest
	json.Unmarshal(m.Data, &doc)
	if len(doc.Images) != MaxImages {
		t.Errorf("images %d, want %d", len(doc.Images), MaxImages)
	}
}

func TestAttachWithoutSidecarsChangesNothing(t *testing.T) {
	// ACT
	b, _, err := Attach(book.Book{}, Target{}, nil)

	// ASSERT
	if err != nil || len(b.Entries) != 0 {
		t.Errorf("entries %d, err %v", len(b.Entries), err)
	}
}
