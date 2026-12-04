package css

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Style is the computed style of an element, limited to what tilepress bakes.
// Lengths are in em of the root font size.
type Style struct {
	Italic, Bold, Underline, Strike, SmallCaps bool
	// Pre keeps white space: pre, pre-wrap, pre-line or break-spaces.
	Pre bool
	// Hidden is visibility: hidden or collapse.
	Hidden bool
	// ListNone is list-style-type: none.
	ListNone bool
	// VAlign is "super", "sub" or "".
	VAlign string
	// Align is "left", "right", "center", "justify" or "" for the default.
	Align string
	// Display is the computed display value, e.g. "block", "inline", "none", "list-item".
	Display  string
	FontSize float64
	// MarginTop, MarginLeft, PaddingLeft and Width are in root em. Width is 0 when auto.
	MarginTop, MarginLeft, PaddingLeft, MarginRight, PaddingRight, Width float64
	// TextIndent is the indent of the first line in root em. It is inherited.
	TextIndent float64
	// FontFamily is the font-family declared on the element itself, or "". It is not inherited
	// here, because the user agent gives code, kbd and samp a monospace family of their own.
	FontFamily string
}

// monoHints are parts of the names of monospace font families.
var monoHints = []string{"mono", "courier", "consol", "menlo", "monaco", "code", "typewriter", "fixed", "lucida console"}

// Monospace reports whether a font-family value names a monospace family.
func Monospace(family string) bool {
	f := strings.ToLower(family)
	for _, h := range monoHints {
		if strings.Contains(f, h) {
			return true
		}
	}
	return false
}

// Indent is where the first line of the element starts, relative to its container.
// A hanging indent, with a negative text-indent, moves it back to the left.
func (s Style) Indent() float64 { return s.MarginLeft + s.PaddingLeft + min(0, s.TextIndent) }

// containerWidth is the width that percentages refer to, in root em: 458 px at 16 px per em.
const containerWidth = 458.0 / 16

// rootStyle is the style the root element inherits from.
var rootStyle = Style{FontSize: 1, Display: "block"}

type matched struct {
	decl        Declaration
	rank        int // origin and importance
	specificity [3]int
	order       int
}

// Compute returns the computed style of every element below root, root included.
// sheets are the author stylesheets in document order; style attributes are read from the elements.
func Compute(root *html.Node, sheets []Sheet) map[*html.Node]Style {
	idx := []*index{uaIndex}
	for _, sh := range sheets {
		idx = append(idx, newIndex(sh))
	}
	out := map[*html.Node]Style{}
	var walk func(n *html.Node, parent Style)
	walk = func(n *html.Node, parent Style) {
		if n.Type != html.ElementNode {
			return
		}
		s := computeOne(n, parent, idx)
		out[n] = s
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, s)
		}
	}
	walk(root, rootStyle)
	return out
}

func computeOne(n *html.Node, parent Style, idx []*index) Style {
	var decls []matched
	order := 0
	for i, x := range idx {
		normalRank, importantRank := 1, 3
		if i == 0 {
			normalRank, importantRank = 0, 0
		}
		for _, m := range x.match(n) {
			for j, d := range x.sheet.Rules[m.rule].Declarations {
				rank := normalRank
				if d.Important {
					rank = importantRank
				}
				decls = append(decls, matched{d, rank, m.specificity, order + x.offsets[m.rule] + j})
			}
		}
		order += x.total
	}
	if v, ok := attr(n, "style"); ok {
		for _, d := range ParseDeclarations(v) {
			rank := 2
			if d.Important {
				rank = 4
			}
			decls = append(decls, matched{d, rank, [3]int{}, order})
			order++
		}
	}
	slices.SortStableFunc(decls, func(a, b matched) int {
		if c := cmp.Compare(a.rank, b.rank); c != 0 {
			return c
		}
		if c := compareSpec(a.specificity, b.specificity); c != 0 {
			return c
		}
		return cmp.Compare(a.order, b.order)
	})
	specified := map[string]string{}
	for _, m := range decls {
		for prop, val := range expand(m.decl.Property, m.decl.Value) {
			specified[prop] = val
		}
	}
	return resolve(specified, parent)
}

func compareSpec(a, b [3]int) int {
	for i := range a {
		if c := cmp.Compare(a[i], b[i]); c != 0 {
			return c
		}
	}
	return 0
}

// expand turns shorthands into the longhands tilepress reads.
func expand(prop, val string) map[string]string {
	v := strings.ToLower(strings.TrimSpace(val))
	switch prop {
	case "margin", "padding":
		f := strings.Fields(v)
		if len(f) == 0 || len(f) > 4 {
			return nil
		}
		top, right, left := f[0], f[0], f[0]
		if len(f) >= 2 {
			right, left = f[1], f[1]
		}
		if len(f) == 4 {
			left = f[3]
		}
		return map[string]string{prop + "-top": top, prop + "-right": right, prop + "-left": left}
	case "font":
		return expandFont(v)
	case "list-style":
		if slices.Contains(strings.Fields(v), "none") {
			return map[string]string{"list-style-type": "none"}
		}
		return nil
	case "text-decoration-line":
		return map[string]string{"text-decoration": v}
	case "font-variant-caps":
		return map[string]string{"font-variant": v}
	case "page-break-before", "break-before":
		return nil
	}
	return map[string]string{prop: v}
}

// expandFont reads font-style, font-weight, font-variant, font-size and font-family from the font
// shorthand.
func expandFont(v string) map[string]string {
	out := map[string]string{"font-style": "normal", "font-weight": "normal", "font-variant": "normal"}
	fields := strings.Fields(v)
	for i, f := range fields {
		switch {
		case f == "italic" || f == "oblique":
			out["font-style"] = f
		case f == "bold" || f == "bolder" || f == "lighter" || len(f) == 3 && f[1:] == "00":
			out["font-weight"] = f
		case f == "small-caps":
			out["font-variant"] = f
		case f != "normal" && (f[0] >= '0' && f[0] <= '9' || f[0] == '.' || sizeKeywords[strings.SplitN(f, "/", 2)[0]] > 0):
			out["font-size"] = strings.SplitN(f, "/", 2)[0]
			if family := strings.Join(fields[i+1:], " "); family != "" {
				out["font-family"] = family // the family follows the size
			}
			return out
		}
	}
	return out
}

// sizeKeywords are the absolute font sizes, relative to medium, as CrossInk reads them.
var sizeKeywords = map[string]float64{
	"xx-small": 0.6, "x-small": 0.75, "small": 0.889, "medium": 1, "large": 1.2, "x-large": 1.5, "xx-large": 2,
}

func resolve(sp map[string]string, parent Style) Style {
	s := Style{
		Italic: parent.Italic, Bold: parent.Bold, SmallCaps: parent.SmallCaps, Pre: parent.Pre,
		Hidden: parent.Hidden, ListNone: parent.ListNone, Align: parent.Align, FontSize: parent.FontSize,
		// Text decoration is drawn across descendants and cannot be undone by them.
		Underline: parent.Underline, Strike: parent.Strike,
		TextIndent: parent.TextIndent,
		Display:    "inline",
	}
	weight := 400
	if parent.Bold {
		weight = 700
	}
	if v, ok := sp["font-size"]; ok {
		s.FontSize = fontSize(v, parent.FontSize)
	}
	if v, ok := sp["font-family"]; ok && v != "inherit" && v != "initial" && v != "unset" {
		s.FontFamily = v
	}
	if v, ok := sp["font-style"]; ok && v != "inherit" {
		s.Italic = v == "italic" || strings.HasPrefix(v, "oblique")
	}
	if v, ok := sp["font-weight"]; ok && v != "inherit" {
		switch v {
		case "bold":
			weight = 700
		case "bolder":
			weight = min(900, weight+300)
		case "lighter":
			if weight >= 700 {
				weight = 400
			} else {
				weight = 100
			}
		case "normal", "initial", "unset":
			weight = 400
		default:
			if w, err := strconv.Atoi(v); err == nil {
				weight = w
			}
		}
		s.Bold = weight >= 700
	}
	if v, ok := sp["text-decoration"]; ok {
		s.Underline = s.Underline || strings.Contains(v, "underline")
		s.Strike = s.Strike || strings.Contains(v, "line-through")
	}
	if v, ok := sp["font-variant"]; ok && v != "inherit" {
		s.SmallCaps = strings.Contains(v, "small-caps")
	}
	if v, ok := sp["vertical-align"]; ok && (v == "super" || v == "sub") {
		s.VAlign = v
	}
	if v, ok := sp["text-align"]; ok && v != "inherit" {
		switch v {
		case "center", "right", "left", "justify":
			s.Align = v
		case "end":
			s.Align = "right"
		case "start", "initial", "unset":
			s.Align = ""
		case "-webkit-center", "-moz-center":
			s.Align = "center"
		}
	}
	if v, ok := sp["display"]; ok && v != "inherit" {
		s.Display = v
	}
	if v, ok := sp["visibility"]; ok && v != "inherit" {
		s.Hidden = v == "hidden" || v == "collapse"
	}
	if v, ok := sp["white-space"]; ok && v != "inherit" {
		s.Pre = v == "pre" || v == "pre-wrap" || v == "pre-line" || v == "break-spaces"
	}
	if v, ok := sp["list-style-type"]; ok && v != "inherit" {
		s.ListNone = v == "none"
	}
	length := func(prop string) float64 {
		v, ok := sp[prop]
		if !ok {
			return 0
		}
		l, _ := lengthEm(v, s.FontSize, containerWidth)
		return l
	}
	s.MarginTop = length("margin-top")
	s.MarginLeft = length("margin-left")
	s.MarginRight = length("margin-right")
	s.PaddingLeft = length("padding-left")
	s.PaddingRight = length("padding-right")
	s.Width = length("width")
	if _, ok := sp["text-indent"]; ok {
		s.TextIndent = length("text-indent")
	}
	return s
}

// fontSize computes a font-size value against the parent's size, both in root em.
func fontSize(v string, parent float64) float64 {
	switch v {
	case "inherit", "unset":
		return parent
	case "initial":
		return 1
	case "larger":
		return parent * 1.2
	case "smaller":
		return parent / 1.2
	}
	if k, ok := sizeKeywords[v]; ok {
		return k
	}
	if strings.HasSuffix(v, "%") {
		if f, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 64); err == nil && f > 0 {
			return parent * f / 100
		}
		return parent
	}
	if l, ok := lengthEm(v, parent, containerWidth); ok && l > 0 {
		return l
	}
	return parent
}

// lengthEm converts a CSS length to root em. em refers to fontSize, % to percentOf.
func lengthEm(v string, fontSize, percentOf float64) (float64, bool) {
	v = strings.TrimSpace(v)
	if v == "0" {
		return 0, true
	}
	units := []struct {
		suffix string
		factor float64
	}{
		{"rem", 1}, {"em", fontSize}, {"ex", fontSize / 2}, {"ch", fontSize / 2}, {"px", 1.0 / 16}, {"pt", 1.0 / 12},
		{"pc", 1}, {"in", 6}, {"cm", 6 / 2.54}, {"mm", 6 / 25.4}, {"%", percentOf / 100}, {"vw", containerWidth / 100},
	}
	for _, u := range units {
		if strings.HasSuffix(v, u.suffix) {
			f, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(v, u.suffix)), 64)
			if err != nil {
				return 0, false
			}
			return f * u.factor, true
		}
	}
	return 0, false
}

// userAgent is the default style of HTML elements, as far as tilepress reads it.
var userAgent = Parse(`
html, body, address, blockquote, center, div, figure, figcaption, footer, form, header, hr, main, nav,
menu, ol, ul, p, pre, section, article, aside, dl, dt, dd, fieldset, legend, h1, h2, h3, h4, h5, h6,
hgroup, details, summary, caption, listing, xmp, plaintext { display: block }
li { display: list-item }
table { display: table } tr { display: table-row } td, th { display: table-cell }
thead { display: table-header-group } tbody { display: table-row-group } tfoot { display: table-footer-group }
colgroup { display: table-column-group } col { display: table-column }
head, script, style, title, meta, link, template { display: none }
[hidden] { display: none }
h1 { font-size: 2em; font-weight: bold }
h2 { font-size: 1.5em; font-weight: bold }
h3 { font-size: 1.17em; font-weight: bold }
h4 { font-weight: bold }
h5 { font-size: 0.83em; font-weight: bold }
h6 { font-size: 0.67em; font-weight: bold }
b, strong, th { font-weight: bold }
i, em, cite, var, dfn, address { font-style: italic }
u, ins { text-decoration: underline }
s, strike, del { text-decoration: line-through }
sup { vertical-align: super; font-size: smaller }
sub { vertical-align: sub; font-size: smaller }
small { font-size: smaller }
big { font-size: larger }
center, th { text-align: center }
pre, listing, xmp, plaintext { white-space: pre }
blockquote { margin-left: 40px; margin-right: 40px }
dd { margin-left: 40px }
ul, ol { padding-left: 40px }
p { margin-top: 1em }
`, nil)

// index groups the selectors of a sheet by the id, class or tag their rightmost part requires,
// so that an element is only tested against selectors that can match it.
type index struct {
	sheet   Sheet
	byKey   map[string][]entry
	any     []entry
	offsets []int // declaration offset of every rule, for source order
	total   int
}

type entry struct {
	rule int
	sel  Selector
}

type ruleMatch struct {
	rule        int
	specificity [3]int
}

var uaIndex = newIndex(userAgent)

func newIndex(sh Sheet) *index {
	x := &index{sheet: sh, byKey: map[string][]entry{}}
	for i, r := range sh.Rules {
		x.offsets = append(x.offsets, x.total)
		x.total += len(r.Declarations)
		for _, sel := range r.Selectors {
			e := entry{i, sel}
			last := sel.parts[len(sel.parts)-1]
			switch {
			case len(last.ids) > 0:
				x.byKey["#"+last.ids[0]] = append(x.byKey["#"+last.ids[0]], e)
			case len(last.classes) > 0:
				x.byKey["."+last.classes[0]] = append(x.byKey["."+last.classes[0]], e)
			case last.tag != "" && last.tag != "*":
				x.byKey[last.tag] = append(x.byKey[last.tag], e)
			default:
				x.any = append(x.any, e)
			}
		}
	}
	return x
}

// match returns the rules that match n in source order, each with its most specific selector.
func (x *index) match(n *html.Node) []ruleMatch {
	best := map[int][3]int{}
	try := func(es []entry) {
		for _, e := range es {
			if prev, seen := best[e.rule]; seen && compareSpec(e.sel.Specificity, prev) <= 0 {
				continue
			}
			if e.sel.Matches(n) {
				best[e.rule] = e.sel.Specificity
			}
		}
	}
	try(x.any)
	try(x.byKey[localName(strings.ToLower(n.Data))])
	if id, ok := attr(n, "id"); ok {
		try(x.byKey["#"+id])
	}
	if cl, ok := attr(n, "class"); ok {
		for _, c := range strings.Fields(cl) {
			try(x.byKey["."+c])
		}
	}
	out := make([]ruleMatch, 0, len(best))
	for r, sp := range best {
		out = append(out, ruleMatch{r, sp})
	}
	slices.SortFunc(out, func(a, b ruleMatch) int { return cmp.Compare(a.rule, b.rule) })
	return out
}
