# tilepress

tilepress optimizes EPUB files for the CrossInk firmware on a BOOX Tiles.
It strips publisher styling, fonts and decorations, and pre-dithers images for 4 grey levels.

## Use

    go build -o tilepress ./cmd/tilepress
    tilepress optimize -o out/ books/
    tilepress check out/

`optimize` writes an optimized copy of every EPUB below a path.
Without `-o`, it replaces each book in place.
`check` reports what CrossInk would drop or render badly.
`tilepress COMMAND --help` lists the flags.

## Documents

- The design is in `docs/specs/archive/2026-12-04_tilepress-cli/SPEC.md`.
- The firmware limits it works around are in `docs/crossink-firmware.md`.
- Known open items are in `docs/technical-debt/`.
