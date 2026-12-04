package xhtml

import (
	"fmt"
	"slices"

	"tilepress/internal/book"
	"tilepress/internal/finding"
)

// Finding codes of this stage.
const (
	CodeRepaired   = "xhtml-repaired"
	CodeUnreadable = "xhtml-unreadable"
	CodeMathML     = "mathml-replaced"
)

// Apply rewrites every XHTML content document of a book as clean, well-formed XHTML.
// A document that cannot be read at all stays unchanged and is reported.
func Apply(b book.Book) (book.Book, []finding.Finding) {
	var findings []finding.Finding
	for _, item := range b.Package.Manifest {
		if item.MediaType != "application/xhtml+xml" {
			continue
		}
		e, ok := b.Entry(item.Path)
		if !ok {
			continue
		}
		doc, repaired, err := Parse(e.Data)
		if err != nil {
			findings = append(findings, finding.Finding{Path: item.Path, Code: CodeUnreadable, Message: err.Error()})
			continue
		}
		if repaired {
			findings = append(findings, finding.Finding{Path: item.Path, Code: CodeRepaired,
				Message: "not well-formed XML; repaired with the HTML5 parser"})
		}
		c := Clean(doc, slices.Contains(item.Properties, "nav"))
		if c.MathML > 0 {
			findings = append(findings, finding.Finding{Path: item.Path, Code: CodeMathML,
				Message: fmt.Sprintf("%d MathML formulas replaced by their text", c.MathML)})
		}
		e.Data = Write(doc)
		e.Store = false
		b = b.WithEntry(e)
	}
	return b, findings
}
