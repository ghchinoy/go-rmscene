# go-rmscene

[![Go Reference](https://pkg.go.dev/badge/github.com/ghchinoy/go-rmscene.svg)](https://pkg.go.dev/github.com/ghchinoy/go-rmscene)
[![Go Version](https://img.shields.io/badge/go-1.27.4+-00ADD8?logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Pure-Go, zero-dependency library and CLI for reading and writing reMarkable `.rm` v6 (CRDT scene graph) files (plus legacy v5 reading), bidirectional Markdown ↔ `.rm` conversion, typed-text and PDF highlight extraction, native image block decoding, and standalone SVG rendering. Inspired by [`ricklupton/rmscene`](https://github.com/ricklupton/rmscene), [`ricklupton/rmc`](https://github.com/ricklupton/rmc), and [`ddvk`](https://github.com/ddvk/reader), built so Go tools can process and author reMarkable notebooks without a Python runtime.

## Installation

Install the `rmscene` CLI with Homebrew (macOS / Linux):

```bash
brew install ghchinoy/tap/rmscene
```

Or install via `go install` (requires Go 1.27.4+):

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

# Export typed text and highlights as Markdown (or convert Markdown -> editable .rm v6)
rmscene markdown page.rm
rmscene from-markdown --out page.rm notes.md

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
- **Explanation:** [Understanding `.rm` v6 CRDT Scene Architecture](docs/explanation/rm-v6-architecture.md) and [Choosing Between `go-rmscene` (`rmscene`) and `remtool`](docs/explanation/rmscene-vs-remtool.md).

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

# Reproducible public corpus stress tests, benchmarks, and fuzzing (see testdata/README.md)
make fetch-corpus
make test-corpus
make bench
```

## Publishing / Releasing

Pushing a semantic version tag triggers [`.github/workflows/release.yml`](.github/workflows/release.yml), which verifies tests, cross-compiles archives for `darwin/{arm64,amd64}` and `linux/{arm64,amd64,armv7}` with `checksums.txt`, and publishes a GitHub Release:

```bash
git tag v0.3.0
git push origin v0.3.0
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

- Inspired by [`ricklupton/rmscene`](https://github.com/ricklupton/rmscene) (Copyright (c) 2023 Rick Lupton, MIT License) and [`ricklupton/rmc`](https://github.com/ricklupton/rmc), building on `.rm` format reverse-engineering by [`ddvk`](https://github.com/ddvk/reader) and `remt`, and extended with firmware 3.27+ support and bidirectional Markdown ↔ `.rm` v6 conversion. See [NOTICE](NOTICE).
- Licensed under the [MIT License](LICENSE).
