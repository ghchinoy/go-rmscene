# CLI & Go API Reference

## CLI Reference (`cmd/rmscene`)

```text
rmscene <command> [flags] <file.rm>
```

| Command | Flags | Output |
| :--- | :--- | :--- |
| `info` | *(none)* | Human-readable summary (format version, layers, strokes, points, highlights, images, typed text, unreadable block count) |
| `text` | *(none)* | Plain typed text from `RootTextBlock` followed by `[highlight] ...` lines for each `GlyphRange` |
| `markdown` (`md`) | *(none)* | Structured Markdown with headings, inline bold/italic, bullets, nested numbered lists, checkboxes, and `## Highlights` |
| `from-markdown` (`from-md`) | `--out` (default stdout) | Converts Markdown (stdin or file) into an editable `.rm` v6 typed-text file |
| `svg` | `--bg` (default `#ffffff`), `--out` (default stdout), `--images-dir`, `--embed-images` | Standalone SVG document (strokes, highlights, and `<image>` placements) |
| `json` | *(none)* | Indented JSON serialization of `rmscene.Summary` |
| `blocks` | `--data` | Lists raw `.rm` v6 top-level block types (and decoded fields with `--data`) |
| `version` | *(or `--version`)* | Build version, commit SHA, build date, and `GOOS/GOARCH` |

## Go Package Reference (`github.com/ghchinoy/go-rmscene`)

### Entry Points

- `ReadFile(path string) (*SceneTree, error)` — Reads a `.rm` file from disk, auto-detecting version 5 or version 6.
- `ReadTree(r io.ReadSeeker) (*SceneTree, error)` — Reads a `.rm` v5 or v6 stream into an assembled `SceneTree`.
- `ReadBlocks(r io.ReadSeeker) ([]Block, error)` — Reads raw top-level v6 blocks without building a tree.
- `BuildTree(tree *SceneTree, blocks []Block) error` — Populates a `SceneTree` from decoded blocks.
- `RenderSVG(tree *SceneTree, w io.Writer, opts SVGOptions) error` — Renders visible layers, highlights, and strokes to SVG.
- `ParseTextDocument(text *Text) (*TextDocument, error)` — Expands CRDT text spans into styled `Paragraph`s.
- `ExtractText(text *Text) (string, error)` — Returns plain text joined by newlines.
- `ExtractHighlights(tree *SceneTree) ([]*GlyphRange, error)` — Returns all `GlyphRange` items in topological order.
- `FormatMarkdown(doc *TextDocument, highlights []*GlyphRange) string` — Formats typed paragraphs (headings, nested lists, checkboxes, inline bold/italic) and highlights as Markdown.
- `ParseMarkdown(md string) *TextDocument` — Parses Markdown (H1–H3, inline bold/italic, nested bullets/numbered lists, checkboxes) into a `TextDocument`.
- `BuildTextBlocks(doc *TextDocument, authorUUID string) []Block` — Builds a valid `.rm` v6 block sequence for an editable typed-text page.
- `WriteBlocks(w io.Writer, blocks []Block) error` — Serializes `.rm` v6 blocks (strokes `0x05`, highlights `0x03`, tombstones `0x06`/`0x08`, native images `0x0E`/`0x0F`, text, metadata, and `UnreadableBlock` versions).
- `AllocateAuthorID(blocks []Block, authorUUID string) (uint8, []Block, error)` — Idempotently allocates a non-colliding `uint8` author ID in `AuthorIDsBlock`.
- `UpsertLayer(existingBlocks []Block, authorUUID, label string, items []LayerItem) ([]Block, error)` — Creates or replaces a named toggleable `Group` layer under `RootID` containing `LineLayerItem` strokes and/or `ImageLayerItem` (`0x0E`/`0x0F`) positioned PNG cards while preserving all other layers, `SceneInfo.CurrentLayer`, user images, and `UnreadableBlock`s.
- `RemoveLayer(existingBlocks []Block, label string) ([]Block, error)` — Removes a named layer and its exclusively owned items/image assets.
- `MarkdownToRM(md string, w io.Writer) error` — Convenience helper combining `ParseMarkdown`, `BuildTextBlocks`, and `WriteBlocks`.

### Supported `.rm` v6 Block Types

| Block ID | Go Type | Purpose |
| :--- | :--- | :--- |
| `0x00` | `*MigrationInfoBlock` | Migration metadata (`MigrationID`, `IsDevice`) |
| `0x01` | `*SceneTreeBlock` | Registers a `Group` node in the scene tree |
| `0x02` | `*TreeNodeBlock` | Sets `Label`, `Visible`, and text-anchor properties on a `Group` |
| `0x03` | `*SceneGlyphItemBlock` | PDF/EPUB text highlight (`*GlyphRange`) |
| `0x04` | `*SceneGroupItemBlock` | Places a child `Group` inside a parent `Group`'s CRDT sequence |
| `0x05` | `*SceneLineItemBlock` | Handwritten stroke (`*Line`, point v1 and v2) |
| `0x06` | `*SceneTextItemBlock` | Text item placeholder |
| `0x07` | `*RootTextBlock` | Typed text CRDT sequence, paragraph styles/fields, and bounding box |
| `0x08` | `*SceneTombstoneItemBlock` | Deleted sequence item tombstone |
| `0x09` | `*AuthorIDsBlock` | Maps uint16 author IDs to little-endian UUIDs |
| `0x0A` | `*PageInfoBlock` | Page load/merge/text counters |
| `0x0D` | `*SceneInfoBlock` | Active layer, visibility flags, `PaperSize`, and firmware 3.27+ `Viewport`/`PaperSizeRaw`/`PaperSizeLWW`/`UnknownByte9` |
| `0x0E` | `*SceneImageInfoBlock` | Declares native image assets (UUID → PNG filename & flags) |
| `0x0F` | `*SceneImageItemBlock` | Places an image asset quad (`*Image`, item type `0x07`) with optional `MoveID` |
| *(other)* | `*UnreadableBlock` | Captures unknown/future blocks safely without aborting the stream |
