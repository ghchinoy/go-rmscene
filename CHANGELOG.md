# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and [Common Changelog](https://common-changelog.org/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-11-29

_Initial release._

### Added

- Pure-Go, zero-dependency `.rm` v6 CRDT scene graph parser (`stream.go`, `blocks.go`, `crdt.go`, `items.go`, `rmscene.go`) ported with attribution from Rick Lupton's `ricklupton/rmscene` (MIT), plus legacy `.rm` v5 binary support (`v5.go`).
- Typed text expansion (`ParseTextDocument`, `ExtractText`), PDF/EPUB glyph highlight extraction (`ExtractHighlights`), and pure-Go SVG renderer (`RenderSVG`) supporting both v6 centered and v5 top-left coordinates.
- Composable `rmscene` CLI (`cmd/rmscene`) with `info`, `text`, `svg`, `json`, and `version` subcommands.
- Build-time version/commit/date stamping (`internal/version`, `Makefile`), GitHub Actions CI (`.github/workflows/ci.yml`), and tag-triggered multi-platform release workflow (`.github/workflows/release.yml` for `darwin`/`linux` `arm64`/`amd64` + `linux/armv7` + `checksums.txt`).
- Diataxis documentation under `docs/` (`tutorials/`, `how-to/`, `reference/`, `explanation/`) and `NOTICE` / MIT `LICENSE` attribution.

[Unreleased]: https://github.com/ghchinoy/go-rmscene/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/ghchinoy/go-rmscene/releases/tag/v0.1.0
