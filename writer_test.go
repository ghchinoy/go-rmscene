package rmscene

import (
	"bytes"
	"strings"
	"testing"
)

func TestMarkdownToRM_RoundTrip(t *testing.T) {
	input := strings.Join([]string{
		"# Weekly Agenda",
		"## Project Updates",
		"### Deep Dive",
		"Regular text with **bold**, *italic*, and ***both***.",
		"- Top bullet",
		"  - Nested bullet level 1",
		"    - Nested bullet level 2",
		"1. First numbered",
		"  1. Nested numbered A",
		"  2. Nested numbered B",
		"2. Second numbered",
		"- [ ] Open task",
		"- [x] Completed task",
		"",
	}, "\n")

	var buf bytes.Buffer
	if err := MarkdownToRM(input, &buf); err != nil {
		t.Fatalf("MarkdownToRM error: %v", err)
	}

	blocks, err := ReadBlocks(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("ReadBlocks error: %v", err)
	}
	for i, blk := range blocks {
		if u, ok := blk.(*UnreadableBlock); ok {
			t.Fatalf("block[%d] is UnreadableBlock (type=0x%02X): %s", i, u.Info.BlockType, u.Error)
		}
	}

	tree, err := ReadTree(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("ReadTree error: %v", err)
	}
	if len(tree.Unreadable) != 0 {
		t.Fatalf("len(tree.Unreadable) = %d, want 0", len(tree.Unreadable))
	}
	if tree.RootText == nil {
		t.Fatal("tree.RootText is nil")
	}

	doc, err := ParseTextDocument(tree.RootText)
	if err != nil {
		t.Fatalf("ParseTextDocument error: %v", err)
	}
	got := FormatMarkdown(doc, nil)
	if got != input {
		t.Errorf("round-trip Markdown mismatch:\ngot:\n%s\nwant:\n%s", got, input)
	}
}

func TestWriteBlocks_UnreadableVersionPreservation(t *testing.T) {
	// PR #58: UnreadableBlock must write back with its original (MinVersion, CurrentVersion).
	orig := &UnreadableBlock{
		Info: MainBlockInfo{
			BlockType:      0x0E,
			MinVersion:     3,
			CurrentVersion: 3,
		},
		Data: []byte{0xDE, 0xAD, 0xBE, 0xEF},
	}

	var buf bytes.Buffer
	if err := WriteBlocks(&buf, []Block{orig}); err != nil {
		t.Fatalf("WriteBlocks error: %v", err)
	}

	blocks, err := ReadBlocks(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("ReadBlocks error: %v", err)
	}
	if len(blocks) != 1 {
		t.Fatalf("len(blocks) = %d, want 1", len(blocks))
	}
	u, ok := blocks[0].(*UnreadableBlock)
	if !ok {
		t.Fatalf("blocks[0] = %T, want *UnreadableBlock", blocks[0])
	}
	if u.Info.MinVersion != 3 || u.Info.CurrentVersion != 3 {
		t.Errorf("versions = (%d, %d), want (3, 3)", u.Info.MinVersion, u.Info.CurrentVersion)
	}
	if !bytes.Equal(u.Data, orig.Data) {
		t.Errorf("data = %x, want %x", u.Data, orig.Data)
	}
}

func TestWriteBlocks_SceneInfo327AndAuthorUUIDRoundTrip(t *testing.T) {
	wantUUID := "04030201-0605-0807-090a-0b0c0d0e0f10"
	vp := LwwValue[Rectangle]{Timestamp: CrdtID{1, 2}, Value: Rectangle{X: 0, Y: 10, W: 1404, H: 1872}}
	rawSize := [2]float64{1620, 2160}
	lwwSize := LwwValue[[2]float64]{Timestamp: CrdtID{1, 3}, Value: rawSize}
	b9 := LwwValue[uint8]{Timestamp: CrdtID{1, 4}, Value: 2}

	inBlocks := []Block{
		&AuthorIDsBlock{AuthorUUIDs: map[uint16]string{1: wantUUID}},
		&SceneInfoBlock{
			CurrentLayer: LwwValue[CrdtID]{Timestamp: CrdtID{0, 1}, Value: CrdtID{0, 11}},
			Viewport:     &vp,
			PaperSizeRaw: &rawSize,
			PaperSizeLWW: &lwwSize,
			UnknownByte9: &b9,
		},
	}

	var buf bytes.Buffer
	if err := WriteBlocks(&buf, inBlocks); err != nil {
		t.Fatalf("WriteBlocks error: %v", err)
	}

	outBlocks, err := ReadBlocks(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("ReadBlocks error: %v", err)
	}
	if len(outBlocks) != 2 {
		t.Fatalf("len(outBlocks) = %d, want 2", len(outBlocks))
	}

	auth, ok := outBlocks[0].(*AuthorIDsBlock)
	if !ok || auth.AuthorUUIDs[1] != wantUUID {
		t.Errorf("AuthorIDsBlock = %+v, want UUID %s", outBlocks[0], wantUUID)
	}
	si, ok := outBlocks[1].(*SceneInfoBlock)
	if !ok {
		t.Fatalf("outBlocks[1] = %T, want *SceneInfoBlock", outBlocks[1])
	}
	if si.Viewport == nil || si.Viewport.Value != vp.Value {
		t.Errorf("Viewport = %+v, want %+v", si.Viewport, vp)
	}
	if si.PaperSizeRaw == nil || *si.PaperSizeRaw != rawSize {
		t.Errorf("PaperSizeRaw = %+v, want %+v", si.PaperSizeRaw, rawSize)
	}
	if si.PaperSizeLWW == nil || si.PaperSizeLWW.Value != rawSize {
		t.Errorf("PaperSizeLWW = %+v, want %+v", si.PaperSizeLWW, rawSize)
	}
	if si.UnknownByte9 == nil || si.UnknownByte9.Value != 2 {
		t.Errorf("UnknownByte9 = %+v, want 2", si.UnknownByte9)
	}
}
