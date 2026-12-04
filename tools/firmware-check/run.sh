#!/bin/sh
# Decodes tilepress PXC2 output with CrossInk's firmware decoder, compiled in a GCC container.
# Then runs the calibration book through CrossInk's ZIP reader, index validation and decoder.
# Usage: tools/firmware-check/run.sh [CROSSINK_DIR]
# Both checkouts must lie below /workspace, which the Docker daemon mounts at the same path.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
crossink=${1:-/workspace/crossink}
out="$here/out"

rm -f "$out"/*.pxc2 "$out"/*.raw "$out"/book.epub
(cd "$here/../.." && go run ./tools/firmware-check/gen "$out")
(cd "$here/../.." && go run ./cmd/tilepress calibrate -f -o "$out/book.epub" >/dev/null)
cases=$(cd "$out" && ls *.pxc2 | sed 's/\.pxc2$//')

docker run --rm --user "$(id -u):$(id -g)" -v "$here:$here" -v "$crossink:$crossink:ro" -w "$out" gcc:14 sh -euc "
  c=$crossink; t=\$c/test/pxc_v2/stubs
  gcc -c -O1 -I\$c/lib/uzlib/src \$c/lib/uzlib/src/tinflate.c \$c/lib/uzlib/src/uzlib_checksums.c
  g++ -std=c++17 -O1 -I\$t -I\$c/lib/Epub/Epub/image -I\$c/lib/InflateReader -I\$c/lib/uzlib/src \
    $here/decode.cpp \$c/lib/Epub/Epub/image/PxcV2.cpp \$c/lib/InflateReader/InflateReader.cpp \
    tinflate.o uzlib_checksums.o -o decode
  ./decode $out $(echo $cases)
  g++ -std=c++20 -O1 -I\$t -I\$c/test/memory_policy/stubs -I\$c/lib/ZipFile -I\$c/lib/Memory \
    -I\$c/lib/Epub/Epub/image -I\$c/lib/InflateReader -I\$c/lib/uzlib/src \
    $here/book.cpp \$c/lib/ZipFile/ZipFile.cpp \$c/lib/Epub/Epub/image/PxcV2.cpp \
    \$c/lib/InflateReader/InflateReader.cpp tinflate.o uzlib_checksums.o -o book
  ./book $out/book.epub
"
