// Package meta fixes the package metadata where CrossInk reads it differently from the EPUB
// specification: the creators it shows as authors, the language it hyphenates with, and the
// NCX identifier that epubcheck compares with the package.
package meta

import (
	"html"
	"regexp"
	"slices"
	"strings"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/finding"
	"github.com/benweidig/tilepress/internal/lang"
	"github.com/benweidig/tilepress/internal/xhtml"
)

// Codes of the findings of this stage.
const (
	CodeNCX       = "ncx-uid-set"
	CodeCreators  = "creators-moved"
	CodeLanguage  = "language-set"
	CodeLanguages = "languages-removed"
	CodeMismatch  = "language-mismatch"
	CodeUnknown   = "language-unknown"
)

const ncxMediaType = "application/x-dtbncx+xml"

// sampleSize is the amount of text, in bytes, the language is detected from.
const sampleSize = 100 * 1024

// Options are the settings of the stage.
type Options struct {
	// Lang sets dc:language and skips detection when not empty.
	Lang string
}

// Apply changes the package document and the NCX of b.
func Apply(b book.Book, o Options) (book.Book, []finding.Finding, error) {
	e, ok := b.Entry(b.Package.Path)
	if !ok {
		return b, nil, nil
	}
	els, err := book.Metadata(e.Data)
	if err != nil {
		return b, nil, err
	}
	var findings []finding.Finding
	edits := map[int]book.MetaEdit{}

	if msg := creators(els, edits); msg != "" {
		findings = append(findings, finding.Finding{Path: e.Name, Code: CodeCreators, Message: msg})
	}
	appended, more := language(b, els, edits, o)
	for _, f := range more {
		f.Path = e.Name
		findings = append(findings, f)
	}

	if len(edits) > 0 || appended != "" {
		data, err := book.EditMetadata(e.Data, edits, appended)
		if err != nil {
			return b, findings, err
		}
		e.Data = data
		b = b.WithEntry(e)
	}

	b, f := ncx(b, els)
	if f != nil {
		findings = append(findings, *f)
	}
	return b, findings, nil
}

// creators turns creators with a role other than author into contributors. CrossInk joins every
// dc:creator into the author line, so an editor or translator would read as an author. They stay
// creators when no author would be left.
func creators(els []book.MetaElement, edits map[int]book.MetaEdit) string {
	roles := map[string]string{} // creator id to role, from EPUB 3 refinements
	for _, el := range els {
		if el.Name == "meta" && el.Attr("property") == "role" {
			if id, ok := strings.CutPrefix(el.Attr("refines"), "#"); ok {
				roles[id] = strings.TrimSpace(el.Text)
			}
		}
	}
	var others []int
	authors := 0
	for i, el := range els {
		if el.Name != "creator" {
			continue
		}
		role := el.Attr("role")
		if role == "" {
			role = roles[el.Attr("id")]
		}
		if role == "" || role == "aut" {
			authors++
		} else {
			others = append(others, i)
		}
	}
	if authors == 0 || len(others) == 0 {
		return ""
	}
	var names []string
	for _, i := range others {
		edits[i] = book.MetaEdit{Name: "contributor"}
		role := els[i].Attr("role")
		if role == "" {
			role = roles[els[i].Attr("id")]
		}
		names = append(names, strings.TrimSpace(els[i].Text)+" ("+role+")")
	}
	noun := "creator"
	if len(others) > 1 {
		noun += "s"
	}
	return strings.Join(names, ", ") + ": " + noun + " turned into contributors, because CrossInk shows every creator as an author"
}

// language sets dc:language to one value CrossInk can read. It returns the XML to append when
// the book has no dc:language.
func language(b book.Book, els []book.MetaElement, edits map[int]book.MetaEdit, o Options) (string, []finding.Finding) {
	var idx []int
	for i, el := range els {
		if el.Name == "language" {
			idx = append(idx, i)
		}
	}
	// set makes value the only dc:language.
	set := func(value string) string {
		if len(idx) == 0 {
			p := dcPrefix(els)
			return "<" + p + "language>" + html.EscapeString(value) + "</" + p + "language>"
		}
		edits[idx[0]] = book.MetaEdit{Text: value}
		for _, i := range idx[1:] {
			edits[i] = book.MetaEdit{Remove: true}
		}
		return ""
	}
	values := func() []string {
		var v []string
		for _, i := range idx {
			v = append(v, strings.TrimSpace(els[i].Text))
		}
		return v
	}

	if o.Lang != "" {
		if v := values(); len(v) == 1 && v[0] == o.Lang {
			return "", nil
		}
		return set(o.Lang), []finding.Finding{{Code: CodeLanguage, Message: "dc:language set to " + o.Lang + " by --lang"}}
	}

	detected, ok := lang.Detect(sample(b))
	keep := -1
	for _, i := range idx {
		p, readable := lang.Primary(els[i].Text)
		if !readable {
			continue
		}
		if keep < 0 || ok && p == detected {
			keep = i
		}
		if ok && p == detected {
			break
		}
	}

	if keep < 0 {
		was := "dc:language is missing"
		if len(idx) > 0 {
			was = "dc:language " + quote(values()) + " is unreadable to CrossInk"
		}
		if !ok {
			return "", []finding.Finding{{Code: CodeUnknown,
				Message: was + " and the text matches none of the languages CrossInk hyphenates; hyphenation stays off"}}
		}
		return set(detected), []finding.Finding{{Code: CodeLanguage, Message: was + "; set to " + detected + ", detected from the text"}}
	}

	var findings []finding.Finding
	if len(idx) > 1 {
		var removed []string
		for _, i := range idx {
			if i != keep {
				edits[i] = book.MetaEdit{Remove: true}
				removed = append(removed, strings.TrimSpace(els[i].Text))
			}
		}
		findings = append(findings, finding.Finding{Code: CodeLanguages,
			Message: "kept dc:language " + strings.TrimSpace(els[keep].Text) + " and removed " + quote(removed) + ", because CrossInk reads all values as one"})
	}
	if p, _ := lang.Primary(els[keep].Text); ok && p != detected && slices.Contains(lang.Hyphenated, p) {
		findings = append(findings, finding.Finding{Code: CodeMismatch,
			Message: "dc:language is " + strings.TrimSpace(els[keep].Text) + ", but the text reads as " + detected + "; left unchanged, --lang sets it"})
	}
	return "", findings
}

// sample returns up to sampleSize bytes of text from the middle of the linear spine documents,
// away from front and back matter.
func sample(b book.Book) string {
	var text strings.Builder
	for _, ref := range b.Package.Spine {
		if !ref.Linear {
			continue
		}
		i := slices.IndexFunc(b.Package.Manifest, func(it book.Item) bool { return it.ID == ref.IDRef })
		if i < 0 || b.Package.Manifest[i].MediaType != "application/xhtml+xml" {
			continue
		}
		e, ok := b.Entry(b.Package.Manifest[i].Path)
		if !ok {
			continue
		}
		d, _, err := xhtml.Parse(e.Data)
		if err != nil {
			continue
		}
		for _, n := range xhtml.Elements(d.Root) {
			if n.Data == "body" {
				text.WriteString(xhtml.TextContent(n))
				text.WriteString(" ")
				break
			}
		}
	}
	s := text.String()
	if len(s) <= sampleSize {
		return s
	}
	start := (len(s) - sampleSize) / 2
	return s[start : start+sampleSize]
}

// dcPrefix returns the prefix of the Dublin Core elements, with its colon.
func dcPrefix(els []book.MetaElement) string {
	for _, el := range els {
		if el.Name == "title" || el.Name == "identifier" {
			if el.Prefix == "" {
				return ""
			}
			return el.Prefix + ":"
		}
	}
	return "dc:"
}

func quote(values []string) string {
	q := make([]string, len(values))
	for i, v := range values {
		q[i] = `"` + v + `"`
	}
	return strings.Join(q, ", ")
}

// uidMeta finds the dtb:uid meta element of an NCX, whatever the order of its attributes.
var uidMeta = regexp.MustCompile(`<meta\s[^>]*name\s*=\s*["']dtb:uid["'][^>]*>`)

// uidContent finds the content attribute inside the meta element.
var uidContent = regexp.MustCompile(`(content\s*=\s*)("[^"]*"|'[^']*')`)

// ncx sets the dtb:uid of the NCX to the unique identifier of the package. epubcheck reports a
// mismatch as an error.
func ncx(b book.Book, els []book.MetaElement) (book.Book, *finding.Finding) {
	uid := ""
	for _, el := range els {
		if el.Name == "identifier" && b.Package.UniqueID != "" && el.Attr("id") == b.Package.UniqueID {
			uid = strings.TrimSpace(el.Text)
		}
	}
	i := slices.IndexFunc(b.Package.Manifest, func(it book.Item) bool { return it.MediaType == ncxMediaType })
	if uid == "" || i < 0 {
		return b, nil
	}
	e, ok := b.Entry(b.Package.Manifest[i].Path)
	if !ok {
		return b, nil
	}
	loc := uidMeta.FindIndex(e.Data)
	if loc == nil {
		return b, nil
	}
	tag := e.Data[loc[0]:loc[1]]
	m := uidContent.FindSubmatchIndex(tag)
	if m == nil {
		return b, nil
	}
	old := html.UnescapeString(string(tag[m[4]+1 : m[5]-1]))
	if strings.TrimSpace(old) == uid {
		return b, nil
	}
	var out []byte
	out = append(out, e.Data[:loc[0]+m[4]]...)
	out = append(out, `"`+html.EscapeString(uid)+`"`...)
	out = append(out, e.Data[loc[0]+m[5]:]...)
	e.Data = out
	return b.WithEntry(e), &finding.Finding{Path: e.Name, Code: CodeNCX,
		Message: "NCX identifier " + quote([]string{old}) + " set to the package identifier " + quote([]string{uid})}
}
