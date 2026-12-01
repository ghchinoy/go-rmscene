package rmscene

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
)

// TaggedBlockWriter writes structured .rm v6 blocks, subblocks, and tagged values.
type TaggedBlockWriter struct {
	w io.Writer
}

// NewTaggedBlockWriter wraps an io.Writer for emitting .rm v6 binary streams.
func NewTaggedBlockWriter(w io.Writer) *TaggedBlockWriter {
	return &TaggedBlockWriter{w: w}
}

// WriteHeader writes the 43-byte .rm v6 file header.
func (tw *TaggedBlockWriter) WriteHeader() error {
	_, err := io.WriteString(tw.w, HeaderV6)
	return err
}

func (tw *TaggedBlockWriter) writeBytes(b []byte) error {
	_, err := tw.w.Write(b)
	return err
}

func (tw *TaggedBlockWriter) writeUint8(v uint8) error {
	var b [1]byte
	b[0] = v
	return tw.writeBytes(b[:])
}

func (tw *TaggedBlockWriter) writeBoolRaw(v bool) error {
	if v {
		return tw.writeUint8(1)
	}
	return tw.writeUint8(0)
}

func (tw *TaggedBlockWriter) writeUint16(v uint16) error {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], v)
	return tw.writeBytes(b[:])
}

func (tw *TaggedBlockWriter) writeUint32(v uint32) error {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	return tw.writeBytes(b[:])
}

func (tw *TaggedBlockWriter) writeFloat32(v float32) error {
	return tw.writeUint32(math.Float32bits(v))
}

func (tw *TaggedBlockWriter) writeFloat64(v float64) error {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], math.Float64bits(v))
	return tw.writeBytes(b[:])
}

func (tw *TaggedBlockWriter) writeVaruint(v uint64) error {
	for {
		b := byte(v & 0x7F)
		v >>= 7
		if v != 0 {
			b |= 0x80
		}
		if err := tw.writeUint8(b); err != nil {
			return err
		}
		if v == 0 {
			return nil
		}
	}
}

func (tw *TaggedBlockWriter) writeCrdtID(id CrdtID) error {
	if err := tw.writeUint8(id.Part1); err != nil {
		return err
	}
	return tw.writeVaruint(id.Part2)
}

func (tw *TaggedBlockWriter) writeTag(index uint64, tt TagType) error {
	return tw.writeVaruint((index << 4) | uint64(tt))
}

// WriteID writes a tagged CrdtID.
func (tw *TaggedBlockWriter) WriteID(index uint64, id CrdtID) error {
	if err := tw.writeTag(index, TagID); err != nil {
		return err
	}
	return tw.writeCrdtID(id)
}

// WriteBool writes a tagged 1-byte boolean.
func (tw *TaggedBlockWriter) WriteBool(index uint64, v bool) error {
	if err := tw.writeTag(index, TagByte1); err != nil {
		return err
	}
	return tw.writeBoolRaw(v)
}

// WriteTaggedByte writes a tagged uint8.
func (tw *TaggedBlockWriter) WriteTaggedByte(index uint64, v uint8) error {
	if err := tw.writeTag(index, TagByte1); err != nil {
		return err
	}
	return tw.writeUint8(v)
}

// WriteInt writes a tagged little-endian uint32.
func (tw *TaggedBlockWriter) WriteInt(index uint64, v uint32) error {
	if err := tw.writeTag(index, TagByte4); err != nil {
		return err
	}
	return tw.writeUint32(v)
}

// WriteFloat writes a tagged little-endian float32.
func (tw *TaggedBlockWriter) WriteFloat(index uint64, v float32) error {
	if err := tw.writeTag(index, TagByte4); err != nil {
		return err
	}
	return tw.writeFloat32(v)
}

// WriteDouble writes a tagged little-endian float64.
func (tw *TaggedBlockWriter) WriteDouble(index uint64, v float64) error {
	if err := tw.writeTag(index, TagByte8); err != nil {
		return err
	}
	return tw.writeFloat64(v)
}

// WriteColor writes an RGBA value packed as a little-endian BGRA uint32.
func (tw *TaggedBlockWriter) WriteColor(index uint64, c RGBA) error {
	packed := (uint32(c.A) << 24) | (uint32(c.R) << 16) | (uint32(c.G) << 8) | uint32(c.B)
	return tw.WriteInt(index, packed)
}

// WriteBytes writes an opaque length-prefixed subblock of raw bytes.
func (tw *TaggedBlockWriter) WriteBytes(index uint64, raw []byte) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		return sub.writeBytes(raw)
	})
}

// WriteLwwBytes writes a Last-Write-Wins opaque bytes subblock.
func (tw *TaggedBlockWriter) WriteLwwBytes(index uint64, v LwwValue[[]byte]) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.WriteID(1, v.Timestamp); err != nil {
			return err
		}
		return sub.WriteBytes(2, v.Value)
	})
}

// WriteSubblock buffers fn's output and writes it as a length-prefixed subblock.
func (tw *TaggedBlockWriter) WriteSubblock(index uint64, fn func(*TaggedBlockWriter) error) error {
	var buf bytes.Buffer
	sub := NewTaggedBlockWriter(&buf)
	if err := fn(sub); err != nil {
		return err
	}
	if err := tw.writeTag(index, TagLength4); err != nil {
		return err
	}
	if err := tw.writeUint32(uint32(buf.Len())); err != nil {
		return err
	}
	return tw.writeBytes(buf.Bytes())
}

// WriteString writes a UTF-8 string subblock.
func (tw *TaggedBlockWriter) WriteString(index uint64, s string) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.writeVaruint(uint64(len(s))); err != nil {
			return err
		}
		if err := sub.writeBoolRaw(true); err != nil {
			return err
		}
		return sub.writeBytes([]byte(s))
	})
}

// WriteStringWithFormat writes a string subblock with an optional inline format code.
func (tw *TaggedBlockWriter) WriteStringWithFormat(index uint64, s string, fmtCode *int) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.writeVaruint(uint64(len(s))); err != nil {
			return err
		}
		if err := sub.writeBoolRaw(true); err != nil {
			return err
		}
		if err := sub.writeBytes([]byte(s)); err != nil {
			return err
		}
		if fmtCode != nil {
			return sub.WriteInt(2, uint32(*fmtCode))
		}
		return nil
	})
}

// WriteLwwBool writes a Last-Write-Wins boolean subblock.
func (tw *TaggedBlockWriter) WriteLwwBool(index uint64, v LwwValue[bool]) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.WriteID(1, v.Timestamp); err != nil {
			return err
		}
		return sub.WriteBool(2, v.Value)
	})
}

// WriteLwwByte writes a Last-Write-Wins byte subblock.
func (tw *TaggedBlockWriter) WriteLwwByte(index uint64, v LwwValue[uint8]) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.WriteID(1, v.Timestamp); err != nil {
			return err
		}
		return sub.WriteTaggedByte(2, v.Value)
	})
}

// WriteLwwFloat writes a Last-Write-Wins float32 subblock.
func (tw *TaggedBlockWriter) WriteLwwFloat(index uint64, v LwwValue[float32]) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.WriteID(1, v.Timestamp); err != nil {
			return err
		}
		return sub.WriteFloat(2, v.Value)
	})
}

// WriteLwwID writes a Last-Write-Wins CrdtID subblock.
func (tw *TaggedBlockWriter) WriteLwwID(index uint64, v LwwValue[CrdtID]) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.WriteID(1, v.Timestamp); err != nil {
			return err
		}
		return sub.WriteID(2, v.Value)
	})
}

// WriteLwwString writes a Last-Write-Wins string subblock.
func (tw *TaggedBlockWriter) WriteLwwString(index uint64, v LwwValue[string]) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.WriteID(1, v.Timestamp); err != nil {
			return err
		}
		return sub.WriteString(2, v.Value)
	})
}

// WriteIntPair writes a subblock containing two little-endian uint32 values.
func (tw *TaggedBlockWriter) WriteIntPair(index uint64, p [2]uint32) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.writeUint32(p[0]); err != nil {
			return err
		}
		return sub.writeUint32(p[1])
	})
}

// WriteDoublePair writes a subblock containing two little-endian float64 values.
func (tw *TaggedBlockWriter) WriteDoublePair(index uint64, p [2]float64) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.writeFloat64(p[0]); err != nil {
			return err
		}
		return sub.writeFloat64(p[1])
	})
}

// WriteLwwDoublePair writes an LWW subblock containing two float64 values.
func (tw *TaggedBlockWriter) WriteLwwDoublePair(index uint64, v LwwValue[[2]float64]) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.WriteID(1, v.Timestamp); err != nil {
			return err
		}
		return sub.WriteDoublePair(2, v.Value)
	})
}

// WriteLwwDoubleRect writes an LWW subblock containing four float64 values (x, y, w, h).
func (tw *TaggedBlockWriter) WriteLwwDoubleRect(index uint64, v LwwValue[Rectangle]) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.WriteID(1, v.Timestamp); err != nil {
			return err
		}
		return sub.WriteSubblock(2, func(r *TaggedBlockWriter) error {
			if err := r.writeFloat64(v.Value.X); err != nil {
				return err
			}
			if err := r.writeFloat64(v.Value.Y); err != nil {
				return err
			}
			if err := r.writeFloat64(v.Value.W); err != nil {
				return err
			}
			return r.writeFloat64(v.Value.H)
		})
	})
}

// WriteLwwSubblockByte writes an LWW uint8 wrapped in subblock 2.
func (tw *TaggedBlockWriter) WriteLwwSubblockByte(index uint64, v LwwValue[uint8]) error {
	return tw.WriteSubblock(index, func(sub *TaggedBlockWriter) error {
		if err := sub.WriteID(1, v.Timestamp); err != nil {
			return err
		}
		return sub.WriteSubblock(2, func(b *TaggedBlockWriter) error {
			return b.writeUint8(v.Value)
		})
	})
}

// WriteMainBlock writes a top-level block header and payload.
func (tw *TaggedBlockWriter) WriteMainBlock(blockType, minVer, curVer uint8, payload []byte) error {
	if err := tw.writeUint32(uint32(len(payload))); err != nil {
		return err
	}
	if err := tw.writeUint8(0); err != nil {
		return err
	}
	if err := tw.writeUint8(minVer); err != nil {
		return err
	}
	if err := tw.writeUint8(curVer); err != nil {
		return err
	}
	if err := tw.writeUint8(blockType); err != nil {
		return err
	}
	return tw.writeBytes(payload)
}

// WriteBlocks writes a complete .rm v6 stream (43-byte header + blocks) to w.
func WriteBlocks(w io.Writer, blocks []Block) error {
	tw := NewTaggedBlockWriter(w)
	if err := tw.WriteHeader(); err != nil {
		return err
	}
	for _, blk := range blocks {
		if err := writeBlock(tw, blk); err != nil {
			return err
		}
	}
	return nil
}

func writeBlock(tw *TaggedBlockWriter, blk Block) error {
	if u, ok := blk.(*UnreadableBlock); ok {
		// Preserve the original block's min/current versions (ricklupton/rmscene PR #58).
		return tw.WriteMainBlock(u.Info.BlockType, u.Info.MinVersion, u.Info.CurrentVersion, u.Data)
	}

	var buf bytes.Buffer
	bw := NewTaggedBlockWriter(&buf)
	var minVer, curVer uint8 = 1, 1
	var extra []byte

	switch b := blk.(type) {
	case *AuthorIDsBlock:
		if err := writeAuthorIDsBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	case *MigrationInfoBlock:
		if err := writeMigrationInfoBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	case *PageInfoBlock:
		minVer, curVer = 0, 1
		if err := writePageInfoBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	case *SceneTreeBlock:
		if err := writeSceneTreeBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	case *TreeNodeBlock:
		if b.Group != nil && (b.Group.AnchorID != nil || b.Group.AnchorType != nil || b.Group.AnchorThreshold != nil || b.Group.AnchorOriginX != nil) {
			curVer = 2
		}
		if err := writeTreeNodeBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	case *SceneGroupItemBlock:
		if err := writeSceneGroupItemBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	case *SceneLineItemBlock:
		minVer, curVer = 2, 2
		if err := writeSceneLineItemBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	case *SceneGlyphItemBlock:
		if err := writeSceneGlyphItemBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	case *SceneTextItemBlock:
		if err := writeSceneItemHeader(bw, b.ParentID, b.Item.ItemID, b.Item.LeftID, b.Item.RightID, b.Item.DeletedLength); err != nil {
			return err
		}
		extra = b.ExtraData
	case *SceneTombstoneItemBlock:
		if err := writeSceneItemHeader(bw, b.ParentID, b.Item.ItemID, b.Item.LeftID, b.Item.RightID, b.Item.DeletedLength); err != nil {
			return err
		}
		extra = b.ExtraData
	case *SceneInfoBlock:
		minVer, curVer = 0, 1
		if err := writeSceneInfoBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	case *SceneImageInfoBlock:
		minVer, curVer = 3, 3
		if err := writeSceneImageInfoBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	case *SceneImageItemBlock:
		minVer, curVer = 2, 2
		if err := writeSceneImageItemBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	case *RootTextBlock:
		if err := writeRootTextBlock(bw, b); err != nil {
			return err
		}
		extra = b.ExtraData
	default:
		return fmt.Errorf("rmscene: writing block type 0x%02X (%T) is not supported", blk.BlockType(), blk)
	}

	if len(extra) > 0 {
		if err := bw.writeBytes(extra); err != nil {
			return err
		}
	}
	return tw.WriteMainBlock(blk.BlockType(), minVer, curVer, buf.Bytes())
}

func parseUUIDLE(s string) ([]byte, error) {
	clean := strings.ReplaceAll(strings.TrimSpace(s), "-", "")
	if len(clean) != 32 {
		return nil, fmt.Errorf("rmscene: invalid UUID %q", s)
	}
	b, err := hex.DecodeString(clean)
	if err != nil {
		return nil, fmt.Errorf("rmscene: invalid UUID %q: %w", s, err)
	}
	// Convert canonical big-endian UUID bytes into mixed-endian bytes_le.
	return []byte{
		b[3], b[2], b[1], b[0],
		b[5], b[4],
		b[7], b[6],
		b[8], b[9],
		b[10], b[11], b[12], b[13], b[14], b[15],
	}, nil
}

func writeAuthorIDsBlock(w *TaggedBlockWriter, b *AuthorIDsBlock) error {
	keys := make([]int, 0, len(b.AuthorUUIDs))
	for k := range b.AuthorUUIDs {
		keys = append(keys, int(k))
	}
	sort.Ints(keys)

	if err := w.writeVaruint(uint64(len(keys))); err != nil {
		return err
	}
	for _, k := range keys {
		aid := uint16(k)
		raw, err := parseUUIDLE(b.AuthorUUIDs[aid])
		if err != nil {
			return err
		}
		if err := w.WriteSubblock(0, func(sub *TaggedBlockWriter) error {
			if err := sub.writeVaruint(uint64(len(raw))); err != nil {
				return err
			}
			if err := sub.writeBytes(raw); err != nil {
				return err
			}
			return sub.writeUint16(aid)
		}); err != nil {
			return err
		}
	}
	return nil
}

func writeMigrationInfoBlock(w *TaggedBlockWriter, b *MigrationInfoBlock) error {
	if err := w.WriteID(1, b.MigrationID); err != nil {
		return err
	}
	if err := w.WriteBool(2, b.IsDevice); err != nil {
		return err
	}
	if b.Unknown {
		return w.WriteBool(3, b.Unknown)
	}
	return nil
}

func writePageInfoBlock(w *TaggedBlockWriter, b *PageInfoBlock) error {
	if err := w.WriteInt(1, b.LoadsCount); err != nil {
		return err
	}
	if err := w.WriteInt(2, b.MergesCount); err != nil {
		return err
	}
	if err := w.WriteInt(3, b.TextCharsCount); err != nil {
		return err
	}
	if err := w.WriteInt(4, b.TextLinesCount); err != nil {
		return err
	}
	if b.TypeFolioUseCount > 0 {
		return w.WriteInt(5, b.TypeFolioUseCount)
	}
	return nil
}

func writeSceneTreeBlock(w *TaggedBlockWriter, b *SceneTreeBlock) error {
	if err := w.WriteID(1, b.TreeID); err != nil {
		return err
	}
	if err := w.WriteID(2, b.NodeID); err != nil {
		return err
	}
	if err := w.WriteBool(3, b.IsUpdate); err != nil {
		return err
	}
	return w.WriteSubblock(4, func(sub *TaggedBlockWriter) error {
		return sub.WriteID(1, b.ParentID)
	})
}

func writeTreeNodeBlock(w *TaggedBlockWriter, b *TreeNodeBlock) error {
	g := b.Group
	if g == nil {
		return fmt.Errorf("rmscene: TreeNodeBlock has nil Group")
	}
	if err := w.WriteID(1, g.NodeID); err != nil {
		return err
	}
	if err := w.WriteLwwString(2, g.Label); err != nil {
		return err
	}
	if err := w.WriteLwwBool(3, g.Visible); err != nil {
		return err
	}
	if g.AnchorID != nil {
		if err := w.WriteLwwID(7, *g.AnchorID); err != nil {
			return err
		}
	}
	if g.AnchorType != nil {
		if err := w.WriteLwwByte(8, *g.AnchorType); err != nil {
			return err
		}
	}
	if g.AnchorThreshold != nil {
		if err := w.WriteLwwFloat(9, *g.AnchorThreshold); err != nil {
			return err
		}
	}
	if g.AnchorOriginX != nil {
		if err := w.WriteLwwFloat(10, *g.AnchorOriginX); err != nil {
			return err
		}
	}
	return nil
}

func writeSceneItemHeader(w *TaggedBlockWriter, parentID, itemID, leftID, rightID CrdtID, deletedLen uint32) error {
	if err := w.WriteID(1, parentID); err != nil {
		return err
	}
	if err := w.WriteID(2, itemID); err != nil {
		return err
	}
	if err := w.WriteID(3, leftID); err != nil {
		return err
	}
	if err := w.WriteID(4, rightID); err != nil {
		return err
	}
	return w.WriteInt(5, deletedLen)
}

func writeSceneGroupItemBlock(w *TaggedBlockWriter, b *SceneGroupItemBlock) error {
	if err := writeSceneItemHeader(w, b.ParentID, b.Item.ItemID, b.Item.LeftID, b.Item.RightID, b.Item.DeletedLength); err != nil {
		return err
	}
	if b.Item.HasValue {
		return w.WriteSubblock(6, func(sub *TaggedBlockWriter) error {
			if err := sub.writeUint8(ItemTypeGroup); err != nil {
				return err
			}
			if err := sub.WriteID(2, b.Item.Value); err != nil {
				return err
			}
			if len(b.ExtraValueData) > 0 {
				return sub.writeBytes(b.ExtraValueData)
			}
			return nil
		})
	}
	return nil
}

func writeSceneLineItemBlock(w *TaggedBlockWriter, b *SceneLineItemBlock) error {
	if err := writeSceneItemHeader(w, b.ParentID, b.Item.ItemID, b.Item.LeftID, b.Item.RightID, b.Item.DeletedLength); err != nil {
		return err
	}
	if !b.Item.HasValue || b.Item.Value == nil {
		return nil
	}
	line := b.Item.Value
	return w.WriteSubblock(6, func(sub *TaggedBlockWriter) error {
		if err := sub.writeUint8(ItemTypeLine); err != nil {
			return err
		}
		if err := sub.WriteInt(1, uint32(line.Tool)); err != nil {
			return err
		}
		if err := sub.WriteInt(2, uint32(line.Color)); err != nil {
			return err
		}
		if err := sub.WriteDouble(3, line.ThicknessScale); err != nil {
			return err
		}
		if err := sub.WriteFloat(4, line.StartingLength); err != nil {
			return err
		}
		if err := sub.WriteSubblock(5, func(pts *TaggedBlockWriter) error {
			for _, pt := range line.Points {
				if err := pts.writeFloat32(pt.X); err != nil {
					return err
				}
				if err := pts.writeFloat32(pt.Y); err != nil {
					return err
				}
				if err := pts.writeUint16(pt.Speed); err != nil {
					return err
				}
				if err := pts.writeUint16(pt.Width); err != nil {
					return err
				}
				if err := pts.writeUint8(pt.Direction); err != nil {
					return err
				}
				if err := pts.writeUint8(pt.Pressure); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		// Tag 6: unused timestamp
		if err := sub.WriteID(6, EndMarker); err != nil {
			return err
		}
		if line.MoveID != nil {
			if err := sub.WriteID(7, *line.MoveID); err != nil {
				return err
			}
		}
		if line.ColorRGBA != nil {
			if err := sub.WriteColor(8, *line.ColorRGBA); err != nil {
				return err
			}
		}
		if len(b.ExtraValueData) > 0 {
			return sub.writeBytes(b.ExtraValueData)
		}
		return nil
	})
}

func writeSceneGlyphItemBlock(w *TaggedBlockWriter, b *SceneGlyphItemBlock) error {
	if err := writeSceneItemHeader(w, b.ParentID, b.Item.ItemID, b.Item.LeftID, b.Item.RightID, b.Item.DeletedLength); err != nil {
		return err
	}
	if !b.Item.HasValue || b.Item.Value == nil {
		return nil
	}
	gr := b.Item.Value
	return w.WriteSubblock(6, func(sub *TaggedBlockWriter) error {
		if err := sub.writeUint8(ItemTypeGlyph); err != nil {
			return err
		}
		if gr.Start != nil {
			if err := sub.WriteInt(2, *gr.Start); err != nil {
				return err
			}
		}
		if err := sub.WriteInt(3, gr.Length); err != nil {
			return err
		}
		if err := sub.WriteInt(4, uint32(gr.Color)); err != nil {
			return err
		}
		if err := sub.WriteString(5, gr.Text); err != nil {
			return err
		}
		if err := sub.WriteSubblock(6, func(rb *TaggedBlockWriter) error {
			if err := rb.writeVaruint(uint64(len(gr.Rectangles))); err != nil {
				return err
			}
			for _, rect := range gr.Rectangles {
				if err := rb.writeFloat64(rect.X); err != nil {
					return err
				}
				if err := rb.writeFloat64(rect.Y); err != nil {
					return err
				}
				if err := rb.writeFloat64(rect.W); err != nil {
					return err
				}
				if err := rb.writeFloat64(rect.H); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if gr.ColorRGBA != nil {
			if err := sub.WriteColor(10, *gr.ColorRGBA); err != nil {
				return err
			}
		}
		if len(b.ExtraValueData) > 0 {
			return sub.writeBytes(b.ExtraValueData)
		}
		return nil
	})
}

func writeSceneImageInfoBlock(w *TaggedBlockWriter, b *SceneImageInfoBlock) error {
	keys := make([]string, 0, len(b.Images))
	for k := range b.Images {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	return w.WriteSubblock(1, func(sub *TaggedBlockWriter) error {
		if err := sub.writeVaruint(uint64(len(keys))); err != nil {
			return err
		}
		for _, k := range keys {
			info := b.Images[k]
			rawUUID, err := parseUUIDLE(k)
			if err != nil {
				return err
			}
			if err := sub.WriteSubblock(0, func(entry *TaggedBlockWriter) error {
				if err := entry.writeBytes(rawUUID); err != nil {
					return err
				}
				if err := entry.WriteLwwString(1, info.Filename); err != nil {
					return err
				}
				return entry.WriteLwwBytes(2, info.Flags)
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func writeSceneImageItemBlock(w *TaggedBlockWriter, b *SceneImageItemBlock) error {
	if err := writeSceneItemHeader(w, b.ParentID, b.Item.ItemID, b.Item.LeftID, b.Item.RightID, b.Item.DeletedLength); err != nil {
		return err
	}
	if !b.Item.HasValue || b.Item.Value == nil {
		return nil
	}
	img := b.Item.Value
	return w.WriteSubblock(6, func(sub *TaggedBlockWriter) error {
		if err := sub.writeUint8(ItemTypeImage); err != nil {
			return err
		}
		if err := sub.WriteLwwBytes(1, img.UUID); err != nil {
			return err
		}
		if err := sub.WriteID(2, img.Timestamp); err != nil {
			return err
		}
		if err := sub.WriteSubblock(3, func(vb *TaggedBlockWriter) error {
			if err := vb.writeVaruint(uint64(len(img.Vertices) * 4)); err != nil {
				return err
			}
			for _, v := range img.Vertices {
				if err := vb.writeFloat32(v.X); err != nil {
					return err
				}
				if err := vb.writeFloat32(v.Y); err != nil {
					return err
				}
				if err := vb.writeFloat32(v.U); err != nil {
					return err
				}
				if err := vb.writeFloat32(v.V); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if err := sub.WriteSubblock(4, func(ib *TaggedBlockWriter) error {
			if err := ib.writeVaruint(uint64(len(img.UnknownInts))); err != nil {
				return err
			}
			for _, u := range img.UnknownInts {
				if err := ib.writeUint32(u); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if img.MoveID != nil {
			if err := sub.WriteID(5, *img.MoveID); err != nil {
				return err
			}
		}
		if len(b.ExtraValueData) > 0 {
			return sub.writeBytes(b.ExtraValueData)
		}
		return nil
	})
}

func writeSceneInfoBlock(w *TaggedBlockWriter, b *SceneInfoBlock) error {
	if err := w.WriteLwwID(1, b.CurrentLayer); err != nil {
		return err
	}
	if b.BackgroundVisible != nil {
		if err := w.WriteLwwBool(2, *b.BackgroundVisible); err != nil {
			return err
		}
	}
	if b.RootDocumentVisible != nil {
		if err := w.WriteLwwBool(3, *b.RootDocumentVisible); err != nil {
			return err
		}
	}
	if b.PaperSize != nil {
		if err := w.WriteIntPair(5, *b.PaperSize); err != nil {
			return err
		}
	}
	if b.Viewport != nil {
		if err := w.WriteLwwDoubleRect(6, *b.Viewport); err != nil {
			return err
		}
	}
	if b.PaperSizeRaw != nil {
		if err := w.WriteDoublePair(7, *b.PaperSizeRaw); err != nil {
			return err
		}
	}
	if b.PaperSizeLWW != nil {
		if err := w.WriteLwwDoublePair(8, *b.PaperSizeLWW); err != nil {
			return err
		}
	}
	if b.UnknownByte9 != nil {
		if err := w.WriteLwwSubblockByte(9, *b.UnknownByte9); err != nil {
			return err
		}
	}
	return nil
}

func writeRootTextBlock(w *TaggedBlockWriter, b *RootTextBlock) error {
	if b.Value == nil {
		return fmt.Errorf("rmscene: RootTextBlock has nil Value")
	}
	if err := w.WriteID(1, b.BlockID); err != nil {
		return err
	}
	if err := w.WriteSubblock(2, func(sub *TaggedBlockWriter) error {
		// Subblock 1: Text items
		if err := sub.WriteSubblock(1, func(s1 *TaggedBlockWriter) error {
			return s1.WriteSubblock(1, func(list *TaggedBlockWriter) error {
				items := b.Value.Items.SequenceItems()
				if err := list.writeVaruint(uint64(len(items))); err != nil {
					return err
				}
				for _, it := range items {
					if err := writeTextItem(list, it); err != nil {
						return err
					}
				}
				return nil
			})
		}); err != nil {
			return err
		}

		// Subblock 2: Paragraph styles (deterministic CrdtID order)
		return sub.WriteSubblock(2, func(s2 *TaggedBlockWriter) error {
			return s2.WriteSubblock(1, func(list *TaggedBlockWriter) error {
				keys := make([]CrdtID, 0, len(b.Value.Styles))
				for k := range b.Value.Styles {
					keys = append(keys, k)
				}
				sort.Slice(keys, func(i, j int) bool {
					if keys[i].Part1 != keys[j].Part1 {
						return keys[i].Part1 < keys[j].Part1
					}
					return keys[i].Part2 < keys[j].Part2
				})
				if err := list.writeVaruint(uint64(len(keys))); err != nil {
					return err
				}
				for _, cid := range keys {
					var fields *ParagraphStyleFields
					if f, ok := b.Value.StyleFields[cid]; ok {
						fCopy := f
						fields = &fCopy
					}
					extra := b.Value.StyleExtraData[cid]
					if err := writeTextFormat(list, cid, b.Value.Styles[cid], fields, extra); err != nil {
						return err
					}
				}
				return nil
			})
		})
	}); err != nil {
		return err
	}

	if err := w.WriteSubblock(3, func(pos *TaggedBlockWriter) error {
		if err := pos.writeFloat64(b.Value.PosX); err != nil {
			return err
		}
		return pos.writeFloat64(b.Value.PosY)
	}); err != nil {
		return err
	}
	return w.WriteFloat(4, b.Value.Width)
}

func writeTextItem(w *TaggedBlockWriter, it CrdtSequenceItem[TextItemValue]) error {
	return w.WriteSubblock(0, func(sub *TaggedBlockWriter) error {
		if err := sub.WriteID(2, it.ItemID); err != nil {
			return err
		}
		if err := sub.WriteID(3, it.LeftID); err != nil {
			return err
		}
		if err := sub.WriteID(4, it.RightID); err != nil {
			return err
		}
		if err := sub.WriteInt(5, it.DeletedLength); err != nil {
			return err
		}
		if it.HasValue && it.DeletedLength == 0 {
			return sub.WriteStringWithFormat(6, it.Value.Text, it.Value.FormatCode)
		}
		return nil
	})
}

func writeTextFormat(w *TaggedBlockWriter, cid CrdtID, style LwwValue[ParagraphStyle], fields *ParagraphStyleFields, extra []byte) error {
	if err := w.writeCrdtID(cid); err != nil {
		return err
	}
	if err := w.WriteID(1, style.Timestamp); err != nil {
		return err
	}
	return w.WriteSubblock(2, func(sub *TaggedBlockWriter) error {
		if err := sub.WriteTaggedByte(1, uint8(style.Value)); err != nil {
			return err
		}
		if fields != nil && fields.Field2 != nil {
			if err := sub.WriteTaggedByte(2, *fields.Field2); err != nil {
				return err
			}
		}
		if fields != nil && fields.Field3 != nil {
			if err := sub.WriteInt(3, *fields.Field3); err != nil {
				return err
			}
		}
		if len(extra) > 0 {
			return sub.writeBytes(extra)
		}
		return nil
	})
}
