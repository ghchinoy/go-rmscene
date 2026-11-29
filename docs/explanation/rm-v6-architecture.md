# Understanding `.rm` v6 CRDT Scene Architecture

This document explains how reMarkable's `.rm` v6 format works and the design choices behind `go-rmscene`.

## Why `.rm` v6 Uses Tagged Blocks & CRDTs

Legacy reMarkable `.rm` v5 files stored a flat list of layers, strokes, and points. Starting with reMarkable OS 3.x, the format shifted to **v6**, which models a page as a **Conflict-free Replicated Data Type (CRDT)** scene graph so edits from multiple devices (tablet, desktop app, Type Folio) can merge deterministically without clobbering each other.

Each v6 file starts with a 43-byte ASCII header (`reMarkable .lines file, version=6          `) followed by a stream of length-prefixed top-level blocks:

- **Tagged fields:** Every field begins with a LEB128 varuint encoding `(index << 4) | tagType`, where `tagType` is `0x1` (1 byte), `0x4` (4 bytes), `0x8` (8 bytes), `0xC` (4-byte length-prefixed subblock), or `0xF` (CRDT ID).
- **Forward compatibility:** Because every block and subblock declares its exact byte length, unknown trailing fields or future block types are skipped cleanly into `ExtraData` / `UnreadableBlock` instead of failing to parse.
- **LWW values:** Mutable properties like layer labels and visibility are wrapped in `LwwValue[T]` carrying a `CrdtID` timestamp.

## Deterministic Ordering via Kahn's Topological Sort

Children of a `Group` (and characters in a `RootTextBlock`) are stored as `CrdtSequenceItem` nodes referencing `LeftID` and `RightID` neighbors rather than array indices. `go-rmscene` reconstructs display order using Kahn's topological sort with a min-heap tie-breaker matching `ricklupton/rmscene`:

- Sentinel nodes `__start` and `__end` anchor boundary items (`CrdtID(0, 0)` or references to pruned IDs).
- When two concurrent inserts become ready simultaneously, higher `Part1` (author ID) sorts first, then lower `Part2`.

## Coordinate Systems: v6 vs. v5

- **`.rm` v5:** Origin `(0, 0)` is at the **top-left** of the `1404 × 1872` canvas (`x ∈ [0, 1404]`).
- **`.rm` v6:** Origin `(0, 0)` is at the **top-center** of the canvas (`x ∈ [-702, +702]`, `y ≥ 0`), and `y` can grow beyond `1872` on infinite-scroll pages.

`RenderSVG` automatically shifts v6 coordinates by `+width/2` and expands the SVG `viewBox` height when strokes extend past the default page height.

## Attribution

`go-rmscene` is inspired by Rick Lupton's MIT-licensed [`ricklupton/rmscene`](https://github.com/ricklupton/rmscene) and [`ricklupton/rmc`](https://github.com/ricklupton/rmc) Python projects, builds on community reverse-engineering by [`ddvk`](https://github.com/ddvk/reader) and `remt`, and extends them with a pure-Go v6 binary writer and bidirectional Markdown ↔ `.rm` conversion.
