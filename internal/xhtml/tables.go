package xhtml

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// CrossInk lays out a table only within these limits. Beyond them it shows the cells as plain
// paragraphs, one after the other.
const (
	maxTableColumns   = 8
	maxTableCellWords = 160
)

// Reasons why CrossInk flattens a table, in the order the finding lists them.
var tableReasons = []string{
	"more than 8 columns",
	"a cell over 160 words",
	"rowspan",
	"a nested table",
	"an image or rule inside",
}

// flattenedTables returns, for every table in root that CrossInk flattens, the index of its first
// reason in tableReasons.
func flattenedTables(root *html.Node) []int {
	var out []int
	for _, t := range elements(root) {
		if t.Data != "table" || insideTable(t) {
			continue
		}
		if r := tableReason(t); r >= 0 {
			out = append(out, r)
		}
	}
	return out
}

func insideTable(n *html.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == html.ElementNode && p.Data == "table" {
			return true
		}
	}
	return false
}

// tableReason returns the first reason in tableReasons that applies to the table t, or -1.
func tableReason(t *html.Node) int {
	columns, words, rowspan, nested, content := 0, false, false, false, false
	var walk func(n *html.Node, row *int)
	walk = func(n *html.Node, row *int) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			switch c.Data {
			case "table":
				nested = true
				continue
			case "img", "svg", "image", "hr":
				content = true
			case "tr":
				cols := 0
				walk(c, &cols)
				columns = max(columns, cols)
				continue
			case "td", "th":
				if row != nil {
					*row += span(c, "colspan")
				}
				if span(c, "rowspan") != 1 {
					rowspan = true
				}
				if len(strings.Fields(textContent(c))) > maxTableCellWords {
					words = true
				}
			}
			walk(c, row)
		}
	}
	walk(t, nil)
	for i, applies := range []bool{columns > maxTableColumns, words, rowspan, nested, content} {
		if applies {
			return i
		}
	}
	return -1
}

// span reads a colspan or rowspan attribute. A missing or unreadable value counts as 1.
func span(n *html.Node, key string) int {
	v, ok := attr(n, key)
	if !ok {
		return 1
	}
	i, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || i <= 0 {
		return 1
	}
	return i
}
