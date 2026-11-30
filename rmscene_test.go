package rmscene

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// --- Minimal v6 binary builder helpers for deterministic unit tests ---

func writeVaruint(buf *bytes.Buffer, v uint64) {
	for {
		b := byte(v & 0x7F)
		v >>= 7
		if v != 0 {
			b |= 0x80
		}
		buf.WriteByte(b)
		if v == 0 {
			break
		}
	}
}

func writeTag(buf *bytes.Buffer, index uint64, tt TagType) {
	writeVaruint(buf, (index<<4)|uint64(tt))
}

func writeCrdtID(buf *bytes.Buffer, id CrdtID) {
	buf.WriteByte(id.Part1)
	writeVaruint(buf, id.Part2)
}

func writeTaggedID(buf *bytes.Buffer, index uint64, id CrdtID) {
	writeTag(buf, index, TagID)
	writeCrdtID(buf, id)
}

func writeTaggedByte(buf *bytes.Buffer, index uint64, v uint8) {
	writeTag(buf, index, TagByte1)
	buf.WriteByte(v)
}

func writeTaggedInt(buf *bytes.Buffer, index uint64, v uint32) {
	writeTag(buf, index, TagByte4)
	_ = binary.Write(buf, binary.LittleEndian, v)
}

func writeTaggedFloat(buf *bytes.Buffer, index uint64, v float32) {
	writeTag(buf, index, TagByte4)
	_ = binary.Write(buf, binary.LittleEndian, math.Float32bits(v))
}

func writeTaggedDouble(buf *bytes.Buffer, index uint64, v float64) {
	writeTag(buf, index, TagByte8)
	_ = binary.Write(buf, binary.LittleEndian, math.Float64bits(v))
}

func writeSubblock(buf *bytes.Buffer, index uint64, payload []byte) {
	writeTag(buf, index, TagLength4)
	_ = binary.Write(buf, binary.LittleEndian, uint32(len(payload)))
	buf.Write(payload)
}

func wrapMainBlock(blockType, minVer, curVer uint8, payload []byte) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(payload)))
	buf.WriteByte(0)
	buf.WriteByte(minVer)
	buf.WriteByte(curVer)
	buf.WriteByte(blockType)
	buf.Write(payload)
	return buf.Bytes()
}

func writeLwwString(buf *bytes.Buffer, index uint64, ts CrdtID, s string) {
	var strSub bytes.Buffer
	writeVaruint(&strSub, uint64(len(s)))
	strSub.WriteByte(1) // is_ascii=1
	strSub.WriteString(s)

	var inner bytes.Buffer
	writeTaggedID(&inner, 1, ts)
	writeSubblock(&inner, 2, strSub.Bytes())
	writeSubblock(buf, index, inner.Bytes())
}

func writeLwwBytes(buf *bytes.Buffer, index uint64, ts CrdtID, raw []byte) {
	var inner bytes.Buffer
	writeTaggedID(&inner, 1, ts)
	writeSubblock(&inner, 2, raw)
	writeSubblock(buf, index, inner.Bytes())
}

// --- Core tests ---

func TestCrdtSequence_Values(t *testing.T) {
	a := CrdtID{Part1: 1, Part2: 1}
	b := CrdtID{Part1: 1, Part2: 2}
	c := CrdtID{Part1: 2, Part2: 1}

	tests := []struct {
		name  string
		items []CrdtSequenceItem[string]
		want  []string
	}{
		{
			name:  "empty",
			items: nil,
			want:  nil,
		},
		{
			name: "concurrent_insert_higher_author_first",
			items: []CrdtSequenceItem[string]{
				{ItemID: b, LeftID: a, RightID: EndMarker, Value: "B", HasValue: true},
				{ItemID: a, LeftID: EndMarker, RightID: EndMarker, Value: "A", HasValue: true},
				{ItemID: c, LeftID: a, RightID: EndMarker, Value: "C", HasValue: true},
			},
			want: []string{"A", "C", "B"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			seq := NewCrdtSequence(tc.items)
			got, err := seq.Values()
			if err != nil {
				t.Fatalf("CrdtSequence.Values(%v) returned unexpected error: %v", tc.items, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("CrdtSequence.Values(%v) = %v, want %v", tc.items, got, tc.want)
			}
		})
	}
}

func TestParseTextDocument_Formatting(t *testing.T) {
	boldOn := 1
	boldOff := 2
	txt := &Text{
		Items: NewCrdtSequence([]CrdtSequenceItem[TextItemValue]{
			{ItemID: CrdtID{1, 1}, LeftID: EndMarker, RightID: EndMarker, Value: TextItemValue{Text: "Hello "}, HasValue: true},
			{ItemID: CrdtID{1, 10}, LeftID: CrdtID{1, 6}, RightID: EndMarker, Value: TextItemValue{FormatCode: &boldOn}, HasValue: true},
			{ItemID: CrdtID{1, 11}, LeftID: CrdtID{1, 10}, RightID: EndMarker, Value: TextItemValue{Text: "World"}, HasValue: true},
			{ItemID: CrdtID{1, 20}, LeftID: CrdtID{1, 15}, RightID: EndMarker, Value: TextItemValue{FormatCode: &boldOff}, HasValue: true},
		}),
		Styles: map[CrdtID]LwwValue[ParagraphStyle]{},
	}

	doc, err := ParseTextDocument(txt)
	if err != nil {
		t.Fatalf("ParseTextDocument(%+v) returned unexpected error: %v", txt, err)
	}
	if got, want := doc.String(), "Hello World"; got != want {
		t.Errorf("ParseTextDocument(%+v).String() = %q, want %q", txt, got, want)
	}
	if len(doc.Paragraphs) != 1 || len(doc.Paragraphs[0].Contents) != 2 {
		t.Fatalf("ParseTextDocument(%+v) paragraphs = %+v, want 1 paragraph with 2 spans", txt, doc.Paragraphs)
	}
	if got, want := doc.Paragraphs[0].Contents[1].FontWeight, "bold"; got != want {
		t.Errorf("ParseTextDocument(%+v) span[1].FontWeight = %q, want %q", txt, got, want)
	}
}

func TestRenderSVG_Coordinates(t *testing.T) {
	tests := []struct {
		name      string
		version   int
		x         float32
		wantCoord string
	}{
		{name: "v6_centered_origin", version: 6, x: -100, wantCoord: "M602.00 50.00"},
		{name: "v5_top_left_origin", version: 5, x: 100, wantCoord: "M100.00 50.00"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tree := NewSceneTree()
			tree.Version = tc.version
			layer := NewGroup(CrdtID{0, 11})
			tree.nodes[layer.NodeID] = layer
			if err := tree.AddItem(CrdtSequenceItem[SceneItem]{
				ItemID: CrdtID{0, 12}, LeftID: EndMarker, RightID: EndMarker, Value: layer, HasValue: true,
			}, RootID); err != nil {
				t.Fatalf("SceneTree.AddItem(layer) unexpected error: %v", err)
			}
			if err := tree.AddItem(CrdtSequenceItem[SceneItem]{
				ItemID: CrdtID{1, 1}, LeftID: EndMarker, RightID: EndMarker,
				Value: &Line{
					Color: PenColorBlack,
					Tool:  PenBallpoint2,
					Points: []Point{
						{X: tc.x, Y: 50, Width: 8},
						{X: tc.x + 200, Y: 150, Width: 8},
					},
					ThicknessScale: 2,
				},
				HasValue: true,
			}, layer.NodeID); err != nil {
				t.Fatalf("SceneTree.AddItem(line) unexpected error: %v", err)
			}

			opts := SVGOptions{Background: "#ffffff"}
			var buf bytes.Buffer
			if err := RenderSVG(tree, &buf, opts); err != nil {
				t.Fatalf("RenderSVG(v%d, %+v) returned unexpected error: %v", tc.version, opts, err)
			}
			svg := buf.String()
			if !strings.Contains(svg, tc.wantCoord) {
				t.Errorf("RenderSVG(v%d, x=%v) missing coordinate %q in SVG:\n%s", tc.version, tc.x, tc.wantCoord, svg)
			}
		})
	}
}

func TestReadTree_UnsupportedHeader(t *testing.T) {
	input := strings.Repeat("X", len(HeaderV6))
	_, err := ReadTree(strings.NewReader(input))
	if err == nil {
		t.Errorf("ReadTree(%q) = nil error, want unsupported header error", input)
	}
}

// --- PR #60 regression: optional field must not read past subblock/block end ---

func TestOptionalFieldDoesNotReadPastBlockEnd(t *testing.T) {
	// Build a SceneLineItemBlock without optional tag 8 (ColorRGBA), followed
	// immediately by a 388-byte block whose LE uint32 length starts with 0x84 0x01
	// (which decodes as varuint tag index=8, type=TagByte4).
	var pts bytes.Buffer
	_ = binary.Write(&pts, binary.LittleEndian, float32(1.0))
	_ = binary.Write(&pts, binary.LittleEndian, float32(2.0))
	_ = binary.Write(&pts, binary.LittleEndian, uint16(0))
	_ = binary.Write(&pts, binary.LittleEndian, uint16(12))
	pts.WriteByte(0)
	pts.WriteByte(0)

	var lineVal bytes.Buffer
	lineVal.WriteByte(ItemTypeLine)
	writeTaggedInt(&lineVal, 1, uint32(PenFineliner2))
	writeTaggedInt(&lineVal, 2, uint32(PenColorBlack))
	writeTaggedDouble(&lineVal, 3, 2.0)
	writeTaggedFloat(&lineVal, 4, 0.0)
	writeSubblock(&lineVal, 5, pts.Bytes())
	writeTaggedID(&lineVal, 6, CrdtID{0, 1})

	var blockPayload bytes.Buffer
	writeTaggedID(&blockPayload, 1, CrdtID{0, 11})
	writeTaggedID(&blockPayload, 2, CrdtID{1, 20})
	writeTaggedID(&blockPayload, 3, EndMarker)
	writeTaggedID(&blockPayload, 4, EndMarker)
	writeTaggedInt(&blockPayload, 5, 0)
	writeSubblock(&blockPayload, 6, lineVal.Bytes())
	// Also append trailing outer-block bytes starting with 0x84 0x01 to verify
	// subblock-level boundary tracking inside subblock 6.
	blockPayload.Write([]byte{0x84, 0x01, 0x11, 0x22, 0x33, 0x44})

	var stream bytes.Buffer
	stream.WriteString(HeaderV6)
	stream.Write(wrapMainBlock(BlockTypeSceneLineItem, 2, 2, blockPayload.Bytes()))
	// Follow with a 388-byte unknown block (length 388 = 0x84 0x01 0x00 0x00).
	stream.Write(wrapMainBlock(0xEE, 1, 1, make([]byte, 388)))

	blocks, err := ReadBlocks(bytes.NewReader(stream.Bytes()))
	if err != nil {
		t.Fatalf("ReadBlocks returned error: %v", err)
	}
	if len(blocks) != 2 {
		t.Fatalf("len(blocks) = %d, want 2", len(blocks))
	}
	lineBlk, ok := blocks[0].(*SceneLineItemBlock)
	if !ok {
		t.Fatalf("blocks[0] = %T, want *SceneLineItemBlock (not UnreadableBlock)", blocks[0])
	}
	if lineBlk.Item.Value.ColorRGBA != nil {
		t.Errorf("line ColorRGBA = %+v, want nil", lineBlk.Item.Value.ColorRGBA)
	}
	if len(lineBlk.ExtraData) != 6 {
		t.Errorf("len(lineBlk.ExtraData) = %d, want 6", len(lineBlk.ExtraData))
	}
}

// --- PR #53 & #59: Firmware 3.27+ SceneInfo optional fields (tags 6-9) & omitted tag 5 ---

func TestSceneInfo_Firmware327Fields(t *testing.T) {
	var payload bytes.Buffer
	// Tag 1: CurrentLayer (LWW ID)
	var curLayer bytes.Buffer
	writeTaggedID(&curLayer, 1, CrdtID{0, 1})
	writeTaggedID(&curLayer, 2, CrdtID{0, 11})
	writeSubblock(&payload, 1, curLayer.Bytes())

	// Omit tags 2, 3, and 5 (PR #59 scenario: firmware 3.27 skips paper_size).

	// Tag 6: Viewport (LWW double rect)
	var vpRect bytes.Buffer
	for _, v := range []float64{0, 10, 1404, 1872} {
		_ = binary.Write(&vpRect, binary.LittleEndian, math.Float64bits(v))
	}
	var vpSub bytes.Buffer
	writeTaggedID(&vpSub, 1, CrdtID{1, 2})
	writeSubblock(&vpSub, 2, vpRect.Bytes())
	writeSubblock(&payload, 6, vpSub.Bytes())

	// Tag 7: PaperSizeRaw (double pair)
	var rawPair bytes.Buffer
	_ = binary.Write(&rawPair, binary.LittleEndian, math.Float64bits(1620.0))
	_ = binary.Write(&rawPair, binary.LittleEndian, math.Float64bits(2160.0))
	writeSubblock(&payload, 7, rawPair.Bytes())

	// Tag 8: PaperSizeLWW (LWW double pair)
	var lwwPairSub bytes.Buffer
	writeTaggedID(&lwwPairSub, 1, CrdtID{1, 3})
	writeSubblock(&lwwPairSub, 2, rawPair.Bytes())
	writeSubblock(&payload, 8, lwwPairSub.Bytes())

	// Tag 9: UnknownByte9 (LWW subblock byte)
	var b9Sub bytes.Buffer
	writeTaggedID(&b9Sub, 1, CrdtID{1, 15})
	writeSubblock(&b9Sub, 2, []byte{2})
	writeSubblock(&payload, 9, b9Sub.Bytes())

	var stream bytes.Buffer
	stream.WriteString(HeaderV6)
	stream.Write(wrapMainBlock(BlockTypeSceneInfo, 0, 1, payload.Bytes()))

	blocks, err := ReadBlocks(bytes.NewReader(stream.Bytes()))
	if err != nil {
		t.Fatalf("ReadBlocks error: %v", err)
	}
	si, ok := blocks[0].(*SceneInfoBlock)
	if !ok {
		t.Fatalf("blocks[0] = %T, want *SceneInfoBlock", blocks[0])
	}
	if si.PaperSize != nil {
		t.Errorf("PaperSize = %v, want nil", si.PaperSize)
	}
	if si.Viewport == nil || si.Viewport.Value != (Rectangle{X: 0, Y: 10, W: 1404, H: 1872}) {
		t.Errorf("Viewport = %+v, want {0 10 1404 1872}", si.Viewport)
	}
	if si.PaperSizeRaw == nil || *si.PaperSizeRaw != [2]float64{1620, 2160} {
		t.Errorf("PaperSizeRaw = %+v, want [1620 2160]", si.PaperSizeRaw)
	}
	if si.PaperSizeLWW == nil || si.PaperSizeLWW.Value != [2]float64{1620, 2160} {
		t.Errorf("PaperSizeLWW = %+v, want [1620 2160]", si.PaperSizeLWW)
	}
	if si.UnknownByte9 == nil || si.UnknownByte9.Value != 2 {
		t.Errorf("UnknownByte9 = %+v, want 2", si.UnknownByte9)
	}
	if len(si.ExtraData) != 0 {
		t.Errorf("ExtraData = %x, want empty", si.ExtraData)
	}
}

// --- PR #54: Native image blocks 0x0E & 0x0F, tombstones, second-pass resolution ---

func TestImageBlocks_AndSecondPassResolution(t *testing.T) {
	rawUUID := []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10}

	// Build a SceneImageItemBlock (0x0F) placed BEFORE SceneImageInfoBlock (0x0E)
	// to verify second-pass filename lookup.
	var imgVal bytes.Buffer
	imgVal.WriteByte(ItemTypeImage)
	writeLwwBytes(&imgVal, 1, CrdtID{1, 1}, rawUUID)
	writeTaggedID(&imgVal, 2, CrdtID{1, 2})

	var verts bytes.Buffer
	writeVaruint(&verts, 16)
	for _, f := range []float32{
		-100, 200, 0, 0,
		300, 200, 1, 0,
		300, 500, 1, 1,
		-100, 500, 0, 1,
	} {
		_ = binary.Write(&verts, binary.LittleEndian, math.Float32bits(f))
	}
	writeSubblock(&imgVal, 3, verts.Bytes())

	var unkInts bytes.Buffer
	writeVaruint(&unkInts, 6)
	for _, u := range []uint32{0, 1, 2, 2, 3, 0} {
		_ = binary.Write(&unkInts, binary.LittleEndian, u)
	}
	writeSubblock(&imgVal, 4, unkInts.Bytes())
	writeTaggedID(&imgVal, 5, CrdtID{1, 9}) // optional move_id

	// Deleted placement tombstone (no subblock 6)
	var tombPayload bytes.Buffer
	writeTaggedID(&tombPayload, 1, RootID)
	writeTaggedID(&tombPayload, 2, CrdtID{1, 9})
	writeTaggedID(&tombPayload, 3, EndMarker)
	writeTaggedID(&tombPayload, 4, EndMarker)
	writeTaggedInt(&tombPayload, 5, 1)

	// Live placement referencing tombstone as LeftID
	var itemPayload bytes.Buffer
	writeTaggedID(&itemPayload, 1, RootID)
	writeTaggedID(&itemPayload, 2, CrdtID{1, 10})
	writeTaggedID(&itemPayload, 3, CrdtID{1, 9})
	writeTaggedID(&itemPayload, 4, EndMarker)
	writeTaggedInt(&itemPayload, 5, 0)
	writeSubblock(&itemPayload, 6, imgVal.Bytes())

	// SceneImageInfoBlock (0x0E)
	var entry bytes.Buffer
	entry.Write(rawUUID)
	writeLwwString(&entry, 1, CrdtID{1, 1}, "diagram.png")
	writeLwwBytes(&entry, 2, CrdtID{1, 1}, []byte{0x11, 0x00})

	var infoList bytes.Buffer
	writeVaruint(&infoList, 1)
	writeSubblock(&infoList, 0, entry.Bytes())

	var infoPayload bytes.Buffer
	writeSubblock(&infoPayload, 1, infoList.Bytes())

	// Malformed image item (bad UUID length) should become UnreadableBlock
	var badImgVal bytes.Buffer
	badImgVal.WriteByte(ItemTypeImage)
	writeLwwBytes(&badImgVal, 1, CrdtID{1, 1}, []byte{0x01, 0x02})
	var badItemPayload bytes.Buffer
	writeTaggedID(&badItemPayload, 1, RootID)
	writeTaggedID(&badItemPayload, 2, CrdtID{1, 99})
	writeTaggedID(&badItemPayload, 3, EndMarker)
	writeTaggedID(&badItemPayload, 4, EndMarker)
	writeTaggedInt(&badItemPayload, 5, 0)
	writeSubblock(&badItemPayload, 6, badImgVal.Bytes())

	var stream bytes.Buffer
	stream.WriteString(HeaderV6)
	stream.Write(wrapMainBlock(BlockTypeSceneImageItem, 2, 2, tombPayload.Bytes()))
	stream.Write(wrapMainBlock(BlockTypeSceneImageItem, 2, 2, itemPayload.Bytes()))
	stream.Write(wrapMainBlock(BlockTypeSceneImageInfo, 3, 3, infoPayload.Bytes()))
	stream.Write(wrapMainBlock(BlockTypeSceneImageItem, 2, 2, badItemPayload.Bytes()))

	tree, err := ReadTree(bytes.NewReader(stream.Bytes()))
	if err != nil {
		t.Fatalf("ReadTree error: %v", err)
	}
	if len(tree.Unreadable) != 1 {
		t.Fatalf("len(tree.Unreadable) = %d, want 1 (malformed UUID)", len(tree.Unreadable))
	}

	s, err := tree.Summarize()
	if err != nil {
		t.Fatalf("Summarize error: %v", err)
	}
	if s.Images != 1 {
		t.Fatalf("Summary.Images = %d, want 1", s.Images)
	}

	var found *Image
	_ = tree.Walk(func(item SceneItem) error {
		if img, ok := item.(*Image); ok {
			found = img
		}
		return nil
	})
	if found == nil {
		t.Fatal("SceneTree.Walk(imageStream) found no *Image item, want 1")
	}
	if found.Filename != "diagram.png" {
		t.Errorf("Image.Filename = %q, want %q", found.Filename, "diagram.png")
	}
	if found.MoveID == nil || *found.MoveID != (CrdtID{1, 9}) {
		t.Errorf("Image.MoveID = %+v, want CrdtId(1, 9)", found.MoveID)
	}
	rect, ok := found.BoundingRect()
	if !ok || rect != (Rectangle{X: -100, Y: 200, W: 400, H: 300}) {
		t.Errorf("Image.BoundingRect(%+v) = %+v, %v; want {-100 200 400 300}, true", found.Vertices, rect, ok)
	}

	// Verify SVG rendering with both linked and embedded image modes.
	tmpDir := t.TempDir()
	pngPath := filepath.Join(tmpDir, "diagram.png")
	if err := os.WriteFile(pngPath, []byte("fakepng"), 0o600); err != nil {
		t.Fatal(err)
	}

	var linkedSVG bytes.Buffer
	if err := RenderSVG(tree, &linkedSVG, SVGOptions{ImagesDir: tmpDir}); err != nil {
		t.Fatalf("RenderSVG linked error: %v", err)
	}
	if !strings.Contains(linkedSVG.String(), `<image x="602.00" y="200.00" width="400.00" height="300.00" href="`+pngPath+`"/>`) {
		t.Errorf("linked SVG missing expected <image>:\n%s", linkedSVG.String())
	}

	var embedSVG bytes.Buffer
	if err := RenderSVG(tree, &embedSVG, SVGOptions{ImagesDir: tmpDir, EmbedImages: true}); err != nil {
		t.Fatalf("RenderSVG embed error: %v", err)
	}
	if !strings.Contains(embedSVG.String(), `href="data:image/png;base64,`) {
		t.Errorf("embedded SVG missing base64 data URI:\n%s", embedSVG.String())
	}
}

// --- PRs #56, #57, #61: ParagraphStyleFields, unknown styles, and FormatMarkdown ---

func TestParagraphStylesAndFormatMarkdown(t *testing.T) {
	f2Heading := uint8(2)
	f3Heading := uint32(3)
	f2List := uint8(3)
	f3NumNested1 := uint32(0x21) // level 1 numbered
	f3Bullet2 := uint32(2)       // level 2 bullet

	doc := &TextDocument{
		Paragraphs: []Paragraph{
			{
				Contents: []CrdtStr{{Text: "Title", FontWeight: "normal", FontStyle: "normal"}},
				Style:    LwwValue[ParagraphStyle]{Value: ParagraphStyleHeading},
			},
			{
				Contents: []CrdtStr{{Text: "Section", FontWeight: "normal", FontStyle: "normal"}},
				Style:    LwwValue[ParagraphStyle]{Value: ParagraphStyleBold},
				Fields:   &ParagraphStyleFields{Field2: &f2Heading, Field3: &f3Heading},
			},
			{
				Contents: []CrdtStr{{Text: "Item One", FontWeight: "bold", FontStyle: "normal"}},
				Style:    LwwValue[ParagraphStyle]{Value: ParagraphStyleNumbered},
			},
			{
				Contents: []CrdtStr{{Text: "Subitem", FontWeight: "normal", FontStyle: "italic"}},
				Style:    LwwValue[ParagraphStyle]{Value: ParagraphStyleNumberedNested},
				Fields:   &ParagraphStyleFields{Field2: &f2List, Field3: &f3NumNested1},
			},
			{
				Contents: []CrdtStr{{Text: "Deep bullet", FontWeight: "normal", FontStyle: "normal"}},
				Style:    LwwValue[ParagraphStyle]{Value: ParagraphStyleBullet2},
				Fields:   &ParagraphStyleFields{Field2: &f2List, Field3: &f3Bullet2},
			},
			{
				Contents: []CrdtStr{{Text: "Done task", FontWeight: "normal", FontStyle: "normal"}},
				Style:    LwwValue[ParagraphStyle]{Value: ParagraphStyleCheckboxChecked},
			},
		},
	}

	highlights := []*GlyphRange{{Text: "Important quote"}}
	got := FormatMarkdown(doc, highlights)
	want := strings.Join([]string{
		"# Title",
		"## Section",
		"1. **Item One**",
		"  1. *Subitem*",
		"    - Deep bullet",
		"- [x] Done task",
		"",
		"## Highlights",
		"> Important quote",
		"",
	}, "\n")
	if got != want {
		t.Errorf("FormatMarkdown(%+v, %+v) =\n%s\nwant:\n%s", doc, highlights, got, want)
	}
}

func TestReadTextFormat_PreservesUnknownStyleAndFields(t *testing.T) {
	// Subblock 2 containing: field 1 = 99 (unknown style), field 2 = 3, field 3 = 0x22, plus extra byte 0xFF.
	var fmtSub bytes.Buffer
	writeTaggedByte(&fmtSub, 1, 99)
	writeTaggedByte(&fmtSub, 2, 3)
	writeTaggedInt(&fmtSub, 3, 0x22)
	fmtSub.WriteByte(0xFF)

	var entry bytes.Buffer
	writeCrdtID(&entry, CrdtID{1, 5})
	writeTaggedID(&entry, 1, CrdtID{1, 6})
	writeSubblock(&entry, 2, fmtSub.Bytes())

	reader := NewTaggedBlockReader(bytes.NewReader(entry.Bytes()))
	cid, style, fields, extra, err := readTextFormat(reader)
	if err != nil {
		t.Fatalf("readTextFormat error: %v", err)
	}
	if cid != (CrdtID{1, 5}) {
		t.Errorf("charID = %v, want CrdtId(1, 5)", cid)
	}
	if style.Value != ParagraphStyle(99) {
		t.Errorf("style = %d, want 99 (preserved unknown code)", style.Value)
	}
	lvl, ok := fields.ListLevel()
	if !ok || lvl != 2 {
		t.Errorf("ParagraphStyleFields(%+v).ListLevel() = %d, %v; want 2, true", fields, lvl, ok)
	}
	if !bytes.Equal(extra, []byte{0xFF}) {
		t.Errorf("extra = %x, want ff", extra)
	}
}

func TestRenderSVG_ShaderRGBAOpacity(t *testing.T) {
	tree := NewSceneTree()
	layer := NewGroup(CrdtID{0, 11})
	tree.nodes[layer.NodeID] = layer
	_ = tree.AddItem(CrdtSequenceItem[SceneItem]{
		ItemID: CrdtID{0, 12}, LeftID: EndMarker, RightID: EndMarker, Value: layer, HasValue: true,
	}, RootID)
	_ = tree.AddItem(CrdtSequenceItem[SceneItem]{
		ItemID: CrdtID{1, 1}, LeftID: EndMarker, RightID: EndMarker,
		Value: &Line{
			Color:     PenColorBlue,
			Tool:      PenShader,
			ColorRGBA: &RGBA{R: 48, G: 74, B: 224, A: 77},
			Points:    []Point{{X: 0, Y: 10, Width: 12}, {X: 50, Y: 10, Width: 12}},
		},
		HasValue: true,
	}, layer.NodeID)

	var buf bytes.Buffer
	if err := RenderSVG(tree, &buf, SVGOptions{}); err != nil {
		t.Fatalf("RenderSVG error: %v", err)
	}
	// 77 / 255 = 0.30196 -> "0.30" (not double-faded).
	if !strings.Contains(buf.String(), `stroke="#304ae0"`) || !strings.Contains(buf.String(), `stroke-opacity="0.30"`) {
		t.Errorf("unexpected shader SVG:\n%s", buf.String())
	}
}
