package marker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/benweidig/tilepress/internal/epubtest"
)

func TestSameRun(t *testing.T) {
	base := Marker{Tool: Tool, Version: "1", Profile: "picco", Settings: map[string]string{"max-width": "456"}, Source: "sha256:a"}
	tests := []struct {
		name  string
		other func(Marker) Marker
		want  bool
	}{
		{"identical", func(m Marker) Marker { return m }, true},
		{"other source", func(m Marker) Marker { m.Source = "sha256:b"; return m }, true},
		{"other version", func(m Marker) Marker { m.Version = "2"; return m }, false},
		{"other profile", func(m Marker) Marker { m.Profile = "x4"; return m }, false},
		{"other setting", func(m Marker) Marker { m.Settings = map[string]string{"max-width": "464"}; return m }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			got := base.SameRun(tt.other(base))

			// ASSERT
			if got != tt.want {
				t.Errorf("SameRun = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReadFile(t *testing.T) {
	// ARRANGE
	want := Marker{Tool: Tool, Version: "1", Profile: "picco", Source: SourceHash([]byte("x"))}
	files := append(epubtest.Minimal(), epubtest.File{Name: Path, Data: string(want.Entry().Data)})
	dir := t.TempDir()
	marked := filepath.Join(dir, "marked.epub")
	plain := filepath.Join(dir, "plain.epub")
	writeFile(t, marked, epubtest.Build(t, files))
	writeFile(t, plain, epubtest.Build(t, epubtest.Minimal()))

	// ACT
	got, ok := ReadFile(marked)
	_, plainOK := ReadFile(plain)
	_, missingOK := ReadFile(filepath.Join(dir, "missing.epub"))

	// ASSERT
	if !ok || !got.SameRun(want) || got.Source != want.Source {
		t.Errorf("ReadFile = %+v, %v", got, ok)
	}
	if plainOK {
		t.Error("a book without marker reports one")
	}
	if missingOK {
		t.Error("a missing file reports a marker")
	}
}

func writeFile(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(name, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
