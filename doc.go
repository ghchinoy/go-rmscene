// Package rmscene is a pure-Go, zero-dependency library for reading and writing
// reMarkable .rm v6 (CRDT scene graph) files, reading legacy .rm v5 files,
// performing bidirectional Markdown <-> .rm conversion, extracting typed text
// and PDF highlights, decoding native 0x0E/0x0F image blocks, and rendering
// pages to standalone SVG.
//
// Inspired by Rick Lupton's rmscene (https://github.com/ricklupton/rmscene) and
// rmc (https://github.com/ricklupton/rmc), building on format reverse-engineering
// by ddvk (https://github.com/ddvk/reader) and remt.
//
// # Reading .rm Files
//
// Use [ReadFile] or [ReadTree] to parse a .rm v5 or v6 file into a [SceneTree]:
//
//	tree, err := rmscene.ReadFile("page.rm")
//	if err != nil {
//		log.Fatal(err)
//	}
//	summary, err := tree.Summarize()
//
// For low-level inspection of raw v6 tagged blocks without building a scene
// graph, use [ReadBlocks]. Unknown or malformed blocks are preserved as
// [*UnreadableBlock] rather than aborting the stream.
//
// # Rendering SVG & Extracting Text
//
// [RenderSVG] renders visible layers, strokes (including v6 explicit RGBA colors
// and shader opacity), PDF highlight rectangles, and optional 0x0E/0x0F image
// placements into standalone SVG. [ParseTextDocument], [ExtractText],
// [ExtractHighlights], and [FormatMarkdown] extract typed text and highlights.
//
// # Writing .rm v6 Files, Layer Merge & Markdown Conversion
//
// [WriteBlocks] serializes all supported v6 blocks (including strokes, PDF
// highlights, 0x0E/0x0F native images, firmware 3.27+ SceneInfo, and
// [UnreadableBlock] version headers). [AllocateAuthorID], [UpsertLayer], and
// [RemoveLayer] safely merge or replace a named toggleable layer (strokes and
// positioned 0x0E/0x0F PNG cards) into an existing .rm file without disturbing
// user handwriting or unknown firmware blocks. [MarkdownToRM] converts Markdown
// (H1–H3, inline bold/italic, nested bullets, nested numbered lists, and
// checkboxes) directly into an editable .rm v6 typed-text page.
package rmscene
