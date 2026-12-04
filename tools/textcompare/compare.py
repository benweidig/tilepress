"""Compare the text of source books with their optimized copies, chapter by chapter.

Usage: python3 -I tools/textcompare/compare.py SOURCE-DIR OUTPUT-DIR [--show N]

Books are matched by their path below the two folders. Output documents split by tilepress,
named like chapter-tp2.xhtml, are joined back to their source chapter in spine order. The text of
a document is its body text, with block elements and br read as word breaks.

For each chapter the script lists the words removed and added, grouped, so that expected changes
such as replaced arrows can be told from lost text. --show prints up to N groups per book, 10 by
default. The exit code is 1 when a source chapter is missing from the output.
"""

import collections
import difflib
import html.parser
import posixpath
import re
import sys
import zipfile
from pathlib import Path
from urllib.parse import unquote
from xml.etree import ElementTree

BLOCKS = {
    "address", "article", "aside", "blockquote", "br", "caption", "dd", "div", "dl", "dt", "figcaption",
    "figure", "footer", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hr", "li", "nav", "ol", "p",
    "pre", "section", "table", "td", "th", "tr", "ul",
}
SKIP = {"head", "script", "style", "title"}
PART = re.compile(r"-tp\d+(?=\.[^.]+$)")


class TextParser(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.out, self.skip = [], 0

    def handle_starttag(self, tag, attrs):
        tag = tag.split(":")[-1]
        if tag in SKIP:
            self.skip += 1
        elif tag in BLOCKS:
            self.out.append(" ")

    def handle_startendtag(self, tag, attrs):
        if tag.split(":")[-1] in BLOCKS:
            self.out.append(" ")

    def handle_endtag(self, tag):
        tag = tag.split(":")[-1]
        if tag in SKIP:
            self.skip = max(0, self.skip - 1)
        elif tag in BLOCKS:
            self.out.append(" ")

    def handle_data(self, data):
        if not self.skip:
            self.out.append(data)


def words(data):
    p = TextParser()
    p.feed(data.decode("utf-8", "replace"))
    return "".join(p.out).split()


def spine(z):
    """Returns the container paths of the spine documents in order."""
    container = ElementTree.fromstring(z.read("META-INF/container.xml"))
    opf_path = next(e.get("full-path") for e in container.iter() if e.tag.endswith("rootfile"))
    opf = ElementTree.fromstring(z.read(opf_path))
    base = posixpath.dirname(opf_path)
    items = {e.get("id"): e.get("href") for e in opf.iter() if e.tag.endswith("}item")}
    out = []
    for ref in (e for e in opf.iter() if e.tag.endswith("}itemref")):
        href = items.get(ref.get("idref"))
        if href:
            out.append(posixpath.normpath(posixpath.join(base, unquote(href.split("#")[0]))))
    return out


def chapters(path, join_parts):
    z = zipfile.ZipFile(path)
    names = set(z.namelist())
    out = collections.OrderedDict()
    for doc in spine(z):
        if doc not in names:
            continue
        key = PART.sub("", doc) if join_parts else doc
        out.setdefault(key, []).extend(words(z.read(doc)))
    return out


def compare(source, output, show):
    src, out = chapters(source, False), chapters(output, True)
    missing = [c for c in src if c not in out and src[c]]
    removed, added = collections.Counter(), collections.Counter()
    total = changed_words = 0
    for chapter, sw in src.items():
        ow = out.get(chapter, [])
        total += len(sw)
        m = difflib.SequenceMatcher(None, sw, ow, autojunk=False)
        for op, i1, i2, j1, j2 in m.get_opcodes():
            if op == "equal":
                continue
            changed_words += i2 - i1
            removed[" ".join(sw[i1:i2])[:80]] += 1 if i2 > i1 else 0
            if j2 > j1:
                added[" ".join(ow[j1:j2])[:80]] += 1
    return total, changed_words, missing, removed, added


def main(argv):
    show = 10
    if "--show" in argv:
        i = argv.index("--show")
        show = int(argv[i + 1])
        argv = argv[:i] + argv[i + 2:]
    if len(argv) != 3:
        print(__doc__.strip().splitlines()[2], file=sys.stderr)
        return 2
    src_dir, out_dir = Path(argv[1]), Path(argv[2])
    failed = False
    for source in sorted(src_dir.rglob("*.epub")):
        output = out_dir / source.relative_to(src_dir)
        if not output.exists():
            print(f"{source.relative_to(src_dir)}: no output")
            failed = True
            continue
        total, changed, missing, removed, added = compare(source, output, show)
        share = 100 * changed / total if total else 0
        print(f"{source.relative_to(src_dir)}: {total} words, {changed} removed or replaced ({share:.3f}%), {len(missing)} chapters missing")
        for c in missing:
            print(f"   missing chapter {c}")
        failed = failed or bool(missing)
        for text, n in [kv for kv in removed.most_common() if kv[0]][:show]:
            print(f"   - {n:5d} {text}")
        for text, n in added.most_common(show):
            print(f"   + {n:5d} {text}")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
