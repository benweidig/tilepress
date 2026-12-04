#!/bin/sh
# Runs W3C epubcheck on EPUB files. The first run fetches it from Maven Central into lib/.
# Usage: tools/epubcheck/run.sh BOOK.epub...
set -eu

here=$(cd "$(dirname "$0")" && pwd)
if [ ! -d "$here/lib" ]; then
  mvn -q -f "$here/pom.xml" dependency:copy-dependencies -DoutputDirectory="$here/lib"
fi
status=0
for book in "$@"; do
  echo "== $book"
  java -cp "$here/lib/*" com.adobe.epubcheck.tool.Checker "$book" || status=1
done
exit $status
