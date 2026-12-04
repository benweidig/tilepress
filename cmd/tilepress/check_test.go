package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/benweidig/tilepress/internal/epubtest"
)

// coverBook writes an EPUB whose only image is a real JPEG cover and returns its path.
func coverBook(t *testing.T) string {
	t.Helper()
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 600, 900)), nil); err != nil {
		t.Fatal(err)
	}
	files := epubtest.Minimal()
	for i := range files {
		if files[i].Name == "OEBPS/images/a.jpg" {
			files[i].Data = jpg.String()
		}
	}
	name := filepath.Join(t.TempDir(), "cover.epub")
	if err := os.WriteFile(name, epubtest.Build(t, files), 0o644); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestCheckReportsAndWritesNothing(t *testing.T) {
	// ARRANGE
	lib := library(t)
	before, _ := os.ReadFile(filepath.Join(lib, "a.epub"))

	// ACT
	code, text := cli(t, "", false, "check", lib)

	// ASSERT
	if code != exitFailure {
		t.Errorf("exit %d, want %d", code, exitFailure)
	}
	for _, want := range []string{"a.epub  ", "b.epub  ", "  open   image-unreadable", "2 books, 2 with findings, 0 failed"} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q:\n%s", want, text)
		}
	}
	if after, _ := os.ReadFile(filepath.Join(lib, "a.epub")); !bytes.Equal(before, after) {
		t.Error("the book changed")
	}
	entries, _ := os.ReadDir(lib)
	if len(entries) != 2 {
		t.Errorf("%d entries in the folder, want a.epub and sub", len(entries))
	}
}

func TestCheckWritesJSON(t *testing.T) {
	// ACT
	code, text := cli(t, "", false, "check", "--json", coverBook(t))

	// ASSERT
	if code != exitFailure {
		t.Errorf("exit %d", code)
	}
	var report []checkedBook
	if err := json.Unmarshal([]byte(text), &report); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, text)
	}
	if len(report) != 1 || len(report[0].Findings) == 0 {
		t.Fatalf("report %+v", report)
	}
	for _, f := range report[0].Findings {
		if !f.Fixed {
			t.Errorf("%s is open, but optimize fixes everything in this book", f.Code)
		}
	}
}

func TestAnOptimizedBookChecksClean(t *testing.T) {
	// ARRANGE
	out := t.TempDir()
	if code, text := cli(t, "", false, "optimize", coverBook(t), "-o", out); code != exitOK {
		t.Fatalf("optimize: exit %d\n%s", code, text)
	}

	// ACT
	code, text := cli(t, "", false, "check", filepath.Join(out, "cover.epub"))

	// ASSERT
	if code != exitOK || !strings.Contains(text, "cover.epub  no findings") {
		t.Errorf("exit %d:\n%s", code, text)
	}
}

func TestCheckReportsABrokenBook(t *testing.T) {
	// ARRANGE
	name := filepath.Join(t.TempDir(), "broken.epub")
	if err := os.WriteFile(name, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}

	// ACT
	code, text := cli(t, "", false, "check", name)

	// ASSERT
	if code != exitFailure || !strings.Contains(text, "broken.epub  failed: ") || !strings.Contains(text, "1 failed") {
		t.Errorf("exit %d:\n%s", code, text)
	}
}

func TestCheckNeedsAPath(t *testing.T) {
	// ACT
	code, text := cli(t, "", false, "check")

	// ASSERT
	if code != exitUsage || !strings.Contains(text, "check needs at least one PATH") {
		t.Errorf("exit %d:\n%s", code, text)
	}
}
