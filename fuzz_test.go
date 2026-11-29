package rmscene

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func seedFuzzCorpus(f *testing.F) {
	f.Helper()
	var buf bytes.Buffer
	if err := MarkdownToRM("# Seed\n- [ ] Item\n", &buf); err == nil {
		f.Add(buf.Bytes())
	}
	dir := filepath.Join("testdata", "corpus")
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".rm") {
			if raw, rErr := os.ReadFile(path); rErr == nil && len(raw) <= 1<<20 {
				f.Add(raw)
			}
		}
		return nil
	})
}

func FuzzReadTree(f *testing.F) {
	seedFuzzCorpus(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		tree, err := ReadTree(bytes.NewReader(data))
		if err != nil || tree == nil {
			return
		}
		_, _ = tree.Summarize()
		var svg bytes.Buffer
		_ = RenderSVG(tree, &svg, SVGOptions{})
		if tree.RootText != nil {
			if doc, err := ParseTextDocument(tree.RootText); err == nil {
				_ = FormatMarkdown(doc, nil)
			}
		}
	})
}

func FuzzParseMarkdown(f *testing.F) {
	f.Add("# Title\n## Section\n- [ ] **Bold** *italic*\n  1. Nested\n")
	f.Add("")
	f.Add("***unclosed\n\r\n123. item")
	f.Fuzz(func(t *testing.T, md string) {
		var buf bytes.Buffer
		if err := MarkdownToRM(md, &buf); err != nil {
			return
		}
		tree, err := ReadTree(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatalf("ReadTree failed on MarkdownToRM output: %v", err)
		}
		if tree.RootText != nil {
			if doc, err := ParseTextDocument(tree.RootText); err == nil {
				_ = FormatMarkdown(doc, nil)
			}
		}
	})
}
