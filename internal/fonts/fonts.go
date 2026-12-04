package fonts

import (
	"bytes"
	_ "embed"
	"encoding/xml"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/net/html"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/finding"
	"github.com/benweidig/tilepress/internal/xhtml"
)

// Finding codes of this stage.
const (
	CodeRemoved    = "fonts-removed"
	CodeOrnaments  = "ornaments-removed"
	CodeMissing    = "glyphs-missing"
	CodeMono       = "mono-added"
	CodeEncryption = "encryption-kept"
	CodeReplaced   = "characters-replaced"
)

// MonoFamily is the font-family name of the added monospace font.
const MonoFamily = "tilepress mono"

// monoName is the file name of the added monospace font, next to tilepress.css.
const monoName = "DejaVuSansMono.ttf"

//go:embed mono/DejaVuSansMono.ttf
var monoFont []byte

// monoCoverage holds the code points the monospace font draws.
var monoCoverage = sync.OnceValue(func() []Range {
	r, err := Ranges(monoFont)
	if err != nil {
		panic(fmt.Sprintf("embedded monospace font: %v", err))
	}
	return r
})

// monoRule is appended to tilepress.css when a book has code. href is relative to the stylesheet.
func monoRule(href string) string {
	return fmt.Sprintf("@font-face { font-family: \"%s\"; src: url(\"%s\") }\ncode, kbd, samp, .pre { font-family: \"%s\" }\n",
		MonoFamily, href, MonoFamily)
}

const encryptionPath = "META-INF/encryption.xml"

// fontTypes are the media types publishers give embedded fonts.
var fontTypes = map[string]bool{
	"application/vnd.ms-opentype":    true,
	"application/font-sfnt":          true,
	"application/font-woff":          true,
	"application/x-font-ttf":         true,
	"application/x-font-truetype":    true,
	"application/x-font-otf":         true,
	"application/x-font-opentype":    true,
	"application/x-font-woff":        true,
	"application/x-opentype-font":    true,
	"application/x-truetype-font":    true,
	"application/x-font-woff2":       true,
	"application/vnd.adobe.font-otf": true,
}

// fontExtensions are the file extensions of embedded fonts.
var fontExtensions = []string{".ttf", ".otf", ".woff", ".woff2"}

// isFont reports whether a manifest item or a container entry is a font.
func isFont(mediaType, name string) bool {
	mediaType = strings.ToLower(mediaType)
	ext := strings.ToLower(path.Ext(name))
	return strings.HasPrefix(mediaType, "font/") || fontTypes[mediaType] || slices.Contains(fontExtensions, ext)
}

// isOrnament reports whether r only decorates: fleurons, floral hearts, florettes, asterisms.
func isOrnament(r rune) bool {
	switch {
	case r == 0x2042, r == 0x2051, r == 0x2619, r == 0x2756, r == 0x2766, r == 0x2767:
		return true
	case r >= 0x2722 && r <= 0x274B:
		return true
	case r >= 0x1F650 && r <= 0x1F67F:
		return true
	}
	return false
}

// readerDraws reports whether CrossInk draws r in the reader fonts, with a glyph or without one.
func readerDraws(r rune) bool {
	if covers(readerCoverage, r) || drawnWithoutGlyph(r) {
		return true
	}
	// CrossInk shows a turned comma as a left single quote.
	return r == 0x02BB && covers(readerCoverage, 0x2018)
}

// drawnWithoutGlyph reports the code points CrossInk renders or skips without a font glyph.
func drawnWithoutGlyph(r rune) bool {
	switch {
	case unicode.IsSpace(r), r == 0x180E, r >= 0x200B && r <= 0x200F, r >= 0x2060 && r <= 0x2064, r == 0xFEFF:
		return true // white space and invisible spacing
	case r >= 0xFE00 && r <= 0xFE0F, r >= 0xE0100 && r <= 0xE01EF:
		return true // variation selectors
	case r == 0x2588, r == 0x25A0, r == 0x0393, r == 0x03B5, r == 0x03C9:
		return true // solid blocks and Greek letters CrossInk draws itself
	}
	return false
}

// counts tallies code points in descending order of frequency.
type counts map[rune]int

func (c counts) total() int {
	n := 0
	for _, v := range c {
		n += v
	}
	return n
}

// String lists the most frequent code points, at most ten.
func (c counts) String() string {
	keys := make([]rune, 0, len(c))
	for r := range c {
		keys = append(keys, r)
	}
	slices.SortFunc(keys, func(a, b rune) int {
		if c[a] != c[b] {
			return c[b] - c[a]
		}
		return int(a - b)
	})
	var parts []string
	for i, r := range keys {
		if i == 10 {
			parts = append(parts, fmt.Sprintf("and %d more", len(keys)-10))
			break
		}
		parts = append(parts, fmt.Sprintf("U+%04X %c (%d)", r, r, c[r]))
	}
	return strings.Join(parts, ", ")
}

// Apply removes embedded fonts and ornaments, reports characters the fonts cannot draw, and adds
// the monospace font to a book with code. It runs after the CSS stage.
func Apply(b book.Book) (book.Book, []finding.Finding, error) {
	var findings []finding.Finding
	ornaments, swapped, missing, monoMissing := 0, replaced{}, counts{}, counts{}
	hasCode := false
	for _, it := range b.Package.Manifest {
		if it.MediaType != "application/xhtml+xml" {
			continue
		}
		e, ok := b.Entry(it.Path)
		if !ok {
			continue
		}
		d, _, err := xhtml.Parse(e.Data)
		if err != nil {
			continue // the XHTML stage reported it
		}
		isNav := slices.Contains(it.Properties, "nav")
		t := text{replaced: swapped, missing: missing, monoMissing: monoMissing}
		t.walk(d.Root, false, isNav)
		hasCode = hasCode || t.code && !isNav
		if t.ornaments > 0 || t.changed {
			ornaments += t.ornaments
			e.Data = xhtml.Write(d)
			b = b.WithEntry(e)
		}
	}
	// A book optimized before keeps the monospace font it got then.
	own := ""
	if hasCode {
		own = ownMono(b)
	}
	encrypted := encryptedPaths(b)
	b, removed, err := removeFonts(b, own)
	if err != nil {
		return b, findings, err
	}
	if n := len(removed); n > 0 {
		findings = append(findings, finding.Finding{Code: CodeRemoved,
			Message: fmt.Sprintf("%s removed: %s", count(n, "embedded font"), describeFonts(removed, encrypted))})
	}
	b, kept, err := removeEncryption(b, removed)
	if err != nil {
		return b, findings, err
	}
	if kept {
		findings = append(findings, finding.Finding{Path: encryptionPath, Code: CodeEncryption,
			Message: "kept, because it lists files other than the removed fonts"})
	}
	if ornaments > 0 {
		findings = append(findings, finding.Finding{Code: CodeOrnaments,
			Message: fmt.Sprintf("%s removed that the reader fonts cannot draw", count(ornaments, "ornament"))})
	}
	if len(swapped) > 0 {
		findings = append(findings, finding.Finding{Code: CodeReplaced,
			Message: "replaced with text the reader fonts draw: " + swapped.String()})
	}
	if n := missing.total(); n > 0 {
		findings = append(findings, finding.Finding{Code: CodeMissing,
			Message: fmt.Sprintf("%s the reader fonts cannot draw: %s", count(n, "character"), missing)})
	}
	if !hasCode {
		return b, findings, nil
	}
	if n := monoMissing.total(); n > 0 {
		findings = append(findings, finding.Finding{Code: CodeMissing,
			Message: fmt.Sprintf("%s in code the monospace font cannot draw: %s", count(n, "character"), monoMissing)})
	}
	b, err = addMono(b, own)
	if err == nil && own == "" {
		findings = append(findings, finding.Finding{Code: CodeMono, Message: "monospace font added for code"})
	}
	return b, findings, err
}

// ownMono returns the path of the monospace font a former run added, or "".
func ownMono(b book.Book) string {
	for _, it := range b.Package.Manifest {
		if e, ok := b.Entry(it.Path); ok && isFont(it.MediaType, it.Path) && bytes.Equal(e.Data, monoFont) {
			return it.Path
		}
	}
	return ""
}

// count writes n with the noun in singular or plural.
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// removeFonts deletes every font except keep from the manifest and the container. It returns the
// removed paths.
func removeFonts(b book.Book, keep string) (book.Book, map[string]bool, error) {
	removed := map[string]bool{}
	edit := book.PackageEdit{Items: map[string]book.ItemEdit{}}
	for _, it := range b.Package.Manifest {
		if isFont(it.MediaType, it.Path) && it.Path != keep {
			edit.Items[it.ID] = book.ItemEdit{Remove: true}
			removed[it.Path] = true
		}
	}
	for _, e := range b.Entries {
		if !strings.HasPrefix(e.Name, "META-INF/") && isFont("", e.Name) && e.Name != keep {
			removed[e.Name] = true
		}
	}
	if len(removed) == 0 {
		return b, removed, nil
	}
	if len(edit.Items) > 0 {
		var err error
		if b, err = editPackage(b, edit); err != nil {
			return b, removed, err
		}
	}
	b.Entries = slices.DeleteFunc(slices.Clone(b.Entries), func(e book.Entry) bool { return removed[e.Name] })
	return b, removed, nil
}

// encryptedPaths returns the container paths encryption.xml lists. For fonts this is IDPF or
// Adobe obfuscation.
func encryptedPaths(b book.Book) map[string]bool {
	out := map[string]bool{}
	e, ok := b.Entry(encryptionPath)
	if !ok {
		return out
	}
	var doc struct {
		Data []struct {
			Ref struct {
				URI string `xml:"URI,attr"`
			} `xml:"CipherData>CipherReference"`
		} `xml:"EncryptedData"`
	}
	if xml.Unmarshal(e.Data, &doc) == nil {
		for _, d := range doc.Data {
			out[book.ResolveHref("", d.Ref.URI)] = true
		}
	}
	return out
}

// describeFonts lists the formats of the removed fonts, and how many were obfuscated.
func describeFonts(removed, encrypted map[string]bool) string {
	formats := map[string]int{}
	obfuscated := 0
	for p := range removed {
		f := strings.ToUpper(strings.TrimPrefix(path.Ext(p), "."))
		switch f {
		case "TTF":
			f = "TrueType"
		case "OTF":
			f = "OpenType"
		case "WOFF", "WOFF2":
		default:
			f = "other"
		}
		formats[f]++
		if encrypted[p] {
			obfuscated++
		}
	}
	var parts []string
	for _, f := range []string{"TrueType", "OpenType", "WOFF", "WOFF2", "other"} {
		if n := formats[f]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, f))
		}
	}
	s := strings.Join(parts, ", ")
	if obfuscated > 0 {
		s += fmt.Sprintf("; %d obfuscated", obfuscated)
	}
	return s
}

// encryptedData matches one EncryptedData element of encryption.xml, with any prefix.
// The elements do not nest.
var (
	encryptedData = regexp.MustCompile(`(?s)<([A-Za-z_][\w.-]*:)?EncryptedData\b.*?</([A-Za-z_][\w.-]*:)?EncryptedData\s*>`)
	cipherURI     = regexp.MustCompile(`URI\s*=\s*["']([^"']*)["']`)
)

// removeEncryption drops the entries of encryption.xml for removed fonts and for files the book
// does not contain. The file is deleted when no entry is left. It reports whether the file stays.
func removeEncryption(b book.Book, removed map[string]bool) (book.Book, bool, error) {
	e, ok := b.Entry(encryptionPath)
	if !ok {
		return b, false, nil
	}
	if xml.Unmarshal(e.Data, new(struct{})) != nil {
		return b, true, nil // the DRM check accepted it, so leave it as it is
	}
	kept := 0
	data := encryptedData.ReplaceAllFunc(e.Data, func(block []byte) []byte {
		m := cipherURI.FindSubmatch(block)
		if m == nil {
			kept++
			return block
		}
		p := book.ResolveHref("", html.UnescapeString(string(m[1])))
		if _, exists := b.Entry(p); exists && !removed[p] {
			kept++
			return block
		}
		return nil
	})
	if kept > 0 {
		if !bytes.Equal(data, e.Data) {
			e.Data = data
			b = b.WithEntry(e)
		}
		return b, true, nil
	}
	b.Entries = slices.DeleteFunc(slices.Clone(b.Entries), func(e book.Entry) bool { return e.Name == encryptionPath })
	return b, false, nil
}

// addMono adds the monospace font next to the only stylesheet and declares it there. With own set,
// the font is in the book already and is only declared.
func addMono(b book.Book, own string) (book.Book, error) {
	var sheet book.Item
	n := 0
	for _, it := range b.Package.Manifest {
		if it.MediaType == "text/css" {
			sheet, n = it, n+1
		}
	}
	if n != 1 {
		return b, fmt.Errorf("%d stylesheets, want only tilepress.css", n)
	}
	css, ok := b.Entry(sheet.Path)
	if !ok {
		return b, fmt.Errorf("stylesheet %s missing", sheet.Path)
	}
	if own != "" {
		if !bytes.Contains(css.Data, []byte(MonoFamily)) {
			css.Data = append(slices.Clone(css.Data), monoRule(book.RelativeHref(sheet.Path, own))...)
		}
		return b.WithEntry(css), nil
	}
	fontPath := path.Join(path.Dir(sheet.Path), monoName)
	for i := 2; ; i++ {
		if _, taken := b.Entry(fontPath); !taken {
			break
		}
		fontPath = path.Join(path.Dir(sheet.Path), fmt.Sprintf("DejaVuSansMono-%d.ttf", i))
	}
	id := "tilepress-mono"
	for slices.ContainsFunc(b.Package.Manifest, func(it book.Item) bool { return it.ID == id }) {
		id += "-x"
	}
	edit := book.PackageEdit{Manifest: fmt.Sprintf("  <item id=\"%s\" href=\"%s\" media-type=\"font/ttf\"/>\n  ", id,
		html.EscapeString(book.RelativeHref(b.Package.Path, fontPath)))}
	b, err := editPackage(b, edit)
	if err != nil {
		return b, err
	}
	css.Data = append(slices.Clone(css.Data), monoRule(book.RelativeHref(sheet.Path, fontPath))...)
	b = b.WithEntry(css)
	return b.WithEntry(book.Entry{Name: fontPath, Data: monoFont, Modified: css.Modified}), nil
}

// editPackage applies edit to the package document and reparses it.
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
