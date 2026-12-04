package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tilepress/internal/epubtest"
	"tilepress/internal/marker"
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
