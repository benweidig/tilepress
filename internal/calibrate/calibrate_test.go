package calibrate

import (
	"bytes"
	"encoding/json"
	"image/jpeg"
	"testing"

	"github.com/benweidig/tilepress/internal/container"
	"github.com/benweidig/tilepress/internal/pxc"
)

func TestBuild(t *testing.T) {
	// ARRANGE
	sizes := DefaultSizes()

	// ACT
	b, err := Build("test", sizes)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := container.Write(&out, b); err != nil {
		t.Fatal(err)
	}
	again, err := container.Read(out.Bytes())

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Package.Spine) != len(sizes)+1 {
		t.Errorf("spine has %d items, want %d", len(again.Package.Spine), len(sizes)+1)
	}
	m, ok := again.Entry(pxc.ManifestPath)
	if !ok {
		t.Fatal("no optimizer manifest")
	}
	var doc struct {
		Images []struct {
			Href, Pxc     string
			Width, Height int
		}
	}
	if err := json.Unmarshal(m.Data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Images) != len(sizes) {
		t.Fatalf("%d sidecars, want %d", len(doc.Images), len(sizes))
	}
	for i, img := range doc.Images {
		if img.Width != sizes[i].Width || img.Height != sizes[i].Height {
			t.Errorf("sidecar %d is %dx%d, want %v", i, img.Width, img.Height, sizes[i])
		}
		jpg, ok := again.Entry(img.Href)
		if !ok {
			t.Errorf("image %s missing", img.Href)
			continue
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(jpg.Data))
		if err != nil || cfg.Width != img.Width || cfg.Height != img.Height {
			t.Errorf("JPEG %s is %dx%d (%v), want the sidecar size", img.Href, cfg.Width, cfg.Height, err)
		}
		if !baseline(jpg.Data) {
			t.Errorf("JPEG %s is not baseline", img.Href)
		}
		sidecar, _ := again.Entry(img.Pxc)
		pixels, err := pxc.Decode(sidecar.Data)
		if err != nil {
			t.Errorf("sidecar %s: %v", img.Pxc, err)
			continue
		}
		if levels := distinct(pixels.Levels); levels != 4 {
			t.Errorf("sidecar %s uses %d grey levels, want 4", img.Pxc, levels)
		}
	}
}

// baseline reports whether a JPEG has a baseline frame (SOF0) and no progressive one (SOF2).
func baseline(data []byte) bool {
	return bytes.Contains(data, []byte{0xFF, 0xC0}) && !bytes.Contains(data, []byte{0xFF, 0xC2})
}

func distinct(levels []uint8) int {
	seen := map[uint8]bool{}
	for _, l := range levels {
		seen[l] = true
	}
	return len(seen)
}
