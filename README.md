# go-rmscene

Pure-Go, zero-dependency library and CLI for decoding reMarkable `.rm` v6 (CRDT scene graph) and legacy v5 line files, extracting typed text and PDF highlights, and rendering strokes to SVG.

Attributed Go port of Rick Lupton's [`ricklupton/rmscene`](https://github.com/ricklupton/rmscene) (MIT License). See [NOTICE](NOTICE).

## CLI Usage

```bash
go build -o bin/rmscene ./cmd/rmscene

rmscene info page.rm           # Format version, layers, stroke/text/highlight counts
rmscene text page.rm           # Extract typed text and PDF highlights
rmscene svg  page.rm > out.svg # Render strokes and highlights to SVG
rmscene json page.rm           # Dump structured JSON summary
```

## Library Usage

```go
tree, err := rmscene.ReadFile("page.rm")
if err != nil {
    log.Fatal(err)
}
var svg bytes.Buffer
_ = rmscene.RenderSVG(tree, &svg, rmscene.SVGOptions{})
```
