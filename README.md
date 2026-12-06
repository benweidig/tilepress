# tilepress

An EPUB optimizer for the [CrossInk](https://crossink.dev) firmware on a [BOOX Picco](https://shop.boox.com/products/picco).
Single static binary, no runtime dependencies.

It rewrites a book so that CrossInk opens it fast and shows it cleanly on the eInk screen:

- Publisher styling, fonts and decorations are stripped
- Images are pre-dithered
- Long chapters are split.

The device settings decide the typography, not the publisher.

## Requirements

- Go 1.27 or later, only to build it from source
- A BOOX Picco running CrossInk
- EPUB 2/3 or KEPUB books without DRM

## Installation

### macOS (Homebrew)

```sh
brew install benweidig/tap/tilepress
```

### Debian and Ubuntu

Download the `.deb` for your architecture from the [releases](https://github.com/benweidig/tilepress/releases), then:

```sh
sudo apt install ./tilepress-0.1.0_linux_amd64.deb
```

### Arch Linux

tilepress is not on the AUR.
Each release carries a `PKGBUILD` that installs its binary:

```sh
tmp="$(mktemp -d)" && cd "$tmp"
curl -fsSL https://github.com/benweidig/tilepress/releases/latest/download/PKGBUILD -O
makepkg -si
```

### Pre-built binaries

The [releases](https://github.com/benweidig/tilepress/releases) hold archives for macOS and Linux, on amd64 and arm64, with a `SHA256SUMS` file.
Unpack one and put `tilepress` anywhere on your `PATH`.

### From source

```sh
go install github.com/benweidig/tilepress/cmd/tilepress@latest
```

## Usage

```sh
tilepress optimize -o out/ books/   # optimized copies below out/
tilepress optimize books/           # replace the books in place
tilepress check out/                # what CrossInk would still drop or render badly
```

Both commands take EPUB files and folders.
Folders are walked recursively for `.epub` and `.kepub.epub` files.

`tilepress COMMAND --help` lists every flag.

### `optimize`

- **Output:**
  - `-o DIR` writes the results into `DIR`.
    A folder keeps its structure below it.
  - Without `-o`, each book is replaced in-place.
  - A result is written to a temporary file first, so an interrupted run never leaves a half-written book.

- **Existing files:**
  - By default, all of them are listed first.
    One question decides whether they are replaced or skipped.
  - `--force` replaces them, `--skip` skips them, and `--dry-run` writes nothing.
  - Books already optimized with the same version and options count as up to date.

- **Image box:**
  - Content images are scaled to fit 458x760, the Picco screen size with margins of 8 px left and right and 5 px top and bottom.
  - `--max-width` and `--max-height` change it for other margins or status bar settings.

- **Language:**
  - `--lang CODE` sets `dc:language` instead of detecting it.

- **Report:**
  - One line per book with the result, the size before and after, and the warning count.
  - `--report FILE` writes every finding.

### `check`

`check` reads books and changes nothing.
It runs the same steps as `optimize` in memory and reports, per book, what CrossInk would drop or render badly.

Each finding is marked `fixed` when `optimize` fixes it, and `open` when it stays.

The exit code is `0` when no book has a finding, `1` otherwise, and `2` for wrong usage.

`--json` writes the report as JSON.

## What `tilepress` does

### Markup

- Repairs XHTML until [`expat`](https://pkg.go.dev/modernc.org/expat/lib) accepts it, and converts UTF-16 and other encodings to UTF-8.
- Renames HTML5 elements CrossInk does not treat as blocks, such as `section` or `figcaption`.
- Removes scripts, comments and Kobo's `koboSpan` wrappers.
- Replaces MathML with its alternative text and rasterises inline SVG.

### Styling

Publisher CSS is turned into markup, then removed.

- Italic, bold, underline, strike-through, superscript and subscript become `<i>`, `<b>`, `<u>`, `<s>`, `<sup>` and `<sub>`.
- Centred and right-aligned text, small caps, small print and preformatted text keep their look through a small generated stylesheet.
- Indented blocks become quotes
- Large gaps between paragraphs become scene breaks.
- Large paragraphs used as headings become headings.
- Margins, indents and font sizes are dropped, so the reader settings apply.

### Fonts

- Removes embedded fonts and their font obfuscation.
- Replaces characters the reader fonts cannot draw, such as arrows, circled numbers, the trademark sign and emoji, with text they can draw.
- Turns ornament-only lines into rules.
- Adds DejaVu Sans Mono for books with code/monospace requirments.

### Images

- Converts WebP, BMP, GIF, 16-bit and interlaced PNG, and SVG.
- Scales each image to the image box and maps it to the 4 grey levels: line art sharp, photos with Floyd-Steinberg dithering.
- Writes a PXC2 sidecar per image with the pre-dithered pixels, which CrossInk shows as they are, and a greyscale JPEG or PNG as the fallback.
- Removes blank and unused images, turns decorative ones into rules, and replaces drop-cap images with their letter.
- Declares the cover the way CrossInk looks it up, and converts it to a greyscale JPEG.

### Chapters and metadata

- Splits chapters over 32 KB at a heading or a scene break, and keeps links, the table of contents and the page list pointing at the right part.
- Detects the language from the text and sets `dc:language` when it is missing or unreadable, so hyphenation works.
- Turns creators that are not authors, such as translators, into contributors.
- Refuses books with DRM.

The firmware limits behind these steps are in [docs/crossink-firmware.md](docs/crossink-firmware.md).

## Building

```sh
go build ./...
go test ./...
```

The [justfile](justfile) holds the usual tasks: `just build`, `just verify` runs every check CI runs, and `just` lists the rest.

A release is `just release 0.2.0` on a clean `main` that is pushed.
[CHANGELOG.md](CHANGELOG.md) needs a section for the version first.
`just release` checks and tags, and pushes the tag after asking.
The release workflow then builds the archives, Debian packages, Homebrew formula and `PKGBUILD`.
It publishes them with the changelog section as the release notes.

`tools/` holds checks that need more than Go:

- `tools/epubcheck/run.sh` runs epubcheck on books, and `compare.py` compares the logs of the source books and their optimized copies.
- `tools/textcompare/compare.py` compares the text of a book and its optimized copy, chapter by chapter.
- `tools/firmware-check/run.sh` decodes tilepress output with CrossInk's own ZIP reader and PXC2 decoder, in a Docker container.

## AI Disclosure

This project was built with the help of Claude.

## License

[Apache License 2.0](LICENSE), see also [NOTICE](NOTICE).

DejaVu Sans Mono is distributed under its own [license](internal/fonts/mono/LICENSE).
BOOX is a trademark of Onyx International. This project is not affiliated with or endorsed by Onyx International or the CrossInk project.
