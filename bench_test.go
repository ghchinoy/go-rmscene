package rmscene

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadCorpusFiles(b *testing.B) [][]byte {
	b.Helper()
	dir := os.Getenv("RMS_CORPUS_DIR")
	if dir == "" {
		dir = filepath.Join("testdata", "corpus")
	}
	var payloads [][]byte
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".rm") {
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			payloads = append(payloads, raw)
		}
		return nil
	})
	if err != nil || len(payloads) == 0 {
		b.Skipf("no corpus fixtures in %q (run 'make fetch-corpus' or set RMS_CORPUS_DIR)", dir)
	}
	return payloads
}

func BenchmarkCorpusReadTree(b *testing.B) {
	payloads := loadCorpusFiles(b)
	var totalBytes int64
	for _, p := range payloads {
		totalBytes += int64(len(p))
	}
	b.SetBytes(totalBytes)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, raw := range payloads {
			if _, err := ReadTree(bytes.NewReader(raw)); err != nil {
				b.Fatalf("ReadTree error: %v", err)
			}
		}
	}
}

func BenchmarkCorpusRenderSVG(b *testing.B) {
	payloads := loadCorpusFiles(b)
	trees := make([]*SceneTree, 0, len(payloads))
	for _, raw := range payloads {
		tree, err := ReadTree(bytes.NewReader(raw))
		if err != nil {
			b.Fatalf("ReadTree error: %v", err)
		}
		trees = append(trees, tree)
	}
	var buf bytes.Buffer
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, tree := range trees {
			buf.Reset()
			if err := RenderSVG(tree, &buf, SVGOptions{Background: "#ffffff"}); err != nil {
				b.Fatalf("RenderSVG error: %v", err)
			}
		}
	}
}

func BenchmarkMarkdownRoundTrip(b *testing.B) {
	md := strings.Join([]string{
		"# Weekly Agenda",
		"## Project Updates",
		"### Deep Dive",
		"Regular text with **bold**, *italic*, and ***both***.",
		"- Top bullet",
		"  - Nested bullet level 1",
		"1. First numbered",
		"  1. Nested numbered A",
		"- [ ] Open task",
		"- [x] Completed task",
		"",
	}, "\n")
	var rmBuf bytes.Buffer
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rmBuf.Reset()
		if err := MarkdownToRM(md, &rmBuf); err != nil {
			b.Fatalf("MarkdownToRM: %v", err)
		}
		tree, err := ReadTree(bytes.NewReader(rmBuf.Bytes()))
		if err != nil {
			b.Fatalf("ReadTree: %v", err)
		}
		doc, err := ParseTextDocument(tree.RootText)
		if err != nil {
			b.Fatalf("ParseTextDocument: %v", err)
		}
		_ = FormatMarkdown(doc, nil)
	}
}

func BenchmarkCorpusWriteBlocks(b *testing.B) {
	payloads := loadCorpusFiles(b)
	var blockSets [][]Block
	var totalBytes int64
	for _, raw := range payloads {
		if len(raw) < len(HeaderV6) || string(raw[:len(HeaderV6)]) != HeaderV6 {
			continue
		}
		blocks, err := ReadBlocks(bytes.NewReader(raw))
		if err != nil {
			b.Fatalf("ReadBlocks error: %v", err)
		}
		blockSets = append(blockSets, blocks)
		totalBytes += int64(len(raw))
	}
	b.SetBytes(totalBytes)
	var buf bytes.Buffer
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, blocks := range blockSets {
			buf.Reset()
			if err := WriteBlocks(&buf, blocks); err != nil {
				b.Fatalf("WriteBlocks error: %v", err)
			}
		}
	}
}

func BenchmarkUpsertLayer(b *testing.B) {
	payloads := loadCorpusFiles(b)
	var baseBlocks []Block
	for _, raw := range payloads {
		if len(raw) >= len(HeaderV6) && string(raw[:len(HeaderV6)]) == HeaderV6 {
			blocks, err := ReadBlocks(bytes.NewReader(raw))
			if err == nil && len(blocks) > 10 {
				baseBlocks = blocks
				break
			}
		}
	}
	if len(baseBlocks) == 0 {
		b.Skip("no v6 fixture available for BenchmarkUpsertLayer")
	}
	items := []LayerItem{
		LineLayerItem(&Line{
			Color:          PenColorBlue,
			ColorRGBA:      &RGBA{R: 21, G: 101, B: 192, A: 255},
			Tool:           PenFineliner2,
			ThicknessScale: 2.0,
			Points:         []Point{{X: 100, Y: 100, Width: 10}, {X: 500, Y: 100, Width: 10}},
		}),
		ImageLayerItem(ImagePlacement{
			AssetID:  "33333333-3333-4333-8333-333333333333",
			Filename: "card.png",
			X:        120,
			Y:        140,
			W:        400,
			H:        250,
		}),
	}
	var buf bytes.Buffer
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		merged, err := UpsertLayer(baseBlocks, "99999999-9999-4999-8999-999999999999", "Agent Responses", items)
		if err != nil {
			b.Fatalf("UpsertLayer error: %v", err)
		}
		buf.Reset()
		if err := WriteBlocks(&buf, merged); err != nil {
			b.Fatalf("WriteBlocks error: %v", err)
		}
	}
}
