# go-rmscene

[![Go Version](https://img.shields.io/badge/go-1.27.4+-00ADD8?logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Pure-Go, zero-dependency library and CLI for decoding reMarkable `.rm` v6 (CRDT scene graph) and legacy v5 line files, extracting typed text and PDF highlights, and rendering strokes to standalone SVG. Built as an attributed MIT Go port of Rick Lupton's [`ricklupton/rmscene`](https://github.com/ricklupton/rmscene) so Go tools can process reMarkable notebooks without a Python runtime.

## Installation

Install the `rmscene` CLI (requires Go 1.27.4+):

```bash
go install github.com/ghchinoy/go-rmscene/cmd/rmscene@latest
```

Or add the library to a Go module:

```bash
go get github.com/ghchinoy/go-rmscene
```

## Quick Start

### CLI

```bash
# Inspect a page's format version, layers, strokes, highlights, and typed text
rmscene info page.rm

# Extract typed text and PDF highlights
rmscene text page.rm

# Export typed text and highlights as Markdown
rmscene markdown page.rm

# Render strokes, highlights, and embedded images to standalone SVG
rmscene svg --bg "#ffffff" --embed-images --out page.svg page.rm

# Emit a structured JSON summary or dump raw v6 blocks
rmscene json page.rm
rmscene blocks --data page.rm
```

Example `rmscene info` output:

```text
File:       page.rm
Format:     .rm v6
Layers:     1
Strokes:    183 (8351 points)
Highlights: 0
Typed text: false (0 chars)
```

### Go Library

```go
package main

import (
	"bytes"
	"fmt"
	"log"

	rmscene "github.com/ghchinoy/go-rmscene"
)

func main() {
	tree, err := rmscene.ReadFile("page.rm")
	if err != nil {
		log.Fatal(err)
	}

	summary, err := tree.Summarize()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("v%d: %d strokes (%d points)\n", summary.Version, summary.Lines, summary.Points)

	var svg bytes.Buffer
	if err := rmscene.RenderSVG(tree, &svg, rmscene.SVGOptions{Background: "#ffffff"}); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("rendered %d bytes of SVG\n", svg.Len())
}
```

## Documentation

Documentation in [`docs/`](docs/README.md) follows the [Diataxis](https://diataxis.fr/) framework:

- **Tutorial:** [Getting Started with `go-rmscene`](docs/tutorials/getting-started.md) — install, inspect a page, and render your first SVG.
- **How-To Guides:** [Rendering SVGs & Extracting Text/Highlights](docs/how-to/render-and-extract.md) — batch workflows and library recipes.
- **Reference:** [CLI & Go API Reference](docs/reference/api-and-cli.md) — subcommands, flags, exported types, and `.rm` v6 block IDs.
- **Explanation:** [Understanding `.rm` v6 CRDT Scene Architecture](docs/explanation/rm-v6-architecture.md) and [Choosing Between `go-rmscene` (`rmscene`) and `rmtool`](docs/explanation/rmscene-vs-rmtool.md).

## Local Development Setup

Prerequisites: **Go 1.27.4+** (optional: `golangci-lint` and `govulncheck`).

```bash
git clone https://github.com/ghchinoy/go-rmscene.git
cd go-rmscene

# Format, vet, test with race detector, and build
gofmt -s -w .
go vet ./...
go test -race -v ./...
go build -o bin/rmscene ./cmd/rmscene

# Optional static analysis and vulnerability checks
golangci-lint run ./...
govulncheck ./...
```

## Publishing / Releasing

Pushing a semantic version tag triggers [`.github/workflows/release.yml`](.github/workflows/release.yml), which verifies tests, cross-compiles archives for `darwin/{arm64,amd64}` and `linux/{arm64,amd64,armv7}` with `checksums.txt`, and publishes a GitHub Release:

```bash
git tag v0.1.0
git push origin v0.1.0
```

Local stamped builds use the [`Makefile`](Makefile):

```bash
make build
./bin/rmscene version
```

## Contributing

Issues and pull requests are welcome. Before opening a PR:

1. Run `gofmt -s -w .`, `go vet ./...`, `go test -race ./...`, and `golangci-lint run ./...`.
2. Add table-driven unit tests for new block decoders, CRDT edge cases, or SVG rendering changes.
3. For `.rm` v6 format additions, validate behavior against [`ricklupton/rmscene`](https://github.com/ricklupton/rmscene) on real fixture files.

## Attribution & License

- Ported from [`ricklupton/rmscene`](https://github.com/ricklupton/rmscene) (Copyright (c) 2023 Rick Lupton, MIT License), building on community format research from `ddvk` and `remt`. See [NOTICE](NOTICE).
- Licensed under the [MIT License](LICENSE).
