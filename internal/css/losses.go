package css

import "strings"

// Limits of CrossInk's CSS parser without PSRAM.
const (
	crossInkMaxRules = 1500
	crossInkMaxBytes = 128 * 1024
)

// Losses counts what CrossInk drops when it reads a stylesheet itself.
type Losses struct {
	// Nested are style rules inside @media, @supports and similar blocks. CrossInk loses them.
	Nested int
	// Selectors are selectors with +, ~, [ or a pseudo-class. CrossInk drops them.
	Selectors int
	// TooLarge is true when the file exceeds CrossInk's rule or size limit.
	TooLarge bool
}

// CrossInkLosses reads text the way CrossInk does and counts what it would lose. @import is not
// followed: each file is counted on its own.
func CrossInkLosses(text string) Losses {
	var l Losses
	text = stripComments(text)
	rules := countLosses(&l, text, false)
	l.TooLarge = len(text) > crossInkMaxBytes || rules > crossInkMaxRules
	return l
}

// countLosses walks one block and returns the number of style rules in it.
func countLosses(l *Losses, text string, nested bool) int {
	rules := 0
	for i := 0; i < len(text); {
		i = skipSpace(text, i)
		if i >= len(text) {
			break
		}
		semi := indexOutsideStrings(text, i, ';')
		open := indexOutsideStrings(text, i, '{')
		if text[i] == '@' && (open < 0 || semi >= 0 && semi < open) {
			if semi < 0 {
				break
			}
			i = semi + 1 // @import, @charset, @namespace
			continue
		}
		if open < 0 {
			break
		}
		end := matchingBrace(text, open)
		prelude := strings.TrimSpace(text[i:open])
		if strings.HasPrefix(prelude, "@") {
			name := strings.ToLower(strings.Fields(prelude[1:] + " ")[0])
			if name != "font-face" && name != "page" {
				inner := text[open+1 : max(open+1, end)]
				rules += countLosses(l, inner, true)
			}
		} else {
			rules++
			if nested {
				l.Nested++
			} else {
				for _, sel := range splitOutsideStrings(prelude, ',') {
					if unreadable(sel) {
						l.Selectors++
					}
				}
			}
		}
		i = end + 1
	}
	return rules
}

// unreadable reports a selector CrossInk drops: one with +, ~, [ or :, except ::first-letter.
func unreadable(sel string) bool {
	sel = strings.ReplaceAll(sel, "::first-letter", "")
	return strings.ContainsAny(sel, "+~[:")
}
