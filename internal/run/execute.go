package run

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/container"
	"github.com/benweidig/tilepress/internal/finding"
	"github.com/benweidig/tilepress/internal/marker"
)

// Assess returns what exists at the job's target.
//
// want describes the current run; its Source field is ignored.
func Assess(j Job, want marker.Marker) (Status, error) {
	if _, err := os.Stat(j.Target); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Free, nil
		}
		return Taken, err
	}
	m, ok := marker.ReadFile(j.Target)
	if !ok || !m.SameRun(want) {
		return Taken, nil
	}
	if j.InPlace() {
		return UpToDate, nil
	}
	data, err := os.ReadFile(j.Source)
	if err != nil {
		return Taken, err
	}
	if m.Source != marker.SourceHash(data) {
		return Taken, nil
	}
	return UpToDate, nil
}

// Transform changes a book and reports what it found. It must not change its argument.
type Transform func(book.Book) (book.Book, []finding.Finding, error)

// Result is the outcome of one executed item.
type Result struct {
	Item     Item
	Err      error
	Findings []finding.Finding
	Before   int64
	After    int64
}

// load reads the EPUB at name and refuses a book with DRM. It returns the file content as well.
func load(name string) ([]byte, book.Book, error) {
	src, err := os.ReadFile(name)
	if err != nil {
		return nil, book.Book{}, err
	}
	b, err := container.Read(src)
	if err != nil {
		return src, book.Book{}, err
	}
	return src, b, container.CheckDRM(b)
}

// Check runs transform on the EPUB at name in memory and returns its findings. Nothing is written.
func Check(name string, transform Transform) ([]finding.Finding, error) {
	_, b, err := load(name)
	if err != nil {
		return nil, err
	}
	_, findings, err := transform(b)
	return findings, err
}

// Execute optimizes one item whose action writes.
// Items whose action does not write are returned unchanged.
func Execute(it Item, want marker.Marker, transform Transform) Result {
	res := Result{Item: it}
	if !it.Action.Writes() {
		return res
	}
	src, b, err := load(it.Job.Source)
	res.Before = int64(len(src))
	if err != nil {
		res.Err = err
		return res
	}
	if b, res.Findings, err = transform(b); err != nil {
		res.Err = err
		return res
	}
	m := want
	m.Source = marker.SourceHash(src)
	b = b.WithEntry(m.Entry())

	var out bytes.Buffer
	if err := container.Write(&out, b); err != nil {
		res.Err = err
		return res
	}
	if err := WriteFileAtomic(it.Job.Target, out.Bytes()); err != nil {
		res.Err = err
		return res
	}
	res.After = int64(out.Len())
	return res
}

// WriteFileAtomic writes data to a temporary file next to name and renames it over name.
// An interrupted write leaves name untouched. A symlink is followed, so the file it points at is
// replaced, and an existing file keeps its mode. A new file gets mode 0644.
func WriteFileAtomic(name string, data []byte) error {
	mode := os.FileMode(0o644)
	if resolved, err := filepath.EvalSymlinks(name); err == nil {
		name = resolved
		if info, err := os.Stat(name); err == nil {
			mode = info.Mode().Perm()
		}
	}
	dir := filepath.Dir(name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tilepress-*.tmp")
	if err != nil {
		return err
	}
	cleanup := func(err error) error {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return cleanup(err)
	}
	if err := tmp.Sync(); err != nil {
		return cleanup(err)
	}
	if err := tmp.Chmod(mode); err != nil {
		return cleanup(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), name); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}
