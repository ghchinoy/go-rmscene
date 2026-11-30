package rmscene

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestCorpus sweeps a directory of real reMarkable .rm files when RMS_CORPUS_DIR
// is set (e.g. RMS_CORPUS_DIR=../remarkable/cache/xochitl go test -v -run TestCorpus).
// It is skipped automatically when RMS_CORPUS_DIR is unset so CI remains self-contained.
func TestCorpus(t *testing.T) {
	corpusDir := os.Getenv("RMS_CORPUS_DIR")
	if corpusDir == "" {
		t.Skip("set RMS_CORPUS_DIR to run corpus tests against real .rm files")
	}

	var rmFiles []string
	err := filepath.WalkDir(corpusDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".rm") {
			rmFiles = append(rmFiles, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk corpus dir %q: %v", corpusDir, err)
	}
	if len(rmFiles) == 0 {
		t.Fatalf("no .rm files found under %q", corpusDir)
	}
	sort.Strings(rmFiles)

	var (
		v5Count         int
		v6Count         int
		parseErrCount   int
		svgErrCount     int
		totalBlocks     int
		totalUnreadable int
		sceneInfoExtra  int
		sceneInfo327    int
		imageBlocks     int
		markdownPages   int
	)
	unreadableByType := make(map[string]int)

	for _, path := range rmFiles {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("read %s: %v", path, err)
			continue
		}

		// Inspect raw v6 blocks if header matches v6.
		if len(data) >= len(HeaderV6) && string(data[:len(HeaderV6)]) == HeaderV6 {
			blocks, bErr := ReadBlocks(bytes.NewReader(data))
			if bErr != nil {
				parseErrCount++
				t.Errorf("ReadBlocks(%s): %v", path, bErr)
				continue
			}
			totalBlocks += len(blocks)
			for _, blk := range blocks {
				switch b := blk.(type) {
				case *UnreadableBlock:
					totalUnreadable++
					key := fmt.Sprintf("0x%02X: %s", b.Info.BlockType, b.Error)
					unreadableByType[key]++
				case *SceneInfoBlock:
					if len(b.ExtraData) > 0 {
						sceneInfoExtra++
					}
					if b.Viewport != nil || b.PaperSizeRaw != nil || b.PaperSizeLWW != nil || b.UnknownByte9 != nil {
						sceneInfo327++
					}
				case *SceneImageInfoBlock, *SceneImageItemBlock:
					imageBlocks++
				}
			}
		}

		tree, err := ReadTree(bytes.NewReader(data))
		if err != nil {
			parseErrCount++
			t.Errorf("ReadTree(%s): %v", path, err)
			continue
		}
		if tree.Version == 5 {
			v5Count++
		} else {
			v6Count++
		}

		if _, err := tree.Summarize(); err != nil {
			t.Errorf("Summarize(%s): %v", path, err)
		}

		if tree.RootText != nil {
			doc, err := ParseTextDocument(tree.RootText)
			if err != nil {
				t.Errorf("ParseTextDocument(%s): %v", path, err)
			}
			if err == nil {
				highlights, _ := ExtractHighlights(tree)
				if FormatMarkdown(doc, highlights) != "" {
					markdownPages++
				}
			}
		}

		imgDir := strings.TrimSuffix(path, filepath.Ext(path))
		if info, statErr := os.Stat(imgDir); statErr != nil || !info.IsDir() {
			imgDir = ""
		}
		var svgBuf bytes.Buffer
		if err := RenderSVG(tree, &svgBuf, SVGOptions{Background: "#ffffff", ImagesDir: imgDir}); err != nil {
			svgErrCount++
			t.Errorf("RenderSVG(%s): %v", path, err)
		}
	}

	t.Logf("Corpus summary (%s):", corpusDir)
	t.Logf("  Total .rm files:      %d (v5=%d, v6=%d)", len(rmFiles), v5Count, v6Count)
	t.Logf("  Total v6 blocks:      %d", totalBlocks)
	t.Logf("  Parse errors:         %d", parseErrCount)
	t.Logf("  SVG render errors:    %d", svgErrCount)
	t.Logf("  Unreadable blocks:    %d", totalUnreadable)
	t.Logf("  SceneInfo 3.27+ hits: %d", sceneInfo327)
	t.Logf("  SceneInfo extra data: %d", sceneInfoExtra)
	t.Logf("  Image blocks (E/F):   %d", imageBlocks)
	t.Logf("  Markdown pages:       %d", markdownPages)
	if len(unreadableByType) > 0 {
		keys := make([]string, 0, len(unreadableByType))
		for k := range unreadableByType {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			t.Logf("    unreadable [%s] = %d", k, unreadableByType[k])
		}
	}
}
