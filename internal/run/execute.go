package run

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"tilepress/internal/book"
	"tilepress/internal/container"
	"tilepress/internal/finding"
	"tilepress/internal/marker"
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

// Execute optimizes one item whose action writes.
// Items whose action does not write are returned unchanged.
func Execute(it Item, want marker.Marker, transform Transform) Result {
	res := Result{Item: it}
	if !it.Action.Writes() {
		return res
	}
	src, err := os.ReadFile(it.Job.Source)
	if err != nil {
		res.Err = err
		return res
	}
	res.Before = int64(len(src))
	b, err := container.Read(src)
	if err != nil {
		res.Err = err
		return res
	}
	if err := container.CheckDRM(b); err != nil {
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
// An interrupted write leaves name untouched.
func WriteFileAtomic(name string, data []byte) error {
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
	if err := tmp.Chmod(0o644); err != nil {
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
