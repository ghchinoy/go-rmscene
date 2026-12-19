package rmscene

import (
	"fmt"
	"math"
)

// Top-level .rm v6 block type constants.
const (
	BlockTypeMigrationInfo  uint8 = 0x00
	BlockTypeSceneTree      uint8 = 0x01
	BlockTypeTreeNode       uint8 = 0x02
	BlockTypeSceneGlyphItem uint8 = 0x03
	BlockTypeSceneGroupItem uint8 = 0x04
	BlockTypeSceneLineItem  uint8 = 0x05
	BlockTypeSceneTextItem  uint8 = 0x06
	BlockTypeRootText       uint8 = 0x07
	BlockTypeSceneTombstone uint8 = 0x08
	BlockTypeAuthorIDs      uint8 = 0x09
	BlockTypePageInfo       uint8 = 0x0A
	BlockTypeSceneInfo      uint8 = 0x0D
	BlockTypeSceneImageInfo uint8 = 0x0E
	BlockTypeSceneImageItem uint8 = 0x0F
)

// Item sub-types inside SceneItemBlock subblock 6.
const (
	ItemTypeGlyph uint8 = 0x01
	ItemTypeGroup uint8 = 0x02
	ItemTypeLine  uint8 = 0x03
	ItemTypeText  uint8 = 0x05
	ItemTypeImage uint8 = 0x07
)

// Block is implemented by all top-level .rm v6 blocks.
type Block interface {
	BlockType() uint8
}

// UnreadableBlock captures any unknown or malformed block without aborting the stream.
type UnreadableBlock struct {
	Info  MainBlockInfo
	Error string
	Data  []byte
}

func (b *UnreadableBlock) BlockType() uint8 { return b.Info.BlockType }

// MigrationInfoBlock (0x00)
type MigrationInfoBlock struct {
	MigrationID CrdtID
	IsDevice    bool
	Unknown     bool
	ExtraData   []byte
}

func (*MigrationInfoBlock) BlockType() uint8 { return BlockTypeMigrationInfo }

// SceneTreeBlock (0x01)
type SceneTreeBlock struct {
	TreeID    CrdtID
	NodeID    CrdtID
	IsUpdate  bool
	ParentID  CrdtID
	ExtraData []byte
}

func (*SceneTreeBlock) BlockType() uint8 { return BlockTypeSceneTree }

// TreeNodeBlock (0x02)
type TreeNodeBlock struct {
	Group     *Group
	ExtraData []byte
}

func (*TreeNodeBlock) BlockType() uint8 { return BlockTypeTreeNode }

// AuthorIDsBlock (0x09)
type AuthorIDsBlock struct {
	AuthorUUIDs map[uint16]string
	ExtraData   []byte
}

func (*AuthorIDsBlock) BlockType() uint8 { return BlockTypeAuthorIDs }

// PageInfoBlock (0x0A)
type PageInfoBlock struct {
	LoadsCount        uint32
	MergesCount       uint32
	TextCharsCount    uint32
	TextLinesCount    uint32
	TypeFolioUseCount uint32
	ExtraData         []byte
}

func (*PageInfoBlock) BlockType() uint8 { return BlockTypePageInfo }

// SceneInfoBlock (0x0D)
type SceneInfoBlock struct {
	CurrentLayer        LwwValue[CrdtID]
	BackgroundVisible   *LwwValue[bool]
	RootDocumentVisible *LwwValue[bool]
	PaperSize           *[2]uint32
	// Firmware 3.27+ optional fields (tags 6–9).
	Viewport     *LwwValue[Rectangle]
	PaperSizeRaw *[2]float64
	PaperSizeLWW *LwwValue[[2]float64]
	UnknownByte9 *LwwValue[uint8]
	ExtraData    []byte
}

func (*SceneInfoBlock) BlockType() uint8 { return BlockTypeSceneInfo }

// SceneImageInfoBlock (0x0E) declares image assets by UUID.
type SceneImageInfoBlock struct {
	Images    map[string]*ImageInfo
	ExtraData []byte
}

func (*SceneImageInfoBlock) BlockType() uint8 { return BlockTypeSceneImageInfo }

// SceneImageItemBlock (0x0F) places an image asset in the scene tree.
type SceneImageItemBlock struct {
	ParentID       CrdtID
	Item           CrdtSequenceItem[*Image]
	ExtraValueData []byte
	ExtraData      []byte
}

func (*SceneImageItemBlock) BlockType() uint8 { return BlockTypeSceneImageItem }

// SceneGlyphItemBlock (0x03)
type SceneGlyphItemBlock struct {
	ParentID       CrdtID
	Item           CrdtSequenceItem[*GlyphRange]
	ExtraValueData []byte
	ExtraData      []byte
}

func (*SceneGlyphItemBlock) BlockType() uint8 { return BlockTypeSceneGlyphItem }

// SceneGroupItemBlock (0x04)
type SceneGroupItemBlock struct {
	ParentID       CrdtID
	Item           CrdtSequenceItem[CrdtID]
	ExtraValueData []byte
	ExtraData      []byte
}

func (*SceneGroupItemBlock) BlockType() uint8 { return BlockTypeSceneGroupItem }

// SceneLineItemBlock (0x05)
type SceneLineItemBlock struct {
	ParentID       CrdtID
	Item           CrdtSequenceItem[*Line]
	ExtraValueData []byte
	ExtraData      []byte
}

func (*SceneLineItemBlock) BlockType() uint8 { return BlockTypeSceneLineItem }

// SceneTextItemBlock (0x06)
type SceneTextItemBlock struct {
	ParentID  CrdtID
	Item      CrdtSequenceItem[any]
	ExtraData []byte
}

func (*SceneTextItemBlock) BlockType() uint8 { return BlockTypeSceneTextItem }

// SceneTombstoneItemBlock (0x08)
type SceneTombstoneItemBlock struct {
	ParentID  CrdtID
	Item      CrdtSequenceItem[any]
	ExtraData []byte
}

func (*SceneTombstoneItemBlock) BlockType() uint8 { return BlockTypeSceneTombstone }

// RootTextBlock (0x07)
type RootTextBlock struct {
	BlockID   CrdtID
	Value     *Text
	ExtraData []byte
}

func (*RootTextBlock) BlockType() uint8 { return BlockTypeRootText }

// ReadNextBlock reads the next top-level block from r, returning (nil, nil) at EOF.
func ReadNextBlock(r *TaggedBlockReader) (Block, error) {
	info, err := r.BeginBlock()
	if err != nil || info == nil {
		return nil, err
	}

	var block Block
	var parseErr error
	switch info.BlockType {
	case BlockTypeMigrationInfo:
		block, parseErr = readMigrationInfoBlock(r)
	case BlockTypeSceneTree:
		block, parseErr = readSceneTreeBlock(r)
	case BlockTypeTreeNode:
		block, parseErr = readTreeNodeBlock(r)
	case BlockTypeSceneGlyphItem:
		block, parseErr = readSceneGlyphItemBlock(r)
	case BlockTypeSceneGroupItem:
		block, parseErr = readSceneGroupItemBlock(r)
	case BlockTypeSceneLineItem:
		block, parseErr = readSceneLineItemBlock(r, info.CurrentVersion)
	case BlockTypeSceneTextItem:
		block, parseErr = readSceneGenericItemBlock(r, BlockTypeSceneTextItem)
	case BlockTypeSceneTombstone:
		block, parseErr = readSceneGenericItemBlock(r, BlockTypeSceneTombstone)
	case BlockTypeRootText:
		block, parseErr = readRootTextBlock(r)
	case BlockTypeAuthorIDs:
		block, parseErr = readAuthorIDsBlock(r)
	case BlockTypePageInfo:
		block, parseErr = readPageInfoBlock(r)
	case BlockTypeSceneInfo:
		block, parseErr = readSceneInfoBlock(r)
	case BlockTypeSceneImageInfo:
		block, parseErr = readSceneImageInfoBlock(r)
	case BlockTypeSceneImageItem:
		block, parseErr = readSceneImageItemBlock(r)
	default:
		raw, err := r.Data.ReadBytes(int(info.Size))
		if err != nil {
			_ = r.EndBlock()
			return nil, err
		}
		block = &UnreadableBlock{
			Info:  *info,
			Error: fmt.Sprintf("unknown block type 0x%02X", info.BlockType),
			Data:  raw,
		}
	}

	if parseErr != nil {
		// Rewind to block start and return an UnreadableBlock matching rmscene's resilience.
		_ = r.Data.SeekTo(info.Offset)
		raw, readErr := r.Data.ReadBytes(int(info.Size))
		_ = r.EndBlock()
		if readErr != nil {
			return nil, readErr
		}
		return &UnreadableBlock{
			Info:  *info,
			Error: parseErr.Error(),
			Data:  raw,
		}, nil
	}

	if err := r.EndBlock(); err != nil {
		return nil, err
	}
	if len(info.ExtraData) > 0 {
		setBlockExtraData(block, info.ExtraData)
	}
	return block, nil
}

func setBlockExtraData(block Block, extra []byte) {
	switch b := block.(type) {
	case *MigrationInfoBlock:
		b.ExtraData = extra
	case *SceneTreeBlock:
		b.ExtraData = extra
	case *TreeNodeBlock:
		b.ExtraData = extra
	case *AuthorIDsBlock:
		b.ExtraData = extra
	case *PageInfoBlock:
		b.ExtraData = extra
	case *SceneInfoBlock:
		b.ExtraData = extra
	case *SceneImageInfoBlock:
		b.ExtraData = extra
	case *SceneImageItemBlock:
		b.ExtraData = extra
	case *SceneGlyphItemBlock:
		b.ExtraData = extra
	case *SceneGroupItemBlock:
		b.ExtraData = extra
	case *SceneLineItemBlock:
		b.ExtraData = extra
	case *SceneTextItemBlock:
		b.ExtraData = extra
	case *SceneTombstoneItemBlock:
		b.ExtraData = extra
	case *RootTextBlock:
		b.ExtraData = extra
	}
}

func readMigrationInfoBlock(r *TaggedBlockReader) (*MigrationInfoBlock, error) {
	id, err := r.ReadID(1)
	if err != nil {
		return nil, err
	}
	isDev, err := r.ReadBool(2)
	if err != nil {
		return nil, err
	}
	var unk bool
	if r.BytesRemainingInBlock() > 0 {
		unk, err = r.ReadBool(3)
		if err != nil {
			return nil, err
		}
	}
	return &MigrationInfoBlock{MigrationID: id, IsDevice: isDev, Unknown: unk}, nil
}

func readSceneTreeBlock(r *TaggedBlockReader) (*SceneTreeBlock, error) {
	treeID, err := r.ReadID(1)
	if err != nil {
		return nil, err
	}
	nodeID, err := r.ReadID(2)
	if err != nil {
		return nil, err
	}
	isUpdate, err := r.ReadBool(3)
	if err != nil {
		return nil, err
	}
	var parentID CrdtID
	_, err = r.ReadSubblock(4, func(*SubBlockInfo) error {
		var err error
		parentID, err = r.ReadID(1)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &SceneTreeBlock{TreeID: treeID, NodeID: nodeID, IsUpdate: isUpdate, ParentID: parentID}, nil
}

func readTreeNodeBlock(r *TaggedBlockReader) (*TreeNodeBlock, error) {
	nodeID, err := r.ReadID(1)
	if err != nil {
		return nil, err
	}
	label, err := r.ReadLwwString(2)
	if err != nil {
		return nil, err
	}
	visible, err := r.ReadLwwBool(3)
	if err != nil {
		return nil, err
	}
	g := NewGroup(nodeID)
	g.Label = label
	g.Visible = visible

	if r.BytesRemainingInBlock() > 0 && r.HasSubblock(7) {
		aid, err := r.ReadLwwID(7)
		if err != nil {
			return nil, err
		}
		g.AnchorID = &aid
	}
	if r.BytesRemainingInBlock() > 0 && r.HasSubblock(8) {
		at, err := r.ReadLwwByte(8)
		if err != nil {
			return nil, err
		}
		g.AnchorType = &at
	}
	if r.BytesRemainingInBlock() > 0 && r.HasSubblock(9) {
		ath, err := r.ReadLwwFloat(9)
		if err != nil {
			return nil, err
		}
		g.AnchorThreshold = &ath
	}
	if r.BytesRemainingInBlock() > 0 && r.HasSubblock(10) {
		aox, err := r.ReadLwwFloat(10)
		if err != nil {
			return nil, err
		}
		g.AnchorOriginX = &aox
	}
	return &TreeNodeBlock{Group: g}, nil
}

func readAuthorIDsBlock(r *TaggedBlockReader) (*AuthorIDsBlock, error) {
	n, err := r.Data.ReadVaruint()
	if err != nil {
		return nil, err
	}
	if err := r.Data.checkAvailable(n, minSubblockSize); err != nil {
		return nil, err
	}
	out := make(map[uint16]string, n)
	for i := uint64(0); i < n; i++ {
		_, err := r.ReadSubblock(0, func(*SubBlockInfo) error {
			uuidLen, err := r.Data.ReadVaruint()
			if err != nil {
				return err
			}
			if uuidLen != 16 {
				return fmt.Errorf("rmscene: expected 16-byte UUID, got %d", uuidLen)
			}
			b, err := r.Data.ReadBytes(16)
			if err != nil {
				return err
			}
			aid, err := r.Data.ReadUint16()
			if err != nil {
				return err
			}
			out[aid] = formatUUIDLE(b)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return &AuthorIDsBlock{AuthorUUIDs: out}, nil
}

func formatUUIDLE(b []byte) string {
	// Match Python uuid.UUID(bytes_le=b) formatting.
	return fmt.Sprintf("%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		b[3], b[2], b[1], b[0],
		b[5], b[4],
		b[7], b[6],
		b[8], b[9],
		b[10], b[11], b[12], b[13], b[14], b[15],
	)
}

func readPageInfoBlock(r *TaggedBlockReader) (*PageInfoBlock, error) {
	loads, err := r.ReadInt(1)
	if err != nil {
		return nil, err
	}
	merges, err := r.ReadInt(2)
	if err != nil {
		return nil, err
	}
	chars, err := r.ReadInt(3)
	if err != nil {
		return nil, err
	}
	lines, err := r.ReadInt(4)
	if err != nil {
		return nil, err
	}
	var tf uint32
	if r.BytesRemainingInBlock() > 0 && r.Data.CheckTag(5, TagByte4) {
		tf, err = r.ReadInt(5)
		if err != nil {
			return nil, err
		}
	}
	return &PageInfoBlock{
		LoadsCount:        loads,
		MergesCount:       merges,
		TextCharsCount:    chars,
		TextLinesCount:    lines,
		TypeFolioUseCount: tf,
	}, nil
}

func readSceneInfoBlock(r *TaggedBlockReader) (*SceneInfoBlock, error) {
	curLayer, err := r.ReadLwwID(1)
	if err != nil {
		return nil, err
	}
	out := &SceneInfoBlock{CurrentLayer: curLayer}
	if r.HasSubblock(2) {
		v, err := r.ReadLwwBool(2)
		if err != nil {
			return nil, err
		}
		out.BackgroundVisible = &v
	}
	if r.HasSubblock(3) {
		v, err := r.ReadLwwBool(3)
		if err != nil {
			return nil, err
		}
		out.RootDocumentVisible = &v
	}
	if r.HasSubblock(5) {
		p, err := r.ReadIntPair(5)
		if err != nil {
			return nil, err
		}
		out.PaperSize = &p
	}
	if r.HasSubblock(6) {
		vp, err := r.ReadLwwDoubleRect(6)
		if err != nil {
			return nil, err
		}
		out.Viewport = &vp
	}
	if r.HasSubblock(7) {
		raw, err := r.ReadDoublePair(7)
		if err != nil {
			return nil, err
		}
		out.PaperSizeRaw = &raw
	}
	if r.HasSubblock(8) {
		lww, err := r.ReadLwwDoublePair(8)
		if err != nil {
			return nil, err
		}
		out.PaperSizeLWW = &lww
	}
	if r.HasSubblock(9) {
		b9, err := r.ReadLwwSubblockByte(9)
		if err != nil {
			return nil, err
		}
		out.UnknownByte9 = &b9
	}
	return out, nil
}

func readSceneImageInfoBlock(r *TaggedBlockReader) (*SceneImageInfoBlock, error) {
	images := make(map[string]*ImageInfo)
	_, err := r.ReadSubblock(1, func(*SubBlockInfo) error {
		n, err := r.Data.ReadVaruint()
		if err != nil {
			return err
		}
		for i := uint64(0); i < n; i++ {
			_, err := r.ReadSubblock(0, func(*SubBlockInfo) error {
				rawUUID, err := r.Data.ReadBytes(AssetIDBytes)
				if err != nil {
					return err
				}
				filename, err := r.ReadLwwString(1)
				if err != nil {
					return err
				}
				flags, err := r.ReadLwwBytes(2)
				if err != nil {
					return err
				}
				images[formatUUIDLE(rawUUID)] = &ImageInfo{
					Filename: filename,
					Flags:    flags,
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &SceneImageInfoBlock{Images: images}, nil
}

func readSceneImageItemBlock(r *TaggedBlockReader) (*SceneImageItemBlock, error) {
	parentID, itemID, leftID, rightID, delLen, err := readSceneItemHeader(r)
	if err != nil {
		return nil, err
	}
	blk := &SceneImageItemBlock{
		ParentID: parentID,
		Item: CrdtSequenceItem[*Image]{
			ItemID:        itemID,
			LeftID:        leftID,
			RightID:       rightID,
			DeletedLength: delLen,
		},
	}
	if r.HasSubblock(6) {
		sb, err := r.ReadSubblock(6, func(*SubBlockInfo) error {
			it, err := r.Data.ReadUint8()
			if err != nil {
				return err
			}
			if it != ItemTypeImage {
				return fmt.Errorf("rmscene: expected image item type 0x%02X, got 0x%02X", ItemTypeImage, it)
			}
			img, err := readImage(r)
			if err != nil {
				return err
			}
			blk.Item.Value = img
			blk.Item.HasValue = true
			return nil
		})
		if err != nil {
			return nil, err
		}
		blk.ExtraValueData = sb.ExtraData
	}
	return blk, nil
}

func readImage(r *TaggedBlockReader) (*Image, error) {
	assetID, err := r.ReadLwwBytes(1)
	if err != nil {
		return nil, err
	}
	if len(assetID.Value) != AssetIDBytes {
		return nil, fmt.Errorf("rmscene: image asset id is %d bytes, expected %d", len(assetID.Value), AssetIDBytes)
	}
	ts, err := r.ReadID(2)
	if err != nil {
		return nil, err
	}

	var vertices []ImageVertex
	_, err = r.ReadSubblock(3, func(*SubBlockInfo) error {
		numFloats, err := r.Data.ReadVaruint()
		if err != nil {
			return err
		}
		if numFloats == 0 || numFloats%4 != 0 {
			return fmt.Errorf("rmscene: image vertex data is not a whole number of (x, y, u, v) tuples: %d floats", numFloats)
		}
		if err := r.Data.checkAvailable(numFloats, 4); err != nil {
			return err
		}
		count := int(numFloats / 4)
		vertices = make([]ImageVertex, count)
		for i := 0; i < count; i++ {
			x, err := r.Data.ReadFloat32()
			if err != nil {
				return err
			}
			y, err := r.Data.ReadFloat32()
			if err != nil {
				return err
			}
			u, err := r.Data.ReadFloat32()
			if err != nil {
				return err
			}
			v, err := r.Data.ReadFloat32()
			if err != nil {
				return err
			}
			vertices[i] = ImageVertex{X: x, Y: y, U: u, V: v}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var unknownInts []uint32
	_, err = r.ReadSubblock(4, func(*SubBlockInfo) error {
		numInts, err := r.Data.ReadVaruint()
		if err != nil {
			return err
		}
		if err := r.Data.checkAvailable(numInts, 4); err != nil {
			return err
		}
		unknownInts = make([]uint32, numInts)
		for i := uint64(0); i < numInts; i++ {
			v, err := r.Data.ReadUint32()
			if err != nil {
				return err
			}
			unknownInts[i] = v
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	moveID, err := r.ReadIDOptional(5)
	if err != nil {
		return nil, err
	}

	return &Image{
		UUID:        assetID,
		Vertices:    vertices,
		Timestamp:   ts,
		MoveID:      moveID,
		UnknownInts: unknownInts,
	}, nil
}

func readSceneItemHeader(r *TaggedBlockReader) (parentID, itemID, leftID, rightID CrdtID, deletedLen uint32, err error) {
	if parentID, err = r.ReadID(1); err != nil {
		return
	}
	if itemID, err = r.ReadID(2); err != nil {
		return
	}
	if leftID, err = r.ReadID(3); err != nil {
		return
	}
	if rightID, err = r.ReadID(4); err != nil {
		return
	}
	deletedLen, err = r.ReadInt(5)
	return
}

func readSceneGlyphItemBlock(r *TaggedBlockReader) (*SceneGlyphItemBlock, error) {
	parentID, itemID, leftID, rightID, delLen, err := readSceneItemHeader(r)
	if err != nil {
		return nil, err
	}
	blk := &SceneGlyphItemBlock{
		ParentID: parentID,
		Item: CrdtSequenceItem[*GlyphRange]{
			ItemID:        itemID,
			LeftID:        leftID,
			RightID:       rightID,
			DeletedLength: delLen,
		},
	}
	if r.HasSubblock(6) {
		sb, err := r.ReadSubblock(6, func(*SubBlockInfo) error {
			it, err := r.Data.ReadUint8()
			if err != nil {
				return err
			}
			if it != ItemTypeGlyph {
				return fmt.Errorf("rmscene: expected glyph item type 0x%02X, got 0x%02X", ItemTypeGlyph, it)
			}
			gr, err := readGlyphRange(r)
			if err != nil {
				return err
			}
			blk.Item.Value = gr
			blk.Item.HasValue = true
			return nil
		})
		if err != nil {
			return nil, err
		}
		blk.ExtraValueData = sb.ExtraData
	}
	return blk, nil
}

func readGlyphRange(r *TaggedBlockReader) (*GlyphRange, error) {
	start, err := r.ReadIntOptional(2)
	if err != nil {
		return nil, err
	}
	lengthOpt, err := r.ReadIntOptional(3)
	if err != nil {
		return nil, err
	}
	colorID, err := r.ReadInt(4)
	if err != nil {
		return nil, err
	}
	text, err := r.ReadString(5)
	if err != nil {
		return nil, err
	}
	length := uint32(len(text))
	if lengthOpt != nil {
		length = *lengthOpt
	}

	var rects []Rectangle
	_, err = r.ReadSubblock(6, func(*SubBlockInfo) error {
		n, err := r.Data.ReadVaruint()
		if err != nil {
			return err
		}
		if err := r.Data.checkAvailable(n, 4*8); err != nil {
			return err
		}
		rects = make([]Rectangle, n)
		for i := uint64(0); i < n; i++ {
			x, err := r.Data.ReadFloat64()
			if err != nil {
				return err
			}
			y, err := r.Data.ReadFloat64()
			if err != nil {
				return err
			}
			w, err := r.Data.ReadFloat64()
			if err != nil {
				return err
			}
			h, err := r.Data.ReadFloat64()
			if err != nil {
				return err
			}
			rects[i] = Rectangle{X: x, Y: y, W: w, H: h}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	rgba, err := r.ReadColorOptional(10)
	if err != nil {
		return nil, err
	}
	return &GlyphRange{
		Start:      start,
		Length:     length,
		Text:       text,
		Color:      PenColor(colorID),
		Rectangles: rects,
		ColorRGBA:  rgba,
	}, nil
}

func readSceneGroupItemBlock(r *TaggedBlockReader) (*SceneGroupItemBlock, error) {
	parentID, itemID, leftID, rightID, delLen, err := readSceneItemHeader(r)
	if err != nil {
		return nil, err
	}
	blk := &SceneGroupItemBlock{
		ParentID: parentID,
		Item: CrdtSequenceItem[CrdtID]{
			ItemID:        itemID,
			LeftID:        leftID,
			RightID:       rightID,
			DeletedLength: delLen,
		},
	}
	if r.HasSubblock(6) {
		sb, err := r.ReadSubblock(6, func(*SubBlockInfo) error {
			it, err := r.Data.ReadUint8()
			if err != nil {
				return err
			}
			if it != ItemTypeGroup {
				return fmt.Errorf("rmscene: expected group item type 0x%02X, got 0x%02X", ItemTypeGroup, it)
			}
			val, err := r.ReadID(2)
			if err != nil {
				return err
			}
			blk.Item.Value = val
			blk.Item.HasValue = true
			return nil
		})
		if err != nil {
			return nil, err
		}
		blk.ExtraValueData = sb.ExtraData
	}
	return blk, nil
}

func readSceneLineItemBlock(r *TaggedBlockReader, version uint8) (*SceneLineItemBlock, error) {
	parentID, itemID, leftID, rightID, delLen, err := readSceneItemHeader(r)
	if err != nil {
		return nil, err
	}
	blk := &SceneLineItemBlock{
		ParentID: parentID,
		Item: CrdtSequenceItem[*Line]{
			ItemID:        itemID,
			LeftID:        leftID,
			RightID:       rightID,
			DeletedLength: delLen,
		},
	}
	if r.HasSubblock(6) {
		sb, err := r.ReadSubblock(6, func(*SubBlockInfo) error {
			it, err := r.Data.ReadUint8()
			if err != nil {
				return err
			}
			if it != ItemTypeLine {
				return fmt.Errorf("rmscene: expected line item type 0x%02X, got 0x%02X", ItemTypeLine, it)
			}
			line, err := readLine(r, version)
			if err != nil {
				return err
			}
			blk.Item.Value = line
			blk.Item.HasValue = true
			return nil
		})
		if err != nil {
			return nil, err
		}
		blk.ExtraValueData = sb.ExtraData
	}
	return blk, nil
}

func readLine(r *TaggedBlockReader, version uint8) (*Line, error) {
	toolID, err := r.ReadInt(1)
	if err != nil {
		return nil, err
	}
	colorID, err := r.ReadInt(2)
	if err != nil {
		return nil, err
	}
	thicknessScale, err := r.ReadDouble(3)
	if err != nil {
		return nil, err
	}
	startingLen, err := r.ReadFloat(4)
	if err != nil {
		return nil, err
	}

	var ptSize int64
	switch version {
	case 1:
		ptSize = 0x18
	case 2:
		ptSize = 0x0E
	default:
		return nil, fmt.Errorf("rmscene: unsupported line version %d", version)
	}

	var points []Point
	_, err = r.ReadSubblock(5, func(sb *SubBlockInfo) error {
		if sb.Size%ptSize != 0 {
			return fmt.Errorf("rmscene: point data size %d not divisible by %d", sb.Size, ptSize)
		}
		count := int(sb.Size / ptSize)
		if err := r.Data.checkAvailable(uint64(count), uint64(ptSize)); err != nil {
			return err
		}
		points = make([]Point, count)
		for i := 0; i < count; i++ {
			pt, err := readPoint(r.Data, version)
			if err != nil {
				return err
			}
			points[i] = pt
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Tag 6: unused timestamp
	if _, err := r.ReadID(6); err != nil {
		return nil, err
	}

	moveID, err := r.ReadIDOptional(7)
	if err != nil {
		return nil, err
	}

	rgba, err := r.ReadColorOptional(8)
	if err != nil {
		return nil, err
	}

	return &Line{
		Color:          PenColor(colorID),
		Tool:           Pen(toolID),
		Points:         points,
		ThicknessScale: thicknessScale,
		StartingLength: startingLen,
		MoveID:         moveID,
		ColorRGBA:      rgba,
	}, nil
}

func readPoint(d *DataStream, version uint8) (Point, error) {
	x, err := d.ReadFloat32()
	if err != nil {
		return Point{}, err
	}
	y, err := d.ReadFloat32()
	if err != nil {
		return Point{}, err
	}
	if version == 1 {
		speedF, err := d.ReadFloat32()
		if err != nil {
			return Point{}, err
		}
		dirF, err := d.ReadFloat32()
		if err != nil {
			return Point{}, err
		}
		widthF, err := d.ReadFloat32()
		if err != nil {
			return Point{}, err
		}
		pressF, err := d.ReadFloat32()
		if err != nil {
			return Point{}, err
		}
		return Point{
			X:         x,
			Y:         y,
			Speed:     uint16(math.Round(float64(speedF * 4))),
			Direction: uint8(math.Round(255 * float64(dirF) / (math.Pi * 2))),
			Width:     uint16(math.Round(float64(widthF * 4))),
			Pressure:  uint8(math.Round(float64(pressF * 255))),
		}, nil
	}
	speed, err := d.ReadUint16()
	if err != nil {
		return Point{}, err
	}
	width, err := d.ReadUint16()
	if err != nil {
		return Point{}, err
	}
	dir, err := d.ReadUint8()
	if err != nil {
		return Point{}, err
	}
	press, err := d.ReadUint8()
	if err != nil {
		return Point{}, err
	}
	return Point{
		X:         x,
		Y:         y,
		Speed:     speed,
		Direction: dir,
		Width:     width,
		Pressure:  press,
	}, nil
}

func readSceneGenericItemBlock(r *TaggedBlockReader, blockType uint8) (Block, error) {
	parentID, itemID, leftID, rightID, delLen, err := readSceneItemHeader(r)
	if err != nil {
		return nil, err
	}
	item := CrdtSequenceItem[any]{
		ItemID:        itemID,
		LeftID:        leftID,
		RightID:       rightID,
		DeletedLength: delLen,
	}
	if blockType == BlockTypeSceneTextItem {
		return &SceneTextItemBlock{ParentID: parentID, Item: item}, nil
	}
	return &SceneTombstoneItemBlock{ParentID: parentID, Item: item}, nil
}

func readRootTextBlock(r *TaggedBlockReader) (*RootTextBlock, error) {
	blockID, err := r.ReadID(1)
	if err != nil {
		return nil, err
	}

	var textItems []CrdtSequenceItem[TextItemValue]
	styles := make(map[CrdtID]LwwValue[ParagraphStyle])
	styleFields := make(map[CrdtID]ParagraphStyleFields)
	styleExtraData := make(map[CrdtID][]byte)

	_, err = r.ReadSubblock(2, func(*SubBlockInfo) error {
		// Subblock 1: Text items
		_, err := r.ReadSubblock(1, func(*SubBlockInfo) error {
			_, err := r.ReadSubblock(1, func(*SubBlockInfo) error {
				n, err := r.Data.ReadVaruint()
				if err != nil {
					return err
				}
				if err := r.Data.checkAvailable(n, minSubblockSize); err != nil {
					return err
				}
				textItems = make([]CrdtSequenceItem[TextItemValue], 0, n)
				for i := uint64(0); i < n; i++ {
					ti, err := readTextItem(r)
					if err != nil {
						return err
					}
					textItems = append(textItems, ti)
				}
				return nil
			})
			return err
		})
		if err != nil {
			return err
		}

		// Subblock 2: Paragraph styles
		_, err = r.ReadSubblock(2, func(*SubBlockInfo) error {
			_, err := r.ReadSubblock(1, func(*SubBlockInfo) error {
				n, err := r.Data.ReadVaruint()
				if err != nil {
					return err
				}
				for i := uint64(0); i < n; i++ {
					cid, style, fields, extra, err := readTextFormat(r)
					if err != nil {
						return err
					}
					styles[cid] = style
					if fields != nil {
						styleFields[cid] = *fields
					}
					if len(extra) > 0 {
						styleExtraData[cid] = extra
					}
				}
				return nil
			})
			return err
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	var posX, posY float64
	_, err = r.ReadSubblock(3, func(*SubBlockInfo) error {
		var err error
		if posX, err = r.Data.ReadFloat64(); err != nil {
			return err
		}
		posY, err = r.Data.ReadFloat64()
		return err
	})
	if err != nil {
		return nil, err
	}

	width, err := r.ReadFloat(4)
	if err != nil {
		return nil, err
	}

	return &RootTextBlock{
		BlockID: blockID,
		Value: &Text{
			Items:          NewCrdtSequence(textItems),
			Styles:         styles,
			StyleFields:    styleFields,
			StyleExtraData: styleExtraData,
			PosX:           posX,
			PosY:           posY,
			Width:          width,
		},
	}, nil
}

func readTextItem(r *TaggedBlockReader) (CrdtSequenceItem[TextItemValue], error) {
	var out CrdtSequenceItem[TextItemValue]
	_, err := r.ReadSubblock(0, func(*SubBlockInfo) error {
		itemID, err := r.ReadID(2)
		if err != nil {
			return err
		}
		leftID, err := r.ReadID(3)
		if err != nil {
			return err
		}
		rightID, err := r.ReadID(4)
		if err != nil {
			return err
		}
		delLen, err := r.ReadInt(5)
		if err != nil {
			return err
		}
		var val TextItemValue
		if r.HasSubblock(6) {
			txt, fmtCode, err := r.ReadStringWithFormat(6)
			if err != nil {
				return err
			}
			val.Text = txt
			if fmtCode != nil {
				val.Text = ""
				val.FormatCode = fmtCode
			}
		}
		out = CrdtSequenceItem[TextItemValue]{
			ItemID:        itemID,
			LeftID:        leftID,
			RightID:       rightID,
			DeletedLength: delLen,
			Value:         val,
			HasValue:      true,
		}
		return nil
	})
	return out, err
}

func readTextFormat(r *TaggedBlockReader) (CrdtID, LwwValue[ParagraphStyle], *ParagraphStyleFields, []byte, error) {
	charID, err := r.Data.ReadCrdtID()
	if err != nil {
		return CrdtID{}, LwwValue[ParagraphStyle]{}, nil, nil, err
	}
	ts, err := r.ReadID(1)
	if err != nil {
		return CrdtID{}, LwwValue[ParagraphStyle]{}, nil, nil, err
	}
	var style ParagraphStyle
	var fields *ParagraphStyleFields
	sb, err := r.ReadSubblock(2, func(*SubBlockInfo) error {
		// Field 1 is tagged byte 0x11 (decimal 17) followed by the style code.
		code, err := r.ReadTaggedByte(1)
		if err != nil {
			return err
		}
		style = ParagraphStyle(code)

		f2, err := r.ReadByteOptional(2)
		if err != nil {
			return err
		}
		f3, err := r.ReadIntOptional(3)
		if err != nil {
			return err
		}
		if f2 != nil || f3 != nil {
			fields = &ParagraphStyleFields{Field2: f2, Field3: f3}
		}
		return nil
	})
	if err != nil {
		return CrdtID{}, LwwValue[ParagraphStyle]{}, nil, nil, err
	}
	return charID, LwwValue[ParagraphStyle]{Timestamp: ts, Value: style}, fields, sb.ExtraData, nil
}
