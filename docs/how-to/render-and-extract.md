# How-To: Render SVGs & Extract Text/Highlights

Task-oriented recipes for using `go-rmscene` from the command line and inside Go applications.

## Render a Transparent Overlay SVG for PDF Compositing

Pass an empty `--bg ""` flag so the rendered SVG contains only strokes and highlight rectangles with no background fill:

```bash
rmscene svg --bg "" --out overlay.svg page.rm
```

In Go:

```go
tree, err := rmscene.ReadFile("page.rm")
if err != nil {
	return err
}
return rmscene.RenderSVG(tree, outWriter, rmscene.SVGOptions{
	Background: "", // transparent
})
```

## Extract Typed Text and PDF Highlights in Go

```go
tree, err := rmscene.ReadFile("page.rm")
if err != nil {
	return err
}

if tree.RootText != nil {
	doc, err := rmscene.ParseTextDocument(tree.RootText)
	if err != nil {
		return err
	}
	for _, p := range doc.Paragraphs {
		fmt.Printf("[%d] %s\n", p.Style.Value, p.String())
	}
}

highlights, err := rmscene.ExtractHighlights(tree)
if err != nil {
	return err
}
for _, h := range highlights {
	fmt.Printf("Highlight (%d rects): %s\n", len(h.Rectangles), h.Text)
}
```

## Batch-Inspect a Directory of `.rm` Files

Use `rmscene json` with `jq` to find pages containing typed text or PDF highlights:

```bash
for f in /path/to/xochitl/*/*.rm; do
  rmscene json "$f" | jq -c --arg f "$f" 'select(.highlights > 0 or .has_typed_text) | {file: $f, highlights, typed_text_chars}'
done
```

## Iterate Over Every Stroke in Topological Order

```go
err := tree.Walk(func(item rmscene.SceneItem) error {
	line, ok := item.(*rmscene.Line)
	if !ok || line.Tool.IsEraser() {
		return nil
	}
	fmt.Printf("tool=%d color=%d points=%d\n", line.Tool, line.Color, len(line.Points))
	return nil
})
```

## Convert Markdown to an Editable `.rm` v6 Page (and Back)

`go-rmscene` supports bidirectional Markdown ↔ `.rm` conversion for headings (`#`, `##`, `###`), inline `**bold**` / `*italic*`, nested bullets, nested numbered lists, and checkboxes (`- [ ]`, `- [x]`):

```bash
# Markdown -> editable .rm v6 page
rmscene from-markdown --out agenda.rm agenda.md

# .rm v6 page -> Markdown
rmscene markdown agenda.rm
```

In Go:

```go
var rmBuf bytes.Buffer
if err := rmscene.MarkdownToRM("# Notes\n- [ ] Follow up\n", &rmBuf); err != nil {
	return err
}

tree, err := rmscene.ReadTree(bytes.NewReader(rmBuf.Bytes()))
if err != nil {
	return err
}
doc, err := rmscene.ParseTextDocument(tree.RootText)
if err != nil {
	return err
}
fmt.Print(rmscene.FormatMarkdown(doc, nil))
```

## Render Embedded Images (`0x0E`/`0x0F`) and Debug Raw v6 Blocks

For firmware 3.27+ pages with inserted images, pass `--embed-images` to inline sibling PNG assets as base64 data URIs in the SVG, or use `rmscene blocks --data` to inspect raw v6 block headers and fields:

```bash
rmscene svg --embed-images --out page.svg path/to/<page-uuid>.rm
rmscene blocks --data path/to/<page-uuid>.rm
```
