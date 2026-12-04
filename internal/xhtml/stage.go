package xhtml

import (
	"fmt"
	"slices"
	"strings"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/finding"
)

// Finding codes of this stage.
const (
	CodeRepaired   = "xhtml-repaired"
	CodeUnreadable = "xhtml-unreadable"
	CodeMathML     = "mathml-replaced"
	CodeTables     = "tables-flattened"
)

// Apply rewrites every XHTML content document of a book as clean, well-formed XHTML.
// Renaming elements is left to the CSS stage, which calls Rename after reading the styles.
// A document that cannot be read at all stays unchanged and is reported.
// The manifest loses the mathml and scripted properties of documents that no longer need them.
func Apply(b book.Book) (book.Book, []finding.Finding, error) {
	var findings []finding.Finding
	edits := map[string]book.ItemEdit{}
	tables := make([]int, len(tableReasons)) // flattened tables by reason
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
				Message: "not well-formed XML (" + problem(e.Data) + "); repaired with the HTML5 parser"})
		}
		c := Clean(doc)
		for _, r := range flattenedTables(doc.Root) {
			tables[r]++
		}
		if c.MathML > 0 {
			findings = append(findings, finding.Finding{Path: item.Path, Code: CodeMathML,
				Message: fmt.Sprintf("%d MathML formulas replaced by their text", c.MathML)})
		}
		var drop []string
		if c.MathML > 0 && slices.Contains(item.Properties, "mathml") {
			drop = append(drop, "mathml")
		}
		if c.Scripts > 0 && slices.Contains(item.Properties, "scripted") {
			drop = append(drop, "scripted")
		}
		if len(drop) > 0 {
			edits[item.ID] = book.ItemEdit{RemoveProperties: drop}
		}
		e.Data = Write(doc)
		e.Store = false
		b = b.WithEntry(e)
	}
	if f, ok := tablesFinding(tables); ok {
		findings = append(findings, f)
	}
	if len(edits) == 0 {
		return b, findings, nil
	}
	b, err := editPackage(b, book.PackageEdit{Items: edits})
	return b, findings, err
}

// tablesFinding summarises the flattened tables of a book.
func tablesFinding(tables []int) (finding.Finding, bool) {
	total := 0
	var parts []string
	for i, n := range tables {
		if n > 0 {
			total += n
			parts = append(parts, fmt.Sprintf("%d with %s", n, tableReasons[i]))
		}
	}
	if total == 0 {
		return finding.Finding{}, false
	}
	noun := "table"
	if total > 1 {
		noun += "s"
	}
	return finding.Finding{Code: CodeTables, Message: fmt.Sprintf("%d %s CrossInk shows as plain paragraphs: %s",
		total, noun, strings.Join(parts, ", "))}, true
}

// editPackage applies an edit to the package document and parses it again.
func editPackage(b book.Book, edit book.PackageEdit) (book.Book, error) {
	opf, ok := b.Entry(b.Package.Path)
	if !ok {
		return b, fmt.Errorf("package document %s missing", b.Package.Path)
	}
	data, err := book.EditPackage(opf.Data, edit)
	if err != nil {
		return b, fmt.Errorf("edit package document: %w", err)
	}
	pkg, err := book.ParsePackage(opf.Name, data)
	if err != nil {
		return b, fmt.Errorf("edited package document: %w", err)
	}
	opf.Data = data
	b = b.WithEntry(opf)
	b.Package = pkg
	return b, nil
}
