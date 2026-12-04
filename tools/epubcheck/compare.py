"""Compare two epubcheck logs written by run.sh: the source books and their optimized copies.

Usage: python3 tools/epubcheck/compare.py SOURCE.log OUTPUT.log [SOURCE-PREFIX OUTPUT-PREFIX]

Books are matched by their path below the prefixes, test-books/ and test-books-out/ by default.
Messages are grouped by code and text, without file names and positions, because splitting
renames files. For each book the script prints the error count before and after, and every error
group that the optimized book has more often than its source. The exit code is 1 when any book
has such a group, or when a book is missing from a log or has no epubcheck summary there, as
after a crash.

An error that splitting copies into several parts counts as added here. It needs a look: when its
cause is in the source, it is not new.
"""

import collections
import re
import sys


def parse(path, prefix):
    """Returns the message counts per book and the set of books with an epubcheck summary."""
    books = collections.defaultdict(collections.Counter)
    finished = set()
    book = None
    with open(path, errors="replace") as f:
        for line in f:
            if line.startswith("== "):
                book = line[3:].strip().removeprefix(prefix)
                books[book]  # a book without messages still appears
                continue
            if line.startswith("Messages: ") and book is not None:
                finished.add(book)
                continue
            m = re.match(r"^(ERROR|FATAL|WARNING)\(([A-Z_]+-?\d+)\): (.*)$", line)
            if not m or book is None:
                continue
            severity, code, text = m.groups()
            text = re.sub(r"^.*?\.epub/?[^ ]*?\(-?\d+,-?\d+\): ", "", text)
            text = text.removeprefix("Error while parsing file: ")
            text = re.sub(r'"[^"]*\.(x?html?|css|png|jpe?g|gif|svg|ncx|opf)(#[^"]*)?"', '"FILE"', text)
            text = re.sub(r"; expected .*", "", text)
            books[book][(severity, code, text[:140])] += 1
    return books, finished


def errors(counter):
    return sum(n for key, n in counter.items() if key[0] != "WARNING")


def main(argv):
    if len(argv) not in (3, 5):
        print(__doc__.strip().splitlines()[2], file=sys.stderr)
        return 2
    src_prefix, out_prefix = (argv[3], argv[4]) if len(argv) == 5 else ("test-books/", "test-books-out/")
    (source, source_done), (output, output_done) = parse(argv[1], src_prefix), parse(argv[2], out_prefix)
    added_books = incomplete = 0
    for book in sorted(set(source) | set(output)):
        missing = [name for name, done in (("source", source_done), ("output", output_done)) if book not in done]
        if missing:
            incomplete += 1
            print(f"{book}: no epubcheck summary in the {' and '.join(missing)} log")
            continue
        s, o = source[book], output[book]
        print(f"{book}: errors {errors(s)} -> {errors(o)}")
        added = {k: o[k] - s[k] for k in o if o[k] > s[k] and k[0] != "WARNING"}
        if added:
            added_books += 1
        for (_, code, text), n in sorted(added.items(), key=lambda kv: -kv[1]):
            print(f"   + {n:5d} {code} {text}")
    complete = source_done & output_done
    total_s = sum(errors(source[b]) for b in complete)
    total_o = sum(errors(output[b]) for b in complete)
    print(f"{len(set(source) | set(output))} books, errors {total_s} -> {total_o}, {added_books} with added errors, {incomplete} incomplete")
    return 1 if added_books or incomplete else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
