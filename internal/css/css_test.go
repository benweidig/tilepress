package css

import (
	"math"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// tree parses an XHTML body fragment and returns its elements by id.
func tree(t *testing.T, body string) (*html.Node, map[string]*html.Node) {
	t.Helper()
	root, err := html.Parse(strings.NewReader(`<html><head></head><body>` + body + `</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]*html.Node{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if id, ok := attr(n, "id"); ok {
				byID[id] = n
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return root.FirstChild, byID
}

func TestParse(t *testing.T) {
	// ARRANGE
	imported := map[string]string{"base.css": `p { color: red }`}
	importer := func(href string) (string, Importer, bool) {
		s, ok := imported[href]
		return s, nil, ok
	}
	src := `@charset "utf-8";
@import url("base.css");
@import "missing.css";
/* a comment with { braces } */
@font-face { font-family: X; src: url(x.ttf) }
@media print { .a { font-style: italic } }
@media amzn-kf8 { .b { font-style: italic } }
@media screen and (min-width: 300px) { .c { font-style: italic } }
@page { margin: 0 }
h1, h2::before, h3 { font-weight: bold !important; content: "a;b" }`

	// ACT
	s := Parse(src, importer)

	// ASSERT
	var got []string
	for _, r := range s.Rules {
		var decls []string
		for _, d := range r.Declarations {
			decls = append(decls, d.Property)
		}
		got = append(got, len2(r.Selectors)+":"+strings.Join(decls, ","))
	}
	want := []string{"1:color", "1:font-style", "2:font-weight,content"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("rules %v, want %v", got, want)
	}
	if !s.Rules[2].Declarations[0].Important || s.Rules[2].Declarations[1].Value != `"a;b"` {
		t.Errorf("declarations %+v", s.Rules[2].Declarations)
	}
}

func len2(s []Selector) string { return string(rune('0' + len(s))) }

func TestSelectors(t *testing.T) {
	_, el := tree(t, `<div id="d" class="ch one"><p id="p1" class="first">a</p><p id="p2" epub:type="footnote">b</p>`+
		`<p id="p3" lang="en-GB">c</p></div><p id="p4">d</p>`)
	tests := []struct {
		sel, id string
		want    bool
	}{
		{"div p", "p1", true},
		{"div > p", "p4", false},
		{".ch.one p", "p2", true},
		{"#d > .first", "p1", true},
		{"p + p", "p2", true},
		{"p + p", "p1", false},
		{".first ~ p", "p3", true},
		{"p:first-child", "p1", true},
		{"p:last-child", "p3", true},
		{"p:nth-child(2n+1)", "p3", true},
		{"p:nth-child(even)", "p2", true},
		{"p:not(.first)", "p1", false},
		{"p:not(.first)", "p2", true},
		{`[epub|type~="footnote"]`, "p2", true},
		{`[lang|="en"]`, "p3", true},
		{`p[class^="fi"]`, "p1", true},
		{`P.FIRST`, "p1", false},
		{"*", "p4", true},
	}
	for _, tt := range tests {
		t.Run(tt.sel+" "+tt.id, func(t *testing.T) {
			// ARRANGE
			sels := ParseSelectorList(tt.sel)
			if len(sels) != 1 {
				t.Fatalf("parsed %d selectors", len(sels))
			}

			// ACT
			got := sels[0].Matches(el[tt.id])

			// ASSERT
			if got != tt.want {
				t.Errorf("matches = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSelectorsLeftOut(t *testing.T) {
	for _, s := range []string{"p::first-letter", "p:before", "a:hover", "p:first-line", "p >", ""} {
		if got := ParseSelectorList(s); len(got) != 0 {
			t.Errorf("%q parsed to %d selectors, want none", s, len(got))
		}
	}
}

func TestCascade(t *testing.T) {
	// ARRANGE
	root, el := tree(t, `<div id="d" class="poem"><p id="a" class="x">a<span id="s">s</span></p>`+
		`<p id="b" class="x" style="font-style: normal">b</p><p id="c" class="hang">c</p></div><h2 id="h">h</h2>`)
	sheet := Parse(`
.poem { margin: 0 0 0 10%; font-size: 1.5em }
p.x { font-style: italic }
.x { font-style: normal }
#b { font-style: italic !important }
span { font-size: 50%; font-variant: small-caps }
.hang { margin-left: 2em; text-indent: -2em }
h2 { font-weight: normal; text-align: end }`, nil)

	// ACT
	st := Compute(root, []Sheet{sheet})

	// ASSERT
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.001 }
	if !st[el["a"]].Italic {
		t.Error("p.x beats .x by specificity, so a is italic")
	}
	if !st[el["s"]].Italic || !st[el["s"]].SmallCaps || !near(st[el["s"]].FontSize, 0.75) {
		t.Errorf("span inherits italic and gets 50%% of 1.5em: %+v", st[el["s"]])
	}
	if !st[el["b"]].Italic {
		t.Error("!important in a sheet beats the style attribute")
	}
	if !near(st[el["d"]].MarginLeft, containerWidth/10) {
		t.Errorf("10%% margin is %v, want %v", st[el["d"]].MarginLeft, containerWidth/10)
	}
	if !near(st[el["c"]].Indent(), 0) {
		t.Errorf("a hanging indent starts flush, indent %v", st[el["c"]].Indent())
	}
	if h := st[el["h"]]; h.Bold || h.Align != "right" || !near(h.FontSize, 1.5) || h.Display != "block" {
		t.Errorf("h2 %+v, want normal weight, right, 1.5em from the user agent, block", h)
	}
}
