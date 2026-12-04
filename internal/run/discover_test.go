package run

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDiscover(t *testing.T) {
	// ARRANGE
	root := t.TempDir()
	lib := filepath.Join(root, "lib")
	touch(t, lib, "a.epub", "Author/b.EPUB", "Author/c.kepub.epub", "notes.txt", ".hidden.epub",
		"._a.epub", ".cache/d.epub", "out/old.epub")
	out := filepath.Join(lib, "out")

	tests := []struct {
		name   string
		args   []string
		outDir string
		want   []Job
	}{
		{
			name:   "folder keeps its structure below the output folder",
			args:   []string{lib},
			outDir: out,
			want: []Job{
				{filepath.Join(lib, "Author/b.EPUB"), filepath.Join(out, "Author/b.EPUB")},
				{filepath.Join(lib, "Author/c.kepub.epub"), filepath.Join(out, "Author/c.kepub.epub")},
				{filepath.Join(lib, "a.epub"), filepath.Join(out, "a.epub")},
			},
		},
		{
			name: "without output folder every job is in place",
			args: []string{filepath.Join(lib, "Author")},
			want: []Job{
				{filepath.Join(lib, "Author/b.EPUB"), filepath.Join(lib, "Author/b.EPUB")},
				{filepath.Join(lib, "Author/c.kepub.epub"), filepath.Join(lib, "Author/c.kepub.epub")},
			},
		},
		{
			name:   "a file goes to the output folder under its base name",
			args:   []string{filepath.Join(lib, "Author/b.EPUB")},
			outDir: filepath.Join(root, "sd"),
			want:   []Job{{filepath.Join(lib, "Author/b.EPUB"), filepath.Join(root, "sd/b.EPUB")}},
		},
		{
			name:   "a source named twice is processed once",
			args:   []string{filepath.Join(lib, "a.epub"), filepath.Join(lib, "a.epub")},
			outDir: filepath.Join(root, "sd"),
			want:   []Job{{filepath.Join(lib, "a.epub"), filepath.Join(root, "sd/a.epub")}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			got, err := Discover(tt.args, tt.outDir)

			// ASSERT
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("jobs:\n got %v\nwant %v", got, tt.want)
			}
		})
	}
}

func TestDiscoverErrors(t *testing.T) {
	// ARRANGE
	root := t.TempDir()
	touch(t, root, "x/a.epub", "y/a.epub", "notes.txt")

	tests := []struct {
		name    string
		args    []string
		outDir  string
		wantErr string
	}{
		{"file that is not an EPUB", []string{filepath.Join(root, "notes.txt")}, "", "not an .epub file"},
		{"missing path", []string{filepath.Join(root, "missing")}, "", "no such file"},
		{"two sources, one target", []string{filepath.Join(root, "x/a.epub"), filepath.Join(root, "y/a.epub")}, filepath.Join(root, "sd"), "would both be written"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			_, err := Discover(tt.args, tt.outDir)

			// ASSERT
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func touch(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		p := filepath.Join(root, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDiscoverInPlace(t *testing.T) {
	// ARRANGE
	root := t.TempDir()
	lib := filepath.Join(root, "lib")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "a.epub"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(lib)

	tests := []struct {
		name   string
		args   []string
		outDir string
	}{
		{"output folder given as an absolute path", []string{"a.epub"}, lib},
		{"output folder equal to the input folder", []string{lib}, lib},
		{"output folder given as dot", []string{"."}, "."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			jobs, err := Discover(tt.args, tt.outDir)

			// ASSERT
			if err != nil {
				t.Fatal(err)
			}
			if len(jobs) != 1 || !jobs[0].InPlace() {
				t.Errorf("jobs %+v, want one job in place", jobs)
			}
		})
	}
}
