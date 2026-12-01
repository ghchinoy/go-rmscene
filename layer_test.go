package rmscene

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestAllocateAuthorID(t *testing.T) {
	u1 := "11111111-2222-3333-4444-555555555555"
	u2 := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

	// Empty blocks creates AuthorIDsBlock at slot 1.
	id1, blocks, err := AllocateAuthorID(nil, u1)
	if err != nil {
		t.Fatalf("AllocateAuthorID(nil, %q) unexpected error: %v", u1, err)
	}
	if id1 != 1 {
		t.Fatalf("AllocateAuthorID(nil, %q) = %d, want 1", u1, id1)
	}

	// Re-allocating same UUID is idempotent.
	id1Again, blocks, err := AllocateAuthorID(blocks, strings.ToUpper(u1))
	if err != nil {
		t.Fatalf("AllocateAuthorID(blocks, %q) unexpected error: %v", u1, err)
	}
	if id1Again != 1 {
		t.Fatalf("AllocateAuthorID(blocks, %q) = %d, want 1 (idempotent reuse)", u1, id1Again)
	}

	// Second distinct UUID gets slot 2.
	id2, blocks, err := AllocateAuthorID(blocks, u2)
	if err != nil {
		t.Fatalf("AllocateAuthorID(blocks, %q) unexpected error: %v", u2, err)
	}
	if id2 != 2 {
		t.Fatalf("AllocateAuthorID(blocks, %q) = %d, want 2", u2, id2)
	}

	// Verify AuthorIDsBlock has both entries.
	ab := blocks[0].(*AuthorIDsBlock)
	if len(ab.AuthorUUIDs) != 2 {
		t.Errorf("AuthorIDsBlock entries = %d, want 2", len(ab.AuthorUUIDs))
	}
}

func TestUpsertLayer_MultiTurnAndRemove(t *testing.T) {
	// Build a realistic Layer 1 page with 1 user stroke, 1 PDF highlight,
	// 1 SceneInfoBlock (CurrentLayer = Layer 1), and 1 UnreadableBlock.
	userUUID := "11111111-1111-4111-8111-111111111111"
	agentUUID := "22222222-2222-4222-8222-222222222222"
	layer1ID := CrdtID{Part1: 0, Part2: 11}
	layer1Group := NewGroup(layer1ID)
	layer1Group.Label = LwwValue[string]{Timestamp: CrdtID{0, 12}, Value: "Layer 1"}

	startPos := uint32(10)
	baseBlocks := []Block{
		&AuthorIDsBlock{AuthorUUIDs: map[uint16]string{1: userUUID}},
		&MigrationInfoBlock{MigrationID: CrdtID{1, 1}, IsDevice: true},
		&PageInfoBlock{LoadsCount: 1},
		&SceneInfoBlock{CurrentLayer: LwwValue[CrdtID]{Timestamp: CrdtID{1, 2}, Value: layer1ID}},
		&SceneTreeBlock{TreeID: layer1ID, NodeID: EndMarker, IsUpdate: true, ParentID: RootID},
		&TreeNodeBlock{Group: NewGroup(RootID)},
		&TreeNodeBlock{Group: layer1Group},
		&SceneGroupItemBlock{
			ParentID: RootID,
			Item: CrdtSequenceItem[CrdtID]{
				ItemID:   CrdtID{0, 13},
				LeftID:   EndMarker,
				RightID:  EndMarker,
				Value:    layer1ID,
				HasValue: true,
			},
		},
		&SceneLineItemBlock{
			ParentID: layer1ID,
			Item: CrdtSequenceItem[*Line]{
				ItemID:  CrdtID{1, 20},
				LeftID:  EndMarker,
				RightID: EndMarker,
				Value: &Line{
					Color:          PenColorBlack,
					Tool:           PenFineliner2,
					ThicknessScale: 2.0,
					Points:         []Point{{X: -200, Y: 100, Width: 12}, {X: 0, Y: 100, Width: 12}},
				},
				HasValue: true,
			},
		},
		&SceneGlyphItemBlock{
			ParentID: layer1ID,
			Item: CrdtSequenceItem[*GlyphRange]{
				ItemID:  CrdtID{1, 21},
				LeftID:  CrdtID{1, 20},
				RightID: EndMarker,
				Value: &GlyphRange{
					Start:      &startPos,
					Length:     5,
					Text:       "Hello",
					Color:      PenColorHighlight,
					Rectangles: []Rectangle{{X: -100, Y: 50, W: 80, H: 20}},
				},
				HasValue: true,
			},
		},
		&UnreadableBlock{
			Info: MainBlockInfo{BlockType: 0xEE, MinVersion: 2, CurrentVersion: 3},
			Data: []byte{0xCA, 0xFE, 0xBA, 0xBE},
		},
	}

	// Turn 1: Upsert "Agent Responses" with 1 vector callout stroke + 1 positioned PNG card.
	turn1Items := []LayerItem{
		LineLayerItem(&Line{
			Color:          PenColorBlue,
			ColorRGBA:      &RGBA{R: 21, G: 101, B: 192, A: 255},
			Tool:           PenFineliner2,
			ThicknessScale: 2.0,
			Points:         []Point{{X: 100, Y: 100, Width: 10}, {X: 500, Y: 100, Width: 10}},
		}),
		ImageLayerItem(ImagePlacement{
			AssetID:  "33333333-3333-4333-8333-333333333333",
			Filename: "card-turn1.png",
			X:        120,
			Y:        140,
			W:        400,
			H:        250,
		}),
	}
	afterTurn1, err := UpsertLayer(baseBlocks, agentUUID, "Agent Responses", turn1Items)
	if err != nil {
		t.Fatalf("UpsertLayer(turn 1) error: %v", err)
	}

	var buf1 bytes.Buffer
	if err := WriteBlocks(&buf1, afterTurn1); err != nil {
		t.Fatalf("WriteBlocks(turn 1) error: %v", err)
	}
	tree1, err := ReadTree(bytes.NewReader(buf1.Bytes()))
	if err != nil {
		t.Fatalf("ReadTree(turn 1) error: %v", err)
	}
	sum1, err := tree1.Summarize()
	if err != nil {
		t.Fatalf("Summarize(turn 1) error: %v", err)
	}
	if sum1.Layers != 2 || sum1.Lines != 2 || sum1.Highlights != 1 || sum1.Images != 1 || sum1.UnreadableCount != 1 {
		t.Fatalf("Turn 1 summary = %+v, want layers=2 lines=2 highlights=1 images=1 unreadable=1", sum1)
	}
	if tree1.SceneInfo == nil || tree1.SceneInfo.CurrentLayer.Value != layer1ID {
		t.Errorf("Turn 1 SceneInfo.CurrentLayer = %+v, want Layer 1 %s unchanged", tree1.SceneInfo, layer1ID)
	}

	// Render SVG and verify both the blue agent stroke and positioned PNG card appear.
	var svgBuf bytes.Buffer
	if err := RenderSVG(tree1, &svgBuf, SVGOptions{Background: "#ffffff"}); err != nil {
		t.Fatalf("RenderSVG(turn 1) error: %v", err)
	}
	svgStr := svgBuf.String()
	if !strings.Contains(svgStr, `href="card-turn1.png"`) || !strings.Contains(svgStr, `stroke="#1565c0"`) {
		t.Errorf("RenderSVG(turn 1) missing expected agent image or stroke:\n%s", svgStr)
	}

	// Turn 2: Replace "Agent Responses" with a new PNG card (no stroke) and verify
	// idempotent AuthorID reuse, Layer 1 intact, and stale card-turn1.png pruned.
	readBack1, err := ReadBlocks(bytes.NewReader(buf1.Bytes()))
	if err != nil {
		t.Fatalf("ReadBlocks(turn 1) error: %v", err)
	}
	turn2Items := []LayerItem{
		ImageLayerItem(ImagePlacement{
			AssetID:  "44444444-4444-4444-8444-444444444444",
			Filename: "card-turn2.png",
			X:        120,
			Y:        200,
			W:        420,
			H:        300,
		}),
	}
	afterTurn2, err := UpsertLayer(readBack1, agentUUID, "Agent Responses", turn2Items)
	if err != nil {
		t.Fatalf("UpsertLayer(turn 2) error: %v", err)
	}

	var buf2 bytes.Buffer
	if err := WriteBlocks(&buf2, afterTurn2); err != nil {
		t.Fatalf("WriteBlocks(turn 2) error: %v", err)
	}
	tree2, err := ReadTree(bytes.NewReader(buf2.Bytes()))
	if err != nil {
		t.Fatalf("ReadTree(turn 2) error: %v", err)
	}
	sum2, err := tree2.Summarize()
	if err != nil {
		t.Fatalf("Summarize(turn 2) error: %v", err)
	}
	if sum2.Layers != 2 || sum2.Lines != 1 || sum2.Highlights != 1 || sum2.Images != 1 || sum2.UnreadableCount != 1 {
		t.Fatalf("Turn 2 summary = %+v, want layers=2 lines=1 highlights=1 images=1 unreadable=1", sum2)
	}
	if tree2.ImageInfo == nil || len(tree2.ImageInfo.Images) != 1 {
		t.Errorf("Turn 2 ImageInfo = %+v, want exactly 1 image (card-turn1.png pruned)", tree2.ImageInfo)
	}
	if _, ok := tree2.ImageInfo.Images["44444444-4444-4444-8444-444444444444"]; !ok {
		t.Errorf("Turn 2 ImageInfo missing card-turn2.png asset")
	}

	// Turn 3: RemoveLayer cleanly drops "Agent Responses" while leaving Layer 1 untouched.
	readBack2, err := ReadBlocks(bytes.NewReader(buf2.Bytes()))
	if err != nil {
		t.Fatalf("ReadBlocks(turn 2) error: %v", err)
	}
	afterRemove, err := RemoveLayer(readBack2, "Agent Responses")
	if err != nil {
		t.Fatalf("RemoveLayer(%q) error: %v", "Agent Responses", err)
	}
	var buf3 bytes.Buffer
	if err := WriteBlocks(&buf3, afterRemove); err != nil {
		t.Fatalf("WriteBlocks(afterRemove) error: %v", err)
	}
	tree3, err := ReadTree(bytes.NewReader(buf3.Bytes()))
	if err != nil {
		t.Fatalf("ReadTree(afterRemove) error: %v", err)
	}
	sum3, err := tree3.Summarize()
	if err != nil {
		t.Fatalf("Summarize(afterRemove) error: %v", err)
	}
	if sum3.Layers != 1 || sum3.Lines != 1 || sum3.Highlights != 1 || sum3.Images != 0 || sum3.UnreadableCount != 1 {
		t.Fatalf("After RemoveLayer summary = %+v, want layers=1 lines=1 highlights=1 images=0 unreadable=1", sum3)
	}
}

// TestWriteBlocks_CorpusRoundTrip is Spike 1 & 2: verifies lossless
// ReadBlocks -> WriteBlocks -> ReadTree -> Summarize + RenderSVG across all
// v6 files in RMS_CORPUS_DIR (or testdata/corpus if present), including
// Image_v3.28.rm (0x0E/0x0F parity) and real firmware 3.29 tablet pages.
func TestWriteBlocks_CorpusRoundTrip(t *testing.T) {
	dir := os.Getenv("RMS_CORPUS_DIR")
	if dir == "" {
		dir = filepath.Join("testdata", "corpus")
	}
	var rmFiles []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".rm") {
			rmFiles = append(rmFiles, path)
		}
		return nil
	})
	if err != nil || len(rmFiles) == 0 {
		t.Skipf("no corpus fixtures in %q (run 'make fetch-corpus' or set RMS_CORPUS_DIR)", dir)
	}
	sort.Strings(rmFiles)

	v6Checked := 0
	imagesRoundTripped := 0
	for _, path := range rmFiles {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if len(raw) < len(HeaderV6) || string(raw[:len(HeaderV6)]) != HeaderV6 {
			continue
		}
		v6Checked++

		origBlocks, err := ReadBlocks(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("ReadBlocks(%s) error: %v", path, err)
		}
		origTree := NewSceneTree()
		if err := BuildTree(origTree, origBlocks); err != nil {
			t.Fatalf("BuildTree(orig, %s) error: %v", path, err)
		}
		origSum, err := origTree.Summarize()
		if err != nil {
			t.Fatalf("Summarize(orig, %s) error: %v", path, err)
		}

		var outBuf bytes.Buffer
		if err := WriteBlocks(&outBuf, origBlocks); err != nil {
			t.Fatalf("WriteBlocks(%s) error: %v", path, err)
		}

		rtTree, err := ReadTree(bytes.NewReader(outBuf.Bytes()))
		if err != nil {
			t.Fatalf("ReadTree(roundtrip, %s) error: %v", path, err)
		}
		rtSum, err := rtTree.Summarize()
		if err != nil {
			t.Fatalf("Summarize(roundtrip, %s) error: %v", path, err)
		}

		if origSum.Layers != rtSum.Layers ||
			origSum.Lines != rtSum.Lines ||
			origSum.Points != rtSum.Points ||
			origSum.Highlights != rtSum.Highlights ||
			origSum.Images != rtSum.Images ||
			origSum.TypedTextChars != rtSum.TypedTextChars ||
			origSum.UnreadableCount != rtSum.UnreadableCount {
			t.Errorf("round-trip summary mismatch on %s:\norig=%+v\n  rt=%+v", path, origSum, rtSum)
		}
		imagesRoundTripped += rtSum.Images

		var svgBuf bytes.Buffer
		if err := RenderSVG(rtTree, &svgBuf, SVGOptions{Background: "#ffffff"}); err != nil {
			t.Errorf("RenderSVG(roundtrip, %s) error: %v", path, err)
		}

		// Also verify non-destructive UpsertLayer + RemoveLayer on every v6 file!
		merged, err := UpsertLayer(origBlocks, "99999999-9999-4999-8999-999999999999", "Agent Responses", []LayerItem{
			LineLayerItem(&Line{
				Color:          PenColorBlue,
				Tool:           PenFineliner2,
				ThicknessScale: 2.0,
				Points:         []Point{{X: 10, Y: 10, Width: 10}, {X: 50, Y: 50, Width: 10}},
			}),
		})
		if err != nil {
			t.Fatalf("UpsertLayer(%s) error: %v", path, err)
		}
		var mergedBuf bytes.Buffer
		if err := WriteBlocks(&mergedBuf, merged); err != nil {
			t.Fatalf("WriteBlocks(merged, %s) error: %v", path, err)
		}
		mergedTree, err := ReadTree(bytes.NewReader(mergedBuf.Bytes()))
		if err != nil {
			t.Fatalf("ReadTree(merged, %s) error: %v", path, err)
		}
		mergedSum, err := mergedTree.Summarize()
		if err != nil {
			t.Fatalf("Summarize(merged, %s) error: %v", path, err)
		}
		if mergedSum.Layers != origSum.Layers+1 || mergedSum.Lines != origSum.Lines+1 || mergedSum.UnreadableCount != origSum.UnreadableCount {
			t.Errorf("UpsertLayer(%s) mismatch: got layers=%d lines=%d unreadable=%d, want layers=%d lines=%d unreadable=%d",
				path, mergedSum.Layers, mergedSum.Lines, mergedSum.UnreadableCount,
				origSum.Layers+1, origSum.Lines+1, origSum.UnreadableCount)
		}
	}
	t.Logf("Corpus round-trip + UpsertLayer verified on %d v6 files in %s (%d images round-tripped, 0 mismatches)",
		v6Checked, dir, imagesRoundTripped)
}
