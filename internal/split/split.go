// Package split cuts long content documents into parts and merges spine documents without
// readable content into the next one, then rewrites every reference to them.
package split

import (
	"fmt"
	"html"
	"path"
	"regexp"
	"slices"
	"strings"

	nethtml "golang.org/x/net/html"

	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/finding"
	"github.com/benweidig/tilepress/internal/xhtml"
)

// Finding codes of this stage.
const (
	CodeSplit   = "documents-split"
	CodeMerged  = "documents-merged"
	CodeTooLong = "document-not-split"
)

// content are elements that make a document readable without text.
var content = []string{"img", "image", "svg", "object", "video", "audio", "math", "table", "hr"}

// doc is one spine document during the run.
type doc struct {
	item   book.Item
	linear bool
	d      xhtml.Document
	body   *nethtml.Node
}

// moves records where documents and their ids went.
type moves struct {
	// file maps a removed document to the document that took its place.
	file map[string]string
	// id maps a document and an id to the part that holds the id now.
	id map[string]map[string]string
}

// target returns where a reference to file#frag points now.
func (m moves) target(file, frag string) string {
	if to, ok := m.file[file]; ok {
		file = to
	}
	if p, ok := m.id[file][frag]; ok && frag != "" {
		return p
	}
	return file
}

// maxPasses bounds the passes of Apply. The second pass catches parts that rewritten links made
// too long; more are a safeguard.
const maxPasses = 4

// Apply splits and merges the spine documents of b. It repeats until a pass splits nothing, so the
// parts stay within the limits after their links are rewritten, and a second run changes nothing.
func Apply(b book.Book) (book.Book, []finding.Finding, error) {
	var findings []finding.Finding
	origin := map[string]string{} // part path to the document of the source it comes from
	parts := map[string]int{}     // document of the source to its number of parts
	for range maxPasses {
		next, more, split, err := once(b)
		if err != nil {
			return b, findings, err
		}
		b = next
		for _, f := range more {
			// Only the last pass knows which documents stay too long.
			if f.Code != CodeTooLong || len(split) == 0 {
				findings = append(findings, f)
			}
		}
		for doc, paths := range split {
			o, ok := origin[doc]
			if !ok {
				o, parts[doc] = doc, 1
			}
			for _, p := range paths {
				origin[p] = o
			}
			parts[o] += len(paths) - 1
		}
		if len(split) == 0 {
			break
		}
	}
	if n := len(parts); n > 0 {
		total := 0
		for _, k := range parts {
			total += k
		}
		findings = append(findings, finding.Finding{Code: CodeSplit,
			Message: fmt.Sprintf("%s split into %d parts", count(n, "document"), total)})
	}
	return b, findings, nil
}

// once makes one pass. It returns the paths of the parts of every document it split.
func once(b book.Book) (book.Book, []finding.Finding, map[string][]string, error) {
	var findings []finding.Finding
	var docs []*doc
	for _, ref := range b.Package.Spine {
		i := slices.IndexFunc(b.Package.Manifest, func(it book.Item) bool { return it.ID == ref.IDRef })
		if i < 0 {
			continue
		}
		it := b.Package.Manifest[i]
		if it.MediaType != "application/xhtml+xml" || slices.Contains(it.Properties, "nav") {
			continue
		}
		e, ok := b.Entry(it.Path)
		if !ok {
			continue
		}
		d, _, err := xhtml.Parse(e.Data)
		if err != nil {
			continue
		}
		body := find(d.Root, "body")
		if body == nil {
			continue
		}
		docs = append(docs, &doc{item: it, linear: ref.Linear, d: d, body: body})
	}

	m := moves{file: map[string]string{}, id: map[string]map[string]string{}}
	edit := book.PackageEdit{Items: map[string]book.ItemEdit{}, Spine: map[string]book.SpineEdit{}}
	written := map[string]xhtml.Document{} // documents to write, by path
	removed := map[string]bool{}

	// Merge documents without readable content into the next spine document.
	merged := 0
	for i := 0; i < len(docs)-1; i++ {
		d, next := docs[i], docs[i+1]
		if !empty(d.body) || d.linear != next.linear {
			continue
		}
		first := next.body.FirstChild
		for c := d.body.FirstChild; c != nil; {
			following := c.NextSibling
			d.body.RemoveChild(c)
			next.body.InsertBefore(c, first)
			c = following
		}
		m.file[d.item.Path] = next.item.Path
		for to, from := range m.file {
			if from == d.item.Path {
				m.file[to] = next.item.Path
			}
		}
		edit.Items[d.item.ID] = book.ItemEdit{Remove: true}
		edit.Spine[d.item.ID] = book.SpineEdit{Remove: true}
		removed[d.item.Path] = true
		written[next.item.Path] = next.d
		merged++
	}
	docs = slices.DeleteFunc(docs, func(d *doc) bool { return removed[d.item.Path] })
	if merged > 0 {
		findings = append(findings, finding.Finding{Code: CodeMerged,
			Message: count(merged, "document") + " without readable content merged into the next one"})
	}

	// Split long documents.
	partPaths := map[string][]string{} // original path to the paths of its parts
	var manifest strings.Builder
	taken := map[string]bool{}
	for _, e := range b.Entries {
		taken[e.Name] = true
	}
	ids := map[string]bool{}
	for _, it := range b.Package.Manifest {
		ids[it.ID] = true
	}
	for _, d := range docs {
		ps, long := splitDoc(d.d)
		for _, size := range long {
			findings = append(findings, finding.Finding{Path: d.item.Path, Code: CodeTooLong,
				Message: fmt.Sprintf("%d KB without a place to split", size/1024)})
		}
		if len(ps) == 1 {
			continue
		}
		paths := []string{d.item.Path}
		var spineIDs []string
		for k := 1; k < len(ps); k++ {
			p := partPath(d.item.Path, k+1, taken)
			id := partID(d.item.ID, k+1, ids)
			paths = append(paths, p)
			spineIDs = append(spineIDs, id)
			fmt.Fprintf(&manifest, "  <item id=\"%s\" href=\"%s\" media-type=\"application/xhtml+xml\"%s/>\n  ",
				html.EscapeString(id), html.EscapeString(book.RelativeHref(b.Package.Path, p)), properties(d.item, ps[k]))
		}
		edit.Spine[d.item.ID] = book.SpineEdit{After: spineIDs}
		if props := keptProperties(d.item, ps[0]); !slices.Equal(props, d.item.Properties) {
			edit.Items[d.item.ID] = book.ItemEdit{RemoveProperties: removedProperties(d.item.Properties, props)}
		}
		// Ids of the original document now live in the part that holds them.
		idParts := map[string]string{}
		for k, p := range ps {
			for _, n := range xhtml.Elements(find(p.Root, "body")) {
				for _, key := range []string{"id", "name"} {
					if v, ok := xhtml.Attr(n, key); ok && v != "" {
						if _, seen := idParts[v]; !seen {
							idParts[v] = paths[k]
						}
					}
				}
			}
		}
		m.id[d.item.Path] = idParts
		partPaths[d.item.Path] = paths
		for k, p := range ps {
			written[paths[k]] = p
		}
	}
	if len(written) == 0 && len(removed) == 0 {
		return b, findings, partPaths, nil
	}
	edit.Manifest = manifest.String()

	// Rewrite references in every content document, the new parts included.
	for _, it := range b.Package.Manifest {
		if it.MediaType != "application/xhtml+xml" || removed[it.Path] {
			continue
		}
		if paths, ok := partPaths[it.Path]; ok {
			for _, p := range paths {
				rewriteDoc(written[p].Root, it.Path, p, m)
			}
			continue
		}
		d, ok := written[it.Path]
		if !ok {
			e, _ := b.Entry(it.Path)
			parsed, _, err := xhtml.Parse(e.Data)
			if err != nil {
				continue
			}
			d = parsed
		}
		if rewriteDoc(d.Root, it.Path, it.Path, m) {
			written[it.Path] = d
		}
	}

	// The NCX and the guide.
	for _, it := range b.Package.Manifest {
		if it.MediaType != "application/x-dtbncx+xml" {
			continue
		}
		if e, ok := b.Entry(it.Path); ok {
			e.Data = rewriteNCX(e.Data, it.Path, m)
			b = b.WithEntry(e)
		}
	}
	edit.GuideHref = func(href string) string { return rewriteHrefAt(href, b.Package.Path, b.Package.Path, m) }

	opf, ok := b.Entry(b.Package.Path)
	if !ok {
		return b, findings, nil, fmt.Errorf("package document %s missing", b.Package.Path)
	}
	data, err := book.EditPackage(opf.Data, edit)
	if err != nil {
		return b, findings, nil, fmt.Errorf("edit package document: %w", err)
	}
	pkg, err := book.ParsePackage(opf.Name, data)
	if err != nil {
		return b, findings, nil, fmt.Errorf("edited package document: %w", err)
	}
	opf.Data = data
	b = b.WithEntry(opf)
	b.Package = pkg
	b.Entries = slices.DeleteFunc(slices.Clone(b.Entries), func(e book.Entry) bool { return removed[e.Name] })
	for _, p := range sortedKeys(written) {
		modified := opf.Modified
		if e, ok := b.Entry(p); ok {
			modified = e.Modified
		}
		b = b.WithEntry(book.Entry{Name: p, Data: xhtml.Write(written[p]), Modified: modified})
	}
	return b, findings, partPaths, nil
}

// empty reports whether a body has neither text nor content such as an image.
func empty(body *nethtml.Node) bool {
	if strings.TrimSpace(xhtml.TextContent(body)) != "" {
		return false
	}
	return !slices.ContainsFunc(xhtml.Elements(body), func(e *nethtml.Node) bool {
		local := e.Data[strings.LastIndex(e.Data, ":")+1:] // svg:image counts as image
		return slices.Contains(content, local)
	})
}

// partPath names part k of the document at p: chapter.xhtml becomes chapter-tp2.xhtml.
// partSuffix is the suffix of a part made by an earlier pass or run.
var partSuffix = regexp.MustCompile(`-tp\d+$`)

// partPath names part k of the document at p, or the next free number after k. A part that is
// split again numbers on from the name of its document.
func partPath(p string, k int, taken map[string]bool) string {
	ext := path.Ext(p)
	stem := partSuffix.ReplaceAllString(strings.TrimSuffix(p, ext), "")
	for ; ; k++ {
		if name := fmt.Sprintf("%s-tp%d%s", stem, k, ext); !taken[name] {
			taken[name] = true
			return name
		}
	}
}

// partID names part k like partPath.
func partID(id string, k int, ids map[string]bool) string {
	stem := partSuffix.ReplaceAllString(id, "")
	for ; ; k++ {
		if n := fmt.Sprintf("%s-tp%d", stem, k); !ids[n] {
			ids[n] = true
			return n
		}
	}
}

// contentProperties are manifest properties that depend on what a document contains.
var contentProperties = map[string]string{"svg": "svg", "mathml": "math", "scripted": "script"}

// keptProperties returns the properties of item that still apply to the first part.
func keptProperties(item book.Item, d xhtml.Document) []string {
	return slices.DeleteFunc(slices.Clone(item.Properties), func(p string) bool {
		el, ok := contentProperties[p]
		return ok && !has(d.Root, el)
	})
}

func removedProperties(all, kept []string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(p string) bool { return slices.Contains(kept, p) })
}

// properties returns the properties attribute for a later part: only content properties apply.
func properties(item book.Item, d xhtml.Document) string {
	var out []string
	for _, p := range item.Properties {
		if el, ok := contentProperties[p]; ok && has(d.Root, el) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return ` properties="` + strings.Join(out, " ") + `"`
}

func has(root *nethtml.Node, element string) bool {
	return slices.ContainsFunc(xhtml.Elements(root), func(e *nethtml.Node) bool { return e.Data == element })
}

// splitDoc cuts doc into parts, and each part again until no part would be cut. Cuts are chosen
// from estimated sizes, so only the real size of a part shows whether it still needs one. A
// second run over the parts therefore finds nothing to do. It also returns the sizes of parts over
// naturalUpTo that have no place to split.
func splitDoc(doc xhtml.Document) ([]xhtml.Document, []int) {
	body := find(doc.Root, "body")
	size := len(xhtml.Write(doc))
	if body == nil || size <= splitAbove {
		return []xhtml.Document{doc}, nil
	}
	t := number(body)
	t.scale(size)
	cutAt := cuts(t, candidates(body))
	if len(cutAt) == 0 {
		// Up to naturalUpTo a document may stay whole when it has no heading or scene break.
		if size > naturalUpTo {
			return []xhtml.Document{doc}, []int{size}
		}
		return []xhtml.Document{doc}, nil
	}
	var out []xhtml.Document
	var long []int
	for _, p := range parts(doc, body, t, cutAt) {
		sub, l := splitDoc(p)
		out = append(out, sub...)
		long = append(long, l...)
	}
	return out, long
}

func find(n *nethtml.Node, name string) *nethtml.Node {
	for _, e := range xhtml.Elements(n) {
		if e.Data == name {
			return e
		}
	}
	return nil
}

// rewriteDoc rewrites the links of a document. orig is the path the document had before the
// split, at is its path now. It reports whether anything changed.
func rewriteDoc(root *nethtml.Node, orig, at string, m moves) bool {
	changed := false
	for _, e := range xhtml.Elements(root) {
		for _, key := range []string{"href", "xlink:href"} {
			v, ok := xhtml.Attr(e, key)
			if !ok || v == "" || e.Data == "link" {
				continue
			}
			if nv := rewriteHrefAt(v, orig, at, m); nv != v {
				xhtml.SetAttr(e, key, nv)
				changed = true
			}
		}
	}
	return changed
}

// rewriteHrefAt rewrites href, written in a file that was at orig and is at at now.
func rewriteHrefAt(href, orig, at string, m moves) string {
	if book.IsAbsoluteURL(href) {
		return href
	}
	file, frag, _ := strings.Cut(href, "#")
	target := orig
	if file != "" {
		target = book.ResolveHref(orig, file)
	}
	to := m.target(target, frag)
	if to == target && (file != "" || to == at) {
		return href
	}
	suffix := ""
	if frag != "" {
		suffix = "#" + frag
	}
	if to == at {
		if suffix == "" {
			return book.RelativeHref(at, to)
		}
		return suffix
	}
	return book.RelativeHref(at, to) + suffix
}

var ncxSrc = regexp.MustCompile(`(\ssrc\s*=\s*)("[^"]*"|'[^']*')`)

// rewriteNCX rewrites the src attributes of an NCX at p.
func rewriteNCX(data []byte, p string, m moves) []byte {
	return ncxSrc.ReplaceAllFunc(data, func(match []byte) []byte {
		sub := ncxSrc.FindSubmatch(match)
		q := sub[2][0]
		v := html.UnescapeString(string(sub[2][1 : len(sub[2])-1]))
		nv := rewriteHrefAt(v, p, p, m)
		if nv == v {
			return match
		}
		return []byte(string(sub[1]) + string(q) + html.EscapeString(nv) + string(q))
	})
}

// count writes n with the noun in singular or plural.
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func sortedKeys(m map[string]xhtml.Document) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
