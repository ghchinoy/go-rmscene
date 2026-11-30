# Getting Started with `go-rmscene`

In this tutorial, you will build the `rmscene` CLI from source, inspect a reMarkable `.rm` page file, and render its handwritten strokes to a standalone SVG you can open in any browser.

## Prerequisites

- **Go 1.27.4** or newer (`go version`)
- A `.rm` file from a reMarkable tablet (either version 6 from firmware 3.x or legacy version 5)

## Step 1: Clone and Build

```bash
git clone https://github.com/ghchinoy/go-rmscene.git
cd go-rmscene
go build -o bin/rmscene ./cmd/rmscene
```

Verify the binary runs:

```bash
./bin/rmscene --help
```

## Step 2: Inspect a Page File

Run `rmscene info` against a `.rm` file:

```bash
./bin/rmscene info path/to/page.rm
```

You will see the detected `.rm` format version (`v5` or `v6`), layer count, stroke count, total sampled stylus points, PDF highlight count, and typed text length:

```text
File:       path/to/page.rm
Format:     .rm v6
Layers:     1
Strokes:    183 (8351 points)
Highlights: 0
Typed text: false (0 chars)
```

## Step 3: Render the Page to SVG

Export the page's visible layers and strokes as an SVG with a white paper background:

```bash
./bin/rmscene svg --bg "#ffffff" --out page.svg path/to/page.rm
```

Open `page.svg` in your browser or image viewer to see the rendered handwriting.

## Step 4: Convert Markdown to `.rm` (and Back)

Generate an editable `.rm` v6 typed-text page from Markdown, then export it back to verify the round-trip:

```bash
printf '# Weekly Agenda\n- [ ] Review design doc\n- [x] Ship release\n' \
  | ./bin/rmscene from-markdown --out agenda.rm
./bin/rmscene markdown agenda.rm
```

## Next Steps

- See [Rendering SVGs & Extracting Text/Highlights](../how-to/render-and-extract.md) for Go library recipes, Markdown workflows, and batch scripts.
- See [CLI & Go API Reference](../reference/api-and-cli.md) for all exported structs and functions.
- See [Choosing Between `go-rmscene` and `remtool`](../explanation/rmscene-vs-remtool.md) to understand how `rmscene` composes with full-library device tools.
