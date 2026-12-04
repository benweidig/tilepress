// Package marker records in an optimized book which run produced it.
package marker

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"

	"github.com/benweidig/tilepress/internal/book"
)

// Path is the container entry that holds the marker.
const Path = "META-INF/tilepress.json"

// Tool is the value of the tool field.
const Tool = "tilepress"

// Marker describes the run that wrote a book.
type Marker struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Profile string `json:"profile"`
	// Settings holds every option that changes the output, as text.
	Settings map[string]string `json:"settings,omitempty"`
	// Source is the SHA-256 of the source file, as "sha256:<hex>".
	Source string `json:"source"`
}

// SameRun reports whether m and o come from the same tool version, profile and settings.
// The source is not compared.
func (m Marker) SameRun(o Marker) bool {
	return m.Tool == o.Tool && m.Version == o.Version && m.Profile == o.Profile &&
		maps.Equal(m.Settings, o.Settings)
}

// SourceHash returns the Source value for the given file content.
func SourceHash(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Entry returns m as a container entry.
func (m Marker) Entry() book.Entry {
	data, _ := json.MarshalIndent(m, "", "  ") // a struct of strings always marshals
	return book.Entry{Name: Path, Data: append(data, '\n')}
}

// Decode parses marker JSON.
func Decode(data []byte) (Marker, error) {
	var m Marker
	if err := json.Unmarshal(data, &m); err != nil {
		return Marker{}, fmt.Errorf("parse %s: %w", Path, err)
	}
	return m, nil
}

// ReadFile reads the marker of the EPUB at name without loading the rest of the book.
// It returns false when the file has no readable marker.
func ReadFile(name string) (Marker, bool) {
	zr, err := zip.OpenReader(name)
	if err != nil {
		return Marker{}, false
	}
	defer zr.Close()
	f, err := zr.Open(Path)
	if err != nil {
		return Marker{}, false
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return Marker{}, false
	}
	m, err := Decode(data)
	if err != nil || m.Tool != Tool {
		return Marker{}, false
	}
	return m, true
}
