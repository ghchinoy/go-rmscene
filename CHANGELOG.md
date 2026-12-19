# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and [Common Changelog](https://common-changelog.org/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed

- Corrupt length and count fields no longer make the reader allocate more memory than the input holds. `DataStream.ReadBytes` and the count-prefixed readers in `blocks.go` and `v5.go` now check declared sizes against the bytes left in the stream before allocating; previously a single corrupt byte could request several GiB and abort the process with `fatal error: out of memory`. `ReadBytes` also returns an error for a negative length instead of panicking.

## [0.4.0] - 2026-12-01

### Added

- Full `.rm` v6 block serialization in `WriteBlocks` (`writer.go`) for `SceneLineItemBlock` (`0x05`), `SceneGlyphItemBlock` (`0x03`), `SceneTextItemBlock` (`0x06`), `SceneTombstoneItemBlock` (`0x08`), `SceneImageInfoBlock` (`0x0E`), and `SceneImageItemBlock` (`0x0F`).
- Named layer upsert/replace/remove API in `layer.go`: `AllocateAuthorID`, `UpsertLayer`, `RemoveLayer`, `LineLayerItem`, `ImageLayerItem`, and `ImagePlacement` for safely merging toggleable layers (vector strokes + positioned `0x0E`/`0x0F` PNG cards) into existing `.rm` files while preserving Layer 1, PDF highlights, `SceneInfo.CurrentLayer`, user-owned images, and `UnreadableBlock`s.
- Reproducible public corpus fetch script (`scripts/fetch-corpus.sh`), throughput benchmarks (`bench_test.go`), native Go fuzz tests (`fuzz_test.go`), `doc.go`, and runnable GoDoc examples (`example_test.go`).
- Round-trip & non-destructive merge corpus test (`TestWriteBlocks_CorpusRoundTrip`) verified across 34 public fixtures (including firmware 3.28 `Image_v3.28.rm`) and 435 real firmware 3.29 v6 pages.

## [0.3.0] - 2026-11-29

### Added

- `.rm` v6 binary writer (`TaggedBlockWriter`, `WriteBlocks`) in `writer.go`, including `UnreadableBlock` version preservation (`ricklupton/rmscene` PR #58).
- Bidirectional Markdown → `.rm` v6 typed-text converter (`ParseMarkdown`, `BuildTextBlocks`, `MarkdownToRM` in `markdown.go`) supporting headings (H1–H3), inline bold/italic, nested bullets, nested numbered lists, and checkboxes.
- `rmscene from-markdown` (`from-md`) CLI subcommand for generating editable `.rm` v6 pages from Markdown files or stdin.
- Updated `README.md`, `NOTICE`, and Diataxis `docs/` (`tutorials/`, `how-to/`, `reference/`, `explanation/`) covering bidirectional Markdown workflows and attribution to `ricklupton/` and `ddvk/`.

## [0.2.0] - 2026-11-29

### Added

- Firmware 3.27+ `SceneInfoBlock` (`0x0D`) decoding for optional tags 6–9 (`Viewport`, `PaperSizeRaw`, `PaperSizeLWW`, `UnknownByte9`) and `ExtraData` propagation on decoded blocks.
- Native image block decoding for `SceneImageInfoBlock` (`0x0E`) and `SceneImageItemBlock` (`0x0F`, item type `0x07`), including `Image`/`ImageInfo` types, `BoundingRect()`, tombstone preservation, and second-pass `SceneTree.ImageFilename` lookup.
- Numbered and nested paragraph styles (`ParagraphStyleNumbered`, `ParagraphStyleNumberedNested`), `ParagraphStyleFields` (`Field2`, `Field3`, `ListLevel()`), unknown style preservation, `StyleExtraData`, and `FormatMarkdown`.
- SVG `<image>` rendering (`SVGOptions.ImagesDir`, `SVGOptions.EmbedImages`) and shader opacity handling.
- `rmscene markdown` and `rmscene blocks [--data]` CLI subcommands, plus `--images-dir` / `--embed-images` flags on `rmscene svg`.
- Opt-in real-world corpus test harness (`corpus_test.go`, gated by `RMS_CORPUS_DIR`) and Diataxis explanation guide [`docs/explanation/rmscene-vs-rmtool.md`](docs/explanation/rmscene-vs-rmtool.md).

### Fixed

- Subblock-aware boundary tracking (`subblockStack` / `BytesRemainingInCurrentRegion`) in `TaggedBlockReader` so optional fields inside subblocks cannot read past their subblock or block end into adjacent block headers.

## [0.1.0] - 2026-11-29

_Initial release._

### Added

- Pure-Go, zero-dependency `.rm` v6 CRDT scene graph parser (`stream.go`, `blocks.go`, `crdt.go`, `items.go`, `rmscene.go`) ported with attribution from Rick Lupton's `ricklupton/rmscene` (MIT), plus legacy `.rm` v5 binary support (`v5.go`).
- Typed text expansion (`ParseTextDocument`, `ExtractText`), PDF/EPUB glyph highlight extraction (`ExtractHighlights`), and pure-Go SVG renderer (`RenderSVG`) supporting both v6 centered and v5 top-left coordinates.
- Composable `rmscene` CLI (`cmd/rmscene`) with `info`, `text`, `svg`, `json`, and `version` subcommands.
- Build-time version/commit/date stamping (`internal/version`, `Makefile`), GitHub Actions CI (`.github/workflows/ci.yml`), and tag-triggered multi-platform release workflow (`.github/workflows/release.yml` for `darwin`/`linux` `arm64`/`amd64` + `linux/armv7` + `checksums.txt`).
- Diataxis documentation under `docs/` (`tutorials/`, `how-to/`, `reference/`, `explanation/`) and `NOTICE` / MIT `LICENSE` attribution.

[Unreleased]: https://github.com/ghchinoy/go-rmscene/compare/v0.4.0...HEAD
[0.4.0]: https://github.com/ghchinoy/go-rmscene/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/ghchinoy/go-rmscene/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/ghchinoy/go-rmscene/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/ghchinoy/go-rmscene/releases/tag/v0.1.0
