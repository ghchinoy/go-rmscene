# CLI & Go API Reference

## CLI Reference (`cmd/rmscene`)

```text
rmscene <command> [flags] <file.rm>
```

| Command | Flags | Output |
| :--- | :--- | :--- |
| `info` | *(none)* | Human-readable summary (format version, layers, strokes, points, highlights, typed text, unreadable block count) |
| `text` | *(none)* | Plain typed text from `RootTextBlock` followed by `[highlight] ...` lines for each `GlyphRange` |
| `svg` | `--bg` (default `#ffffff`), `--out` (default stdout) | Standalone SVG document |
| `json` | *(none)* | Indented JSON serialization of `rmscene.Summary` |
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
| `0x07` | `*RootTextBlock` | Typed text CRDT sequence, paragraph styles, and bounding box |
| `0x08` | `*SceneTombstoneItemBlock` | Deleted sequence item tombstone |
| `0x09` | `*AuthorIDsBlock` | Maps uint16 author IDs to little-endian UUIDs |
| `0x0A` | `*PageInfoBlock` | Page load/merge/text counters |
| `0x0D` | `*SceneInfoBlock` | Active layer, visibility flags, and optional `PaperSize` |
| *(other)* | `*UnreadableBlock` | Captures unknown/future blocks safely without aborting the stream |
