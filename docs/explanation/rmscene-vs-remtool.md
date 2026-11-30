# Choosing Between `go-rmscene` (`rmscene`) and `remtool`

`go-rmscene` and the companion [`remarkable`](https://github.com/ghchinoy/remarkable) workspace (`remtool` / `rem-bridge`) are designed to work together with a clean separation of concerns. This guide explains where each tool fits, how they relate to upstream [`ricklupton/rmscene`](https://github.com/ricklupton/rmscene) and [`ricklupton/rmc`](https://github.com/ricklupton/rmc), and when to reach for each one.

## Architectural Boundary

```mermaid
flowchart LR
    subgraph go-rmscene ["go-rmscene (Single-Page Format Layer)"]
        lib["Go Library: rmscene<br/>.rm v5/v6 parser/writer, CRDT, Text, Markdown, SVG"]
        cli["CLI: rmscene<br/>info | text | markdown | from-markdown | svg | json | blocks"]
        lib --> cli
    end
    subgraph remarkable ["remarkable (Device & Library Layer)"]
        remtool["CLI: remtool<br/>mirror | tree | stats | export | inspect | tag | classify | pack | push-notebook"]
        cache["cache/xochitl/<br/>Mirrored .metadata, .content, .rm, PNGs"]
    end
    lib --> remtool
    remtool --> cache
    cache -. "individual .rm pages" .-> cli
```

- **`go-rmscene` (`rmscene`)** is a **pure-Go, zero-dependency format library and single-page CLI**. It knows everything about the binary `.rm` v5/v6 wire format (tagged blocks, CRDT sequences, typed text, paragraph styles, glyph highlights, native `0x0E`/`0x0F` images, `.rm` v6 writing, and SVG/Markdown conversion) and nothing about SSH, tablet filesystems, `.metadata`/`.content` trees, or SQLite catalogs.
- **`remtool` (`remarkable`)** is a **device and library management CLI**. It mirrors a reMarkable tablet over SSH/rsync into a local `cache/xochitl/` directory, reconstructs the folder/document hierarchy from `.metadata` and `.content` files, maintains a local SQLite tagging/classification catalog, packages `.rmdoc`/xochitl notebooks (`remtool pack`, `remtool push-notebook`, `remtool mkdir`), and imports `github.com/ghchinoy/go-rmscene` as a Go library whenever it needs to inspect, render, or author individual `.rm` pages.

## Why One CLI (`rmscene`) Instead of a Separate `rmctl`?

In the Python ecosystem, `ricklupton/rmscene` is a parser library without a CLI, so `ricklupton/rmc` exists as a separate conversion CLI. Because `go-rmscene` already ships `cmd/rmscene`, adding a second binary (`rmctl` or `rmc`) to `go-rmscene` would duplicate build/release artifacts and create naming confusion with device-control tools like `remtool`. Instead:

- File-level conversion and inspection (`info`, `text`, `markdown`, `from-markdown`, `svg`, `json`, `blocks`) live in **`rmscene`**.
- Device mirroring, library browsing, catalog tagging, and multi-page document/notebook workflows live in **`remtool`**.

## Decision Matrix: When to Use Which Tool

| Task | Use `rmscene` (`go-rmscene`) | Use `remtool` (`remarkable`) |
| :--- | :---: | :---: |
| Mirror documents from a reMarkable tablet over SSH/rsync | | **Yes** (`remtool mirror`) |
| Browse notebook folders, counts, or library statistics | | **Yes** (`remtool tree`, `remtool stats`) |
| Tag, annotate, or classify notebooks in a local SQLite catalog | | **Yes** (`remtool tag`, `remtool note`, `remtool classify`) |
| Inspect a multi-page notebook by title or document UUID | | **Yes** (`remtool inspect`) |
| Inspect a single `.rm` file's version, strokes, images, or highlights | **Yes** (`rmscene info`, `rmscene json`) | |
| Dump raw `.rm` v6 blocks to debug new firmware fields | **Yes** (`rmscene blocks [--data]`) | |
| Export a `.rm` page's typed text and highlights to plain text or Markdown | **Yes** (`rmscene text`, `rmscene markdown`) | |
| Convert Markdown into an editable `.rm` v6 typed-text page | **Yes** (`rmscene from-markdown`) | |
| Package `.rm` pages into a `.rmdoc` / xochitl notebook and push to tablet | | **Yes** (`remtool pack`, `remtool push-notebook`) |
| Render a `.rm` page (strokes, highlights, embedded images) to standalone SVG | **Yes** (`rmscene svg`) | |
| Embed `.rm` parsing/writing/rendering inside another Go program | **Yes** (`import "github.com/ghchinoy/go-rmscene"`) | |

## Common Composition Workflows

### 1. Mirror on the Tablet, Debug a Specific Page with `rmscene`

```bash
# Sync the tablet read-only into ../remarkable/cache/xochitl/
remtool mirror

# Inspect raw v6 blocks on a single firmware 3.29+ page
rmscene blocks --data ../remarkable/cache/xochitl/<doc-uuid>/<page-uuid>.rm

# Export typed text & highlights as Markdown
rmscene markdown ../remarkable/cache/xochitl/<doc-uuid>/<page-uuid>.rm

# Render to standalone SVG (embedding any sibling 0x0E/0x0F PNG images)
rmscene svg --embed-images --out page.svg ../remarkable/cache/xochitl/<doc-uuid>/<page-uuid>.rm
```

### 2. Corpus Regression Testing Against Your Mirrored Library

`go-rmscene` includes an opt-in corpus test (`corpus_test.go`) that sweeps every `.rm` file in a local `remtool mirror` directory without committing any private notebook data to `go-rmscene`:

```bash
RMS_CORPUS_DIR=../remarkable/cache/xochitl go test -v -run TestCorpus .
```
