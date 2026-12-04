// Package fonts removes embedded fonts, removes ornaments the reader fonts cannot draw, reports
// other such characters, and adds a monospace font to books with code.
package fonts

//go:generate go run ./gen ../../../crossink/lib/EpdFont/scalableFonts coverage_table.go
