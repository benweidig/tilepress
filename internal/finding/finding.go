// Package finding is what a stage reports about a book: problems it fixed or could not fix.
package finding

// Finding is one report about one file of a book.
type Finding struct {
	// Path is the container path of the file, or empty for the whole book.
	Path string
	// Code identifies the kind of finding, e.g. "xhtml-repaired".
	Code string
	// Message explains the finding for a human.
	Message string
}
