package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/benweidig/tilepress/internal/epubtest"
	"github.com/benweidig/tilepress/internal/marker"
)

// cli runs tilepress with the given stdin and returns exit code and stdout.
func cli(t *testing.T, stdin string, interactive bool, args ...string) (int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := execute(args, env{stdin: strings.NewReader(stdin), stdout: &out, stderr: &errOut, interactive: interactive})
	return code, out.String() + errOut.String()
}

// library writes two plain EPUBs and returns the folder.
func library(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "lib")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	data := epubtest.Build(t, epubtest.Minimal())
	for _, n := range []string{"a.epub", "sub/b.epub"} {
		if err := os.WriteFile(filepath.Join(dir, n), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func hasMarker(t *testing.T, name string) bool {
	t.Helper()
	_, ok := marker.ReadFile(name)
	return ok
}

func TestOutputFolderRun(t *testing.T) {
	// ARRANGE
	lib := library(t)
	out := filepath.Join(t.TempDir(), "sd")

	// ACT: flags after the path
	code, text := cli(t, "", false, "optimize", lib, "-o", out)

	// ASSERT
	if code != exitOK {
		t.Fatalf("exit %d:\n%s", code, text)
	}
	for _, n := range []string{"a.epub", "sub/b.epub"} {
		if !hasMarker(t, filepath.Join(out, n)) {
			t.Errorf("%s not optimized", n)
		}
	}
	if hasMarker(t, filepath.Join(lib, "a.epub")) {
		t.Error("source changed")
	}
	if !strings.Contains(text, "2 written, 0 skipped, 0 failed") {
		t.Errorf("summary missing:\n%s", text)
	}
}

func TestSecondRunIsUpToDate(t *testing.T) {
	// ARRANGE
	lib := library(t)
	out := filepath.Join(t.TempDir(), "sd")
	cli(t, "", false, "optimize", "-o", out, lib)
	before, _ := os.Stat(filepath.Join(out, "a.epub"))

	// ACT
	code, text := cli(t, "", true, "optimize", "-o", out, lib)

	// ASSERT
	if code != exitOK || !strings.Contains(text, "0 written, 2 skipped") {
		t.Fatalf("exit %d:\n%s", code, text)
	}
	if strings.Contains(text, "Replace") {
		t.Errorf("prompted for up-to-date books:\n%s", text)
	}
	after, _ := os.Stat(filepath.Join(out, "a.epub"))
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("up-to-date file was rewritten")
	}
}

func TestInPlacePrompt(t *testing.T) {
	tests := []struct {
		name       string
		answer     string
		wantCode   int
		wantMarker bool
		wantText   string
	}{
		{"replace", "r\n", exitOK, true, "2 written"},
		{"skip", "s\n", exitOK, false, "0 written, 2 skipped"},
		{"abort by default", "\n", exitFailure, false, "Aborted"},
		{"abort on end of input", "", exitFailure, false, "Aborted"},
		{"repeat on unknown answer", "x\nr\n", exitOK, true, "2 written"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ARRANGE
			lib := library(t)

			// ACT
			code, text := cli(t, tt.answer, true, "optimize", lib)

			// ASSERT
			if code != tt.wantCode {
				t.Errorf("exit %d, want %d:\n%s", code, tt.wantCode, text)
			}
			if !strings.Contains(text, "2 books will be overwritten in place") {
				t.Errorf("no conflict list:\n%s", text)
			}
			if !strings.Contains(text, tt.wantText) {
				t.Errorf("missing %q:\n%s", tt.wantText, text)
			}
			if got := hasMarker(t, filepath.Join(lib, "a.epub")); got != tt.wantMarker {
				t.Errorf("optimized = %v, want %v", got, tt.wantMarker)
			}
		})
	}
}

func TestConflictsWithoutTerminalAreSkipped(t *testing.T) {
	// ARRANGE
	lib := library(t)

	// ACT
	code, text := cli(t, "r\n", false, "optimize", lib)

	// ASSERT
	if code != exitOK || !strings.Contains(text, "0 written, 2 skipped") {
		t.Errorf("exit %d:\n%s", code, text)
	}
	if hasMarker(t, filepath.Join(lib, "a.epub")) {
		t.Error("book overwritten without a terminal")
	}
}

func TestForceAndSkip(t *testing.T) {
	tests := []struct {
		flag       string
		wantMarker bool
	}{
		{"--force", true},
		{"--skip", false},
	}
	for _, tt := range tests {
		t.Run(tt.flag, func(t *testing.T) {
			// ARRANGE
			lib := library(t)

			// ACT
			code, text := cli(t, "", true, "optimize", tt.flag, lib)

			// ASSERT
			if code != exitOK || strings.Contains(text, "Replace") {
				t.Errorf("exit %d or prompted:\n%s", code, text)
			}
			if got := hasMarker(t, filepath.Join(lib, "a.epub")); got != tt.wantMarker {
				t.Errorf("optimized = %v, want %v", got, tt.wantMarker)
			}
		})
	}
}

func TestForceRedoesUpToDateBooks(t *testing.T) {
	// ARRANGE
	lib := library(t)
	out := filepath.Join(t.TempDir(), "sd")
	cli(t, "", false, "optimize", "-o", out, lib)

	// ACT
	code, text := cli(t, "", false, "optimize", "--force", "-o", out, lib)

	// ASSERT
	if code != exitOK || !strings.Contains(text, "2 written") {
		t.Errorf("exit %d:\n%s", code, text)
	}
}

func TestForceAndSkipExcludeEachOther(t *testing.T) {
	// ACT
	code, text := cli(t, "", true, "optimize", "--force", "--skip", library(t))

	// ASSERT
	if code != exitUsage || !strings.Contains(text, "exclude each other") {
		t.Errorf("exit %d:\n%s", code, text)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	// ARRANGE
	lib := library(t)
	out := filepath.Join(t.TempDir(), "sd")

	// ACT
	code, text := cli(t, "", true, "optimize", "--dry-run", "-o", out, lib)

	// ASSERT
	if code != exitOK || strings.Count(text, "would write") != 2 {
		t.Errorf("exit %d:\n%s", code, text)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("output folder created: %v", err)
	}
}

func TestBrokenBookFailsAndOthersContinue(t *testing.T) {
	// ARRANGE
	lib := library(t)
	if err := os.WriteFile(filepath.Join(lib, "broken.epub"), []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "sd")

	// ACT
	code, text := cli(t, "", false, "optimize", "-o", out, lib)

	// ASSERT
	if code != exitFailure || !strings.Contains(text, "2 written, 0 skipped, 1 failed") {
		t.Errorf("exit %d:\n%s", code, text)
	}
	if _, err := os.Stat(filepath.Join(out, "broken.epub")); !os.IsNotExist(err) {
		t.Error("broken book produced an output file")
	}
}

func TestDoubleDashEndsFlags(t *testing.T) {
	// ARRANGE: a book whose name looks like a flag
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "-o.epub"), epubtest.Build(t, epubtest.Minimal()), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	out := filepath.Join(t.TempDir(), "sd")

	// ACT
	code, text := cli(t, "", false, "optimize", "-o", out, "--", "-o.epub")

	// ASSERT
	if code != exitOK || !hasMarker(t, filepath.Join(out, "-o.epub")) {
		t.Errorf("exit %d:\n%s", code, text)
	}
}

func TestShortFlagsCombine(t *testing.T) {
	// ARRANGE
	lib := library(t)

	// ACT: -f force, -n dry run
	code, text := cli(t, "", true, "optimize", "-fn", lib)

	// ASSERT
	if code != exitOK || strings.Count(text, "would replace") != 2 {
		t.Errorf("exit %d:\n%s", code, text)
	}
	if hasMarker(t, filepath.Join(lib, "a.epub")) {
		t.Error("dry run wrote a file")
	}
}

func TestUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no path", []string{"optimize"}, "at least one PATH"},
		{"unknown command", []string{"shrink"}, "unknown command"},
		{"unknown flag", []string{"optimize", "--fast", "x.epub"}, "unknown flag"},
		{"zero width", []string{"optimize", "--max-width", "0", "x.epub"}, "--max-width needs a size from 1 to 480"},
		{"wider than the screen", []string{"optimize", "--max-width", "481", "x.epub"}, "--max-width needs a size from 1 to 480"},
		{"taller than the screen", []string{"optimize", "--max-height", "801", "x.epub"}, "--max-height needs a size from 1 to 800"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			code, text := cli(t, "", false, tt.args...)

			// ASSERT
			if code != exitUsage || !strings.Contains(text, tt.want) {
				t.Errorf("exit %d, want %d with %q:\n%s", code, exitUsage, tt.want, text)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	// ACT
	code, text := cli(t, "", false, "--version")

	// ASSERT
	if code != exitOK || text != "tilepress "+version+"\n" {
		t.Errorf("exit %d: %q", code, text)
	}
}

// pictureBook writes an EPUB whose chapter shows one photo of the given size and returns its path.
func pictureBook(t *testing.T, width, height int) string {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, width, height))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * 7 % 251) // noise, so the image is no decoration
	}
	var photo bytes.Buffer
	if err := png.Encode(&photo, img); err != nil {
		t.Fatal(err)
	}
	opf := strings.Replace(epubtest.OPF, `<item id="img"`,
		`<item id="photo" href="images/photo.png" media-type="image/png"/><item id="img"`, 1)
	files := []epubtest.File{
		{Name: "mimetype", Data: "application/epub+zip"},
		{Name: "META-INF/container.xml", Data: epubtest.Container},
		{Name: "OEBPS/content.opf", Data: opf},
		{Name: "OEBPS/text/chapter 1.xhtml", Data: `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>Hello</p><p><img src="../images/photo.png" alt="photo"/></p></body></html>`},
		{Name: "OEBPS/images/photo.png", Data: photo.String()},
	}
	name := filepath.Join(t.TempDir(), "photo.epub")
	if err := os.WriteFile(name, epubtest.Build(t, files), 0o644); err != nil {
		t.Fatal(err)
	}
	return name
}

// photoSize returns the size of the photo in an optimized book, whatever format it has now.
func photoSize(t *testing.T, name string) image.Point {
	t.Helper()
	z, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, "OEBPS/images/photo.") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		c, _, err := image.DecodeConfig(r)
		if err != nil {
			t.Fatal(err)
		}
		return image.Pt(c.Width, c.Height)
	}
	t.Fatal("photo missing from the output")
	return image.Point{}
}

func TestImageBoxFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want image.Point
	}{
		{"profile box", nil, image.Pt(458, 458)},
		{"width", []string{"--max-width", "300"}, image.Pt(300, 300)},
		{"height", []string{"--max-height", "200"}, image.Pt(200, 200)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ARRANGE
			src := pictureBook(t, 900, 900)
			out := filepath.Join(t.TempDir(), "sd")

			// ACT
			code, text := cli(t, "", false, append([]string{"optimize", "-o", out, src}, tt.args...)...)

			// ASSERT
			if code != exitOK {
				t.Fatalf("exit %d:\n%s", code, text)
			}
			if got := photoSize(t, filepath.Join(out, "photo.epub")); got != tt.want {
				t.Errorf("photo is %v, want %v", got, tt.want)
			}
		})
	}
}

func TestImageBoxIsRecordedInTheMarker(t *testing.T) {
	// ARRANGE
	lib := library(t)
	out := filepath.Join(t.TempDir(), "sd")
	if code, text := cli(t, "", false, "optimize", "-o", out, "--max-width", "300", lib); code != exitOK {
		t.Fatalf("setup run: exit %d:\n%s", code, text)
	}

	// ACT
	same, sameText := cli(t, "", false, "optimize", "-o", out, "--max-width", "300", lib)
	other, otherText := cli(t, "", false, "optimize", "-o", out, "--max-width", "400", "--force", lib)

	// ASSERT
	m, ok := marker.ReadFile(filepath.Join(out, "a.epub"))
	if !ok {
		t.Fatal("no marker")
	}
	if m.Settings["max-width"] != "400" || m.Settings["max-height"] != "" {
		t.Errorf("settings %v, want max-width 400 only", m.Settings)
	}
	if same != exitOK || !strings.Contains(sameText, "0 written, 2 skipped") {
		t.Errorf("same box: exit %d:\n%s", same, sameText)
	}
	if other != exitOK || !strings.Contains(otherText, "2 written, 0 skipped") {
		t.Errorf("other box: exit %d:\n%s", other, otherText)
	}
}

func TestTheDefaultBoxIsNotRecorded(t *testing.T) {
	// ARRANGE
	lib := library(t)
	out := filepath.Join(t.TempDir(), "sd")
	if code, text := cli(t, "", false, "optimize", "-o", out, lib); code != exitOK {
		t.Fatalf("setup run: exit %d:\n%s", code, text)
	}

	// ACT: the default sizes, given explicitly
	code, text := cli(t, "", false, "optimize", "-o", out, "--max-width", "458", "--max-height", "760", lib)

	// ASSERT
	if code != exitOK || strings.Count(text, "up to date") != 2 {
		t.Errorf("exit %d, want both books up to date:\n%s", code, text)
	}
}

func TestCheckUsesTheBoxOfTheMarker(t *testing.T) {
	// ARRANGE: a tall photo, optimized to 800 px high, above the default box of 760
	src := pictureBook(t, 300, 1000)
	out := filepath.Join(t.TempDir(), "sd")
	if code, text := cli(t, "", false, "optimize", "-o", out, "--max-height", "800", src); code != exitOK {
		t.Fatalf("setup run: exit %d:\n%s", code, text)
	}
	if got := photoSize(t, filepath.Join(out, "photo.epub")); got.Y != 800 {
		t.Fatalf("photo is %v, want 800 high", got)
	}

	// ACT
	_, text := cli(t, "", false, "check", filepath.Join(out, "photo.epub"))
	_, control := cli(t, "", false, "check", "--json", filepath.Join(out, "photo.epub"))

	// ASSERT
	if strings.Contains(text, "images-too-large") || strings.Contains(text, "failed:") {
		t.Errorf("the photo was measured against the default box:\n%s", text)
	}
	if !strings.Contains(control, `"book"`) {
		t.Errorf("check did not report the book:\n%s", control)
	}
}

func TestASecondRunKeepsTheSidecarsStored(t *testing.T) {
	// ARRANGE
	src := pictureBook(t, 900, 900)
	out := filepath.Join(t.TempDir(), "sd")
	if code, text := cli(t, "", false, "optimize", "-o", out, src); code != exitOK {
		t.Fatalf("setup run: exit %d:\n%s", code, text)
	}

	// ACT: optimize the optimized book in place
	code, text := cli(t, "", false, "optimize", "--force", filepath.Join(out, "photo.epub"))

	// ASSERT
	if code != exitOK {
		t.Fatalf("exit %d:\n%s", code, text)
	}
	z, err := zip.OpenReader(filepath.Join(out, "photo.epub"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	sidecars := 0
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "META-INF/crossink/") {
			sidecars++
			if f.Method != zip.Store {
				t.Errorf("%s is compressed; the firmware reads only stored entries", f.Name)
			}
		}
	}
	if sidecars < 3 {
		t.Errorf("%d CrossInk entries, want the manifest, the index and a sidecar", sidecars)
	}
}
