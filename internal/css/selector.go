package css

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Selector is one complex selector: compound selectors joined by combinators, rightmost last.
type Selector struct {
	parts       []compound
	combinators []byte // combinators[i] joins parts[i] and parts[i+1]: ' ', '>', '+' or '~'
	Specificity [3]int
}

type compound struct {
	tag     string // "" or "*" matches any element
	ids     []string
	classes []string
	attrs   []attrTest
	pseudos []pseudo
}

type attrTest struct {
	name, op, value string
	fold            bool
}

type pseudo struct {
	name string
	a, b int        // for nth-*: an+b
	not  []compound // for :not()
}

// ParseSelectorList parses a comma-separated selector list. Selectors that match pseudo-elements
// or use unsupported syntax are left out, because they cannot style an element as a whole.
func ParseSelectorList(s string) []Selector {
	var out []Selector
	for _, part := range splitOutsideStrings(s, ',') {
		if sel, ok := parseSelector(strings.TrimSpace(part)); ok {
			out = append(out, sel)
		}
	}
	return out
}

func parseSelector(s string) (Selector, bool) {
	if s == "" {
		return Selector{}, false
	}
	p := &selParser{s: s}
	var sel Selector
	for {
		p.space()
		c, ok := p.compound()
		if !ok {
			return Selector{}, false
		}
		sel.parts = append(sel.parts, c)
		hadSpace := p.space()
		if p.done() {
			break
		}
		switch p.s[p.i] {
		case '>', '+', '~':
			sel.combinators = append(sel.combinators, p.s[p.i])
			p.i++
		default:
			if !hadSpace {
				return Selector{}, false
			}
			sel.combinators = append(sel.combinators, ' ')
		}
	}
	for _, c := range sel.parts {
		addSpecificity(&sel.Specificity, c)
	}
	return sel, true
}

func addSpecificity(sp *[3]int, c compound) {
	sp[0] += len(c.ids)
	sp[1] += len(c.classes) + len(c.attrs)
	for _, ps := range c.pseudos {
		if ps.name == "not" {
			for _, n := range ps.not {
				addSpecificity(sp, n)
			}
		} else {
			sp[1]++
		}
	}
	if c.tag != "" && c.tag != "*" {
		sp[2]++
	}
}

type selParser struct {
	s string
	i int
}

func (p *selParser) done() bool { return p.i >= len(p.s) }

func (p *selParser) space() bool {
	start := p.i
	for !p.done() && strings.IndexByte(" \t\n\r\f", p.s[p.i]) >= 0 {
		p.i++
	}
	return p.i > start
}

func (p *selParser) ident() string {
	start := p.i
	for !p.done() {
		c := p.s[p.i]
		if c == '\\' && p.i+1 < len(p.s) {
			p.i += 2
			continue
		}
		if !isIdentChar(c) {
			break
		}
		p.i++
	}
	return unescape(p.s[start:p.i])
}

// unescape resolves backslash escapes of single characters, enough for class names like "a\:b".
func unescape(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (p *selParser) compound() (compound, bool) {
	var c compound
	start := p.i
	if !p.done() && (p.s[p.i] == '*' || isIdentChar(p.s[p.i])) {
		if p.s[p.i] == '*' {
			c.tag = "*"
			p.i++
		} else {
			c.tag = strings.ToLower(p.ident())
		}
		if !p.done() && p.s[p.i] == '|' { // namespace prefix: keep the local name
			p.i++
			if !p.done() && p.s[p.i] == '*' {
				c.tag = "*"
				p.i++
			} else {
				c.tag = strings.ToLower(p.ident())
			}
		}
	}
	for !p.done() {
		switch p.s[p.i] {
		case '#':
			p.i++
			c.ids = append(c.ids, p.ident())
		case '.':
			p.i++
			c.classes = append(c.classes, p.ident())
		case '[':
			a, ok := p.attr()
			if !ok {
				return c, false
			}
			c.attrs = append(c.attrs, a)
		case ':':
			ps, ok := p.pseudo()
			if !ok {
				return c, false
			}
			c.pseudos = append(c.pseudos, ps)
		default:
			return c, p.i > start
		}
	}
	return c, p.i > start
}

func (p *selParser) attr() (attrTest, bool) {
	end := indexOutsideStrings(p.s, p.i, ']')
	if end < 0 {
		return attrTest{}, false
	}
	inner := strings.TrimSpace(p.s[p.i+1 : end])
	p.i = end + 1
	var a attrTest
	for _, op := range []string{"~=", "|=", "^=", "$=", "*=", "="} {
		if i := strings.Index(inner, op); i >= 0 {
			a.name, a.op, a.value = strings.TrimSpace(inner[:i]), op, strings.TrimSpace(inner[i+len(op):])
			break
		}
	}
	if a.op == "" {
		a.name = inner
	}
	if fields := strings.Fields(a.value); len(fields) == 2 && strings.EqualFold(fields[1], "i") {
		a.value, a.fold = fields[0], true
	}
	a.value = unquote(a.value)
	// A namespace prefix in CSS is written ns|name; in the document it is ns:name.
	a.name = strings.TrimPrefix(strings.ReplaceAll(a.name, "|", ":"), "*:")
	a.name = strings.TrimPrefix(a.name, ":")
	return a, a.name != ""
}

func (p *selParser) pseudo() (pseudo, bool) {
	p.i++
	if !p.done() && p.s[p.i] == ':' {
		return pseudo{}, false // a pseudo-element
	}
	name := strings.ToLower(p.ident())
	var arg string
	if !p.done() && p.s[p.i] == '(' {
		depth, start := 0, p.i+1
		for ; !p.done(); p.i++ {
			if p.s[p.i] == '(' {
				depth++
			} else if p.s[p.i] == ')' {
				if depth--; depth == 0 {
					break
				}
			}
		}
		if p.done() {
			return pseudo{}, false
		}
		arg = strings.TrimSpace(p.s[start:p.i])
		p.i++
	}
	ps := pseudo{name: name}
	switch name {
	case "first-child", "last-child", "only-child", "first-of-type", "last-of-type", "only-of-type", "root", "empty", "link":
	case "nth-child", "nth-last-child", "nth-of-type", "nth-last-of-type":
		a, b, ok := parseNth(arg)
		if !ok {
			return ps, false
		}
		ps.a, ps.b = a, b
	case "not":
		for _, part := range splitOutsideStrings(arg, ',') {
			sub := &selParser{s: strings.TrimSpace(part)}
			c, ok := sub.compound()
			if !ok || !sub.done() {
				return ps, false
			}
			ps.not = append(ps.not, c)
		}
	default:
		// :before, :after, :first-letter, :first-line are pseudo-elements in the old syntax.
		// :hover, :visited and the like never apply to a page.
		return ps, false
	}
	return ps, true
}

func parseNth(s string) (int, int, bool) {
	s = strings.ReplaceAll(strings.ToLower(s), " ", "")
	switch s {
	case "odd":
		return 2, 1, true
	case "even":
		return 2, 0, true
	}
	n := strings.IndexByte(s, 'n')
	if n < 0 {
		b, err := strconv.Atoi(s)
		return 0, b, err == nil
	}
	var a int
	switch s[:n] {
	case "", "+":
		a = 1
	case "-":
		a = -1
	default:
		var err error
		if a, err = strconv.Atoi(s[:n]); err != nil {
			return 0, 0, false
		}
	}
	b := 0
	if rest := s[n+1:]; rest != "" {
		var err error
		if b, err = strconv.Atoi(rest); err != nil {
			return 0, 0, false
		}
	}
	return a, b, true
}

// Matches reports whether the selector matches element n.
func (sel Selector) Matches(n *html.Node) bool {
	return sel.matchFrom(len(sel.parts)-1, n)
}

func (sel Selector) matchFrom(i int, n *html.Node) bool {
	if !sel.parts[i].matches(n) {
		return false
	}
	if i == 0 {
		return true
	}
	switch sel.combinators[i-1] {
	case '>':
		p := parentElement(n)
		return p != nil && sel.matchFrom(i-1, p)
	case '+':
		p := prevElement(n)
		return p != nil && sel.matchFrom(i-1, p)
	case '~':
		for p := prevElement(n); p != nil; p = prevElement(p) {
			if sel.matchFrom(i-1, p) {
				return true
			}
		}
		return false
	default:
		for p := parentElement(n); p != nil; p = parentElement(p) {
			if sel.matchFrom(i-1, p) {
				return true
			}
		}
		return false
	}
}

func (c compound) matches(n *html.Node) bool {
	if c.tag != "" && c.tag != "*" && c.tag != localName(strings.ToLower(n.Data)) {
		return false
	}
	for _, id := range c.ids {
		if v, _ := attr(n, "id"); v != id {
			return false
		}
	}
	if len(c.classes) > 0 {
		v, _ := attr(n, "class")
		have := strings.Fields(v)
		for _, cl := range c.classes {
			if !contains(have, cl) {
				return false
			}
		}
	}
	for _, a := range c.attrs {
		if !a.matches(n) {
			return false
		}
	}
	for _, ps := range c.pseudos {
		if !ps.matches(n) {
			return false
		}
	}
	return true
}

func (a attrTest) matches(n *html.Node) bool {
	v, ok := attr(n, a.name)
	if !ok {
		return false
	}
	want := a.value
	if a.fold {
		v, want = strings.ToLower(v), strings.ToLower(want)
	}
	switch a.op {
	case "":
		return true
	case "=":
		return v == want
	case "~=":
		return contains(strings.Fields(v), want)
	case "|=":
		return v == want || strings.HasPrefix(v, want+"-")
	case "^=":
		return want != "" && strings.HasPrefix(v, want)
	case "$=":
		return want != "" && strings.HasSuffix(v, want)
	case "*=":
		return want != "" && strings.Contains(v, want)
	}
	return false
}

func (ps pseudo) matches(n *html.Node) bool {
	switch ps.name {
	case "first-child":
		return prevElement(n) == nil
	case "last-child":
		return nextElement(n) == nil
	case "only-child":
		return prevElement(n) == nil && nextElement(n) == nil
	case "first-of-type":
		return position(n, false, true) == 1
	case "last-of-type":
		return position(n, true, true) == 1
	case "only-of-type":
		return position(n, false, true) == 1 && position(n, true, true) == 1
	case "root":
		return parentElement(n) == nil
	case "empty":
		return n.FirstChild == nil
	case "link":
		_, ok := attr(n, "href")
		return localName(n.Data) == "a" && ok
	case "nth-child":
		return nth(ps.a, ps.b, position(n, false, false))
	case "nth-last-child":
		return nth(ps.a, ps.b, position(n, true, false))
	case "nth-of-type":
		return nth(ps.a, ps.b, position(n, false, true))
	case "nth-last-of-type":
		return nth(ps.a, ps.b, position(n, true, true))
	case "not":
		for _, c := range ps.not {
			if c.matches(n) {
				return false
			}
		}
		return true
	}
	return false
}

// nth reports whether a 1-based position equals a*k+b for some k >= 0.
func nth(a, b, pos int) bool {
	if a == 0 {
		return pos == b
	}
	k := pos - b
	return k%a == 0 && k/a >= 0
}

// position returns the 1-based index of n among its element siblings, counted from the end when
// fromEnd is set, and among siblings of the same name when ofType is set.
func position(n *html.Node, fromEnd, ofType bool) int {
	pos := 1
	step := prevElement
	if fromEnd {
		step = nextElement
	}
	for s := step(n); s != nil; s = step(s) {
		if !ofType || s.Data == n.Data {
			pos++
		}
	}
	return pos
}

func parentElement(n *html.Node) *html.Node {
	if p := n.Parent; p != nil && p.Type == html.ElementNode {
		return p
	}
	return nil
}

func prevElement(n *html.Node) *html.Node {
	for s := n.PrevSibling; s != nil; s = s.PrevSibling {
		if s.Type == html.ElementNode {
			return s
		}
	}
	return nil
}

func nextElement(n *html.Node) *html.Node {
	for s := n.NextSibling; s != nil; s = s.NextSibling {
		if s.Type == html.ElementNode {
			return s
		}
	}
	return nil
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		k := a.Key
		if a.Namespace != "" {
			k = a.Namespace + ":" + a.Key
		}
		if k == key {
			return a.Val, true
		}
	}
	return "", false
}

func localName(s string) string {
	if i := strings.IndexByte(s, ':'); i >= 0 {
		return s[i+1:]
	}
	return s
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
