package rmscene

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"runtime"
	"strings"
	"testing"
)

// boundsPageV6 builds a valid v6 page that reaches every length- or count-prefixed reader.
func boundsPageV6() []byte {
	layerID := CrdtID{0, 11}
	rawUUID := []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10}

	itemHeader := func(itemID CrdtID) *bytes.Buffer {
		var buf bytes.Buffer
		writeTaggedID(&buf, 1, layerID)
		writeTaggedID(&buf, 2, itemID)
		writeTaggedID(&buf, 3, EndMarker)
		writeTaggedID(&buf, 4, EndMarker)
		writeTaggedInt(&buf, 5, 0)
		return &buf
	}

	var author bytes.Buffer
	writeVaruint(&author, uint64(len(rawUUID)))
	author.Write(rawUUID)
	_ = binary.Write(&author, binary.LittleEndian, uint16(1))
	var authors bytes.Buffer
	writeVaruint(&authors, 1)
	writeSubblock(&authors, 0, author.Bytes())

	var parent bytes.Buffer
	writeTaggedID(&parent, 1, RootID)
	var sceneTree bytes.Buffer
	writeTaggedID(&sceneTree, 1, layerID)
	writeTaggedID(&sceneTree, 2, CrdtID{0, 0})
	writeTaggedByte(&sceneTree, 3, 1)
	writeSubblock(&sceneTree, 4, parent.Bytes())

	var visible bytes.Buffer
	writeTaggedID(&visible, 1, CrdtID{0, 0})
	writeTaggedByte(&visible, 2, 1)
	var treeNode bytes.Buffer
	writeTaggedID(&treeNode, 1, layerID)
	writeLwwString(&treeNode, 2, CrdtID{0, 12}, "Layer 1")
	writeSubblock(&treeNode, 3, visible.Bytes())

	var groupVal bytes.Buffer
	groupVal.WriteByte(ItemTypeGroup)
	writeTaggedID(&groupVal, 2, layerID)
	var group bytes.Buffer
	writeTaggedID(&group, 1, RootID)
	writeTaggedID(&group, 2, CrdtID{0, 13})
	writeTaggedID(&group, 3, EndMarker)
	writeTaggedID(&group, 4, EndMarker)
	writeTaggedInt(&group, 5, 0)
	writeSubblock(&group, 6, groupVal.Bytes())

	var pts bytes.Buffer
	for i := 0; i < 4; i++ {
		_ = binary.Write(&pts, binary.LittleEndian, float32(i))
		_ = binary.Write(&pts, binary.LittleEndian, float32(2*i))
		_ = binary.Write(&pts, binary.LittleEndian, uint16(0))
		_ = binary.Write(&pts, binary.LittleEndian, uint16(12))
		pts.WriteByte(0)
		pts.WriteByte(0)
	}
	var lineVal bytes.Buffer
	lineVal.WriteByte(ItemTypeLine)
	writeTaggedInt(&lineVal, 1, uint32(PenFineliner2))
	writeTaggedInt(&lineVal, 2, uint32(PenColorBlack))
	writeTaggedDouble(&lineVal, 3, 2.0)
	writeTaggedFloat(&lineVal, 4, 0.0)
	writeSubblock(&lineVal, 5, pts.Bytes())
	writeTaggedID(&lineVal, 6, CrdtID{0, 1})
	line := itemHeader(CrdtID{1, 20})
	writeSubblock(line, 6, lineVal.Bytes())

	var glyphText bytes.Buffer
	writeVaruint(&glyphText, 5)
	glyphText.WriteByte(1)
	glyphText.WriteString("quote")
	var rects bytes.Buffer
	writeVaruint(&rects, 1)
	for _, f := range []float64{10, 20, 30, 40} {
		_ = binary.Write(&rects, binary.LittleEndian, math.Float64bits(f))
	}
	var glyphVal bytes.Buffer
	glyphVal.WriteByte(ItemTypeGlyph)
	writeTaggedInt(&glyphVal, 2, 0)
	writeTaggedInt(&glyphVal, 3, 5)
	writeTaggedInt(&glyphVal, 4, uint32(PenColorYellow))
	writeSubblock(&glyphVal, 5, glyphText.Bytes())
	writeSubblock(&glyphVal, 6, rects.Bytes())
	glyph := itemHeader(CrdtID{1, 21})
	writeSubblock(glyph, 6, glyphVal.Bytes())

	var textStr bytes.Buffer
	writeVaruint(&textStr, 5)
	textStr.WriteByte(1)
	textStr.WriteString("hello")
	var textItem bytes.Buffer
	writeTaggedID(&textItem, 2, CrdtID{1, 30})
	writeTaggedID(&textItem, 3, EndMarker)
	writeTaggedID(&textItem, 4, EndMarker)
	writeTaggedInt(&textItem, 5, 0)
	writeSubblock(&textItem, 6, textStr.Bytes())
	var textItems bytes.Buffer
	writeVaruint(&textItems, 1)
	writeSubblock(&textItems, 0, textItem.Bytes())
	var textItemsOuter bytes.Buffer
	writeSubblock(&textItemsOuter, 1, textItems.Bytes())

	var styleCode bytes.Buffer
	writeTaggedByte(&styleCode, 1, uint8(ParagraphStylePlain))
	var styles bytes.Buffer
	writeVaruint(&styles, 1)
	writeCrdtID(&styles, EndMarker)
	writeTaggedID(&styles, 1, CrdtID{1, 31})
	writeSubblock(&styles, 2, styleCode.Bytes())
	var stylesOuter bytes.Buffer
	writeSubblock(&stylesOuter, 1, styles.Bytes())

	var textBody bytes.Buffer
	writeSubblock(&textBody, 1, textItemsOuter.Bytes())
	writeSubblock(&textBody, 2, stylesOuter.Bytes())
	var textPos bytes.Buffer
	_ = binary.Write(&textPos, binary.LittleEndian, math.Float64bits(-468))
	_ = binary.Write(&textPos, binary.LittleEndian, math.Float64bits(234))
	var rootText bytes.Buffer
	writeTaggedID(&rootText, 1, CrdtID{0, 0})
	writeSubblock(&rootText, 2, textBody.Bytes())
	writeSubblock(&rootText, 3, textPos.Bytes())
	writeTaggedFloat(&rootText, 4, 936)

	var imageEntry bytes.Buffer
	imageEntry.Write(rawUUID)
	writeLwwString(&imageEntry, 1, CrdtID{1, 1}, "diagram.png")
	writeLwwBytes(&imageEntry, 2, CrdtID{1, 1}, []byte{0x11, 0x00})
	var imageList bytes.Buffer
	writeVaruint(&imageList, 1)
	writeSubblock(&imageList, 0, imageEntry.Bytes())
	var imageInfo bytes.Buffer
	writeSubblock(&imageInfo, 1, imageList.Bytes())

	var verts bytes.Buffer
	writeVaruint(&verts, 16)
	for i := 0; i < 16; i++ {
		_ = binary.Write(&verts, binary.LittleEndian, math.Float32bits(float32(i)))
	}
	var ints bytes.Buffer
	writeVaruint(&ints, uint64(len(DefaultImageInts)))
	for _, u := range DefaultImageInts {
		_ = binary.Write(&ints, binary.LittleEndian, u)
	}
	var imageVal bytes.Buffer
	imageVal.WriteByte(ItemTypeImage)
	writeLwwBytes(&imageVal, 1, CrdtID{1, 1}, rawUUID)
	writeTaggedID(&imageVal, 2, CrdtID{1, 2})
	writeSubblock(&imageVal, 3, verts.Bytes())
	writeSubblock(&imageVal, 4, ints.Bytes())
	image := itemHeader(CrdtID{1, 22})
	writeSubblock(image, 6, imageVal.Bytes())

	var page bytes.Buffer
	page.WriteString(HeaderV6)
	page.Write(wrapMainBlock(BlockTypeAuthorIDs, 1, 1, authors.Bytes()))
	page.Write(wrapMainBlock(BlockTypeSceneTree, 1, 1, sceneTree.Bytes()))
	page.Write(wrapMainBlock(BlockTypeTreeNode, 1, 2, treeNode.Bytes()))
	page.Write(wrapMainBlock(BlockTypeSceneGroupItem, 1, 1, group.Bytes()))
	page.Write(wrapMainBlock(BlockTypeSceneLineItem, 2, 2, line.Bytes()))
	page.Write(wrapMainBlock(BlockTypeSceneGlyphItem, 1, 1, glyph.Bytes()))
	page.Write(wrapMainBlock(BlockTypeRootText, 1, 1, rootText.Bytes()))
	page.Write(wrapMainBlock(BlockTypeSceneImageInfo, 3, 3, imageInfo.Bytes()))
	page.Write(wrapMainBlock(BlockTypeSceneImageItem, 2, 2, image.Bytes()))
	page.Write(wrapMainBlock(0xEE, 1, 1, make([]byte, 8)))
	return page.Bytes()
}

// boundsPageV5 builds a valid v5 page with one layer holding one two-point stroke.
func boundsPageV5() []byte {
	var page bytes.Buffer
	page.WriteString(HeaderV5)
	for _, u := range []uint32{1, 1, uint32(PenFineliner1), uint32(PenColorBlack), 0, math.Float32bits(2), 0, 2} {
		_ = binary.Write(&page, binary.LittleEndian, u)
	}
	for i := 0; i < 2*6; i++ {
		_ = binary.Write(&page, binary.LittleEndian, math.Float32bits(float32(i)))
	}
	return page.Bytes()
}

// readTreeAllocs parses data and reports the bytes allocated while doing so and any panic.
func readTreeAllocs(data []byte) (allocated uint64, panicked any) {
	defer func() { panicked = recover() }()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, _ = ReadTree(bytes.NewReader(data))
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc, nil
}

func TestReadTree_CorruptLengthsDoNotExhaustMemory(t *testing.T) {
	// A valid page allocates a few KiB; before lengths were bounded, one corrupt byte requested GiBs.
	const maxAlloc = 1 << 20

	// Wherever a uint32 length or a varuint count starts, one of these turns it into a huge value.
	patterns := [][]byte{
		{0xFF},
		{0x7F},
		{0xFF, 0xFF, 0xFF, 0xFF},
		{0xFF, 0xFF, 0xFF, 0x7F},
		// A multiple of both point sizes and of 4, so it gets past the divisibility checks.
		{0xA8, 0xFF, 0xFF, 0xFF},
	}

	tests := []struct {
		name           string
		page           []byte
		wantUnreadable int
		wantLines      int
	}{
		{name: "v6", page: boundsPageV6(), wantUnreadable: 1, wantLines: 1},
		{name: "v5", page: boundsPageV5(), wantUnreadable: 0, wantLines: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tree, err := ReadTree(bytes.NewReader(tc.page))
			if err != nil {
				t.Fatalf("ReadTree(valid %s page) error: %v", tc.name, err)
			}
			s, err := tree.Summarize()
			if err != nil {
				t.Fatalf("Summarize(valid %s page) error: %v", tc.name, err)
			}
			if s.UnreadableCount != tc.wantUnreadable || s.Lines != tc.wantLines {
				t.Fatalf("valid %s page: unreadable = %d, lines = %d; want %d, %d",
					tc.name, s.UnreadableCount, s.Lines, tc.wantUnreadable, tc.wantLines)
			}

			for _, pattern := range patterns {
				for off := range tc.page {
					data := bytes.Clone(tc.page)
					copy(data[off:], pattern)
					allocated, panicked := readTreeAllocs(data)
					if panicked != nil {
						t.Fatalf("ReadTree(%s page with % x at offset %d) panicked: %v", tc.name, pattern, off, panicked)
					}
					if allocated > maxAlloc {
						t.Fatalf("ReadTree(%s page with % x at offset %d) allocated %d bytes, want <= %d",
							tc.name, pattern, off, allocated, maxAlloc)
					}
				}
			}
		})
	}
}

func TestDataStream_ReadBytes_Bounds(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		n       int
		wantErr error
	}{
		{name: "exact", input: "abcd", n: 4},
		{name: "one_past_end", input: "abcd", n: 5, wantErr: io.ErrUnexpectedEOF},
		{name: "far_past_end", input: "abcd", n: math.MaxInt32, wantErr: io.ErrUnexpectedEOF},
		{name: "at_end", input: "", n: 1, wantErr: io.EOF},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewDataStream(strings.NewReader(tc.input)).ReadBytes(tc.n)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ReadBytes(%d) on %q error = %v, want %v", tc.n, tc.input, err, tc.wantErr)
			}
			if err == nil && string(got) != tc.input {
				t.Errorf("ReadBytes(%d) on %q = %q, want %q", tc.n, tc.input, got, tc.input)
			}
		})
	}

	if _, err := NewDataStream(strings.NewReader("abcd")).ReadBytes(-1); err == nil {
		t.Errorf("ReadBytes(-1) = nil error, want error")
	}
}
