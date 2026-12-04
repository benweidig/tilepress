package fonts

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"

	"github.com/benweidig/tilepress/internal/xhtml"
)

// monoElements are the elements the monospace font is assigned to.
var monoElements = []string{"code", "kbd", "samp", "pre"}

// ornamentBlocks are the blocks that become <hr/> when only ornaments made up their text.
var ornamentBlocks = []string{"p", "div", "h1", "h2", "h3", "h4", "h5", "h6"}

// content are elements whose presence keeps a block that lost its text.
var content = []string{"img", "svg", "image", "object", "video", "audio", "math", "table", "hr"}

// text walks the text of one document.
type text struct {
	ornaments   int
	replaced    replaced
	changed     bool // a replacement changed the document
	code        bool
	missing     counts
	monoMissing counts
}

// walk checks and cleans the text below n. mono is true inside code.
func (t *text) walk(n *html.Node, mono, isNav bool) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		switch c.Type {
		case html.TextNode:
			c.Data = t.check(c.Data, mono)
		case html.ElementNode:
			if c.Data == "head" {
				break
			}
			m := mono || slices.Contains(monoElements, c.Data) || hasClass(c, "pre")
			t.code = t.code || m
			before := t.ornaments
			t.walk(c, m, isNav)
			if t.ornaments > before && !isNav && slices.Contains(ornamentBlocks, c.Data) && empty(c) {
				replaceByRule(c)
			}
		}
		c = next
	}
}

// replaceByRule replaces a block by <hr/>. The rule takes the block's id, and every id inside it
// gets an empty div before the rule, so that links to them still lead here.
func replaceByRule(block *html.Node) {
	hr := &html.Node{Type: html.ElementNode, Data: "hr"}
	if id, ok := xhtml.Attr(block, "id"); ok {
		xhtml.SetAttr(hr, "id", id)
	}
	for _, e := range xhtml.Elements(block) {
		if id, ok := xhtml.Attr(e, "id"); ok && e != block {
			div := &html.Node{Type: html.ElementNode, Data: "div"}
			xhtml.SetAttr(div, "id", id)
			block.Parent.InsertBefore(div, block)
		}
	}
	block.Parent.InsertBefore(hr, block)
	block.Parent.RemoveChild(block)
}

// check counts characters the fonts cannot draw, and outside code removes ornaments and replaces
// arrows, circled numbers, non-breaking hyphens and emoji with text the reader fonts draw.
func (t *text) check(s string, mono bool) string {
	if mono {
		for _, r := range s {
			if !covers(monoCoverage(), r) && !drawnWithoutGlyph(r) {
				t.monoMissing[r]++
			}
		}
		return s
	}
	var out []byte
	skipSpace, changed := false, false
	// emoji is true right after a replaced emoji, join after a zero-width joiner that follows one.
	emoji, join, flag := false, false, false
	for _, r := range s {
		if emoji {
			switch {
			case isEmojiModifier(r):
				continue
			case r == zeroWidthJ:
				join = true
				continue
			}
		}
		switch {
		case isOrnament(r) && !readerDraws(r):
			t.ornaments++
			changed, skipSpace, emoji, join, flag = true, true, false, false, false
			continue
		case skipSpace && unicode.IsSpace(r):
			continue
		case (isEmoji(r) || r >= flagA && r <= flagZ) && !readerDraws(r):
			isFlag := r >= flagA && r <= flagZ
			switch {
			case isFlag && flag: // the second letter of a flag
				out = append(out[:len(out)-1], emojiName(r)+">"...)
				flag = false
			case join: // the next part of a joined emoji
				out = append(out[:len(out)-1], " "+emojiName(r)+">"...)
				flag = false
			default:
				t.replaced[kindEmoji]++
				out = append(out, "<"+emojiName(r)+">"...)
				flag = isFlag
			}
			changed, skipSpace, emoji, join = true, false, true, false
			continue
		}
		emoji, join, flag = false, false, false
		if text, kind, ok := replacement(r); ok && !readerDraws(r) {
			t.replaced[kind]++
			changed, skipSpace = true, false
			out = append(out, text...)
			continue
		}
		if !readerDraws(r) {
			t.missing[r]++
		}
		skipSpace = false
		out = utf8.AppendRune(out, r)
	}
	if !changed {
		return s
	}
	t.changed = true
	return string(out)
}

// empty reports whether n has neither text nor content such as an image.
func empty(n *html.Node) bool {
	if strings.TrimSpace(xhtml.TextContent(n)) != "" {
		return false
	}
	return !slices.ContainsFunc(xhtml.Elements(n), func(e *html.Node) bool { return slices.Contains(content, e.Data) })
}

func hasClass(n *html.Node, class string) bool {
	v, _ := xhtml.Attr(n, "class")
	return slices.Contains(strings.Fields(v), class)
}
