// Package book holds the in-memory model of an EPUB.
//
// A Book is never changed in place. Every change returns a new Book, and entry data is treated as
// read-only by every holder.
package book

import (
	"slices"
	"time"
)

// Entry is one file inside the EPUB container.
type Entry struct {
	// Name is the slash-separated path inside the container.
	Name string
	Data []byte
	// Modified is the timestamp written to the container.
	Modified time.Time
	// Store marks an entry that must be written without compression.
	Store bool
}

// Book is an EPUB read into memory.
type Book struct {
	// Entries are the files in container order. Directory entries are not kept.
	Entries []Entry
	// Package is the parsed package document.
	Package Package
}

// Entry returns the entry with the given name.
func (b Book) Entry(name string) (Entry, bool) {
	i := b.index(name)
	if i < 0 {
		return Entry{}, false
	}
	return b.Entries[i], true
}

// WithEntry returns a copy of b in which e replaces the entry of the same name.
// A new name is appended.
func (b Book) WithEntry(e Entry) Book {
	entries := slices.Clone(b.Entries)
	if i := b.index(e.Name); i >= 0 {
		entries[i] = e
	} else {
		entries = append(entries, e)
	}
	b.Entries = entries
	return b
}

func (b Book) index(name string) int {
	return slices.IndexFunc(b.Entries, func(e Entry) bool { return e.Name == name })
}
