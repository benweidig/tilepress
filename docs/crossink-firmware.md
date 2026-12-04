# What the CrossInk firmware does with an EPUB

tilepress exists to work around these limits.
Every fact below was read from the CrossInk source in `/workspace/crossink`.
Paths are relative to that checkout.
Recheck them when the firmware is updated.

## Device: BOOX Picco

- The CrossInk build target is `picco` (`platformio.ini`, `FREEINK_DEVICE_PICCO`).
- The panel is 3.97", 800x480 portrait, about 235 PPI.
  Source: `freeink-sdk/libs/hardware/BoardConfig/include/BoardConfig.h`, board `Picco`.
- The controller is an SSD1677 or SSD2677.
- Images are shown with 4 grey levels, at most 2 bits per pixel.
- The build has scalable fonts, PSRAM and touch.

## XHTML

- The parser is expat, a strict XML parser.
  A syntax error ends the chapter at that point (`ChapterHtmlSlimParser.cpp`).
- `head`, `style`, `script`, `title`, `rp` and `rt` are skipped (`SKIP_TAGS`).
- Block tags are `p`, `li`, `div`, `br`, `blockquote`, `ul`, `ol`, `figure`, `fieldset`, `hgroup` and `h1`-`h6` (`BLOCK_TAGS`, `HEADER_TAGS`).
- `section`, `article`, `aside`, `header`, `footer`, `nav`, `dl`, `dt`, `dd` and `pre` are not blocks.
- `b`, `strong`, `i`, `em`, `u`, `ins`, `s`, `strike`, `del`, `sup` and `sub` are honoured.
- `small` and `big` have no handling.
- `hr` renders as a section break.
- `<aside epub:type="footnote">` renders inline in the running text.
- Text inside inline `<svg>` and MathML appears as plain text.
- Named HTML entities are expanded from a built-in table. Unknown ones stay literal.
- The inline style stack holds 64 levels, the block style stack 16.
- A chapter holds at most 1024 anchors.

## CSS

- Every CSS file in the manifest applies to every chapter. `<link>` per chapter is irrelevant.
- `<style>` blocks are ignored.
- Inline `style=` is honoured and applied last.
- Rules inside `@media` and `@supports` are lost. Only `@font-face` is read among at-rules.
- Selectors containing `+`, `~`, `[` or `:` are dropped, except `::first-letter`.
- Limits: 1500 rules, 100 complex rules, 128 KiB per file (512 KiB with PSRAM) (`CssParser.h`).
- Not parsed: `line-height`, `letter-spacing`, `word-spacing`, `text-transform`, `color`, `max-width`, `position`.
- Horizontal margin and padding are capped at 2em per side (`BlockStyle.h`).
- Font sizes accept em, rem, %, px, pt and keywords. Unitless values are ignored.
- The device setting "Embedded Style" off ignores all publisher CSS (`Section.cpp`).
- Light mode keeps CSS but drops publisher spacing, font sizes and decorations.

## Device settings that overlap with publisher CSS

`src/CrossPointSettings.h` holds reader settings that the device applies itself:

- paragraph alignment, extra paragraph spacing and forced paragraph indents
- line height, word spacing and character spacing
- screen margins, horizontal and vertical, 5 to 150 px

## Fonts

- Embedded fonts load only as TTF or OTF.
  WOFF, WOFF2, SVG fonts and `data:` URLs are skipped.
- One file may be 2 MiB, a book 4 MiB in total, with at most 32 faces.
- Only Adobe font obfuscation is handled (`AdobeFontObfuscation.cpp`).
  IDPF-obfuscated fonts fail to load.
- The default "Publisher fonts" setting ignores the body font.

## Language and hyphenation

- Hyphenation uses `dc:language` for the whole book (`Section.cpp`).
  `xml:lang` and `lang` are ignored.
- English patterns are built in. Other languages need a pack on the SD card.
- Soft hyphens (`&shy;`) override pattern breaks.

## Images

- Only `.jpg`, `.jpeg`, `.png` and `.gif` decode. The format is chosen by file extension.
- SVG images are skipped. Other formats show `[Image: alt]`.
- Progressive JPEG decodes at 1/8 resolution and is upscaled.
- 16-bit PNG and interlaced PNG or GIF fail and draw an empty rectangle.
- Transparency is blended onto white. Colour becomes luma (77/150/29).
- Maximum source size is 2048x3072. RGBA PNGs wider than 2047 px fail.
- Shrinking uses nearest-neighbour sampling after JPEG DCT scaling.
- No contrast or gamma correction is applied to inline images.
- Inline images use a 4x4 Bayer dither with an offset of up to ±40 (`DitherUtils.h`).
  Levels: below 64 is 0, below 128 is 1, below 192 is 2, else 3.
- Covers are prescaled with area averaging and dithered with Atkinson (`JpegToBmpConverter.cpp`).
- Without CSS, an image keeps its natural size and is only shrunk to fit. It is never enlarged.
- The reader viewport is the screen minus panel insets, screen margins, status bar and footer (`EpubReaderActivity.cpp`, viewport layout).

## Pre-dithered images: PXC2 sidecars

The format is specified in `docs/file-formats.md`, section "Optimizer image transport".

- `META-INF/crossink/optimizer-v1.json` lists the images.
- `META-INF/crossink/optimizer-images-v1.idx` is the COIX index.
- `META-INF/crossink/pxc/*.pxc2` holds the pixels, four 2-bit pixels per byte.
- All three must be stored uncompressed in the ZIP.
- Limits: sides 1-1024 px, at most 128 KiB raw pixels, at most 256 images per book.
- A sidecar is used only in grey mode.
- A sidecar is used only when its size equals the laid-out size exactly (`Epub::seedOptimizerImageCache`).
  Otherwise the original image is decoded and Bayer-dithered.
  The sentence "Firmware can resize that sidecar" in `docs/file-formats.md` does not match the code.
- The browser implementation is `web/pages/files.js`, functions `buildCrossInkPxc` and `buildCrossInkPxcSidecars`.

## Cover, TOC and metadata

- Cover lookup: `meta name="cover"` with an `image/*` item, then `properties="cover-image"`, then the first image of the guide's cover page.
- The EPUB3 nav document is preferred over the NCX.
- Metadata read: `dc:title`, `dc:creator`, `dc:identifier`, `dc:language`, `dc:subject`, `calibre:series`, `calibre:series_index`, `belongs-to-collection`.

## Speed

- A chapter file is unzipped to SD and laid out before its first page shows.
- An "Indexing" popup appears for chapters of 10 KB or more.
- Each complex CSS rule is checked against every element and its ancestors.
- CrossInk's web optimizer splits chapters at 32 KB, up to 48 KB to reach a natural break (`files.js`, `SECTION_SPLIT_*`).
