// Package css reads publisher stylesheets and computes the style of every element of a content
// document, as far as tilepress needs it to turn styling into markup.
package css

import (
	"strings"
)

// Declaration is one property: value pair.
type Declaration struct {
	Property  string
	Value     string
	Important bool
}

// Rule is one selector list with its declarations.
type Rule struct {
	Selectors    []Selector
	Declarations []Declaration
}

// Sheet is a parsed stylesheet. Rules keep their source order.
type Sheet struct {
	Rules []Rule
}

// Importer returns the text of the stylesheet that an @import names, relative to the importing
// sheet. It returns false when the file does not exist.
type Importer func(href string) (string, Importer, bool)

// Parse reads a stylesheet. @import is followed through importer, which may be nil.
// @media blocks count when they apply to a screen. @font-face, @page and other at-rules are skipped.
func Parse(text string, importer Importer) Sheet {
	var s Sheet
	parseBlock(&s, stripComments(text), importer, 0)
	return s
}

const maxImportDepth = 8

func parseBlock(s *Sheet, text string, importer Importer, depth int) {
	for i := 0; i < len(text); {
		i = skipSpace(text, i)
		if i >= len(text) {
			return
		}
		if text[i] == '@' {
			i = parseAtRule(s, text, i, importer, depth)
			continue
		}
		open := indexOutsideStrings(text, i, '{')
		if open < 0 {
			return
		}
		end := matchingBrace(text, open)
		prelude := strings.TrimSpace(text[i:open])
		body := text[open+1 : max(open+1, end)]
		if sels := ParseSelectorList(prelude); len(sels) > 0 {
			s.Rules = append(s.Rules, Rule{Selectors: sels, Declarations: ParseDeclarations(body)})
		}
		i = end + 1
	}
}

func parseAtRule(s *Sheet, text string, i int, importer Importer, depth int) int {
	nameEnd := i + 1
	for nameEnd < len(text) && (isIdentChar(text[nameEnd])) {
		nameEnd++
	}
	name := strings.ToLower(text[i+1 : nameEnd])
	semi := indexOutsideStrings(text, i, ';')
	open := indexOutsideStrings(text, i, '{')
	if open < 0 || semi >= 0 && semi < open {
		// A statement at-rule: @import, @charset, @namespace.
		end := semi
		if end < 0 {
			end = len(text)
		}
		if name == "import" && importer != nil && depth < maxImportDepth {
			href, media := importTarget(text[nameEnd:end])
			if mediaApplies(media) {
				if sub, subImporter, ok := importer(href); ok {
					parseBlock(s, stripComments(sub), subImporter, depth+1)
				}
			}
		}
		return end + 1
	}
	end := matchingBrace(text, open)
	inner := text[open+1 : max(open+1, end)]
	switch name {
	case "media":
		if mediaApplies(text[nameEnd:open]) {
			parseBlock(s, inner, importer, depth)
		}
	case "supports", "document", "layer":
		parseBlock(s, inner, importer, depth)
	}
	return end + 1
}

// importTarget returns the href and the media list of an @import.
func importTarget(s string) (string, string) {
	s = strings.TrimSpace(s)
	var href string
	switch {
	case strings.HasPrefix(strings.ToLower(s), "url("):
		end := strings.IndexByte(s, ')')
		if end < 0 {
			return "", ""
		}
		href, s = unquote(strings.TrimSpace(s[4:end])), s[end+1:]
	case len(s) > 0 && (s[0] == '"' || s[0] == '\''):
		end := strings.IndexByte(s[1:], s[0])
		if end < 0 {
			return "", ""
		}
		href, s = s[1:end+1], s[end+2:]
	}
	return href, strings.TrimSpace(s)
}

// mediaApplies reports whether a media query list matches a screen.
// Media types other than all and screen do not match; a query with only features does.
// Kindle's amzn-mobi and amzn-kf8 types count as other types.
func mediaApplies(list string) bool {
	list = strings.TrimSpace(strings.ToLower(list))
	if list == "" {
		return true
	}
	for _, q := range strings.Split(list, ",") {
		q = strings.TrimSpace(q)
		not := strings.HasPrefix(q, "not ")
		q = strings.TrimPrefix(strings.TrimPrefix(q, "not "), "only ")
		typ := q
		if i := strings.Index(q, " and "); i >= 0 {
			typ = q[:i]
		}
		typ = strings.TrimSpace(typ)
		matches := typ == "all" || typ == "screen" || strings.HasPrefix(typ, "(")
		if matches != not {
			return true
		}
	}
	return false
}

// ParseDeclarations reads the inside of a rule or a style attribute.
func ParseDeclarations(body string) []Declaration {
	var out []Declaration
	for _, part := range splitOutsideStrings(stripComments(body), ';') {
		prop, val, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		prop = strings.ToLower(strings.TrimSpace(prop))
		val = strings.TrimSpace(val)
		important := false
		if i := strings.LastIndex(strings.ToLower(val), "!important"); i >= 0 && strings.TrimSpace(val[i+len("!important"):]) == "" {
			important, val = true, strings.TrimSpace(val[:i])
		}
		if prop != "" && val != "" {
			out = append(out, Declaration{Property: prop, Value: val, Important: important})
		}
	}
	return out
}

func stripComments(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case s[i] == '"' || s[i] == '\'':
			end := stringEnd(s, i)
			b.WriteString(s[i:end])
			i = end
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return b.String()
			}
			b.WriteByte(' ')
			i += end + 4
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

// stringEnd returns the index after the string that starts at i.
func stringEnd(s string, i int) int {
	q := s[i]
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case q, '\n':
			return j + 1
		}
	}
	return len(s)
}

func indexOutsideStrings(s string, from int, c byte) int {
	for i := from; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			i = stringEnd(s, i) - 1
		case '\\':
			i++
		case c:
			return i
		}
	}
	return -1
}

func splitOutsideStrings(s string, sep byte) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			i = stringEnd(s, i) - 1
		case '(':
			depth++
		case ')':
			depth--
		case sep:
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, s[start:])
}

// matchingBrace returns the index of the brace that closes the one at open, or len(s).
func matchingBrace(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '"', '\'':
			i = stringEnd(s, i) - 1
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(s)
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '\f' || s[i] == ';') {
		i++
	}
	// HTML comment markers are allowed around a stylesheet.
	if strings.HasPrefix(s[i:], "<!--") {
		return skipSpace(s, i+4)
	}
	if strings.HasPrefix(s[i:], "-->") {
		return skipSpace(s, i+3)
	}
	return i
}

func isIdentChar(c byte) bool {
	return c == '-' || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}
