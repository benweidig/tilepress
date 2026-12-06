# Changelog

All notable changes to tilepress are listed here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/).

## [0.1.1] - 2026-12-06

### Added

- The trademark sign ™ is replaced with `(TM)`.
  The reader fonts draw © and ®, but not ™.

### Changed

- SVG images and inline SVGs render closer to the SVG specification, after an update of oksvg and rasterx:
  - A stroke without `stroke-width` is 1 unit wide, and the default miter limit is 4.
  - A stroke under a non-uniform transform scales per axis.
  - Repeated arc commands in a path are parsed correctly, so shapes like a ring keep their hole.
  - A recursive `<use>` reference is rejected instead of crashing.

### Fixed

- The documentation and package descriptions name the BOOX Picco.

## [0.1.0] - 2026-12-04

First release.

[0.1.1]: https://github.com/benweidig/tilepress/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/benweidig/tilepress/releases/tag/v0.1.0
