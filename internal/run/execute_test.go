package run

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/container"
	"github.com/benweidig/tilepress/internal/epubtest"
	"github.com/benweidig/tilepress/internal/finding"
	"github.com/benweidig/tilepress/internal/marker"
)

var current = marker.Marker{Tool: marker.Tool, Version: "1", Profile: "picco"}

func identity(b book.Book) (book.Book, []finding.Finding, error) { return b, nil, nil }

func TestExecuteWritesTheBookWithAMarker(t *testing.T) {
	// ARRANGE
	dir := t.TempDir()
	src := epubtest.Build(t, epubtest.Minimal())
	job := Job{Source: filepath.Join(dir, "a.epub"), Target: filepath.Join(dir, "out/sub/a.epub")}
	write(t, job.Source, src)

	// ACT
	res := Execute(Item{Job: job, Action: Write}, current, identity)

	// ASSERT
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	m, ok := marker.ReadFile(job.Target)
	if !ok || !m.SameRun(current) || m.Source != marker.SourceHash(src) {
		t.Errorf("marker = %+v, %v", m, ok)
	}
	if res.Before != int64(len(src)) || res.After == 0 {
		t.Errorf("sizes = %d -> %d", res.Before, res.After)
	}
	assertNoTempFiles(t, filepath.Dir(job.Target))
}

func TestExecuteRefusesDRMAndWritesNothing(t *testing.T) {
	// ARRANGE
	dir := t.TempDir()
	files := append(epubtest.Minimal(), epubtest.File{Name: "META-INF/rights.xml", Data: "<rights/>"})
	job := Job{Source: filepath.Join(dir, "a.epub"), Target: filepath.Join(dir, "out.epub")}
	write(t, job.Source, epubtest.Build(t, files))

	// ACT
	res := Execute(Item{Job: job, Action: Write}, current, identity)

	// ASSERT
	if !errors.Is(res.Err, container.ErrDRM) {
		t.Errorf("err = %v, want ErrDRM", res.Err)
	}
	if _, err := os.Stat(job.Target); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("target exists after refusal: %v", err)
	}
}

func TestExecuteSkipsItemsThatDoNotWrite(t *testing.T) {
	// ARRANGE
	dir := t.TempDir()
	job := Job{Source: filepath.Join(dir, "missing.epub"), Target: filepath.Join(dir, "out.epub")}

	for _, a := range []Action{SkipTaken, SkipUpToDate} {
		// ACT
		res := Execute(Item{Job: job, Action: a}, current, identity)

		// ASSERT
		if res.Err != nil {
			t.Errorf("%v: err = %v", a, res.Err)
		}
	}
}

func TestExecuteKeepsTheTargetWhenTheTransformFails(t *testing.T) {
	// ARRANGE
	dir := t.TempDir()
	job := Job{Source: filepath.Join(dir, "a.epub"), Target: filepath.Join(dir, "a.epub")}
	src := epubtest.Build(t, epubtest.Minimal())
	write(t, job.Source, src)
	failing := func(book.Book) (book.Book, []finding.Finding, error) { return book.Book{}, nil, errors.New("boom") }

	// ACT
	res := Execute(Item{Job: job, Action: Replace}, current, failing)

	// ASSERT
	if res.Err == nil {
		t.Fatal("no error")
	}
	got, _ := os.ReadFile(job.Source)
	if string(got) != string(src) {
		t.Error("source changed after a failed transform")
	}
}

func TestAssess(t *testing.T) {
	// ARRANGE
	dir := t.TempDir()
	src := epubtest.Build(t, epubtest.Minimal())
	source := filepath.Join(dir, "a.epub")
	write(t, source, src)
	other := filepath.Join(dir, "other.epub")
	write(t, other, src)
	optimized := func(name string, m marker.Marker) string {
		p := filepath.Join(dir, name)
		files := append(epubtest.Minimal(), epubtest.File{Name: marker.Path, Data: string(m.Entry().Data)})
		write(t, p, epubtest.Build(t, files))
		return p
	}
	fromSource := current
	fromSource.Source = marker.SourceHash(src)
	olderVersion := fromSource
	olderVersion.Version = "0"
	otherSource := current
	otherSource.Source = marker.SourceHash([]byte("different"))

	tests := []struct {
		name string
		job  Job
		want Status
	}{
		{"target missing", Job{source, filepath.Join(dir, "none.epub")}, Free},
		{"target without marker", Job{source, other}, Taken},
		{"target from the same run and source", Job{source, optimized("same.epub", fromSource)}, UpToDate},
		{"target from an older version", Job{source, optimized("old.epub", olderVersion)}, Taken},
		{"target from another source", Job{source, optimized("foreign.epub", otherSource)}, Taken},
		{"in place, not optimized", Job{source, source}, Taken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// ACT
			got, err := Assess(tt.job, current)

			// ASSERT
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("status = %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("in place, optimized by the same run", func(t *testing.T) {
		// ARRANGE
		p := optimized("inplace.epub", otherSource)

		// ACT
		got, err := Assess(Job{p, p}, current)

		// ASSERT
		if err != nil || got != UpToDate {
			t.Errorf("status = %v, %v; want UpToDate", got, err)
		}
	})
}

func write(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(name, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	left, _ := filepath.Glob(filepath.Join(dir, ".tilepress-*"))
	if len(left) > 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestWriteFileAtomicWritesThroughASymlink(t *testing.T) {
	// ARRANGE
	dir := t.TempDir()
	target := filepath.Join(dir, "book.epub")
	link := filepath.Join(dir, "link.epub")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	// ACT
	err := WriteFileAtomic(link, []byte("new"))

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v, %v", info, err)
	}
	data, _ := os.ReadFile(target)
	if string(data) != "new" {
		t.Errorf("target holds %q, want the new content", data)
	}
	if info, _ := os.Stat(target); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want the old mode 0600", info.Mode().Perm())
	}
}

func TestWriteFileAtomicCreatesNewFilesReadable(t *testing.T) {
	// ARRANGE
	name := filepath.Join(t.TempDir(), "new.epub")

	// ACT
	err := WriteFileAtomic(name, []byte("x"))

	// ASSERT
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(name); info.Mode().Perm() != 0o644 {
		t.Errorf("mode %v, want 0644", info.Mode().Perm())
	}
}
